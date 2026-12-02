//go:build integration

package cli

import (
	"bytes"
	"context"
	"errors"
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
// without the future being re-planned, an archived class that still carries
// planned future sessions, and a class whose schedule moved from 18:00 to
// 19:30 after its sessions were generated. All three are what the command
// exists to clean up.
type reconcileDrift struct {
	centerID       uuid.UUID
	closed         *classes.Class
	archived       *classes.Class
	retimed        *classes.Class
	futureClosed   int
	futureArchived int
	futureRetimed  int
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
	for _, drift := range []string{"closed", "archived", "retimed"} {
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
		switch drift {
		case "archived":
			require.NoError(t, e.db.Exec(`UPDATE classes SET status = 'archived' WHERE id = ?`, class.ID).Error)
			d.archived, d.futureArchived = class, future
		case "closed":
			require.NoError(t, e.db.Exec(`UPDATE class_schedules SET effective_to = ? WHERE id = ?`, today, schedule.ID).Error)
			d.closed, d.futureClosed = class, future
		case "retimed":
			require.NoError(t, e.db.Exec(`UPDATE class_schedules SET start_time = '19:30' WHERE id = ?`, schedule.ID).Error)
			d.retimed, d.futureRetimed = class, future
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

// liveStartTimes maps each live session of the class to its start time.
func liveStartTimes(t *testing.T, db *gorm.DB, classID uuid.UUID) map[string]string {
	t.Helper()
	var rows []struct {
		ID        string
		StartTime *string
	}
	require.NoError(t, db.Table("class_sessions").Select("id, to_char(start_time, 'HH24:MI') AS start_time").
		Where("class_id = ? AND deleted_at IS NULL", classID).Scan(&rows).Error)
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.ID] = "none"
		if r.StartTime != nil {
			out[r.ID] = *r.StartTime
		}
	}
	return out
}

// The operator command against a real database: a dry run reports exactly
// what --apply then removes and retimes and writes nothing, the change log
// lists each affected session once (a retime with its old and new start
// time), a second apply finds nothing left to do, and a center whose owner
// can no longer sign in is skipped and named in the output rather than
// failing the run.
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
	beforeTimes := liveStartTimes(t, e.db, d.retimed.ID)
	wantRemoved := d.futureClosed + d.futureArchived

	var out bytes.Buffer
	dry, err := runReconcile(ctx, deps, centers, false, &out, nil)
	require.NoError(t, err)
	require.Equal(t, 1, dry.Centers)
	require.Equal(t, []uuid.UUID{disabledCenter}, dry.SkippedCenters)
	require.Equal(t, 3, dry.Classes)
	require.Equal(t, wantRemoved, dry.Removed)
	require.Equal(t, d.futureRetimed, dry.Retimed)
	require.Contains(t, out.String(), "mode: dry-run")
	require.Contains(t, out.String(), "center "+disabledCenter.String()+": skipped (owner account is not active)")
	require.Equal(t, beforeClosed, liveSessionCount(t, e.db, d.closed.ID), "a dry run writes nothing")
	require.Equal(t, beforeArchived, liveSessionCount(t, e.db, d.archived.ID), "a dry run writes nothing")
	require.Equal(t, beforeTimes, liveStartTimes(t, e.db, d.retimed.ID), "a dry run writes nothing")

	out.Reset()
	changeLog := &memLog{}
	applied, err := runReconcile(ctx, deps, centers, true, &out, changeLog)
	require.NoError(t, err)
	require.Equal(t, dry.Removed, applied.Removed, "apply removes exactly what the dry run reported")
	require.Equal(t, dry.Retimed, applied.Retimed, "apply retimes exactly what the dry run reported")
	require.Equal(t, 3, changeLog.syncs, "the log is synced once per changed class")
	require.Equal(t, []uuid.UUID{disabledCenter}, applied.SkippedCenters)
	require.Equal(t, beforeClosed-int64(d.futureClosed), liveSessionCount(t, e.db, d.closed.ID))
	require.Equal(t, beforeArchived-int64(d.futureArchived), liveSessionCount(t, e.db, d.archived.ID))

	afterTimes := liveStartTimes(t, e.db, d.retimed.ID)
	lines := strings.Split(strings.TrimSuffix(changeLog.String(), "\n"), "\n")
	require.Len(t, lines, wantRemoved+d.futureRetimed)
	seen := map[string]bool{}
	retimes := 0
	for _, line := range lines {
		fields := strings.Split(line, "\t")
		require.GreaterOrEqual(t, len(fields), 5, line)
		require.Equal(t, []string{"apply", d.centerID.String()}, []string{fields[0], fields[2]})
		require.False(t, seen[fields[4]], "session %s logged twice", fields[4])
		seen[fields[4]] = true
		switch fields[1] {
		case "remove":
			require.Len(t, fields, 5, line)
			var deleted int64
			require.NoError(t, e.db.Table("class_sessions").
				Where("id = ? AND deleted_at IS NOT NULL", fields[4]).Count(&deleted).Error)
			require.EqualValues(t, 1, deleted, "every logged removal is a removed session")
		case "retime":
			require.Len(t, fields, 7, line)
			require.Equal(t, d.retimed.ID.String(), fields[3])
			require.Equal(t, beforeTimes[fields[4]], fields[5], "the log keeps the start time to restore")
			require.Equal(t, "18:00", fields[5])
			require.Equal(t, "19:30", fields[6])
			require.Equal(t, "19:30", afterTimes[fields[4]], "every logged retime is applied")
			retimes++
		default:
			t.Fatalf("unexpected action in %q", line)
		}
	}
	require.Equal(t, d.futureRetimed, retimes)

	again, err := runReconcile(ctx, deps, centers, true, &out, nil)
	require.NoError(t, err)
	require.Zero(t, again.Removed+again.Retimed, "a second apply has nothing left to change")
}

// A change log that cannot be synced stops the run and rolls back the class
// it was recording, so nothing is committed that the log does not hold.
func TestReconcileSessionsRollsBackAClassWhoseLogCannotBeSynced(t *testing.T) {
	t.Parallel()
	e := newCLIEnv(t)
	deps := newReconcileDeps(e.db, e.tx, e.teachersSvc, e.centersSvc)
	d := newReconcileDrift(t, e, deps)
	before := map[uuid.UUID]int64{}
	for _, c := range []*classes.Class{d.closed, d.archived, d.retimed} {
		before[c.ID] = liveSessionCount(t, e.db, c.ID)
	}
	beforeTimes := liveStartTimes(t, e.db, d.retimed.ID)

	diskFull := errors.New("no space left on device")
	var out bytes.Buffer
	_, err := runReconcile(context.Background(), deps, []uuid.UUID{d.centerID}, true, &out, &memLog{syncErr: diskFull})
	require.ErrorIs(t, err, diskFull)
	for id, n := range before {
		require.Equal(t, n, liveSessionCount(t, e.db, id), "class %s must be rolled back", id)
	}
	require.Equal(t, beforeTimes, liveStartTimes(t, e.db, d.retimed.ID))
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
