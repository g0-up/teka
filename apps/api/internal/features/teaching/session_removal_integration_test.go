//go:build integration

package teaching_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/features/teaching"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/testutil"
)

// A note or marks write that reaches a session while a timetable
// reconciliation holds it waits on the session row before writing anything;
// when the reconciliation removes the session the write answers 404 and
// stores nothing, so no record lands on a session that is off the calendar.
func TestNoteAndMarksWaitingOnARemovedSessionAreNotFoundAndWriteNothing(t *testing.T) {
	t.Parallel()
	svc, db := newIntegrationService(t)
	ctx := context.Background()
	_, teacher := testutil.Teacher(t, db)
	sc := testutil.ScopeFor(t, db, teacher.ID)
	class := testutil.Class(t, db, teacher.ID, testutil.WithClassStartDate(date("2026-08-01")))
	contact := testutil.Contact(t, db, teacher.ID)
	student := testutil.Student(t, db, teacher.ID, contact.ID)
	testutil.Enrollment(t, db, teacher.ID, student.ID, class.ID, date("2026-08-01"))

	writes := []struct {
		name  string
		write func(sessionID uuid.UUID) error
	}{
		{"note", func(sessionID uuid.UUID) error {
			_, err := svc.PutNote(ctx, sc, sessionID, teaching.PutNoteRequest{Body: "Lớp học sôi nổi"})
			return err
		}},
		{"marks", func(sessionID uuid.UUID) error {
			_, err := svc.PutMarks(ctx, sc, sessionID, []teaching.MarkEntryRequest{{StudentID: student.ID, Score: setTo(8.5)}})
			return err
		}},
	}
	for i, tc := range writes {
		name, write := tc.name, tc.write
		session := testutil.Session(t, db, teacher.ID, class.ID, date("2026-08-04").AddDate(0, 0, 7*i))
		remover := testutil.LockSessionForRemoval(t, db, session.ID)

		done := make(chan error, 1)
		go func() { done <- write(session.ID) }()
		waiting := testutil.WaitForBlockedBy(t, db, remover.PID)
		require.Contains(t, waiting, `FROM "class_sessions"`, "%s must wait on the session lock, got %q", name, waiting)
		require.Contains(t, waiting, "FOR UPDATE", "%s must wait on the session lock, got %q", name, waiting)

		remover.RemoveAndCommit(t)
		select {
		case err := <-done:
			require.Equal(t, apperror.CodeNotFound, apperror.From(err).Code, "%s: got %v", name, err)
		case <-time.After(10 * time.Second):
			t.Fatalf("%s never returned after the removal committed", name)
		}
		for _, table := range []string{"session_notes", "session_marks"} {
			var rows int64
			require.NoError(t, db.Table(table).Where("session_id = ?", session.ID).Count(&rows).Error)
			require.Zero(t, rows, "%s must store nothing in %s on a removed session", name, table)
		}
	}
}
