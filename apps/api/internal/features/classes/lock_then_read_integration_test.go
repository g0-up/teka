//go:build integration

package classes_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/testutil"
)

// handoffFixture is an owner's class with one schedule row and a member of
// the same center ready to take it over.
type handoffFixture struct {
	svc       *classes.Service
	db        *gorm.DB
	tx        *database.GormTxManager
	owner     authctx.Scope
	successor uuid.UUID
	class     *classes.Class
}

func newHandoffFixture(t *testing.T) handoffFixture {
	t.Helper()
	svc, db := newIntegrationService(t)
	owner, _ := testutil.Teacher(t, db)
	member, _ := testutil.Teacher(t, db)
	ownerScope := testutil.ScopeFor(t, db, owner.ID)
	testutil.JoinCenter(t, db, member.ID, ownerScope.CenterID)

	class, err := svc.Create(context.Background(), ownerScope, createRequest())
	require.NoError(t, err)
	return handoffFixture{
		svc: svc, db: db, tx: database.NewTxManager(db),
		owner: ownerScope, successor: member.ID, class: class,
	}
}

// holdHandoff starts a handoff that locks the class row and moves the class
// and its schedules to the successor, then holds its transaction open. It
// returns the handoff's backend pid and a commit func that releases it and
// reports the handoff's result.
func (f handoffFixture) holdHandoff(t *testing.T) (pid int, commit func() error) {
	t.Helper()
	repo := classes.NewRepository(f.db)
	locked := make(chan int, 1)
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- f.tx.WithinTx(context.Background(), func(ctx context.Context) error {
			if _, err := repo.LockScoped(ctx, f.owner, f.class.ID); err != nil {
				close(locked)
				return err
			}
			if err := repo.ReassignTeacher(ctx, f.owner, f.class.ID, f.successor); err != nil {
				close(locked)
				return err
			}
			// t.Fatal must stay on the test goroutine; a failed pid read
			// reports through the handoff's result instead.
			var pid int
			if err := database.FromContext(ctx, f.db).Raw(`SELECT pg_backend_pid()`).Scan(&pid).Error; err != nil {
				close(locked)
				return err
			}
			locked <- pid
			<-release
			return nil
		})
	}()
	pid, ok := <-locked
	if !ok {
		require.NoError(t, <-done, "handoff setup")
		t.Fatal("handoff stopped before holding the class lock")
	}
	return pid, func() error {
		close(release)
		return <-done
	}
}

// A schedule write or reconcile lookup that queued behind a handoff must
// resolve the class as the handoff left it: same class, new teacher, its
// timetable listed under that teacher. Reading the class before taking the
// lock would look for the previous teacher's row and answer 404.
func TestLockThenReadSurvivesAHandoffCommittedWhileWaiting(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("AddSchedule", func(t *testing.T) {
		t.Parallel()
		f := newHandoffFixture(t)
		pid, commit := f.holdHandoff(t)

		type result struct {
			schedule *classes.Schedule
			err      error
		}
		added := make(chan result, 1)
		go func() {
			s, err := f.svc.AddSchedule(ctx, f.owner, f.class.ID,
				classes.ScheduleRequest{Weekday: int16Ptr(4), StartTime: "18:00", DurationMin: 90})
			added <- result{s, err}
		}()
		testutil.WaitForBlockedBy(t, f.db, pid)
		require.NoError(t, commit())

		got := <-added
		require.NoError(t, got.err, "the owner's schedule write must not 404 because the class changed hands")
		var teacherID uuid.UUID
		require.NoError(t, f.db.Raw(`SELECT teacher_id FROM class_schedules WHERE id = ?`, got.schedule.ID).
			Row().Scan(&teacherID))
		require.Equal(t, f.successor, teacherID, "the new schedule row must belong to the class's current teacher")
	})

	t.Run("LockForReconcile", func(t *testing.T) {
		t.Parallel()
		f := newHandoffFixture(t)
		pid, commit := f.holdHandoff(t)

		type result struct {
			class     *classes.Class
			schedules []classes.Schedule
			err       error
		}
		resolved := make(chan result, 1)
		go func() {
			var r result
			r.err = f.tx.WithinTx(ctx, func(ctx context.Context) error {
				var err error
				r.class, r.schedules, err = f.svc.LockForReconcile(ctx, f.owner, f.class.ID)
				return err
			})
			resolved <- r
		}()
		testutil.WaitForBlockedBy(t, f.db, pid)
		require.NoError(t, commit())

		got := <-resolved
		require.NoError(t, got.err, "reconcile must not skip a class that changed hands as deleted")
		require.Equal(t, f.successor, got.class.TeacherID)
		require.Len(t, got.schedules, 1, "the timetable must be listed under the successor's anchor")
		require.Equal(t, f.successor, got.schedules[0].TeacherID)
	})

	t.Run("LockForReconcile resolves an archived class", func(t *testing.T) {
		t.Parallel()
		f := newHandoffFixture(t)
		_, err := f.svc.Archive(ctx, f.owner, f.class.ID)
		require.NoError(t, err)

		var got *classes.Class
		require.NoError(t, f.tx.WithinTx(ctx, func(ctx context.Context) error {
			var err error
			got, _, err = f.svc.LockForReconcile(ctx, f.owner, f.class.ID)
			return err
		}))
		require.Equal(t, classes.StatusArchived, got.Status)
	})
}
