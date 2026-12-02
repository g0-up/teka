//go:build integration

package attendance_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/features/attendance"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/testutil"
)

// A confirm that reaches a session while a timetable reconciliation holds
// it waits for that transaction; when the reconciliation removes the session
// the confirm answers 404 and writes no record, so attendance never lands on
// a session that is no longer on the calendar.
//
// The 404 and the empty table alone would hold without the session lock as
// well: the record insert's foreign-key check also queues behind the
// remover, and the later held-and-confirmed update skips a deleted session
// and fails the whole transaction. What the lock adds is the order — the
// confirm waits before it writes anything, on the session row itself — so
// the test pins that by checking which statement is the one left waiting.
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

	remover := testutil.LockSessionForRemoval(t, db, session.ID)

	done := make(chan error, 1)
	go func() {
		_, err := svc.Confirm(ctx, sc, session.ID, attendance.ConfirmRequest{})
		done <- err
	}()
	waiting := testutil.WaitForBlockedBy(t, db, remover.PID)
	require.Contains(t, waiting, "FROM \"class_sessions\"", "the confirm must wait on the session lock, got %q", waiting)
	require.Contains(t, waiting, "FOR UPDATE", "the confirm must wait on the session lock, got %q", waiting)

	remover.RemoveAndCommit(t)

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
