//go:build integration

package sessions_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/features/sessions"
	"teka/apps/api/internal/testutil"
)

// The projection reads the class's live sessions straight from Postgres: a
// cancelled row keeps its date uncounted, a makeup row on a day off the
// timetable counts, a row soft-deleted by a reconcile is invisible, a row
// still anchored to the teacher who handed the class off stays on the
// calendar — and nothing is written.
func TestProjectClassReadsLiveSessionsOnly(t *testing.T) {
	t.Parallel()
	svc, db := newIntegrationService(t)
	ctx := context.Background()

	owner, _ := testutil.Teacher(t, db)
	sc := testutil.ScopeFor(t, db, owner.ID)
	_, former := testutil.Teacher(t, db)
	testutil.JoinCenter(t, db, former.ID, sc.CenterID)

	class := testutil.Class(t, db, owner.ID, testutil.WithClassStartDate(date("2026-09-01")))
	testutil.Schedule(t, db, class, 3, "18:00")
	testutil.Schedule(t, db, class, 5, "18:00")

	cancelled := testutil.Session(t, db, former.ID, class.ID, date("2026-10-07"),
		testutil.WithSessionStatus(sessions.StatusCancelled), testutil.WithSessionCancelReason("nghỉ lễ"))
	makeup := testutil.Session(t, db, owner.ID, class.ID, date("2026-10-17"))
	removed := testutil.Session(t, db, owner.ID, class.ID, date("2026-10-24"))
	require.NoError(t, db.Exec("UPDATE class_sessions SET deleted_at = now() WHERE id = ?", removed.ID).Error)

	var before int64
	require.NoError(t, db.Table("class_sessions").Where("class_id = ?", class.ID).Count(&before).Error)

	got, err := svc.ProjectClass(ctx, sc, class, date("2026-09-23"), 20)
	require.NoError(t, err)

	var after int64
	require.NoError(t, db.Table("class_sessions").Where("class_id = ?", class.ID).Count(&after).Error)
	require.Equal(t, before, after, "the projection must not write sessions")

	require.Len(t, got, 21, "20 counted dates plus the cancelled one")
	require.Equal(t, "2026-11-27", got[len(got)-1].Date.Format(time.DateOnly),
		"one cancellation and one makeup leave the 20th session where the timetable put it")

	byDate := map[string]sessions.ProjectionEntry{}
	for _, e := range got {
		byDate[e.Date.Format(time.DateOnly)] = e
	}
	c := byDate["2026-10-07"]
	require.False(t, c.Counted)
	require.Equal(t, sessions.StatusCancelled, c.Status)
	require.NotNil(t, c.SessionID)
	require.Equal(t, cancelled.ID, *c.SessionID, "a row anchored to the former teacher stays on the class calendar")
	require.NotNil(t, c.CancelReason)
	require.Equal(t, "nghỉ lễ", *c.CancelReason)

	m := byDate["2026-10-17"]
	require.True(t, m.Counted)
	require.True(t, m.OffSchedule)
	require.Equal(t, makeup.ID, *m.SessionID)

	_, listed := byDate["2026-10-24"]
	require.False(t, listed, "a soft-deleted session must not be listed")
}
