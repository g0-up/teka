//go:build integration

package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/teachers"
	"teka/apps/api/internal/testutil"
)

// reconcileDrift is a center whose sessions were generated under an older
// timetable: a weekly Monday class whose schedule was later closed at today
// without the future being re-planned, and an archived class that still
// carries planned future sessions. Both are what the command exists to
// clean up.
type reconcileDrift struct {
	centerID       uuid.UUID
	closed         *classes.Class
	archived       *classes.Class
	futureClosed   int
	futureArchived int
}

func newReconcileDrift(t *testing.T, e *cliEnv, deps reconcileDeps) reconcileDrift {
	t.Helper()
	ctx := context.Background()
	_, owner := testutil.Teacher(t, e.db)
	sc := testutil.ScopeFor(t, e.db, owner.ID)
	loc, err := time.LoadLocation(teachers.DefaultTimezone)
	require.NoError(t, err)
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	start := today.AddDate(0, 0, -21)

	d := reconcileDrift{centerID: sc.CenterID}
	for _, archived := range []bool{false, true} {
		class := testutil.Class(t, e.db, owner.ID, testutil.WithClassStartDate(start))
		schedule := testutil.Schedule(t, e.db, class, int16(time.Monday), "18:00")
		listed, err := deps.sessions.ListRange(ctx, sc, class.ID, start, today.AddDate(0, 0, 42))
		require.NoError(t, err)
		future := 0
		for _, s := range listed {
			if s.SessionDate.After(today) {
				future++
			}
		}
		require.Positive(t, future)
		if archived {
			require.NoError(t, e.db.Exec(`UPDATE classes SET status = 'archived' WHERE id = ?`, class.ID).Error)
			d.archived, d.futureArchived = class, future
		} else {
			require.NoError(t, e.db.Exec(`UPDATE class_schedules SET effective_to = ? WHERE id = ?`, today, schedule.ID).Error)
			d.closed, d.futureClosed = class, future
		}
	}
	return d
}

func liveSessionCount(t *testing.T, db *gorm.DB, classID uuid.UUID) int64 {
	t.Helper()
	var n int64
	require.NoError(t, db.Table("class_sessions").Where("class_id = ? AND deleted_at IS NULL", classID).Count(&n).Error)
	return n
}

// The operator command against a real database: a dry run reports exactly
// what --apply then removes and writes nothing, the change log lists each
// removed session once, a second apply finds nothing left to do, and a
// center whose owner can no longer sign in is skipped and named in the
// output rather than failing the run.
func TestReconcileSessionsDryRunThenApply(t *testing.T) {
	t.Parallel()
	e := newCLIEnv(t)
	ctx := context.Background()
	deps := newReconcileDeps(e.db, e.tx, e.teachersSvc, e.centersSvc)
	d := newReconcileDrift(t, e, deps)

	_, disabledOwner := testutil.Teacher(t, e.db, testutil.WithStatus(teachers.StatusDisabled))
	disabledCenter := disabledOwner.CenterID
	centers := []uuid.UUID{d.centerID, disabledCenter}

	beforeClosed := liveSessionCount(t, e.db, d.closed.ID)
	beforeArchived := liveSessionCount(t, e.db, d.archived.ID)
	wantRemoved := d.futureClosed + d.futureArchived

	var out bytes.Buffer
	dry, err := runReconcile(ctx, deps, centers, false, &out, nil)
	require.NoError(t, err)
	require.Equal(t, 1, dry.Centers)
	require.Equal(t, []uuid.UUID{disabledCenter}, dry.SkippedCenters)
	require.Equal(t, 2, dry.Classes)
	require.Equal(t, wantRemoved, dry.Removed)
	require.Zero(t, dry.Retimed)
	require.Contains(t, out.String(), "mode: dry-run")
	require.Contains(t, out.String(), "center "+disabledCenter.String()+": skipped (owner account is not active)")
	require.Equal(t, beforeClosed, liveSessionCount(t, e.db, d.closed.ID), "a dry run writes nothing")
	require.Equal(t, beforeArchived, liveSessionCount(t, e.db, d.archived.ID), "a dry run writes nothing")

	out.Reset()
	var changeLog bytes.Buffer
	applied, err := runReconcile(ctx, deps, centers, true, &out, &changeLog)
	require.NoError(t, err)
	require.Equal(t, dry.Removed, applied.Removed, "apply removes exactly what the dry run reported")
	require.Equal(t, []uuid.UUID{disabledCenter}, applied.SkippedCenters)
	require.Equal(t, beforeClosed-int64(d.futureClosed), liveSessionCount(t, e.db, d.closed.ID))
	require.Equal(t, beforeArchived-int64(d.futureArchived), liveSessionCount(t, e.db, d.archived.ID))

	lines := strings.Split(strings.TrimSuffix(changeLog.String(), "\n"), "\n")
	require.Len(t, lines, wantRemoved)
	seen := map[string]bool{}
	for _, line := range lines {
		fields := strings.Split(line, "\t")
		require.Len(t, fields, 5, line)
		require.Equal(t, []string{"apply", "remove", d.centerID.String()}, fields[:3])
		require.False(t, seen[fields[4]], "session %s logged twice", fields[4])
		seen[fields[4]] = true
		var deleted int64
		require.NoError(t, e.db.Table("class_sessions").
			Where("id = ? AND deleted_at IS NOT NULL", fields[4]).Count(&deleted).Error)
		require.EqualValues(t, 1, deleted, "every logged session is the one that was removed")
	}

	again, err := runReconcile(ctx, deps, centers, true, &out, nil)
	require.NoError(t, err)
	require.Zero(t, again.Removed+again.Retimed, "a second apply has nothing left to change")
}

// An unknown or dissolved center id is reported and skipped; it never
// aborts the reconciliation of the other centers on the command line.
func TestReconcileSessionsSkipsUnknownCenter(t *testing.T) {
	t.Parallel()
	e := newCLIEnv(t)
	deps := newReconcileDeps(e.db, e.tx, e.teachersSvc, e.centersSvc)
	unknown := uuid.New()

	var out bytes.Buffer
	totals, err := runReconcile(context.Background(), deps, []uuid.UUID{unknown}, false, &out, nil)
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{unknown}, totals.SkippedCenters)
	require.Contains(t, out.String(), "center "+unknown.String()+": skipped (dissolved or unknown center)")
}
