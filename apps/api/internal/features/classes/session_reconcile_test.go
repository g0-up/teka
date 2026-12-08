package classes

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/id"
)

// reconcileCall is one ReconcileFutureSessions invocation as the fake saw it.
type reconcileCall struct {
	anchor    authctx.Anchor
	class     Class
	schedules []Schedule
}

type fakeReconciler struct {
	calls []reconcileCall
	err   error
}

func (f *fakeReconciler) ReconcileFutureSessions(_ context.Context, a authctx.Anchor, class Class, schedules []Schedule) error {
	f.calls = append(f.calls, reconcileCall{anchor: a, class: class, schedules: schedules})
	return f.err
}

// reconcileSetup creates a member's class and returns an owner scope of the
// same center, so every assertion can check the reconciler is anchored on
// the class's own teacher rather than the acting owner.
func reconcileSetup(t *testing.T) (*Service, *fakeRepository, *fakeReconciler, authctx.Scope, *Class) {
	t.Helper()
	svc, repo := newTestService()
	rec := &fakeReconciler{}
	svc.SetSessionReconciler(rec)
	member := memberScope()
	class, err := svc.Create(context.Background(), member, validCreateRequest())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	owner := authctx.Scope{TeacherID: id.New(), CenterID: member.CenterID, IsOwner: true}
	return svc, repo, rec, owner, class
}

func assertOneCall(t *testing.T, rec *fakeReconciler, class *Class) reconcileCall {
	t.Helper()
	if len(rec.calls) != 1 {
		t.Fatalf("want exactly one reconcile, got %d", len(rec.calls))
	}
	call := rec.calls[0]
	want := authctx.Anchor{TeacherID: class.TeacherID, CenterID: class.CenterID}
	if call.anchor != want || call.class.ID != class.ID {
		t.Fatalf("reconcile must be anchored on the class's own teacher and center, got %+v for class %s", call.anchor, call.class.ID)
	}
	return call
}

func TestScheduleWritesReconcileSessionsWithTheFullTimetable(t *testing.T) {
	ctx := context.Background()
	monday := int16(1)

	t.Run("AddSchedule", func(t *testing.T) {
		svc, _, rec, owner, class := reconcileSetup(t)
		if _, err := svc.AddSchedule(ctx, owner, class.ID, ScheduleRequest{Weekday: &monday, StartTime: "08:00", DurationMin: 60}); err != nil {
			t.Fatalf("add schedule: %v", err)
		}
		if call := assertOneCall(t, rec, class); len(call.schedules) != 2 {
			t.Fatalf("reconcile must see the new row alongside the existing one, got %d", len(call.schedules))
		}
	})

	t.Run("AddScheduleAnchored", func(t *testing.T) {
		svc, _, rec, _, class := reconcileSetup(t)
		a := authctx.Anchor{TeacherID: class.TeacherID, CenterID: class.CenterID}
		if _, err := svc.AddScheduleAnchored(ctx, a, class.ID, class.StartDate, ScheduleRequest{Weekday: &monday, StartTime: "08:00", DurationMin: 60}); err != nil {
			t.Fatalf("add schedule anchored: %v", err)
		}
		if call := assertOneCall(t, rec, class); len(call.schedules) != 2 {
			t.Fatalf("reconcile must see the imported row, got %d", len(call.schedules))
		}
	})

	t.Run("UpdateSchedule", func(t *testing.T) {
		svc, _, rec, owner, class := reconcileSetup(t)
		if _, err := svc.UpdateSchedule(ctx, owner, class.ID, class.Schedules[0].ID, UpdateScheduleRequest{
			Weekday: &monday, StartTime: "19:00", DurationMin: 90, EffectiveFrom: "2026-01-05",
		}); err != nil {
			t.Fatalf("update schedule: %v", err)
		}
		call := assertOneCall(t, rec, class)
		if len(call.schedules) != 1 || call.schedules[0].Weekday != monday || call.schedules[0].StartTime != "19:00" {
			t.Fatalf("reconcile must see the edited row, got %+v", call.schedules)
		}
	})

	t.Run("DeleteSchedule", func(t *testing.T) {
		svc, _, rec, owner, class := reconcileSetup(t)
		if err := svc.DeleteSchedule(ctx, owner, class.ID, class.Schedules[0].ID); err != nil {
			t.Fatalf("delete schedule: %v", err)
		}
		if call := assertOneCall(t, rec, class); len(call.schedules) != 0 {
			t.Fatalf("reconcile must no longer see the deleted row, got %d", len(call.schedules))
		}
	})
}

func TestClassLifecycleWritesReconcileSessions(t *testing.T) {
	ctx := context.Background()

	t.Run("Archive", func(t *testing.T) {
		svc, _, rec, owner, class := reconcileSetup(t)
		if _, err := svc.Archive(ctx, owner, class.ID); err != nil {
			t.Fatalf("archive: %v", err)
		}
		if call := assertOneCall(t, rec, class); call.class.Status != StatusArchived {
			t.Fatalf("reconcile must see the class archived, got %q", call.class.Status)
		}
	})

	t.Run("Delete", func(t *testing.T) {
		svc, _, rec, owner, class := reconcileSetup(t)
		if err := svc.Delete(ctx, owner, class.ID); err != nil {
			t.Fatalf("delete: %v", err)
		}
		if call := assertOneCall(t, rec, class); !call.class.DeletedAt.Valid {
			t.Fatalf("reconcile must see the class deleted")
		}
	})

	t.Run("Update window change", func(t *testing.T) {
		svc, _, rec, owner, class := reconcileSetup(t)
		req := UpdateClassRequest{Name: class.Name, StartDate: "2026-01-05", EndDate: "2026-03-31", DefaultUnitPrice: int64Ptr(150_000)}
		if _, err := svc.Update(ctx, owner, class.ID, req); err != nil {
			t.Fatalf("update: %v", err)
		}
		call := assertOneCall(t, rec, class)
		if call.class.EndDate == nil || call.class.EndDate.Format(dateLayout) != "2026-03-31" {
			t.Fatalf("reconcile must see the new end date, got %v", call.class.EndDate)
		}
	})

	t.Run("Update without window change", func(t *testing.T) {
		svc, _, rec, owner, class := reconcileSetup(t)
		req := UpdateClassRequest{Name: "Toán 8A", StartDate: "2026-01-05", DefaultUnitPrice: int64Ptr(150_000)}
		if _, err := svc.Update(ctx, owner, class.ID, req); err != nil {
			t.Fatalf("update: %v", err)
		}
		if len(rec.calls) != 0 {
			t.Fatalf("a rename must not reconcile sessions, got %d calls", len(rec.calls))
		}
	})
}

// A write that waited on the class lock applies its request to the row as
// it stands when the lock is granted: an archive committed in the meantime
// survives an edit that saves the row whole, and a handoff committed in the
// meantime neither turns an owner's write into a 404 nor leaves the
// reconciler anchored on the previous teacher.
func TestClassWritesApplyToTheRowCommittedBeforeTheirLock(t *testing.T) {
	ctx := context.Background()

	t.Run("Update keeps a concurrent archive", func(t *testing.T) {
		svc, repo, _, owner, class := reconcileSetup(t)
		repo.beforeLock = func() { repo.classes[class.ID].Status = StatusArchived }
		req := UpdateClassRequest{Name: "Toán 8A", StartDate: "2026-01-05", DefaultUnitPrice: int64Ptr(150_000)}
		got, err := svc.Update(ctx, owner, class.ID, req)
		if err != nil {
			t.Fatalf("update: %v", err)
		}
		if got.Status != StatusArchived || repo.classes[class.ID].Status != StatusArchived {
			t.Fatalf("an edit must not un-archive the class, got %q stored %q", got.Status, repo.classes[class.ID].Status)
		}
		if repo.classes[class.ID].Name != "Toán 8A" {
			t.Fatalf("the edit itself must still land, got name %q", repo.classes[class.ID].Name)
		}
	})

	monday := int16(1)
	writes := map[string]func(svc *Service, sc authctx.Scope, class *Class) error{
		"Archive": func(svc *Service, sc authctx.Scope, class *Class) error {
			_, err := svc.Archive(ctx, sc, class.ID)
			return err
		},
		"Delete": func(svc *Service, sc authctx.Scope, class *Class) error {
			return svc.Delete(ctx, sc, class.ID)
		},
		"Update": func(svc *Service, sc authctx.Scope, class *Class) error {
			_, err := svc.Update(ctx, sc, class.ID, UpdateClassRequest{Name: class.Name, StartDate: "2026-01-05", EndDate: "2026-03-31", DefaultUnitPrice: int64Ptr(150_000)})
			return err
		},
		"UpdateSchedule": func(svc *Service, sc authctx.Scope, class *Class) error {
			_, err := svc.UpdateSchedule(ctx, sc, class.ID, class.Schedules[0].ID, UpdateScheduleRequest{Weekday: &monday, StartTime: "09:00", DurationMin: 60, EffectiveFrom: "2026-01-05"})
			return err
		},
		"DeleteSchedule": func(svc *Service, sc authctx.Scope, class *Class) error {
			return svc.DeleteSchedule(ctx, sc, class.ID, class.Schedules[0].ID)
		},
		"AddSchedule": func(svc *Service, sc authctx.Scope, class *Class) error {
			_, err := svc.AddSchedule(ctx, sc, class.ID, ScheduleRequest{Weekday: &monday, StartTime: "10:00", DurationMin: 60})
			return err
		},
	}
	for name, write := range writes {
		t.Run(name+" after a handoff", func(t *testing.T) {
			svc, repo, rec, owner, class := reconcileSetup(t)
			successor := handOffWhileLocking(repo, class.ID)
			if err := write(svc, owner, class); err != nil {
				t.Fatalf("an owner's write must not fail because the class changed hands while it waited: %v", err)
			}
			if len(rec.calls) != 1 || rec.calls[0].anchor.TeacherID != successor {
				t.Fatalf("reconcile must be anchored on the class's current teacher %s, got %+v", successor, rec.calls)
			}
			for _, s := range repo.liveSchedules(class.ID) {
				if s.TeacherID != successor {
					t.Fatalf("schedule %s must carry the class's current teacher %s, got %s", s.ID, successor, s.TeacherID)
				}
			}
		})
	}

	t.Run("LockForReconcile after a handoff", func(t *testing.T) {
		svc, repo, _, owner, class := reconcileSetup(t)
		want := len(repo.liveSchedules(class.ID))
		successor := handOffWhileLocking(repo, class.ID)
		got, schedules, err := svc.LockForReconcile(ctx, owner, class.ID)
		if err != nil {
			t.Fatalf("a handoff while the lock was pending must not hide the class: %v", err)
		}
		if got.TeacherID != successor {
			t.Fatalf("locked class teacher = %s, want the successor %s", got.TeacherID, successor)
		}
		if len(schedules) != want || want == 0 {
			t.Fatalf("timetable must be listed under the successor's anchor: got %d schedules, want %d", len(schedules), want)
		}
	})
}

// handOffWhileLocking arranges for the class to change hands, schedules
// included as the real handoff does, at the moment the next class lock is
// granted, and returns the successor teacher.
func handOffWhileLocking(repo *fakeRepository, classID uuid.UUID) uuid.UUID {
	successor := id.New()
	repo.beforeLock = func() {
		repo.beforeLock = nil
		repo.classes[classID].TeacherID = successor
		for _, s := range repo.schedules {
			if s.ClassID == classID {
				s.TeacherID = successor
			}
		}
	}
	return successor
}

func TestReconcileFailureFailsTheWrite(t *testing.T) {
	svc, _, rec, owner, class := reconcileSetup(t)
	rec.err = errors.New("boom")
	monday := int16(1)
	if _, err := svc.AddSchedule(context.Background(), owner, class.ID, ScheduleRequest{Weekday: &monday, StartTime: "08:00", DurationMin: 60}); err == nil {
		t.Fatalf("a failed reconcile must fail the schedule write so its transaction rolls back")
	}
}

func TestOutOfScopeLifecycleWritesAre404AndNeverReconcile(t *testing.T) {
	ctx := context.Background()
	svc, _, rec, _, class := reconcileSetup(t)
	outsider := ownerScope() // owner of a different center

	_, err := svc.Archive(ctx, outsider, class.ID)
	if apperror.From(err).Code != apperror.CodeNotFound {
		t.Fatalf("archiving another center's class must be 404, got %v", err)
	}
	err = svc.DeleteSchedule(ctx, outsider, class.ID, class.Schedules[0].ID)
	if apperror.From(err).Code != apperror.CodeNotFound {
		t.Fatalf("deleting another center's schedule must be 404, got %v", err)
	}
	err = svc.DeleteSchedule(ctx, outsider, class.ID, uuid.New())
	if apperror.From(err).Code != apperror.CodeNotFound {
		t.Fatalf("deleting a missing schedule of another center's class must be 404, got %v", err)
	}
	if len(rec.calls) != 0 {
		t.Fatalf("an out-of-scope write must never reach the reconciler, got %d calls", len(rec.calls))
	}
}

func TestLockForReconcileReturnsTheLiveTimetableAndHonoursScope(t *testing.T) {
	ctx := context.Background()
	svc, _, _, owner, class := reconcileSetup(t)
	monday := int16(1)
	if _, err := svc.AddSchedule(ctx, owner, class.ID, ScheduleRequest{Weekday: &monday, StartTime: "08:00", DurationMin: 60}); err != nil {
		t.Fatalf("add schedule: %v", err)
	}
	if _, err := svc.Archive(ctx, owner, class.ID); err != nil {
		t.Fatalf("archive: %v", err)
	}

	got, schedules, err := svc.LockForReconcile(ctx, owner, class.ID)
	if err != nil {
		t.Fatalf("lock for reconcile: %v", err)
	}
	if got.ID != class.ID || got.Status != StatusArchived || len(schedules) != 2 {
		t.Fatalf("want the archived class with both schedules, got %s %q and %d schedules", got.ID, got.Status, len(schedules))
	}

	if _, _, err := svc.LockForReconcile(ctx, ownerScope(), class.ID); apperror.From(err).Code != apperror.CodeNotFound {
		t.Fatalf("another center's class must be 404, got %v", err)
	}
}
