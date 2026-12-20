//go:build integration

package statements_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/billing"
	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/classstaff"
	"teka/apps/api/internal/features/enrollments"
	"teka/apps/api/internal/features/sessions"
	"teka/apps/api/internal/features/statements"
	"teka/apps/api/internal/features/teachers"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/events"
	"teka/apps/api/internal/testutil"
)

func ymd(t time.Time) string { return t.Format("2006-01-02") }

// A cycle's facts carry the chain as billing keeps it: the previous cycle's
// dates are its stored snapshot, so cancelling a session of the previous
// cycle (which pulls a session after its planned end into it) moves the
// previous end the notice prints, and the next cycle's start with it.
func TestGroupNoticeFactsFollowTheCycleChain(t *testing.T) {
	t.Parallel()
	db := testutil.StartPostgres(t)
	txMgr := database.NewTxManager(db)
	classesSvc := classes.NewService(classes.NewRepository(db), txMgr, classstaff.NewRepository(db))
	teachersSvc := teachers.NewService(teachers.NewRepository(db))
	enrollmentsSvc := enrollments.NewService(enrollments.NewRepository(db), nil)
	sessionsSvc := sessions.NewService(sessions.NewRepository(db), classesSvc, teachersSvc, enrollmentsSvc)
	classesSvc.SetSessionReconciler(sessionsSvc)
	cycleSvc := billing.NewCycleService(db, txMgr, sessionsSvc, enrollmentsSvc, events.NewSync())
	sessionsSvc.SetCycleBoundaryHook(cycleSvc)
	classesSvc.SetCycleBilling(cycleSvc)
	statementsSvc := statements.NewService(statements.NewRepository(db), txMgr)
	ctx := context.Background()

	_, owner := testutil.Teacher(t, db)
	sc := testutil.ScopeFor(t, db, owner.ID)
	today := classes.Today()
	start := today.AddDate(0, 0, -2)
	class := testutil.Class(t, db, owner.ID,
		testutil.WithClassCode("TA2"),
		testutil.WithClassStartDate(start),
		testutil.WithClassUnitPrice(250_000),
		testutil.WithClassCycleTuition(4, 7, 2))
	for _, wd := range []time.Weekday{time.Sunday, time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday} {
		testutil.Schedule(t, db, class, int16(wd), "18:00")
	}
	contact := testutil.Contact(t, db, owner.ID, testutil.WithContactFullName("PH Bé An"))
	student := testutil.Student(t, db, owner.ID, contact.ID, testutil.WithStudentFullName("Bé An"))
	enrollment := testutil.Enrollment(t, db, owner.ID, student.ID, class.ID, start)
	enrolled := []string{enrollment.ID.String()}
	one, two := 1, 2
	first, err := cycleSvc.Open(ctx, sc, class.ID, billing.OpenCycleRequest{CycleNo: &one, FirstSession: ymd(start), EnrollmentIDs: enrolled})
	require.NoError(t, err)
	second, err := cycleSvc.Open(ctx, sc, class.ID, billing.OpenCycleRequest{CycleNo: &two, EnrollmentIDs: enrolled})
	require.NoError(t, err)

	facts, err := statementsSvc.GroupNoticeFacts(ctx, sc, class.ID, first.Cycle.ID)
	require.NoError(t, err)
	require.True(t, facts.IsCycle())
	require.Nil(t, facts.Previous, "a first cycle has no previous one")

	facts, err = statementsSvc.GroupNoticeFacts(ctx, sc, class.ID, second.Cycle.ID)
	require.NoError(t, err)
	require.Equal(t, "TA2", facts.ClassCode)
	require.Equal(t, 2, facts.CycleNo)
	require.Equal(t, 4, facts.SessionCount)
	require.EqualValues(t, 250_000, facts.UnitPrice)
	require.Equal(t, "4 buổi × 250.000 = 1.000.000 đ", facts.TuitionText())
	require.NotNil(t, facts.DueOn)
	require.Len(t, facts.Weekdays, 7)
	require.Nil(t, facts.Transfer)
	require.Empty(t, facts.TransferText())
	require.Equal(t, ymd(today.AddDate(0, 0, 2)), ymd(facts.Start))
	require.NotNil(t, facts.Previous)
	require.Equal(t, 1, facts.Previous.CycleNo)
	require.Equal(t, 4, facts.Previous.SessionCount)
	require.Equal(t, ymd(start), ymd(facts.Previous.First))
	require.Equal(t, ymd(today.AddDate(0, 0, 1)), ymd(facts.Previous.Last))

	_, err = sessionsSvc.CancelOnDate(ctx, sc, class.ID, sessions.CancelOnDateRequest{Date: ymd(today.AddDate(0, 0, 1)), Reason: "nghỉ lễ"})
	require.NoError(t, err)
	facts, err = statementsSvc.GroupNoticeFacts(ctx, sc, class.ID, second.Cycle.ID)
	require.NoError(t, err)
	require.Equal(t, ymd(today.AddDate(0, 0, 2)), ymd(facts.Previous.Last), "the previous end follows the cancelled session")
	require.Equal(t, ymd(today.AddDate(0, 0, 3)), ymd(facts.Start))

	latest, found, err := statementsSvc.LatestGroupNoticePeriod(ctx, sc, class.ID, "cycle")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, second.Cycle.ID, latest)

	// Another class of the center cannot speak about this class's cycle.
	other := testutil.Class(t, db, owner.ID, testutil.WithClassCycleTuition(4, 7, 2))
	_, err = statementsSvc.GroupNoticeFacts(ctx, sc, other.ID, second.Cycle.ID)
	require.Equal(t, apperror.CodeNotFound, apperror.From(err).Code)
	_, found, err = statementsSvc.LatestGroupNoticePeriod(ctx, sc, other.ID, "cycle")
	require.NoError(t, err)
	require.False(t, found)
}

// A teacher month is the class's when it holds a non-void invoice line of
// the class, whichever teacher's month it is: after the class changes
// teacher mid-month both teachers' months reach it, and a class with no
// line in a month gets a 404.
func TestGroupNoticeFactsOfAMonthNeedAClassLine(t *testing.T) {
	t.Parallel()
	statementsSvc, billingSvc, db := newIntegrationDeps(t)
	classesSvc := classes.NewService(classes.NewRepository(db), database.NewTxManager(db), classstaff.NewRepository(db))
	ctx := context.Background()

	_, owner := testutil.Teacher(t, db)
	ownerScope := testutil.ScopeFor(t, db, owner.ID)
	_, successor := testutil.Teacher(t, db)
	testutil.JoinCenter(t, db, successor.ID, owner.CenterID)
	successorScope := testutil.ScopeFor(t, db, successor.ID)
	require.NoError(t, db.Exec(`UPDATE centers SET transfer_bank_bin = '970436',
		transfer_account_number = '0123456789', transfer_account_holder = 'Trung tam Binh Minh'
		WHERE id = ?`, owner.CenterID).Error)

	april := date("2026-04-01")
	class := testutil.Class(t, db, owner.ID, testutil.WithClassCode("T6A"), testutil.WithClassStartDate(april))
	testutil.Schedule(t, db, class, int16(time.Thursday), "18:00")
	idle := testutil.Class(t, db, owner.ID, testutil.WithClassStartDate(april))

	attend := func(teacherID uuid.UUID, studentName string, on time.Time) {
		contact := testutil.Contact(t, db, teacherID, testutil.WithContactFullName("PH "+studentName))
		student := testutil.Student(t, db, teacherID, contact.ID, testutil.WithStudentFullName(studentName))
		enrollment := testutil.Enrollment(t, db, teacherID, student.ID, class.ID, april)
		sess := testutil.Session(t, db, teacherID, class.ID, on, testutil.WithSessionAttendanceConfirmed(time.Now()))
		testutil.AttendanceRecord(t, db, teacherID, sess.ID, student.ID, enrollment.ID)
	}
	attend(owner.ID, "Bé An", date("2026-04-02"))
	require.NoError(t, classesSvc.ReassignTeacher(ctx, ownerScope, class.ID, successor.ID))
	attend(successor.ID, "Bé Bình", date("2026-04-16"))

	ownerApril, err := billingSvc.EnsurePeriod(ctx, ownerScope, 2026, 4)
	require.NoError(t, err)
	_, err = billingSvc.Close(ctx, ownerScope, ownerApril.ID)
	require.NoError(t, err)
	successorApril, err := billingSvc.EnsurePeriod(ctx, successorScope, 2026, 4)
	require.NoError(t, err)
	require.NotEqual(t, ownerApril.ID, successorApril.ID)

	for _, periodID := range []uuid.UUID{ownerApril.ID, successorApril.ID} {
		if periodID == successorApril.ID {
			_, err = billingSvc.Close(ctx, successorScope, periodID)
			require.NoError(t, err)
		}
		facts, err := statementsSvc.GroupNoticeFacts(ctx, ownerScope, class.ID, periodID)
		require.NoError(t, err, "period %s", periodID)
		require.False(t, facts.IsCycle())
		require.Equal(t, 2026, facts.Year)
		require.Equal(t, 4, facts.Month)
		require.True(t, facts.Closed)
		require.Equal(t, "T6A", facts.ClassCode)
		require.Equal(t, []time.Weekday{time.Thursday}, facts.Weekdays)
		require.Equal(t, "2026-04-01", ymd(facts.Start))
		require.Equal(t, "2026-04-30", ymd(facts.End))
		require.NotNil(t, facts.Transfer)
		require.Contains(t, facts.TransferText(), "STK 0123456789")
		require.Empty(t, facts.TuitionText())

		_, err = statementsSvc.GroupNoticeFacts(ctx, ownerScope, idle.ID, periodID)
		require.Equal(t, apperror.CodeNotFound, apperror.From(err).Code, "a class with no line in the month")
	}

	latest, found, err := statementsSvc.LatestGroupNoticePeriod(ctx, ownerScope, class.ID, "per_session")
	require.NoError(t, err)
	require.True(t, found)
	require.Contains(t, []uuid.UUID{ownerApril.ID, successorApril.ID}, latest)
	_, found, err = statementsSvc.LatestGroupNoticePeriod(ctx, ownerScope, idle.ID, "per_session")
	require.NoError(t, err)
	require.False(t, found)
}
