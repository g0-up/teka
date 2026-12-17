package sessions

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
)

// fakeCycleHook answers ClassCycleFree from a set of cycle classes and
// records every call the session writes make into it.
type fakeCycleHook struct {
	cycled     map[uuid.UUID]bool
	freeErr    error
	refuse     error
	freeChecks int
	causes     []string
	published  int
}

func (h *fakeCycleHook) ClassCycleFree(_ context.Context, _, classID uuid.UUID) (bool, error) {
	h.freeChecks++
	if h.freeErr != nil {
		return false, h.freeErr
	}
	return !h.cycled[classID], nil
}

func (h *fakeCycleHook) SessionCountChanged(_ context.Context, _ authctx.Scope, _ uuid.UUID, _ time.Time, cause string) (func(), error) {
	h.causes = append(h.causes, cause)
	if h.refuse != nil {
		return nil, h.refuse
	}
	return func() { h.published++ }, nil
}

type boundaryFixture struct {
	svc     *Service
	deps    *testDeps
	sc      authctx.Scope
	classID uuid.UUID
	rows    []Detail
}

func newBoundaryFixture(t *testing.T, hook CycleBoundaryHook) boundaryFixture {
	t.Helper()
	svc, deps := newTestService()
	if hook != nil {
		svc.SetCycleBoundaryHook(hook)
	}
	teacherID := uuid.New()
	sc := authctx.Scope{TeacherID: teacherID, CenterID: teacherID, IsOwner: true}
	deps.teachers.addTeacher(teacherID, "Asia/Ho_Chi_Minh")
	classID := deps.classes.addClass(teacherID, d("2026-01-01"), nil)
	deps.classes.addSchedule(classID, 2, "18:00", d("2026-01-01"), nil) // Tuesday
	rows, err := svc.ListRange(context.Background(), sc, classID, d("2026-01-01"), d("2026-01-31"))
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	return boundaryFixture{svc: svc, deps: deps, sc: sc, classID: classID, rows: rows}
}

// runCountedWrites runs every write that changes the counted sessions of a
// class: cancel, uncancel, delete, an ad-hoc session and a cancel by date.
func (fx boundaryFixture) runCountedWrites(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	if _, err := fx.svc.Cancel(ctx, fx.sc, fx.rows[0].ID, "nghỉ lễ"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := fx.svc.Uncancel(ctx, fx.sc, fx.rows[0].ID); err != nil {
		t.Fatalf("uncancel: %v", err)
	}
	if err := fx.svc.Delete(ctx, fx.sc, fx.rows[1].ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := fx.svc.CreateAdHoc(ctx, fx.sc, fx.classID, CreateSessionRequest{SessionDate: "2026-01-15", StartTime: "10:00"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := fx.svc.CancelOnDate(ctx, fx.sc, fx.classID, CancelOnDateRequest{Date: "2026-02-03", Reason: "nghỉ Tết"}); err != nil {
		t.Fatalf("cancel on date: %v", err)
	}
}

// calendar renders the class's live sessions without their ids, so two
// fixtures that ran the same writes compare equal.
func (fx boundaryFixture) calendar() []string {
	var out []string
	for _, r := range fx.deps.repo.rows {
		if r.deleted || r.ClassID != fx.classID {
			continue
		}
		reason := ""
		if r.CancelReason != nil {
			reason = *r.CancelReason
		}
		out = append(out, fmt.Sprintf("%s %s %q", r.SessionDate.Format("2006-01-02"), r.Status, reason))
	}
	sort.Strings(out)
	return out
}

// A class with no cycle writes its sessions as it did before cycles
// existed: no exclusive class lock, no cycle hook, the same calendar after.
func TestSessionWritesOfAClassWithoutCyclesSkipTheCyclePath(t *testing.T) {
	hook := &fakeCycleHook{}
	hooked := newBoundaryFixture(t, hook)
	hooked.runCountedWrites(t)

	if hooked.deps.repo.exclusiveLocks != 0 {
		t.Fatalf("a class without cycles took the exclusive class lock %d times", hooked.deps.repo.exclusiveLocks)
	}
	if len(hook.causes) != 0 || hook.published != 0 {
		t.Fatalf("a class without cycles reached the cycle hook: %v", hook.causes)
	}
	if hook.freeChecks != 5 {
		t.Fatalf("each of the 5 writes must check the class once, got %d checks", hook.freeChecks)
	}

	plain := newBoundaryFixture(t, nil)
	plain.runCountedWrites(t)
	got, want := hooked.calendar(), plain.calendar()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("calendar with the hook wired = %v, without it = %v", got, want)
	}
}

// A class with cycles takes the exclusive class lock and reports every
// write to the hook, which publishes after the commit.
func TestSessionWritesOfACycleClassGoThroughTheHook(t *testing.T) {
	hook := &fakeCycleHook{cycled: map[uuid.UUID]bool{}}
	fx := newBoundaryFixture(t, hook)
	hook.cycled[fx.classID] = true
	fx.runCountedWrites(t)

	want := []string{BoundaryCauseCancel, BoundaryCauseUncancel, BoundaryCauseDelete, BoundaryCauseCreate, BoundaryCauseCancel}
	if fmt.Sprint(hook.causes) != fmt.Sprint(want) {
		t.Fatalf("hook causes = %v, want %v", hook.causes, want)
	}
	if hook.published != len(want) {
		t.Fatalf("published %d events, want %d", hook.published, len(want))
	}
	if fx.deps.repo.exclusiveLocks != len(want) {
		t.Fatalf("exclusive class locks = %d, want one per write (%d)", fx.deps.repo.exclusiveLocks, len(want))
	}
}

// A refusal from either step of the hook fails the write and publishes
// nothing.
func TestSessionWriteFailsWithTheHook(t *testing.T) {
	ctx := context.Background()

	frozen := apperror.Conflict("the session belongs to closed cycles")
	refusing := &fakeCycleHook{cycled: map[uuid.UUID]bool{}, refuse: frozen}
	fx := newBoundaryFixture(t, refusing)
	refusing.cycled[fx.classID] = true
	if _, err := fx.svc.Cancel(ctx, fx.sc, fx.rows[0].ID, "nghỉ"); !errors.Is(err, frozen) {
		t.Fatalf("a refused cycle write must fail with the refusal, got %v", err)
	}
	if refusing.published != 0 {
		t.Fatal("a refused write must publish nothing")
	}

	broken := errors.New("connection reset")
	failing := &fakeCycleHook{freeErr: broken}
	fx = newBoundaryFixture(t, failing)
	if _, err := fx.svc.Cancel(ctx, fx.sc, fx.rows[0].ID, "nghỉ"); !errors.Is(err, broken) {
		t.Fatalf("a failed cycle check must fail the write, got %v", err)
	}
	if failing.causes != nil || fx.deps.repo.exclusiveLocks != 0 {
		t.Fatal("a failed cycle check must not go on to the cycle path")
	}
}
