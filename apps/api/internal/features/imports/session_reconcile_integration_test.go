//go:build integration

package imports_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/testutil"
)

// onOrAfter returns the first date on or after from that falls on wd.
func onOrAfter(from time.Time, wd time.Weekday) time.Time {
	return from.AddDate(0, 0, (int(wd)-int(from.Weekday())+7)%7)
}

// A re-import that adds a slot to an existing class reconciles the class's
// sessions the way the API's schedule add does: untouched sessions from
// tomorrow on that the timetable no longer holds are removed, ones whose
// start time drifted are moved to the slot's time, and a session that is
// past, or carries a record, is left exactly as it was. The dry run reports
// the slot and changes no session.
func TestReimportAddingASlotReconcilesTheClassSessions(t *testing.T) {
	t.Parallel()
	r := newRoster(t)
	student := []string{"Phạm Gia An", "Phạm Văn Hùng", "0901234567", "Toán 9A", namLocal, "", ""}
	monday := []string{"Toán 9A", namLocal, "01/09/2025", "150000", "2", "18:00", "90", ""}
	thursday := []string{"Toán 9A", namLocal, "01/09/2025", "150000", "5", "18:00", "90", ""}

	_, err := r.do(t, workbook(t, [][]string{monday}, [][]string{student}), false)
	require.NoError(t, err)
	var class struct{ ID uuid.UUID }
	require.NoError(t, r.db.Raw(`SELECT id FROM classes WHERE center_id = ? AND name = 'Toán 9A'`,
		r.owner.CenterID).Scan(&class).Error)
	classID := class.ID

	// Sessions materialised under an older timetable: two days of margin
	// keep every "future" date clear of tomorrow in any teacher time zone.
	soon := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 2)
	session := func(date time.Time, start string) uuid.UUID {
		return testutil.Session(t, r.db, r.nam, classID, date, testutil.WithSessionStartTime(start)).ID
	}
	kept := session(onOrAfter(soon, time.Monday), "18:00")
	drifted := session(onOrAfter(soon, time.Monday).AddDate(0, 0, 7), "17:00")
	stray := session(onOrAfter(soon, time.Wednesday), "18:00")
	noted := session(onOrAfter(soon, time.Wednesday).AddDate(0, 0, 7), "18:00")
	past := session(onOrAfter(soon.AddDate(0, 0, -14), time.Wednesday), "18:00")
	require.NoError(t, r.db.Exec(`INSERT INTO session_notes (session_id, teacher_id, center_id, body)
		VALUES (?, ?, ?, 'ôn tập')`, noted, r.nam, r.owner.CenterID).Error)
	before := liveSessions(t, r, classID)

	file := workbook(t, [][]string{monday, thursday}, [][]string{student})
	rep, err := r.do(t, file, true)
	require.NoError(t, err)
	require.Equal(t, 1, rep.Schedules.Created)
	require.Equal(t, before, liveSessions(t, r, classID), "a dry run must not touch any session")

	rep, err = r.do(t, file, false)
	require.NoError(t, err)
	require.Equal(t, 1, rep.Schedules.Created)
	require.Equal(t, map[uuid.UUID]string{
		kept:    "18:00",
		drifted: "18:00",
		noted:   "18:00",
		past:    "18:00",
	}, liveSessions(t, r, classID), "the stray session goes, the drifted one is retimed")
	require.NotContains(t, liveSessions(t, r, classID), stray)
}

// liveSessions maps each live session of the class to its start time.
func liveSessions(t *testing.T, r roster, classID uuid.UUID) map[uuid.UUID]string {
	t.Helper()
	var rows []struct {
		ID        uuid.UUID
		StartTime string
	}
	require.NoError(t, r.db.Raw(`SELECT id, coalesce(to_char(start_time, 'HH24:MI'), 'none') AS start_time
		FROM class_sessions WHERE class_id = ? AND deleted_at IS NULL`, classID).Scan(&rows).Error)
	out := make(map[uuid.UUID]string, len(rows))
	for _, row := range rows {
		out[row.ID] = row.StartTime
	}
	return out
}
