package sessions

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/id"
)

// reconcileFixture is one owner-teacher with a Monday 18:00 class starting
// 2026-03-01, its March sessions already materialised, and "now" pinned to
// 2026-03-02 (a Monday) at noon in Asia/Ho_Chi_Minh.
type reconcileFixture struct {
	svc     *Service
	deps    *testDeps
	sc      authctx.Scope
	anchor  authctx.Anchor
	classID uuid.UUID
}

func newReconcileFixture(t *testing.T, now time.Time) reconcileFixture {
	t.Helper()
	svc, deps := newTestService()
	svc.now = func() time.Time { return now }
	teacherID := id.New()
	sc := authctx.Scope{TeacherID: teacherID, CenterID: teacherID, IsOwner: true}
	deps.teachers.addTeacher(teacherID, "Asia/Ho_Chi_Minh")
	classID := deps.classes.addClass(teacherID, d("2026-03-01"), nil)
	deps.classes.addSchedule(classID, 1, "18:00", d("2026-03-01"), nil) // Monday
	if _, err := svc.ListRange(context.Background(), sc, classID, d("2026-03-01"), d("2026-03-31")); err != nil {
		t.Fatalf("materialise March: %v", err)
	}
	return reconcileFixture{
		svc: svc, deps: deps, sc: sc, classID: classID,
		anchor: authctx.Anchor{TeacherID: teacherID, CenterID: teacherID},
	}
}

func (f reconcileFixture) class() classes.Class { return *f.deps.classes.rows[f.classID].class }

func (f reconcileFixture) schedules() []classes.Schedule {
	return f.deps.classes.rows[f.classID].schedules
}

// liveDates lists the class's non-deleted session dates as YYYY-MM-DD.
func (f reconcileFixture) liveDates() map[string]*fakeSessionRow {
	out := map[string]*fakeSessionRow{}
	for _, r := range f.deps.repo.rows {
		if !r.deleted && r.ClassID == f.classID {
			out[r.SessionDate.Format(dateLayout)] = r
		}
	}
	return out
}

func noonVN(t *testing.T, day string) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := time.ParseInLocation(dateLayout, day, loc)
	if err != nil {
		t.Fatal(err)
	}
	return parsed.Add(12 * time.Hour)
}

func TestReconcileMovesWeekdayFromTomorrowAndKeepsToday(t *testing.T) {
	f := newReconcileFixture(t, noonVN(t, "2026-03-02"))
	ctx := context.Background()
	// The web's close-and-replace: the Monday row ends yesterday, a
	// Wednesday row starts today.
	rows := f.deps.classes.rows[f.classID]
	yesterday := d("2026-03-01")
	rows.schedules[0].EffectiveTo = &yesterday
	f.deps.classes.addSchedule(f.classID, 3, "18:00", d("2026-03-02"), nil)

	res, err := f.svc.Reconcile(ctx, f.anchor, f.class(), f.schedules())
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if len(res.Removed) != 4 || len(res.Retimed) != 0 {
		t.Fatalf("want the 4 future Mondays removed and nothing retimed, got %+v", res)
	}
	live := f.liveDates()
	if _, ok := live["2026-03-02"]; !ok || len(live) != 1 {
		t.Fatalf("only today's Monday session may survive, got %v", keys(live))
	}

	again, err := f.svc.Reconcile(ctx, f.anchor, f.class(), f.schedules())
	if err != nil {
		t.Fatalf("second reconcile: %v", err)
	}
	if len(again.Removed) != 0 || len(again.Retimed) != 0 {
		t.Fatalf("a second run must change nothing, got %+v", again)
	}

	// Reconcile never inserts; the next read materialises the Wednesdays.
	listed, err := f.svc.ListRange(ctx, f.sc, f.classID, d("2026-03-01"), d("2026-03-31"))
	if err != nil {
		t.Fatalf("list after reconcile: %v", err)
	}
	var weds int
	for _, s := range listed {
		if s.SessionDate.Weekday() == time.Wednesday {
			weds++
		}
	}
	if weds != 4 {
		t.Fatalf("want the 4 March Wednesdays generated on read, got %d", weds)
	}
}

func TestReconcileRetimesSameWeekday(t *testing.T) {
	f := newReconcileFixture(t, noonVN(t, "2026-03-02"))
	f.deps.classes.rows[f.classID].schedules[0].StartTime = "19:30"

	res, err := f.svc.Reconcile(context.Background(), f.anchor, f.class(), f.schedules())
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if len(res.Removed) != 0 || len(res.Retimed) != 4 {
		t.Fatalf("want 4 future Mondays retimed, got %+v", res)
	}
	for _, r := range res.Retimed {
		if r.From == nil || string(*r.From) != "18:00" || r.To == nil || string(*r.To) != "19:30" {
			t.Fatalf("retime %s must record 18:00 -> 19:30, got %v -> %v", r.ID, r.From, r.To)
		}
	}
	for day, r := range f.liveDates() {
		want := "19:30"
		if day == "2026-03-02" {
			want = "18:00" // today is never reconciled
		}
		if r.StartTime == nil || string(*r.StartTime) != want {
			t.Fatalf("%s: start_time %v, want %s", day, r.StartTime, want)
		}
	}
}

func TestReconcileInactiveClassRemovesOnlyUntouchedFutureSessions(t *testing.T) {
	for name, retire := range map[string]func(c *classes.Class){
		"archived": func(c *classes.Class) { c.Status = classes.StatusArchived },
		"deleted":  func(c *classes.Class) { c.DeletedAt = gorm.DeletedAt{Time: time.Now(), Valid: true} },
	} {
		t.Run(name, func(t *testing.T) {
			f := newReconcileFixture(t, noonVN(t, "2026-03-02"))
			live := f.liveDates()
			live["2026-03-16"].present = 1 // someone took attendance
			live["2026-03-23"].Status = StatusCancelled
			retire(f.deps.classes.rows[f.classID].class)

			res, err := f.svc.Reconcile(context.Background(), f.anchor, f.class(), f.schedules())
			if err != nil {
				t.Fatalf("reconcile: %v", err)
			}
			if res.ClassActive || len(res.Removed) != 2 {
				t.Fatalf("want the 2 untouched future sessions removed, got %+v", res)
			}
			got := f.liveDates()
			for _, day := range []string{"2026-03-02", "2026-03-16", "2026-03-23"} {
				if _, ok := got[day]; !ok {
					t.Fatalf("%s must survive (today, touched, or cancelled), live: %v", day, keys(got))
				}
			}

			// Reading the archived class back must not regenerate anything.
			listed, err := f.svc.ListRange(context.Background(), f.sc, f.classID, d("2026-03-01"), d("2026-03-31"))
			if err != nil {
				t.Fatalf("list: %v", err)
			}
			if len(listed) != 3 {
				t.Fatalf("an inactive class must not grow sessions on read, got %d", len(listed))
			}
		})
	}
}

func TestReconcileTodayFollowsTeacherTimezoneAcrossMidnight(t *testing.T) {
	// 17:30 UTC on 2026-03-08 is 00:30 on Monday 2026-03-09 in Vietnam: the
	// teacher's today is the 9th even though UTC is still on the 8th.
	f := newReconcileFixture(t, time.Date(2026, 3, 8, 17, 30, 0, 0, time.UTC))
	yesterday := d("2026-03-08")
	f.deps.classes.rows[f.classID].schedules[0].EffectiveTo = &yesterday

	res, err := f.svc.Reconcile(context.Background(), f.anchor, f.class(), f.schedules())
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if len(res.Removed) != 3 {
		t.Fatalf("want 16, 23 and 30 March removed, got %+v", res)
	}
	got := f.liveDates()
	for _, day := range []string{"2026-03-02", "2026-03-09"} {
		if _, ok := got[day]; !ok {
			t.Fatalf("%s is today or earlier in the teacher's zone and must survive, live: %v", day, keys(got))
		}
	}
}

func TestListRangeSkipsGenerationForInactiveClass(t *testing.T) {
	svc, deps := newTestService()
	ctx := context.Background()
	teacherID := id.New()
	sc := authctx.Scope{TeacherID: teacherID, CenterID: teacherID, IsOwner: true}
	deps.teachers.addTeacher(teacherID, "Asia/Ho_Chi_Minh")
	classID := deps.classes.addClass(teacherID, d("2026-01-01"), nil)
	deps.classes.addSchedule(classID, 2, "18:00", d("2026-01-01"), nil)
	deps.classes.rows[classID].class.Status = classes.StatusArchived

	for name, list := range map[string]func() ([]Detail, error){
		"ListRange": func() ([]Detail, error) { return svc.ListRange(ctx, sc, classID, d("2026-01-01"), d("2026-01-31")) },
		"ListRangeReadable": func() ([]Detail, error) {
			return svc.ListRangeReadable(ctx, sc, classID, d("2026-01-01"), d("2026-01-31"))
		},
	} {
		got, err := list()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(got) != 0 {
			t.Fatalf("%s generated %d sessions for an archived class", name, len(got))
		}
	}
}

func keys(m map[string]*fakeSessionRow) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
