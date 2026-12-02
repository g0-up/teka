//go:build integration

package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/features/teachers"
	"teka/apps/api/internal/testutil"
)

// sessionDates GETs a class's sessions in [from, to] and returns their live
// dates, failing the test on anything but 200.
func (e *policyEnv) sessionDates(t *testing.T, token, classID string, from, to time.Time) []time.Time {
	t.Helper()
	rec := e.get(t, fmt.Sprintf("/api/v1/classes/%s/sessions?from=%s&to=%s",
		classID, from.Format(time.DateOnly), to.Format(time.DateOnly)), token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var body struct {
		Data []struct {
			SessionDate string `json:"session_date"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	dates := make([]time.Time, 0, len(body.Data))
	for _, s := range body.Data {
		d, err := time.Parse(time.DateOnly, s.SessionDate)
		require.NoError(t, err)
		dates = append(dates, d)
	}
	return dates
}

// Moving a weekly class from Monday to Wednesday through the timetable
// endpoints the web wizard calls re-plans the already generated future: the
// next read of the calendar shows Wednesday sessions and no Monday ones from
// tomorrow on, while the past keeps its Mondays.
func TestScheduleEditsReplanFutureSessionsOverHTTP(t *testing.T) {
	t.Parallel()
	e := newPolicyEnv(t)
	acct, teacher := testutil.Teacher(t, e.db)
	tok := e.token(t, acct.ID)

	loc, err := time.LoadLocation(teachers.DefaultTimezone)
	require.NoError(t, err)
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	start := today.AddDate(0, 0, -21)
	horizon := today.AddDate(0, 0, 42)

	class := testutil.Class(t, e.db, teacher.ID, testutil.WithClassStartDate(start))
	monday := testutil.Schedule(t, e.db, class, int16(time.Monday), "18:00")
	classID := class.ID.String()

	before := e.sessionDates(t, tok, classID, start, horizon)
	require.NotEmpty(t, before)
	for _, d := range before {
		require.Equal(t, time.Monday, d.Weekday())
	}

	rec := e.send(t, http.MethodPut, fmt.Sprintf("/api/v1/classes/%s/schedules/%s", classID, monday.ID), tok,
		fmt.Sprintf(`{"weekday":1,"start_time":"18:00","duration_min":90,"effective_from":%q,"effective_to":%q}`,
			start.Format(time.DateOnly), today.Format(time.DateOnly)))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = e.send(t, http.MethodPost, fmt.Sprintf("/api/v1/classes/%s/schedules", classID), tok,
		fmt.Sprintf(`{"weekday":3,"start_time":"18:00","duration_min":90,"effective_from":%q}`,
			today.AddDate(0, 0, 1).Format(time.DateOnly)))
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	after := e.sessionDates(t, tok, classID, start, horizon)
	var pastMondays, futureWednesdays int
	for _, d := range after {
		switch {
		case !d.After(today):
			require.Equal(t, time.Monday, d.Weekday(), "today and the past keep their sessions")
			pastMondays++
		case d.Weekday() == time.Wednesday:
			futureWednesdays++
		default:
			t.Fatalf("future session on %s survived the timetable change", d.Format(time.DateOnly))
		}
	}
	require.GreaterOrEqual(t, pastMondays, 3, "the past Mondays stay")
	require.GreaterOrEqual(t, futureWednesdays, 5, "every Wednesday through the horizon is planned")
}
