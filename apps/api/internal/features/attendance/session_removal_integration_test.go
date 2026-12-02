//go:build integration

package attendance_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"teka/apps/api/internal/features/attendance"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/testutil"
)

// A confirm that reaches a session while a timetable reconciliation holds
// it waits for that transaction; when the reconciliation removes the session
// the confirm answers 404 and writes no record, so attendance never lands on
// a session that is no longer on the calendar.
func TestConfirmWaitingOnARemovedSessionIsNotFoundAndWritesNothing(t *testing.T) {
	t.Parallel()
	svc, db := newIntegrationService(t)
	ctx := context.Background()
	teacher, _ := testutil.Teacher(t, db)
	sc := testutil.ScopeFor(t, db, teacher.ID)
	contact := testutil.Contact(t, db, teacher.ID)
	class := testutil.Class(t, db, teacher.ID, testutil.WithClassStartDate(date("2026-01-01")))
	session := testutil.Session(t, db, teacher.ID, class.ID, date("2026-01-06"))
	student := testutil.Student(t, db, teacher.ID, contact.ID)
	testutil.Enrollment(t, db, teacher.ID, student.ID, class.ID, date("2026-01-01"))

	// Stand in for the reconciler: lock the session the way it does.
	remover := db.Begin()
	require.NoError(t, remover.Error)
	t.Cleanup(func() { remover.Rollback() })
	require.NoError(t, remover.Exec(`SELECT id FROM class_sessions WHERE id = ? FOR UPDATE`, session.ID).Error)

	done := make(chan error, 1)
	go func() {
		_, err := svc.Confirm(ctx, sc, session.ID, attendance.ConfirmRequest{})
		done <- err
	}()
	waitForLockWaiter(t, db)

	require.NoError(t, remover.Exec(`UPDATE class_sessions SET deleted_at = now() WHERE id = ?`, session.ID).Error)
	require.NoError(t, remover.Commit().Error)

	select {
	case err := <-done:
		require.Equal(t, apperror.CodeNotFound, apperror.From(err).Code, "got %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("confirm never returned after the removal committed")
	}
	var records int64
	require.NoError(t, db.Table("attendance_records").Where("session_id = ?", session.ID).Count(&records).Error)
	require.Zero(t, records, "no attendance may land on a removed session")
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
