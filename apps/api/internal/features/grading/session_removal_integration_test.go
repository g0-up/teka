//go:build integration

package grading_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/features/grading"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/testutil"
)

// A score write that reaches a session while a timetable reconciliation holds
// it waits on the class row before writing anything; when the
// reconciliation removes the session the write answers 404 and stores no
// score, so no score lands on a session that is off the calendar.
func TestScoresWaitingOnARemovedSessionAreNotFoundAndWriteNothing(t *testing.T) {
	t.Parallel()
	svc, db := newIntegrationService(t)
	ctx := context.Background()
	_, teacher := testutil.Teacher(t, db)
	sc := testutil.ScopeFor(t, db, teacher.ID)
	class := testutil.Class(t, db, teacher.ID, testutil.WithClassStartDate(date("2026-08-01")))
	contact := testutil.Contact(t, db, teacher.ID)
	student := testutil.Student(t, db, teacher.ID, contact.ID)
	testutil.Enrollment(t, db, teacher.ID, student.ID, class.ID, date("2026-08-01"))
	session := testutil.Session(t, db, teacher.ID, class.ID, date("2026-08-04"))
	comp := applyComponents(t, svc, sc, class.ID, "Listening")[0].ID

	remover := testutil.LockSessionForRemoval(t, db, session.ID)
	done := make(chan error, 1)
	go func() {
		_, err := svc.PutSessionScores(ctx, sc, session.ID, []grading.ScoreEntryRequest{
			{StudentID: student.ID, ComponentID: comp, Score: fptr(7.5)},
		})
		done <- err
	}()
	waiting := testutil.WaitForBlockedBy(t, db, remover.PID)
	require.Contains(t, waiting, "FOR KEY SHARE", "the score write must wait on the record lock's class row, got %q", waiting)

	remover.RemoveAndCommit(t)
	select {
	case err := <-done:
		require.Equal(t, apperror.CodeNotFound, apperror.From(err).Code, "got %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("the score write never returned after the removal committed")
	}
	var scores int64
	require.NoError(t, db.Table("student_scores").Where("session_id = ?", session.ID).Count(&scores).Error)
	require.Zero(t, scores, "no score may land on a removed session")
}

// A reconciliation that has locked the class but not yet the session, racing
// a score write: the score write must queue on the class row without taking
// the session, so the reconciliation still gets the session and the write
// answers 404 once it is removed. Were the write to lock the session first,
// its score insert's foreign key would wait on the class while the
// reconciliation waited on the session, and Postgres would abort one side
// with a deadlock.
func TestScoresRaceAReconcileWithoutDeadlock(t *testing.T) {
	t.Parallel()
	svc, db := newIntegrationService(t)
	ctx := context.Background()
	_, teacher := testutil.Teacher(t, db)
	sc := testutil.ScopeFor(t, db, teacher.ID)
	class := testutil.Class(t, db, teacher.ID, testutil.WithClassStartDate(date("2026-08-01")))
	contact := testutil.Contact(t, db, teacher.ID)
	student := testutil.Student(t, db, teacher.ID, contact.ID)
	testutil.Enrollment(t, db, teacher.ID, student.ID, class.ID, date("2026-08-01"))
	session := testutil.Session(t, db, teacher.ID, class.ID, date("2026-08-04"))
	comp := applyComponents(t, svc, sc, class.ID, "Listening")[0].ID

	remover := testutil.BeginSessionRemoval(t, db, session.ID)
	done := make(chan error, 1)
	go func() {
		_, err := svc.PutSessionScores(ctx, sc, session.ID, []grading.ScoreEntryRequest{
			{StudentID: student.ID, ComponentID: comp, Score: fptr(7.5)},
		})
		done <- err
	}()
	testutil.WaitForBlockedBy(t, db, remover.PID)

	remover.LockSession(t)
	remover.RemoveAndCommit(t)
	select {
	case err := <-done:
		require.Equal(t, apperror.CodeNotFound, apperror.From(err).Code, "got %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("the score write never returned after the removal committed")
	}
	var scores int64
	require.NoError(t, db.Table("student_scores").Where("session_id = ?", session.ID).Count(&scores).Error)
	require.Zero(t, scores, "no score may land on a removed session")
}
