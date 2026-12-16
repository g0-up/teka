//go:build integration

package billing_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/attendance"
	"teka/apps/api/internal/features/billing"
	"teka/apps/api/internal/features/billing/cyclecover"
	"teka/apps/api/internal/features/centers"
	"teka/apps/api/internal/features/collections"
	"teka/apps/api/internal/features/enrollments"
	"teka/apps/api/internal/features/notifications"
	"teka/apps/api/internal/features/payments"
	"teka/apps/api/internal/features/sessions"
	"teka/apps/api/internal/features/statements"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/pagination"
	"teka/apps/api/internal/testutil"
)

// Queries keyed by a period id carry no monthly meaning, so they must load a
// class-cycle row — whose year and month are NULL — exactly like a month.
func TestPeriodIDReadersLoadAClassCycle(t *testing.T) {
	t.Parallel()
	_, _, _, _, db := newIntegrationDeps(t)
	ctx := context.Background()
	teacher, _ := testutil.Teacher(t, db)
	sc := testutil.ScopeFor(t, db, teacher.ID)
	contact := testutil.Contact(t, db, teacher.ID)
	class := testutil.Class(t, db, teacher.ID,
		testutil.WithClassStartDate(date("2026-03-02")),
		testutil.WithClassUnitPrice(100000),
		testutil.WithClassCycleTuition(8, 7, 2))
	student := testutil.Student(t, db, teacher.ID, contact.ID)
	enrollment := testutil.Enrollment(t, db, teacher.ID, student.ID, class.ID, date("2026-03-02"))
	cycle := testutil.Cycle(t, db, class.ID, 1, date("2026-03-02"))
	invoice := testutil.CycleInvoice(t, db, cycle, enrollment, billing.InvoiceIssued)

	stmts := statements.NewService(statements.NewRepository(db), database.NewTxManager(db))

	figures, err := stmts.PeriodFigures(ctx, sc, cycle.ID)
	require.NoError(t, err)
	require.Contains(t, figures, contact.ID)
	require.Equal(t, int64(800000), figures[contact.ID].TotalDue)
	require.Equal(t, int64(800000), figures[contact.ID].Outstanding)
	require.Equal(t, "Đợt 1", figures[contact.ID].PeriodLabel)

	classFigures, err := stmts.PeriodFiguresClass(ctx, sc, cycle.ID, class.ID)
	require.NoError(t, err)
	require.Contains(t, classFigures, contact.ID)
	require.Equal(t, int64(800000), classFigures[contact.ID].TotalDue)
	require.Equal(t, "Đợt 1", classFigures[contact.ID].PeriodLabel)

	_, total, err := stmts.List(ctx, sc, cycle.ID, pagination.Params{Page: 1, PerPage: 20})
	require.NoError(t, err)
	require.Zero(t, total, "no statement has been generated for the cycle")

	periodTeacher, err := notifications.NewRepository(db).PeriodTeacher(ctx, sc.CenterID, cycle.ID)
	require.NoError(t, err)
	require.Equal(t, teacher.ID, periodTeacher)

	candidates, err := payments.NewRepository(db).CandidateInvoices(ctx, sc, contact.ID)
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{invoice.ID}, candidateIDs(candidates))
}

func candidateIDs(cands []payments.Candidate) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(cands))
	for _, c := range cands {
		out = append(out, c.InvoiceID)
	}
	return out
}

// The coverage rule over real rows: a live cycle of the session's own class
// whose anchor is on or before the session and whose coverage, when bounded,
// has not ended before it.
func TestCycleCoverTruthTable(t *testing.T) {
	t.Parallel()
	_, _, _, _, db := newIntegrationDeps(t)
	_, teacher := testutil.Teacher(t, db)
	start := testutil.WithClassStartDate(date("2026-02-01"))
	open := testutil.Class(t, db, teacher.ID, start, testutil.WithClassCycleTuition(4, 7, 2))
	bounded := testutil.Class(t, db, teacher.ID, start, testutil.WithClassCycleTuition(4, 7, 2))
	deleted := testutil.Class(t, db, teacher.ID, start, testutil.WithClassCycleTuition(4, 7, 2))
	perSession := testutil.Class(t, db, teacher.ID, start)

	// open: one cycle whose own four sessions end on 03-23, with no
	// successor and no coverage end, so the chain still covers later dates.
	testutil.Cycle(t, db, open.ID, 1, date("2026-03-02"), testutil.WithCycleSpan(date("2026-03-02"), date("2026-03-23")))
	testutil.Cycle(t, db, bounded.ID, 1, date("2026-03-02"), testutil.WithCycleCoverageUntil(date("2026-03-31")))
	gone := testutil.Cycle(t, db, deleted.ID, 1, date("2026-03-02"))
	require.NoError(t, db.Exec(`UPDATE billing_periods SET deleted_at = now() WHERE id = ?`, gone.ID).Error)

	cases := []struct {
		name    string
		classID uuid.UUID
		day     string
		covered bool
	}{
		{"before the anchor", open.ID, "2026-03-01", false},
		{"on the anchor", open.ID, "2026-03-02", true},
		{"inside the cycle", open.ID, "2026-03-16", true},
		{"after the last cycle with no successor", open.ID, "2026-05-04", true},
		{"on coverage_until", bounded.ID, "2026-03-31", true},
		{"after coverage_until", bounded.ID, "2026-04-01", false},
		{"cycle deleted", deleted.ID, "2026-03-16", false},
		{"class without a cycle", perSession.ID, "2026-03-16", false},
	}
	for _, tc := range cases {
		sess := testutil.Session(t, db, teacher.ID, tc.classID, date(tc.day))
		var covered bool
		require.NoError(t, db.Raw(`SELECT `+cyclecover.Covered("s.class_id", "s.session_date")+
			` FROM class_sessions s WHERE s.id = ?`, sess.ID).Scan(&covered).Error)
		require.Equal(t, tc.covered, covered, tc.name)
	}
}

// mixedMonthFixture is one teacher in March 2026 with a per-session class
// (Toán 6) and a class that collects by cycle (Anh 6) from 03-09. Anh 6 met
// once before the cycle's anchor; after it, one session is confirmed and two
// past sessions were never confirmed. Each class has its own family.
type mixedMonthFixture struct {
	teacherID               uuid.UUID
	scope                   authctx.Scope
	perSession, cycled      uuid.UUID
	xuanContact, yenContact uuid.UUID
	yenEnrollment           uuid.UUID
	preAnchor, covered      uuid.UUID
	unconfirmed             []uuid.UUID
	cycle                   *billing.Cycle
	cycleInvoice            *billing.Invoice
	march                   *billing.Period
}

func seedMixedMonthFixture(t *testing.T, db *gorm.DB, svc *billing.Service) mixedMonthFixture {
	t.Helper()
	ctx := context.Background()
	_, teacher := testutil.Teacher(t, db)
	sc := testutil.ScopeFor(t, db, teacher.ID)
	start := testutil.WithClassStartDate(date("2026-03-01"))
	maths := testutil.Class(t, db, teacher.ID, testutil.WithClassName("Toán 6"), start, testutil.WithClassUnitPrice(150_000))
	english := testutil.Class(t, db, teacher.ID, testutil.WithClassName("Anh 6"), start, testutil.WithClassUnitPrice(100_000),
		testutil.WithClassCycleTuition(8, 7, 2))

	family := func(name string) (uuid.UUID, uuid.UUID) {
		contact := testutil.Contact(t, db, teacher.ID, testutil.WithContactFullName("PH "+name))
		return contact.ID, testutil.Student(t, db, teacher.ID, contact.ID, testutil.WithStudentFullName(name)).ID
	}
	enrol := func(studentID, classID uuid.UUID, price int64) *enrollments.Enrollment {
		e := testutil.Enrollment(t, db, teacher.ID, studentID, classID, date("2026-03-01"))
		require.NoError(t, db.Exec(`UPDATE enrollments SET unit_price = ? WHERE id = ?`, price, e.ID).Error)
		return e
	}
	xuanContact, xuan := family("Xuân")
	yenContact, yen := family("Yến")
	xuanMaths := enrol(xuan, maths.ID, 150_000)
	yenEnglish := enrol(yen, english.ID, 100_000)

	confirmed := testutil.WithSessionAttendanceConfirmed(time.Date(2026, 3, 31, 12, 0, 0, 0, time.UTC))
	present := func(sessionID uuid.UUID, e *enrollments.Enrollment) {
		testutil.AttendanceRecord(t, db, teacher.ID, sessionID, e.StudentID, e.ID,
			testutil.WithAttendanceStatus(attendance.StatusPresent), testutil.WithAttendanceBillable(true))
	}
	mathsSession := testutil.Session(t, db, teacher.ID, maths.ID, date("2026-03-03"), confirmed).ID
	present(mathsSession, xuanMaths)
	preAnchor := testutil.Session(t, db, teacher.ID, english.ID, date("2026-03-02"), confirmed).ID
	present(preAnchor, yenEnglish)
	covered := testutil.Session(t, db, teacher.ID, english.ID, date("2026-03-10"), confirmed).ID
	present(covered, yenEnglish)
	unconfirmed := []uuid.UUID{
		testutil.Session(t, db, teacher.ID, english.ID, date("2026-03-17"), testutil.WithSessionStatus(sessions.StatusHeld)).ID,
		testutil.Session(t, db, teacher.ID, english.ID, date("2026-03-24")).ID,
	}

	cycle := testutil.Cycle(t, db, english.ID, 1, date("2026-03-09"),
		testutil.WithCycleSpan(date("2026-03-09"), date("2026-04-27")))
	cycleInvoice := testutil.CycleInvoice(t, db, cycle, yenEnglish, billing.InvoiceIssued)

	march, err := svc.EnsurePeriod(ctx, sc, 2026, 3)
	require.NoError(t, err)
	return mixedMonthFixture{
		teacherID: teacher.ID, scope: sc,
		perSession: maths.ID, cycled: english.ID,
		xuanContact: xuanContact, yenContact: yenContact,
		yenEnrollment: yenEnglish.ID,
		preAnchor:     preAnchor, covered: covered, unconfirmed: unconfirmed,
		cycle: cycle, cycleInvoice: cycleInvoice, march: march,
	}
}

// A month whose teacher also runs a cycle class bills only what the cycle
// does not cover: the per-session class, and the cycle class's sessions
// before the anchor. The cycle's unconfirmed sessions never block the close,
// though the dashboard still lists them as pending attendance.
func TestMonthCloseLeavesCycleCoveredSessionsToTheCycle(t *testing.T) {
	t.Parallel()
	svc, repo, _, sessSvc, db := newIntegrationDeps(t)
	fx := seedMixedMonthFixture(t, db, svc)
	ctx := context.Background()

	from, to := date("2026-03-01"), date("2026-03-31")
	feed, err := sessSvc.ListPending(ctx, fx.scope, &from, &to, 50)
	require.NoError(t, err)
	require.EqualValues(t, 2, feed.Total, "the dashboard still lists the cycle class's unconfirmed sessions")
	pending := make([]uuid.UUID, 0, len(feed.Items))
	for _, item := range feed.Items {
		pending = append(pending, item.SessionID)
	}
	require.ElementsMatch(t, fx.unconfirmed, pending)

	counts, err := repo.LiveBillableCounts(ctx, []uuid.UUID{fx.yenEnrollment}, fx.march)
	require.NoError(t, err)
	require.Equal(t, map[uuid.UUID]int{fx.yenEnrollment: 1}, counts, "only the session before the anchor is the month's")

	drafted, err := svc.Draft(ctx, fx.scope, fx.march.ID)
	require.NoError(t, err)
	require.Equal(t, []string{
		"invoice Xuân/PH Xuân opening=0 charge=150000 adjustment=0 due=150000 prior=0 [Toán 6 1x150000=150000 present=1 absent=0]",
		"invoice Yến/PH Yến opening=0 charge=100000 adjustment=0 due=100000 prior=0 [Anh 6 1x100000=100000 present=1 absent=0]",
		"totals students=2 opening=0 charge=250000 adjustment=0 due=250000 prior=0",
	}, goldenPreview(drafted))

	closed, err := svc.Close(ctx, fx.scope, fx.march.ID)
	require.NoError(t, err, "unconfirmed sessions a cycle covers must not block the month")
	require.Equal(t, "issued=2 voided=0 due=250000 future=0",
		fmt.Sprintf("issued=%d voided=%d due=%d future=%d",
			closed.IssuedCount, closed.VoidedCount, closed.TotalDue, len(closed.Warnings.FutureUnconfirmedSessions)))
	require.Equal(t, []string{
		"Xuân issued opening=0 charge=150000 adjustment=0 due=150000 paid=0 [Toán 6 1x150000=150000 absent=0]",
		"Yến issued opening=0 charge=100000 adjustment=0 due=100000 paid=0 [Anh 6 1x100000=100000 absent=0]",
	}, goldenStoredInvoices(t, db, fx.march.ID))

	// The month's dashboard figures count the month's own invoices only.
	centersRepo := centers.NewRepository(db)
	closedTeachers, err := centersRepo.ClosedPeriodTeachers(ctx, fx.scope.CenterID, 2026, 3)
	require.NoError(t, err)
	require.Contains(t, closedTeachers, fx.teacherID)
	invoiced, err := centersRepo.InvoicedByClass(ctx, fx.scope.CenterID, 2026, 3)
	require.NoError(t, err)
	require.Equal(t, map[uuid.UUID]int64{fx.perSession: 150_000, fx.cycled: 100_000}, invoiced)

	// A session the month billed reads its revenue; one the cycle covers is
	// never the closed month's.
	preAnchorRevenue, err := centersRepo.SessionInvoiced(ctx, fx.scope.CenterID, fx.preAnchor)
	require.NoError(t, err)
	require.NotNil(t, preAnchorRevenue)
	require.EqualValues(t, 100_000, *preAnchorRevenue)
	coveredRevenue, err := centersRepo.SessionInvoiced(ctx, fx.scope.CenterID, fx.covered)
	require.NoError(t, err)
	require.Nil(t, coveredRevenue)

	// A post-close edit reconciles a session the month billed, and nothing
	// for one the cycle covers.
	require.NoError(t, db.Model(&attendance.Record{}).
		Where("session_id IN ?", []uuid.UUID{fx.preAnchor, fx.covered}).Update("billable", false).Error)
	coveredResult, err := svc.ReconcileSession(ctx, fx.scope, fx.covered)
	require.NoError(t, err)
	require.Empty(t, coveredResult.Adjustments)
	preAnchorResult, err := svc.ReconcileSession(ctx, fx.scope, fx.preAnchor)
	require.NoError(t, err)
	require.Len(t, preAnchorResult.Adjustments, 1)
	require.EqualValues(t, -100_000, preAnchorResult.Adjustments[0].Amount)
}

// A cycle row is never a teacher month: month lists, draft, close and the
// month-keyed collection queries do not see it.
func TestClassCycleIsInvisibleToMonthQueries(t *testing.T) {
	t.Parallel()
	svc, _, _, _, db := newIntegrationDeps(t)
	fx := seedMixedMonthFixture(t, db, svc)
	ctx := context.Background()

	periods, total, err := svc.ListPeriods(ctx, fx.scope, pagination.Params{Page: 1, PerPage: 20})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, periods, 1)
	require.Equal(t, fx.march.ID, periods[0].ID)

	_, err = svc.Preview(ctx, fx.scope, fx.cycle.ID)
	require.Equal(t, apperror.CodeNotFound, apperror.From(err).Code)
	_, err = svc.Draft(ctx, fx.scope, fx.cycle.ID)
	require.Equal(t, apperror.CodeNotFound, apperror.From(err).Code)
	_, err = svc.Close(ctx, fx.scope, fx.cycle.ID)
	require.Equal(t, apperror.CodeNotFound, apperror.From(err).Code)

	collectionsRepo := collections.NewRepository(db)
	exists, err := collectionsRepo.PeriodExists(ctx, fx.scope, fx.cycle.ID)
	require.NoError(t, err)
	require.False(t, exists)
	exists, err = collectionsRepo.PeriodExists(ctx, fx.scope, fx.march.ID)
	require.NoError(t, err)
	require.True(t, exists)

	_, err = svc.Close(ctx, fx.scope, fx.march.ID)
	require.NoError(t, err)
	outstanding, err := collectionsRepo.ContactOutstandingByMonth(ctx, fx.scope, 2026, 3)
	require.NoError(t, err)
	byContact := make(map[uuid.UUID]int64, len(outstanding))
	for _, row := range outstanding {
		byContact[row.ContactID] = row.Outstanding
	}
	require.Equal(t, map[uuid.UUID]int64{fx.xuanContact: 150_000, fx.yenContact: 100_000}, byContact)
}

// An unpaid cycle invoice is collected on its own: it is never earlier debt
// of a later month, yet payments can still settle it.
func TestUnpaidCycleInvoiceIsNotPriorDebtOfAMonth(t *testing.T) {
	t.Parallel()
	svc, repo, _, _, db := newIntegrationDeps(t)
	fx := seedMixedMonthFixture(t, db, svc)
	ctx := context.Background()

	_, err := svc.Close(ctx, fx.scope, fx.march.ID)
	require.NoError(t, err)
	april, err := svc.EnsurePeriod(ctx, fx.scope, 2026, 4)
	require.NoError(t, err)
	anchor := fx.scope.AnchorTo(fx.teacherID)

	debts, err := repo.PriorDebts(ctx, anchor, april.ID)
	require.NoError(t, err)
	byContact := make(map[uuid.UUID]int64, len(debts))
	for _, d := range debts {
		byContact[d.ContactID] += d.Amount
	}
	require.Equal(t, map[uuid.UUID]int64{fx.xuanContact: 150_000, fx.yenContact: 100_000}, byContact,
		"the 800000 cycle invoice is not the month's prior debt")

	drafted, err := svc.Draft(ctx, fx.scope, april.ID)
	require.NoError(t, err)
	require.EqualValues(t, 250_000, drafted.Totals.TotalPriorOutstanding)

	prior, err := statements.NewRepository(db).PriorOutstandingByContact(ctx, anchor, april.ID)
	require.NoError(t, err)
	require.EqualValues(t, 100_000, prior[fx.yenContact].Amount)
	require.EqualValues(t, 150_000, prior[fx.xuanContact].Amount)

	candidates, err := payments.NewRepository(db).CandidateInvoices(ctx, fx.scope, fx.yenContact)
	require.NoError(t, err)
	require.Contains(t, candidateIDs(candidates), fx.cycleInvoice.ID)
	require.Len(t, candidates, 2, "the cycle invoice and the March invoice")
}
