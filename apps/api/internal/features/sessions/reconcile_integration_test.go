//go:build integration

package sessions_test

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/classstaff"
	"teka/apps/api/internal/features/enrollments"
	"teka/apps/api/internal/features/sessions"
	"teka/apps/api/internal/features/teachers"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/id"
	"teka/apps/api/internal/testutil"
)

// reconcileStack is the router's wiring of classes and sessions, reconciler
// included, over one database.
type reconcileStack struct {
	db       *gorm.DB
	tx       database.TxManager
	classes  *classes.Service
	sessions *sessions.Service
}

func newReconcileStack(t *testing.T) reconcileStack {
	t.Helper()
	db := testutil.StartPostgres(t)
	tx := database.NewTxManager(db)
	classesSvc := classes.NewService(classes.NewRepository(db), tx, classstaff.NewRepository(db))
	sessionsSvc := sessions.NewService(sessions.NewRepository(db), classesSvc,
		teachers.NewService(teachers.NewRepository(db)), enrollments.NewService(enrollments.NewRepository(db), nil))
	classesSvc.SetSessionReconciler(sessionsSvc)
	return reconcileStack{db: db, tx: tx, classes: classesSvc, sessions: sessionsSvc}
}

// reconcileClassFixture is one teacher's weekly class on today's weekday at
// 18:00, started two weeks ago, with sessions materialised to seven weeks out
// and every kind of "touched" session the reconciler must leave alone:
//
//	+7  attendance record     +28 student score
//	+14 session note          +35 held (not confirmed)
//	+21 session mark          +42 attendance confirmed
//
// plus untouched planned sessions yesterday (ad hoc), tomorrow (ad hoc) and
// on +49. "Days" are calendar days in the teacher's timezone.
type reconcileClassFixture struct {
	sc       authctx.Scope
	class    *classes.Class
	schedule *classes.Schedule
	today    time.Time
	byDay    map[int]uuid.UUID
}

func newReconcileClassFixture(t *testing.T, st reconcileStack, enroll bool) reconcileClassFixture {
	t.Helper()
	ctx := context.Background()
	teacher, _ := testutil.Teacher(t, st.db)
	sc := testutil.ScopeFor(t, st.db, teacher.ID)
	loc, err := time.LoadLocation(teachers.DefaultTimezone)
	require.NoError(t, err)
	today := todayIn(loc)
	class := testutil.Class(t, st.db, teacher.ID, testutil.WithClassStartDate(today.AddDate(0, 0, -14)))
	schedule := testutil.Schedule(t, st.db, class, int16(today.Weekday()), "18:00")

	listed, err := st.sessions.ListRange(ctx, sc, class.ID, today.AddDate(0, 0, -14), today.AddDate(0, 0, 49))
	require.NoError(t, err)
	require.Len(t, listed, 10, "weekly sessions from -14 to +49")

	f := reconcileClassFixture{sc: sc, class: class, schedule: schedule, today: today, byDay: map[int]uuid.UUID{}}
	for _, s := range listed {
		f.byDay[int(s.SessionDate.Sub(today).Hours()/24)] = s.ID
	}
	for _, day := range []int{-1, 1} {
		f.byDay[day] = testutil.Session(t, st.db, teacher.ID, class.ID, today.AddDate(0, 0, day),
			testutil.WithSessionStartTime("18:00")).ID
	}

	exec := func(sql string, args ...any) {
		t.Helper()
		require.NoError(t, st.db.Exec(sql, args...).Error)
	}
	exec(`INSERT INTO session_notes (session_id, teacher_id, center_id, body) VALUES (?, ?, ?, 'ôn tập')`,
		f.byDay[14], teacher.ID, sc.CenterID)
	exec(`UPDATE class_sessions SET status = 'held' WHERE id = ?`, f.byDay[35])
	exec(`UPDATE class_sessions SET status = 'held', attendance_confirmed_at = now() WHERE id = ?`, f.byDay[42])
	if enroll {
		contact := testutil.Contact(t, st.db, teacher.ID)
		student := testutil.Student(t, st.db, teacher.ID, contact.ID)
		enr := testutil.Enrollment(t, st.db, teacher.ID, student.ID, class.ID, class.StartDate)
		testutil.AttendanceRecord(t, st.db, teacher.ID, f.byDay[7], student.ID, enr.ID)
		exec(`INSERT INTO session_marks (id, session_id, student_id, teacher_id, center_id, score) VALUES (?, ?, ?, ?, ?, 8)`,
			id.New(), f.byDay[21], student.ID, teacher.ID, sc.CenterID)
		componentID := id.New()
		exec(`INSERT INTO class_score_components (id, class_id, center_id, name, position) VALUES (?, ?, ?, 'Miệng', 1)`,
			componentID, class.ID, sc.CenterID)
		exec(`INSERT INTO student_scores (id, class_id, session_id, component_id, student_id, teacher_id, center_id, score)
			VALUES (?, ?, ?, ?, ?, ?, ?, 7)`,
			id.New(), class.ID, f.byDay[28], componentID, student.ID, teacher.ID, sc.CenterID)
	}
	return f
}

// liveDays returns the fixture days whose session is still live, sorted.
func (f reconcileClassFixture) liveDays(t *testing.T, db *gorm.DB) []int {
	t.Helper()
	var live []uuid.UUID
	require.NoError(t, db.Table("class_sessions").
		Where("class_id = ? AND deleted_at IS NULL", f.class.ID).Pluck("id", &live).Error)
	alive := map[uuid.UUID]bool{}
	for _, v := range live {
		alive[v] = true
	}
	var days []int
	for day, sessionID := range f.byDay {
		if alive[sessionID] {
			days = append(days, day)
		}
	}
	sort.Ints(days)
	return days
}

func (f reconcileClassFixture) startTime(t *testing.T, db *gorm.DB, day int) string {
	t.Helper()
	var hhmm string
	require.NoError(t, db.Raw(`SELECT to_char(start_time, 'HH24:MI') FROM class_sessions WHERE id = ?`, f.byDay[day]).
		Scan(&hhmm).Error)
	return hhmm
}

// reconcileAgain runs the reconciler directly against the class's current
// timetable, the way the operator command does.
func (f reconcileClassFixture) reconcileAgain(t *testing.T, st reconcileStack) sessions.ReconcileResult {
	t.Helper()
	var res sessions.ReconcileResult
	require.NoError(t, st.tx.WithinTx(context.Background(), func(ctx context.Context) error {
		class, schedules, err := st.classes.LockForReconcile(ctx, f.sc, f.class.ID)
		if err != nil {
			return err
		}
		res, err = st.sessions.Reconcile(ctx, authctx.Anchor{TeacherID: class.TeacherID, CenterID: class.CenterID}, *class, schedules)
		return err
	}))
	return res
}

// touchedAndPast are the days every reconciliation must keep: yesterday and
// earlier, today, and each touched future session.
var touchedAndPast = []int{-14, -7, -1, 0, 7, 14, 21, 28, 35, 42}

func TestScheduleAndClassWritesReconcileUntouchedFutureSessions(t *testing.T) {
	st := newReconcileStack(t)
	ctx := context.Background()

	t.Run("weekday moved", func(t *testing.T) {
		f := newReconcileClassFixture(t, st, true)
		moved := (int16(f.today.Weekday()) + 2) % 7
		_, err := st.classes.UpdateSchedule(ctx, f.sc, f.class.ID, f.schedule.ID, classes.UpdateScheduleRequest{
			Weekday: &moved, StartTime: "18:00", DurationMin: 90, EffectiveFrom: f.class.StartDate.Format("2006-01-02"),
		})
		require.NoError(t, err)
		require.Equal(t, touchedAndPast, f.liveDays(t, st.db), "tomorrow's ad hoc and +49 must go, the rest stays")

		again := f.reconcileAgain(t, st)
		require.Empty(t, again.Removed, "a second run must change nothing")
		require.Empty(t, again.Retimed, "a second run must change nothing")

		// Reconcile never inserts; the next read generates the new weekday.
		listed, err := st.sessions.ListRange(ctx, f.sc, f.class.ID, f.today.AddDate(0, 0, 1), f.today.AddDate(0, 0, 14))
		require.NoError(t, err)
		var onNewDay int
		for _, s := range listed {
			if int16(s.SessionDate.Weekday()) == moved {
				onNewDay++
			}
		}
		require.Equal(t, 2, onNewDay, "the moved weekday is generated on the next read")
	})

	t.Run("start time changed on the same weekday", func(t *testing.T) {
		f := newReconcileClassFixture(t, st, true)
		weekday := int16(f.today.Weekday())
		_, err := st.classes.UpdateSchedule(ctx, f.sc, f.class.ID, f.schedule.ID, classes.UpdateScheduleRequest{
			Weekday: &weekday, StartTime: "19:30", DurationMin: 90, EffectiveFrom: f.class.StartDate.Format("2006-01-02"),
		})
		require.NoError(t, err)
		require.Equal(t, append(append([]int{}, touchedAndPast...), 49), f.liveDays(t, st.db),
			"only tomorrow's ad hoc session (not on the timetable) goes")
		require.Equal(t, "19:30", f.startTime(t, st.db, 49), "the untouched future session is retimed")
		for _, day := range []int{0, 7, 42} {
			require.Equal(t, "18:00", f.startTime(t, st.db, day), "day %+d keeps its time", day)
		}
		again := f.reconcileAgain(t, st)
		require.Empty(t, again.Removed)
		require.Empty(t, again.Retimed)
	})

	t.Run("end date pulled in", func(t *testing.T) {
		f := newReconcileClassFixture(t, st, true)
		price := int64(150_000)
		_, err := st.classes.Update(ctx, f.sc, f.class.ID, classes.UpdateClassRequest{
			Name: f.class.Name, StartDate: f.class.StartDate.Format("2006-01-02"),
			EndDate: f.today.AddDate(0, 0, 20).Format("2006-01-02"), DefaultUnitPrice: &price,
		})
		require.NoError(t, err)
		require.Equal(t, touchedAndPast, f.liveDays(t, st.db), "+49 falls outside the window; touched rows past it stay")
	})

	t.Run("archived then read back", func(t *testing.T) {
		f := newReconcileClassFixture(t, st, true)
		_, err := st.classes.Archive(ctx, f.sc, f.class.ID)
		require.NoError(t, err)
		require.Equal(t, touchedAndPast, f.liveDays(t, st.db))

		listed, err := st.sessions.ListRange(ctx, f.sc, f.class.ID, f.today.AddDate(0, 0, -14), f.today.AddDate(0, 0, 63))
		require.NoError(t, err)
		require.Len(t, listed, len(touchedAndPast), "an archived class grows no sessions on read")
		readable, err := st.sessions.ListRangeReadable(ctx, f.sc, f.class.ID, f.today.AddDate(0, 0, -14), f.today.AddDate(0, 0, 63))
		require.NoError(t, err)
		require.Len(t, readable, len(touchedAndPast), "nor on the staff-readable path")
		require.Equal(t, touchedAndPast, f.liveDays(t, st.db))
	})

	t.Run("deleted", func(t *testing.T) {
		// Delete refuses a class with open enrollments, so this fixture
		// carries only the tallies that need no student.
		f := newReconcileClassFixture(t, st, false)
		require.NoError(t, st.classes.Delete(ctx, f.sc, f.class.ID))
		require.Equal(t, []int{-14, -7, -1, 0, 14, 35, 42}, f.liveDays(t, st.db),
			"every untouched session from tomorrow on goes; the note, held and confirmed ones stay")
	})
}

// TestReconcileSeesAttendanceCommittedWhileItWaited pins the attendance
// lock: the attendance write locks its session first, and the reconciler
// re-reads the tally tables only after its own lock is granted, so a record
// committed while it waited keeps the session alive.
func TestReconcileSeesAttendanceCommittedWhileItWaited(t *testing.T) {
	st := newReconcileStack(t)
	ctx := context.Background()
	f := newReconcileClassFixture(t, st, false)

	contact := testutil.Contact(t, st.db, f.class.TeacherID)
	student := testutil.Student(t, st.db, f.class.TeacherID, contact.ID)
	enr := testutil.Enrollment(t, st.db, f.class.TeacherID, student.ID, f.class.ID, f.class.StartDate)

	// Hold the +49 session the way the attendance write does, insert a
	// record, and only commit after the reconciler has queued behind it.
	locked := make(chan struct{})
	release := make(chan struct{})
	writer := make(chan error, 1)
	go func() {
		writer <- st.tx.WithinTx(ctx, func(ctx context.Context) error {
			if err := st.sessions.LockForAttendance(ctx, f.sc, f.byDay[49]); err != nil {
				return err
			}
			close(locked)
			<-release
			return database.FromContext(ctx, st.db).Exec(`
				INSERT INTO attendance_records (id, teacher_id, center_id, session_id, student_id, enrollment_id,
					status, billable, recorded_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, 'present', true, now(), now())`,
				id.New(), f.class.TeacherID, f.class.CenterID, f.byDay[49], student.ID, enr.ID).Error
		})
	}()
	<-locked

	reconciled := make(chan error, 1)
	go func() {
		_, err := st.classes.Archive(ctx, f.sc, f.class.ID)
		reconciled <- err
	}()
	// Let the attendance write commit only once the archive is queued
	// behind its session lock.
	waitForLockWaiter(t, st.db)
	close(release)
	require.NoError(t, <-writer)
	require.NoError(t, <-reconciled)

	require.Contains(t, f.liveDays(t, st.db), 49, "a session that gained attendance mid-reconcile must survive")
	require.NotContains(t, f.liveDays(t, st.db), 1, "tomorrow's untouched session is still removed")
}

// waitForLockWaiter blocks until some backend of this database waits on a
// row lock, failing the test after five seconds.
func waitForLockWaiter(t *testing.T, db *gorm.DB) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var waiting int64
		require.NoError(t, db.Raw(`SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting).Error)
		if waiting > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("no backend ever waited on a lock")
}
