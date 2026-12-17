//go:build integration

package billing_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/attendance"
	"teka/apps/api/internal/features/billing"
	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/classstaff"
	"teka/apps/api/internal/features/enrollments"
	"teka/apps/api/internal/features/sessions"
	"teka/apps/api/internal/features/teachers"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/events"
	"teka/apps/api/internal/testutil"
)

// cycleDeps is the router's wiring of the cycle lifecycle: the session hook
// and the class tuition port both point at the cycle service.
type cycleDeps struct {
	db       *gorm.DB
	cycles   *billing.CycleService
	billing  *billing.Service
	classes  *classes.Service
	sessions *sessions.Service
	events   *eventRecorder
}

// eventRecorder keeps every event published on a synchronous bus.
type eventRecorder struct {
	mu  sync.Mutex
	got []events.Event
}

func (r *eventRecorder) record(_ context.Context, e events.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.got = append(r.got, e)
}

func (r *eventRecorder) boundaryMoves() []billing.CycleBoundaryMoved {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []billing.CycleBoundaryMoved
	for _, e := range r.got {
		if m, ok := e.(billing.CycleBoundaryMoved); ok {
			out = append(out, m)
		}
	}
	return out
}

func (r *eventRecorder) realignments() []billing.EnrollmentPricesRealigned {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []billing.EnrollmentPricesRealigned
	for _, e := range r.got {
		if m, ok := e.(billing.EnrollmentPricesRealigned); ok {
			out = append(out, m)
		}
	}
	return out
}

func newCycleDeps(t *testing.T) cycleDeps {
	t.Helper()
	db := testutil.StartPostgres(t)
	txMgr := database.NewTxManager(db)
	recorder := &eventRecorder{}
	bus := events.NewSync()
	bus.Subscribe("test-recorder", 0, recorder.record)

	classesSvc := classes.NewService(classes.NewRepository(db), txMgr, classstaff.NewRepository(db))
	teachersSvc := teachers.NewService(teachers.NewRepository(db))
	enrollmentsSvc := enrollments.NewService(enrollments.NewRepository(db), nil)
	sessionsSvc := sessions.NewService(sessions.NewRepository(db), classesSvc, teachersSvc, enrollmentsSvc)
	classesSvc.SetSessionReconciler(sessionsSvc)
	attendanceSvc := attendance.NewService(attendance.NewRepository(db), enrollmentsSvc, sessionsSvc, txMgr)
	billingSvc := billing.NewService(billing.NewRepository(db, attendanceSvc), txMgr, sessionsSvc, enrollmentsSvc)
	cycleSvc := billing.NewCycleService(db, txMgr, sessionsSvc, enrollmentsSvc, bus)
	sessionsSvc.SetCycleBoundaryHook(cycleSvc)
	classesSvc.SetCycleBilling(cycleSvc)
	return cycleDeps{db: db, cycles: cycleSvc, billing: billingSvc, classes: classesSvc, sessions: sessionsSvc, events: recorder}
}

// day formats a date the way the cycle endpoints take and return it.
func day(d time.Time) string { return d.Format("2006-01-02") }

// dailyCycleClass is a cycle class of n sessions at 100000 a session that
// meets every day from start, so the k-th session of a chain anchored on
// start falls on start+k-1. It returns the schedule row of each weekday.
func dailyCycleClass(t *testing.T, db *gorm.DB, teacherID uuid.UUID, start time.Time, n int) (*classes.Class, map[time.Weekday]*classes.Schedule) {
	t.Helper()
	class := testutil.Class(t, db, teacherID,
		testutil.WithClassStartDate(start),
		testutil.WithClassUnitPrice(100_000),
		testutil.WithClassCycleTuition(n, 7, 2))
	schedules := make(map[time.Weekday]*classes.Schedule, 7)
	for wd := time.Sunday; wd <= time.Saturday; wd++ {
		schedules[wd] = testutil.Schedule(t, db, class, int16(wd), "18:00")
	}
	return class, schedules
}

// enrol puts a new student of their own family into the class from startedOn.
func enrol(t *testing.T, db *gorm.DB, teacherID, classID uuid.UUID, name string, startedOn time.Time) *enrollments.Enrollment {
	t.Helper()
	contact := testutil.Contact(t, db, teacherID, testutil.WithContactFullName("PH "+name))
	student := testutil.Student(t, db, teacherID, contact.ID, testutil.WithStudentFullName(name))
	return testutil.Enrollment(t, db, teacherID, student.ID, classID, startedOn)
}

func ids(es ...*enrollments.Enrollment) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.ID.String()
	}
	return out
}

// storedCycle reloads a cycle row as it is stored.
func storedCycle(t *testing.T, db *gorm.DB, cycleID uuid.UUID) billing.Cycle {
	t.Helper()
	var c billing.Cycle
	require.NoError(t, db.Take(&c, "id = ?", cycleID).Error)
	return c
}

// requireCode asserts err is an API error with the given code.
func requireCode(t *testing.T, err error, code string) {
	t.Helper()
	require.Error(t, err)
	require.Equal(t, code, apperror.From(err).Code, "error: %v", err)
}

// requireInvalid asserts a validation error naming field.
func requireInvalid(t *testing.T, err error, field string) {
	t.Helper()
	requireCode(t, err, apperror.CodeValidation)
	require.Contains(t, apperror.From(err).Fields, field)
}

// closedDetails reads the dates a CYCLE_CLOSED_MONTH error carries.
func closedDetails(t *testing.T, err error) billing.ClosedMonthDetails {
	t.Helper()
	requireCode(t, err, billing.CodeCycleClosedMonth)
	var detailed *billing.DetailedError
	require.True(t, errors.As(err, &detailed))
	details, ok := detailed.Details.(billing.ClosedMonthDetails)
	require.True(t, ok)
	return details
}

// closedMonth stores a closed teacher month of the scope's teacher over
// [start, end].
func closedMonth(t *testing.T, db *gorm.DB, sc authctx.Scope, start, end time.Time) *billing.Period {
	t.Helper()
	p := insertOpenPeriod(t, db, sc, start, end)
	setPeriodStatus(t, db, p, billing.PeriodClosed)
	return p
}

func setPeriodStatus(t *testing.T, db *gorm.DB, p *billing.Period, status string) {
	t.Helper()
	require.NoError(t, db.Model(&billing.Period{}).Where("id = ?", p.ID).Update("status", status).Error)
}

// grant gives a member teacher one permission key outright.
func grant(t *testing.T, db *gorm.DB, teacherID, centerID uuid.UUID, key string) {
	t.Helper()
	require.NoError(t, db.Exec(`
		INSERT INTO center_member_permissions (teacher_id, center_id, permission_key, allowed)
		VALUES (?, ?, ?, TRUE)`, teacherID, centerID, key).Error)
}

// The whole flow of one chain: open Đợt 1 over a running timetable, bill a
// student who joins mid-cycle for the sessions left, issue, move a due date,
// discard a draft, open Đợt 2 from where Đợt 1 ends and undo it again.
func TestCycleLifecycleFromOpenToNext(t *testing.T) {
	t.Parallel()
	d := newCycleDeps(t)
	ctx := context.Background()
	_, owner := testutil.Teacher(t, d.db)
	sc := testutil.ScopeFor(t, d.db, owner.ID)
	today := hcmToday(t)
	start := today.AddDate(0, 0, -2)
	class, _ := dailyCycleClass(t, d.db, owner.ID, start, 4)
	an := enrol(t, d.db, owner.ID, class.ID, "An", start)
	binh := enrol(t, d.db, owner.ID, class.ID, "Bình", start)

	draft, err := d.cycles.Draft(ctx, sc, class.ID, billing.CycleDraftQuery{FirstSession: day(start)})
	require.NoError(t, err)
	require.Equal(t, "ok", draft.Status)
	require.Equal(t, "first", draft.Kind)
	require.Equal(t, 1, draft.CycleNo)
	require.Equal(t, day(today.AddDate(0, 0, 1)), *draft.ProjectedEnd)
	require.Len(t, draft.Students, 2)

	opened, err := d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{
		CycleNo:      ptr(1),
		FirstSession: day(start), EnrollmentIDs: ids(an, binh),
	})
	require.NoError(t, err)
	c1 := opened.Cycle
	require.Equal(t, 1, c1.No)
	require.Equal(t, day(start), c1.AnchorStart)
	require.Equal(t, day(start), *c1.First)
	require.Equal(t, day(today.AddDate(0, 0, 1)), *c1.Last)
	require.Equal(t, 3, c1.Passed, "sessions up to and including today have passed")
	require.Equal(t, 1, c1.Remaining)
	require.True(t, c1.Running)
	require.True(t, c1.EndingSoon, "one session left is within remind_at")
	require.Equal(t, day(start.AddDate(0, 0, 7)), c1.DueOn)
	require.Len(t, opened.Invoices, 2)
	for _, inv := range opened.Invoices {
		require.Equal(t, billing.InvoiceDraft, inv.Status)
		require.Equal(t, 4, inv.Quantity)
		require.EqualValues(t, 400_000, inv.TotalDue)
	}
	stored := storedCycle(t, d.db, c1.ID)
	require.Equal(t, day(start), day(stored.PeriodStart))
	require.Equal(t, day(today.AddDate(0, 0, 1)), day(stored.PeriodEnd))
	require.Equal(t, class.TeacherID, stored.TeacherID)

	// A student who joins on the last session pays for that one session,
	// due a week after it; asking again returns the same invoice.
	joinedOn := today.AddDate(0, 0, 1)
	chi := enrol(t, d.db, owner.ID, class.ID, "Chi", joinedOn)
	chiInv, created, err := d.cycles.AddInvoice(ctx, sc, c1.ID, billing.CreateCycleInvoiceRequest{EnrollmentID: chi.ID.String()})
	require.NoError(t, err)
	require.True(t, created)
	require.Equal(t, 1, chiInv.Quantity)
	require.EqualValues(t, 100_000, chiInv.TotalDue)
	require.Equal(t, day(joinedOn.AddDate(0, 0, 7)), *chiInv.DueOn)
	again, created, err := d.cycles.AddInvoice(ctx, sc, c1.ID, billing.CreateCycleInvoiceRequest{EnrollmentID: chi.ID.String()})
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, chiInv.ID, again.ID)

	late := enrol(t, d.db, owner.ID, class.ID, "Dũng", today.AddDate(0, 0, 2))
	_, _, err = d.cycles.AddInvoice(ctx, sc, c1.ID, billing.CreateCycleInvoiceRequest{EnrollmentID: late.ID.String()})
	requireInvalid(t, err, "enrollment_id")

	anInv := invoiceOf(t, opened.Invoices, an)
	issued, err := d.cycles.Issue(ctx, sc, anInv.ID)
	require.NoError(t, err)
	require.Equal(t, billing.InvoiceIssued, issued.Status)
	_, err = d.cycles.Issue(ctx, sc, anInv.ID)
	requireCode(t, err, apperror.CodeConflict)
	requireCode(t, d.cycles.DiscardInvoice(ctx, sc, anInv.ID), apperror.CodeConflict)

	moved, err := d.cycles.SetDueDate(ctx, sc, anInv.ID, billing.UpdateDueDateRequest{DueOn: day(today.AddDate(0, 0, 10))})
	require.NoError(t, err)
	require.Equal(t, day(today.AddDate(0, 0, 10)), *moved.DueOn)

	require.NoError(t, d.cycles.DiscardInvoice(ctx, sc, chiInv.ID))
	detail, err := d.cycles.Detail(ctx, sc, c1.ID)
	require.NoError(t, err)
	require.Len(t, detail.Invoices, 2)
	require.Len(t, detail.Track, 4)
	var without []uuid.UUID
	for _, cand := range detail.WithoutInvoice {
		without = append(without, cand.EnrollmentID)
	}
	require.Equal(t, []uuid.UUID{chi.ID}, without, "a discarded student shows again; one joining after the cycle does not")

	requireCode(t, d.cycles.DeleteCycle(ctx, sc, c1.ID), billing.CodeCycleNotDeletable)

	// Đợt 2 continues the chain from the session after Đợt 1's last.
	next, err := d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{CycleNo: ptr(2), EnrollmentIDs: ids(an)})
	require.NoError(t, err)
	c2 := next.Cycle
	require.Equal(t, 2, c2.No)
	require.Equal(t, day(start), c2.AnchorStart)
	require.Equal(t, day(today.AddDate(0, 0, 2)), *c2.First)
	require.Equal(t, day(today.AddDate(0, 0, 5)), *c2.Last)
	require.Equal(t, day(today.AddDate(0, 0, 9)), c2.DueOn)
	require.Zero(t, c2.Passed)

	_, err = d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{CycleNo: ptr(3), EnrollmentIDs: ids(an)})
	requireCode(t, err, billing.CodeCycleAlreadyExists)
	_, err = d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{CycleNo: ptr(3), FirstSession: day(today), EnrollmentIDs: ids(an)})
	requireInvalid(t, err, "first_session")

	list, err := d.cycles.List(ctx, sc, class.ID)
	require.NoError(t, err)
	require.Len(t, list.Cycles, 2)
	require.True(t, list.ModelLocked)
	require.Equal(t, 3, list.Step, "the latest cycle still has a draft to issue")

	requireCode(t, d.cycles.DeleteCycle(ctx, sc, c1.ID), billing.CodeCycleNotDeletable)
	require.NoError(t, d.cycles.DeleteCycle(ctx, sc, c2.ID))
	list, err = d.cycles.List(ctx, sc, class.ID)
	require.NoError(t, err)
	require.Len(t, list.Cycles, 1)
	var orphans int64
	require.NoError(t, d.db.Model(&billing.Invoice{}).Where("period_id = ?", c2.ID).Count(&orphans).Error)
	require.Zero(t, orphans, "the deleted cycle's drafts go with it")

	// The deleted cycle stays as a soft-deleted row, yet its number is free.
	reopened, err := d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{CycleNo: ptr(2), EnrollmentIDs: ids(an)})
	require.NoError(t, err)
	require.Equal(t, 2, reopened.Cycle.No)
	require.NotEqual(t, c2.ID, reopened.Cycle.ID)
	var numbered int64
	require.NoError(t, d.db.Unscoped().Model(&billing.Cycle{}).
		Where("class_id = ? AND cycle_no = 2", class.ID).Count(&numbered).Error)
	require.EqualValues(t, 2, numbered, "the soft-deleted cycle 2 and the reopened one")
}

func invoiceOf(t *testing.T, invoices []billing.CycleInvoiceResponse, e *enrollments.Enrollment) billing.CycleInvoiceResponse {
	t.Helper()
	for _, inv := range invoices {
		if inv.StudentID == e.StudentID {
			return inv
		}
	}
	t.Fatalf("no invoice for student %s", e.StudentID)
	return billing.CycleInvoiceResponse{}
}

// A cycle bills its sessions, not attendance: a student absent from every
// session owes what one present at every session owes.
func TestCycleChargeIgnoresAttendance(t *testing.T) {
	t.Parallel()
	d := newCycleDeps(t)
	ctx := context.Background()
	_, owner := testutil.Teacher(t, d.db)
	sc := testutil.ScopeFor(t, d.db, owner.ID)
	today := hcmToday(t)
	start := today.AddDate(0, 0, -3)
	class, _ := dailyCycleClass(t, d.db, owner.ID, start, 4)
	present := enrol(t, d.db, owner.ID, class.ID, "Có mặt", start)
	absent := enrol(t, d.db, owner.ID, class.ID, "Vắng", start)
	confirmed := testutil.WithSessionAttendanceConfirmed(time.Now().UTC())
	for i := 0; i < 3; i++ {
		sess := testutil.Session(t, d.db, owner.ID, class.ID, start.AddDate(0, 0, i), confirmed)
		testutil.AttendanceRecord(t, d.db, owner.ID, sess.ID, present.StudentID, present.ID,
			testutil.WithAttendanceStatus(attendance.StatusPresent), testutil.WithAttendanceBillable(true))
		testutil.AttendanceRecord(t, d.db, owner.ID, sess.ID, absent.StudentID, absent.ID,
			testutil.WithAttendanceStatus(attendance.StatusAbsent), testutil.WithAttendanceBillable(false))
	}

	opened, err := d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{
		CycleNo:      ptr(1),
		FirstSession: day(start), EnrollmentIDs: ids(present, absent),
	})
	require.NoError(t, err)
	require.Equal(t, invoiceOf(t, opened.Invoices, present).TotalDue, invoiceOf(t, opened.Invoices, absent).TotalDue)
	require.EqualValues(t, 400_000, invoiceOf(t, opened.Invoices, absent).TotalDue)
}

// The invoice names its student and contact through the enrollment, so a
// student anchored to the owner still resolves on a class a member teaches,
// and the cycle row is labelled with that class teacher.
func TestCycleInvoiceResolvesAStudentAnchoredToAnotherTeacher(t *testing.T) {
	t.Parallel()
	d := newCycleDeps(t)
	ctx := context.Background()
	_, owner := testutil.Teacher(t, d.db)
	sc := testutil.ScopeFor(t, d.db, owner.ID)
	_, member := testutil.Teacher(t, d.db)
	testutil.JoinCenter(t, d.db, member.ID, sc.CenterID)
	start := hcmToday(t).AddDate(0, 0, -1)
	class, _ := dailyCycleClass(t, d.db, member.ID, start, 4)
	require.Equal(t, sc.CenterID, class.CenterID)

	contact := testutil.Contact(t, d.db, owner.ID, testutil.WithContactFullName("PH Lan"))
	student := testutil.Student(t, d.db, owner.ID, contact.ID, testutil.WithStudentFullName("Lan"))
	lan := testutil.Enrollment(t, d.db, member.ID, student.ID, class.ID, start)

	opened, err := d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{
		CycleNo:      ptr(1),
		FirstSession: day(start), EnrollmentIDs: ids(lan),
	})
	require.NoError(t, err)
	inv := invoiceOf(t, opened.Invoices, lan)
	require.Equal(t, student.ID, inv.StudentID)
	require.Equal(t, contact.ID, inv.ContactID)
	require.Equal(t, "Lan", inv.StudentName)
	require.Equal(t, "PH Lan", inv.ContactName)
	require.Equal(t, member.ID, storedCycle(t, d.db, opened.Cycle.ID).TeacherID)
}

// Opening a cycle late — after some of its dates have passed — and
// submitting again opens nothing more: the request names the draft's
// number, and once that cycle exists the number is no longer the next one.
// Two submits racing each other open the cycle once.
func TestRepeatedOpenSubmitOpensTheCycleOnce(t *testing.T) {
	t.Parallel()
	d := newCycleDeps(t)
	ctx := context.Background()
	_, owner := testutil.Teacher(t, d.db)
	sc := testutil.ScopeFor(t, d.db, owner.ID)
	start := hcmToday(t).AddDate(0, 0, -20)
	class, _ := dailyCycleClass(t, d.db, owner.ID, start, 4)
	an := enrol(t, d.db, owner.ID, class.ID, "An", start)
	_, err := d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{CycleNo: ptr(1), FirstSession: day(start), EnrollmentIDs: ids(an)})
	require.NoError(t, err)

	draft, err := d.cycles.Draft(ctx, sc, class.ID, billing.CycleDraftQuery{})
	require.NoError(t, err)
	require.Equal(t, 2, draft.CycleNo)
	late, err := d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{CycleNo: ptr(draft.CycleNo), EnrollmentIDs: ids(an)})
	require.NoError(t, err)
	require.Positive(t, late.Cycle.Passed, "the late cycle has dates behind it")
	_, err = d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{CycleNo: ptr(draft.CycleNo), EnrollmentIDs: ids(an)})
	requireCode(t, err, billing.CodeCycleAlreadyExists)

	draft, err = d.cycles.Draft(ctx, sc, class.ID, billing.CycleDraftQuery{})
	require.NoError(t, err)
	require.Equal(t, 3, draft.CycleNo)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	gate := make(chan struct{})
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-gate
			_, errs[i] = d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{CycleNo: ptr(draft.CycleNo), EnrollmentIDs: ids(an)})
		}()
	}
	close(gate)
	wg.Wait()
	var opened int
	for _, err := range errs {
		if err == nil {
			opened++
			continue
		}
		requireCode(t, err, billing.CodeCycleAlreadyExists)
	}
	require.Equal(t, 1, opened)

	list, err := d.cycles.List(ctx, sc, class.ID)
	require.NoError(t, err)
	require.Len(t, list.Cycles, 3)
	var invoices int64
	require.NoError(t, d.db.Model(&billing.Invoice{}).
		Where("period_id IN (SELECT id FROM billing_periods WHERE class_id = ?)", class.ID).Count(&invoices).Error)
	require.EqualValues(t, 3, invoices, "one draft invoice per opened cycle")
}

// Cycle money is the owner's and billing.view_all's alone. Teaching the
// class — now or before a handover — reveals nothing, and a hidden cycle
// answers 404, not 403. The session calendar carries no money, so the
// class's current teacher still reads it.
func TestCycleMoneyIsReadableByOwnerAndViewAllOnly(t *testing.T) {
	t.Parallel()
	d := newCycleDeps(t)
	ctx := context.Background()
	_, owner := testutil.Teacher(t, d.db)
	sc := testutil.ScopeFor(t, d.db, owner.ID)
	today := hcmToday(t)
	start := today.AddDate(0, 0, -2)
	class, _ := dailyCycleClass(t, d.db, owner.ID, start, 4)
	an := enrol(t, d.db, owner.ID, class.ID, "An", start)
	opened, err := d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{CycleNo: ptr(1), FirstSession: day(start), EnrollmentIDs: ids(an)})
	require.NoError(t, err)

	// A handover ends the class's live main-teacher stint and starts the
	// next one.
	handTo := func() uuid.UUID {
		_, tch := testutil.Teacher(t, d.db)
		testutil.JoinCenter(t, d.db, tch.ID, sc.CenterID)
		require.NoError(t, d.db.Exec(`UPDATE class_staff SET ended_at = now()
			WHERE class_id = ? AND role_key = 'giao_vien' AND ended_at IS NULL`, class.ID).Error)
		testutil.StaffAssignment(t, d.db, class, tch.ID, "giao_vien")
		return tch.ID
	}
	oldTeacher := handTo()
	newTeacher := handTo()
	_, secretary := testutil.Secretary(t, d.db, sc.CenterID)
	window := billing.CycleSessionsQuery{From: day(start), To: day(today.AddDate(0, 0, 3))}

	hidden := func(who uuid.UUID) {
		t.Helper()
		reader := testutil.ScopeFor(t, d.db, who)
		_, err := d.cycles.List(ctx, reader, class.ID)
		requireCode(t, err, apperror.CodeNotFound)
		_, err = d.cycles.Detail(ctx, reader, opened.Cycle.ID)
		requireCode(t, err, apperror.CodeNotFound)
	}
	hidden(newTeacher)
	hidden(oldTeacher)

	// The report sender's grant carries billing.view_all with it.
	_, err = d.cycles.List(ctx, testutil.ScopeFor(t, d.db, secretary.ID), class.ID)
	require.NoError(t, err)

	// The session calendar carries no money: any stint on the class, ended
	// or not, reads it, as every other class read does. A stranger does not.
	for _, who := range []uuid.UUID{newTeacher, oldTeacher} {
		calendar, err := d.cycles.Sessions(ctx, testutil.ScopeFor(t, d.db, who), class.ID, window)
		require.NoError(t, err)
		require.Len(t, calendar, 6)
		require.Equal(t, 1, *calendar[0].CycleNo)
	}
	_, outsider := testutil.Teacher(t, d.db)
	testutil.JoinCenter(t, d.db, outsider.ID, sc.CenterID)
	_, err = d.cycles.Sessions(ctx, testutil.ScopeFor(t, d.db, outsider.ID), class.ID, window)
	requireCode(t, err, apperror.CodeNotFound)

	grant(t, d.db, newTeacher, sc.CenterID, authctx.PermBillingViewAll)
	viewer := testutil.ScopeFor(t, d.db, newTeacher)
	list, err := d.cycles.List(ctx, viewer, class.ID)
	require.NoError(t, err)
	require.Len(t, list.Cycles, 1)
	detail, err := d.cycles.Detail(ctx, viewer, opened.Cycle.ID)
	require.NoError(t, err)
	require.Len(t, detail.Invoices, 1)

	// Reading money is not writing it: every write is the owner's.
	_, err = d.cycles.Open(ctx, viewer, class.ID, billing.OpenCycleRequest{CycleNo: ptr(2), EnrollmentIDs: ids(an)})
	requireCode(t, err, apperror.CodeForbidden)
	requireCode(t, d.cycles.DeleteCycle(ctx, viewer, opened.Cycle.ID), apperror.CodeForbidden)
	_, err = d.cycles.Issue(ctx, viewer, opened.Invoices[0].ID)
	requireCode(t, err, apperror.CodeForbidden)
	_, err = d.cycles.Draft(ctx, viewer, class.ID, billing.CycleDraftQuery{})
	requireCode(t, err, apperror.CodeForbidden)

	// Another center's owner sees nothing of it.
	_, stranger := testutil.Teacher(t, d.db)
	_, err = d.cycles.Detail(ctx, testutil.ScopeFor(t, d.db, stranger.ID), opened.Cycle.ID)
	requireCode(t, err, apperror.CodeNotFound)
}

// Cancelling a future date of a cycle class that has no session row yet
// stores the cancellation, pushes the cycles' ends one session later and
// records the move; uncancelling puts them back. A date the class does not
// meet on is refused, and a per-session class passes through untouched.
func TestCancelOnDateShiftsTheCyclesAndRefreshesTheirDates(t *testing.T) {
	t.Parallel()
	d := newCycleDeps(t)
	ctx := context.Background()
	_, owner := testutil.Teacher(t, d.db)
	sc := testutil.ScopeFor(t, d.db, owner.ID)
	today := hcmToday(t)
	start := today.AddDate(0, 0, -2)
	class, _ := dailyCycleClass(t, d.db, owner.ID, start, 4)
	an := enrol(t, d.db, owner.ID, class.ID, "An", start)
	first, err := d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{CycleNo: ptr(1), FirstSession: day(start), EnrollmentIDs: ids(an)})
	require.NoError(t, err)
	second, err := d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{CycleNo: ptr(2), EnrollmentIDs: ids(an)})
	require.NoError(t, err)

	cancelled := today.AddDate(0, 0, 1)
	sess, err := d.sessions.CancelOnDate(ctx, sc, class.ID, sessions.CancelOnDateRequest{Date: day(cancelled), Reason: "nghỉ lễ"})
	require.NoError(t, err)
	require.Equal(t, sessions.StatusCancelled, sess.Status)
	require.Equal(t, day(cancelled), day(sess.SessionDate))

	requireSpan := func(cycleID uuid.UUID, from, to time.Time) {
		t.Helper()
		c := storedCycle(t, d.db, cycleID)
		require.Equal(t, [2]string{day(from), day(to)}, [2]string{day(c.PeriodStart), day(c.PeriodEnd)})
	}
	requireSpan(first.Cycle.ID, start, today.AddDate(0, 0, 2))
	requireSpan(second.Cycle.ID, today.AddDate(0, 0, 3), today.AddDate(0, 0, 6))
	moves := d.events.boundaryMoves()
	require.Len(t, moves, 1)
	require.Equal(t, sessions.BoundaryCauseCancel, moves[0].Cause)
	require.Equal(t, []int{1, 2}, moves[0].CycleNos)
	require.Equal(t, day(cancelled), day(*moves[0].Date))
	require.Equal(t, class.ID, moves[0].ClassID)

	_, err = d.sessions.CancelOnDate(ctx, sc, class.ID, sessions.CancelOnDateRequest{Date: day(cancelled), Reason: "again"})
	require.Error(t, err, "a cancelled date cannot be cancelled twice")

	_, err = d.sessions.Uncancel(ctx, sc, sess.ID)
	require.NoError(t, err)
	requireSpan(first.Cycle.ID, start, today.AddDate(0, 0, 1))
	requireSpan(second.Cycle.ID, today.AddDate(0, 0, 2), today.AddDate(0, 0, 5))
	require.Len(t, d.events.boundaryMoves(), 2)

	// A stored session whose attendance is confirmed stays held: the
	// refusal leaves the cycles where they were and records no move.
	held := start.AddDate(0, 0, 1)
	testutil.Session(t, d.db, owner.ID, class.ID, held, testutil.WithSessionAttendanceConfirmed(today))
	_, err = d.sessions.CancelOnDate(ctx, sc, class.ID, sessions.CancelOnDateRequest{Date: day(held), Reason: "x"})
	requireCode(t, err, apperror.CodeConflict)
	require.ErrorIs(t, err, sessions.ErrAttendanceConfirmed)
	requireSpan(first.Cycle.ID, start, today.AddDate(0, 0, 1))
	requireSpan(second.Cycle.ID, today.AddDate(0, 0, 2), today.AddDate(0, 0, 5))
	require.Len(t, d.events.boundaryMoves(), 2)

	_, err = d.sessions.CancelOnDate(ctx, sc, class.ID, sessions.CancelOnDateRequest{Date: day(start.AddDate(0, 0, -1)), Reason: "x"})
	requireInvalid(t, err, "date")

	perSession := testutil.Class(t, d.db, owner.ID, testutil.WithClassStartDate(start))
	plain := testutil.Session(t, d.db, owner.ID, perSession.ID, today.AddDate(0, 0, 3))
	_, err = d.sessions.Cancel(ctx, sc, plain.ID, "nghỉ")
	require.NoError(t, err)
	require.Len(t, d.events.boundaryMoves(), 2, "a class without cycles records no move")
}

// A session write of a class without cycles holds the class only in key
// share: it goes through while another transaction holds the class in
// share, which an exclusive lock would wait on. A cycle class's write takes
// the exclusive lock and waits.
func TestSessionWritesLockTheClassExclusivelyOnlyWhenItHasCycles(t *testing.T) {
	t.Parallel()
	d := newCycleDeps(t)
	ctx := context.Background()
	_, owner := testutil.Teacher(t, d.db)
	sc := testutil.ScopeFor(t, d.db, owner.ID)
	today := hcmToday(t)
	start := today.AddDate(0, 0, -2)
	perSession := testutil.Class(t, d.db, owner.ID, testutil.WithClassStartDate(start))
	plain := testutil.Session(t, d.db, owner.ID, perSession.ID, today.AddDate(0, 0, 1))
	cycled, _ := dailyCycleClass(t, d.db, owner.ID, start, 4)
	an := enrol(t, d.db, owner.ID, cycled.ID, "An", start)
	_, err := d.cycles.Open(ctx, sc, cycled.ID, billing.OpenCycleRequest{CycleNo: ptr(1), FirstSession: day(start), EnrollmentIDs: ids(an)})
	require.NoError(t, err)

	hold := func(classID uuid.UUID) {
		t.Helper()
		holder := d.db.Begin()
		require.NoError(t, holder.Error)
		t.Cleanup(func() { holder.Rollback() })
		require.NoError(t, holder.Exec("SELECT 1 FROM classes WHERE id = ? FOR SHARE", classID).Error)
	}
	hold(perSession.ID)
	hold(cycled.ID)

	quick, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err = d.sessions.Cancel(quick, sc, plain.ID, "nghỉ")
	require.NoError(t, err, "a class without cycles must not wait on a share holder")
	_, err = d.sessions.Uncancel(quick, sc, plain.ID)
	require.NoError(t, err)

	brief, cancelBrief := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancelBrief()
	_, err = d.sessions.CancelOnDate(brief, sc, cycled.ID, sessions.CancelOnDateRequest{Date: day(today.AddDate(0, 0, 1)), Reason: "nghỉ"})
	require.Error(t, err, "a cycle class's write must wait for the exclusive class lock")
	require.Equal(t, 0, len(d.events.boundaryMoves()), "the refused write moved no cycle")
}

// Đợt 1 can be opened only after the last session a closed month billed;
// the refusal names the dates and the first allowed start. Deleting Đợt 1
// hands its sessions back to monthly billing, so a closed month holding one
// of them refuses the delete; once it is reopened the chain can be deleted
// and opened again as Đợt 1.
func TestFirstCycleStaysClearOfClosedMonths(t *testing.T) {
	t.Parallel()
	d := newCycleDeps(t)
	ctx := context.Background()
	_, owner := testutil.Teacher(t, d.db)
	sc := testutil.ScopeFor(t, d.db, owner.ID)
	start := hcmToday(t).AddDate(0, 0, -20)
	class, _ := dailyCycleClass(t, d.db, owner.ID, start, 4)
	an := enrol(t, d.db, owner.ID, class.ID, "An", start)
	billed := start.AddDate(0, 0, 1)
	testutil.Session(t, d.db, owner.ID, class.ID, billed, testutil.WithSessionStatus(sessions.StatusHeld))
	month := closedMonth(t, d.db, sc, start, billed)

	_, err := d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{CycleNo: ptr(1), FirstSession: day(start), EnrollmentIDs: ids(an)})
	details := closedDetails(t, err)
	require.Equal(t, []string{day(billed)}, details.Dates)
	require.Equal(t, day(start.AddDate(0, 0, 2)), *details.FirstAllowed)

	draft, err := d.cycles.Draft(ctx, sc, class.ID, billing.CycleDraftQuery{FirstSession: day(start)})
	require.NoError(t, err)
	require.Equal(t, "closed_month", draft.Status)
	require.Equal(t, []string{day(billed)}, draft.BlockingDates)
	require.Equal(t, day(start.AddDate(0, 0, 2)), *draft.FirstAllowed)

	later, err := d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{CycleNo: ptr(1), FirstSession: day(start.AddDate(0, 0, 2)), EnrollmentIDs: ids(an)})
	require.NoError(t, err)
	require.NoError(t, d.cycles.DeleteCycle(ctx, sc, later.Cycle.ID), "no closed month holds a session of this chain")

	setPeriodStatus(t, d.db, month, billing.PeriodOpen)
	opened, err := d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{CycleNo: ptr(1), FirstSession: day(start), EnrollmentIDs: ids(an)})
	require.NoError(t, err)
	require.Equal(t, 1, opened.Cycle.No, "a deleted cycle frees its number")

	setPeriodStatus(t, d.db, month, billing.PeriodClosed)
	details = closedDetails(t, d.cycles.DeleteCycle(ctx, sc, opened.Cycle.ID))
	require.Equal(t, []string{day(billed)}, details.Dates)

	setPeriodStatus(t, d.db, month, billing.PeriodOpen)
	require.NoError(t, d.cycles.DeleteCycle(ctx, sc, opened.Cycle.ID))
	reopened, err := d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{CycleNo: ptr(1), FirstSession: day(start), EnrollmentIDs: ids(an)})
	require.NoError(t, err)
	require.Equal(t, 1, reopened.Cycle.No)
}

// A timetable edit re-projects the active chain and stores the new dates.
func TestTimetableEditRefreshesCycleDates(t *testing.T) {
	t.Parallel()
	d := newCycleDeps(t)
	ctx := context.Background()
	_, owner := testutil.Teacher(t, d.db)
	sc := testutil.ScopeFor(t, d.db, owner.ID)
	today := hcmToday(t)
	start := today.AddDate(0, 0, -2)
	class, schedules := dailyCycleClass(t, d.db, owner.ID, start, 4)
	an := enrol(t, d.db, owner.ID, class.ID, "An", start)
	opened, err := d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{CycleNo: ptr(1), FirstSession: day(start), EnrollmentIDs: ids(an)})
	require.NoError(t, err)

	dropped := today.AddDate(0, 0, 1)
	require.NoError(t, d.classes.DeleteSchedule(ctx, sc, class.ID, schedules[dropped.Weekday()].ID))

	c := storedCycle(t, d.db, opened.Cycle.ID)
	require.Equal(t, day(today.AddDate(0, 0, 2)), day(c.PeriodEnd), "the dropped weekday no longer counts")
	moves := d.events.boundaryMoves()
	require.Len(t, moves, 1)
	require.Equal(t, billing.BoundaryCauseTimetable, moves[0].Cause)
	require.Nil(t, moves[0].Date)
	require.Equal(t, []int{1}, moves[0].CycleNos)
	require.Equal(t, owner.ID, moves[0].ActorID)
}
