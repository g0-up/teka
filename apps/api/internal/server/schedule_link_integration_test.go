//go:build integration

package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/sessions"
	"teka/apps/api/internal/testutil"
)

func scheduleLinkPath(classID uuid.UUID) string {
	return "/api/v1/classes/" + classID.String() + "/schedule-link"
}

type scheduleLinkBody struct {
	Data struct {
		URL       *string `json:"url"`
		CreatedAt *string `json:"created_at"`
		ExpiresOn *string `json:"expires_on"`
		Active    bool    `json:"active"`
	} `json:"data"`
}

// issueScheduleLink creates (or rotates) the class's link as the token holder
// and returns the token at the end of its URL.
func (e *policyEnv) issueScheduleLink(t *testing.T, token string, classID uuid.UUID) string {
	t.Helper()
	rec := e.send(t, http.MethodPost, scheduleLinkPath(classID), token, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var body scheduleLinkBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.NotNil(t, body.Data.URL)
	i := strings.LastIndex(*body.Data.URL, "/lich/")
	require.GreaterOrEqual(t, i, 0, "url %q", *body.Data.URL)
	return (*body.Data.URL)[i+len("/lich/"):]
}

// viewSchedule opens a link the way a family does: no session at all.
func (e *policyEnv) viewSchedule(t *testing.T, linkToken string) *httptest.ResponseRecorder {
	t.Helper()
	return e.send(t, http.MethodPost, "/api/v1/schedule-links/view", "", fmt.Sprintf(`{"token":%q}`, linkToken))
}

// viewScheduleMonth opens a link for one chosen month.
func (e *policyEnv) viewScheduleMonth(t *testing.T, linkToken, month string) *httptest.ResponseRecorder {
	t.Helper()
	return e.send(t, http.MethodPost, "/api/v1/schedule-links/view", "", fmt.Sprintf(`{"token":%q,"month":%q}`, linkToken, month))
}

func dateOnly(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func (e *policyEnv) sessionRowCount(t *testing.T, classID uuid.UUID) int64 {
	t.Helper()
	var n int64
	require.NoError(t, e.db.Raw("SELECT count(*) FROM class_sessions WHERE class_id = ?", classID).Scan(&n).Error)
	return n
}

func jsonKeys(t *testing.T, raw json.RawMessage) []string {
	t.Helper()
	var m map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &m), string(raw))
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// A family opens the link with no session and gets the class's calendar —
// timetable dates that were never generated included — while the request
// leaves class_sessions exactly as it found it, and the payload carries the
// listed fields and nothing that identifies a person or a row.
func TestPublicScheduleLinkShowsTheCalendarWithoutWriting(t *testing.T) {
	t.Parallel()
	e := newPolicyEnv(t)
	ownerAcct, owner := testutil.Teacher(t, e.db, testutil.WithFullName("Cô Lan Bí Mật"))
	ownerTok := e.token(t, ownerAcct.ID)

	today := classes.Today()
	class := testutil.Class(t, e.db, owner.ID,
		testutil.WithClassName("Toán 9A"), testutil.WithClassStartDate(today.AddDate(0, 0, -28)))
	require.NoError(t, e.db.Exec("UPDATE classes SET room = 'P.201' WHERE id = ?", class.ID).Error)
	// A personal center starts out named after its owner; this one has been
	// given a name of its own, so the owner's name has no way onto the page.
	require.NoError(t, e.db.Exec("UPDATE centers SET name = 'Trung tâm Sao Mai' WHERE id = ?", owner.CenterID).Error)
	testutil.Schedule(t, e.db, class, int16(today.Weekday()), "18:00")

	token := e.issueScheduleLink(t, ownerTok, class.ID)
	before := e.sessionRowCount(t, class.ID)
	require.Zero(t, before, "the fixture class starts with no generated session")

	rec := e.viewSchedule(t, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	require.Empty(t, rec.Header().Values("Set-Cookie"))
	require.Equal(t, before, e.sessionRowCount(t, class.ID), "an anonymous read must not generate sessions")

	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envelope))
	require.Equal(t, []string{
		"center_name", "class_name", "from", "max_month", "min_month", "month", "room", "sessions", "timetable", "to", "today",
	}, jsonKeys(t, envelope.Data))
	var data struct {
		CenterName string            `json:"center_name"`
		ClassName  string            `json:"class_name"`
		Room       string            `json:"room"`
		Month      string            `json:"month"`
		MinMonth   string            `json:"min_month"`
		MaxMonth   string            `json:"max_month"`
		Today      string            `json:"today"`
		From       string            `json:"from"`
		To         string            `json:"to"`
		Timetable  []json.RawMessage `json:"timetable"`
		Sessions   []json.RawMessage `json:"sessions"`
	}
	require.NoError(t, json.Unmarshal(envelope.Data, &data))
	require.Equal(t, "Trung tâm Sao Mai", data.CenterName)
	require.Equal(t, "Toán 9A", data.ClassName)
	require.Equal(t, "P.201", data.Room)
	require.Len(t, data.Timetable, 1)
	require.Equal(t, []string{"duration_min", "start_time", "weekday"}, jsonKeys(t, data.Timetable[0]))
	// No month asked: the current one, bounded by the start month and six
	// months ahead for a class with no end date.
	require.Equal(t, today.Format("2006-01"), data.Month)
	require.Equal(t, today.AddDate(0, 0, -28).Format("2006-01"), data.MinMonth)
	require.Equal(t, time.Date(today.Year(), today.Month()+6, 1, 0, 0, 0, 0, time.UTC).Format("2006-01"), data.MaxMonth)
	require.Equal(t, today.Format("2006-01-02"), data.Today)
	// One weekly slot: every matching weekday of the month's grid weeks on or
	// after the start date.
	from, err := time.Parse("2006-01-02", data.From)
	require.NoError(t, err)
	to, err := time.Parse("2006-01-02", data.To)
	require.NoError(t, err)
	start := dateOnly(today.AddDate(0, 0, -28))
	want := 0
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		if d.Weekday() == today.Weekday() && !d.Before(start) {
			want++
		}
	}
	require.Len(t, data.Sessions, want)
	for _, s := range data.Sessions {
		require.Equal(t, []string{"date", "duration_min", "makeup", "start_time", "status"}, jsonKeys(t, s))
	}

	// A cancelled session and a makeup class show up on the next load, the
	// cancellation without its reason.
	testutil.Session(t, e.db, owner.ID, class.ID, today,
		testutil.WithSessionStatus(sessions.StatusCancelled), testutil.WithSessionCancelReason("Giáo viên ốm nặng"))
	testutil.Session(t, e.db, owner.ID, class.ID, today.AddDate(0, 0, 1), testutil.WithSessionStartTime("09:15"))

	// Today's month and tomorrow's may differ; read both so the two sessions
	// are listed whatever day the suite runs on.
	type listedSession struct {
		Date        string  `json:"date"`
		StartTime   *string `json:"start_time"`
		DurationMin *int    `json:"duration_min"`
		Status      string  `json:"status"`
		Makeup      bool    `json:"makeup"`
	}
	var all []listedSession
	var body string
	for _, month := range []string{today.Format("2006-01"), today.AddDate(0, 0, 1).Format("2006-01")} {
		rec = e.viewScheduleMonth(t, token, month)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var listed struct {
			Data struct {
				Sessions []listedSession `json:"sessions"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &listed))
		all = append(all, listed.Data.Sessions...)
		body += rec.Body.String()
	}
	byDate := map[string]int{}
	for i, s := range all {
		byDate[s.Date] = i
	}
	cancelledIdx, ok := byDate[today.Format("2006-01-02")]
	require.True(t, ok, "the cancelled session is listed")
	cancelled := all[cancelledIdx]
	require.Equal(t, sessions.StatusCancelled, cancelled.Status)
	require.False(t, cancelled.Makeup)
	require.Equal(t, "18:00", *cancelled.StartTime)
	require.Equal(t, 90, *cancelled.DurationMin)
	makeupIdx, ok := byDate[today.AddDate(0, 0, 1).Format("2006-01-02")]
	require.True(t, ok, "the makeup session is listed")
	makeup := all[makeupIdx]
	require.True(t, makeup.Makeup)
	require.Equal(t, "09:15", *makeup.StartTime)
	require.Nil(t, makeup.DurationMin)

	for _, hidden := range []string{"Giáo viên ốm nặng", "Cô Lan Bí Mật", owner.ID.String(), class.ID.String(), owner.CenterID.String()} {
		require.NotContains(t, body, hidden)
	}
}

// Managing the link is the owner's alone: a member with the operational
// baseline is stopped on all three routes, and the owner of another center
// cannot see that the class exists.
func TestScheduleLinkManagementIsOwnerOnlyAndCenterBound(t *testing.T) {
	t.Parallel()
	e := newPolicyEnv(t)
	ownerAcct, owner := testutil.Teacher(t, e.db)
	memberAcct, member := testutil.Teacher(t, e.db)
	testutil.JoinCenter(t, e.db, member.ID, owner.CenterID)
	e.giaoVien(t, member.ID, owner.CenterID)
	outsiderAcct, _ := testutil.Teacher(t, e.db)

	// The member teaches the class and still may not share it.
	class := testutil.Class(t, e.db, member.ID)
	ownerTok, memberTok, outsiderTok := e.token(t, ownerAcct.ID), e.token(t, memberAcct.ID), e.token(t, outsiderAcct.ID)

	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
		require.Equal(t, http.StatusForbidden, e.send(t, method, scheduleLinkPath(class.ID), memberTok, "").Code, method)
		require.Equal(t, http.StatusNotFound, e.send(t, method, scheduleLinkPath(class.ID), outsiderTok, "").Code, method)
		require.Equal(t, http.StatusUnauthorized, e.send(t, method, scheduleLinkPath(class.ID), "", "").Code, method)
	}
	var links int64
	require.NoError(t, e.db.Raw("SELECT count(*) FROM class_schedule_links").Scan(&links).Error)
	require.Zero(t, links)

	token := e.issueScheduleLink(t, ownerTok, class.ID)
	require.Equal(t, http.StatusNotFound, e.send(t, http.MethodDelete, scheduleLinkPath(class.ID), outsiderTok, "").Code)
	require.Equal(t, http.StatusOK, e.viewSchedule(t, token).Code, "and the link survives the attempt")
}

// Rotating, revoking, archiving, deleting and expiring all end the same way
// for whoever holds the link: one 404 whose bytes match an unknown token's.
func TestPublicScheduleLinkDiesTheSameWayEveryTime(t *testing.T) {
	t.Parallel()
	e := newPolicyEnv(t)
	ownerAcct, owner := testutil.Teacher(t, e.db)
	ownerTok := e.token(t, ownerAcct.ID)
	today := classes.Today()
	class := testutil.Class(t, e.db, owner.ID, testutil.WithClassStartDate(today.AddDate(0, 0, -60)))

	unknown := e.viewSchedule(t, strings.Repeat("A", 43))
	require.Equal(t, http.StatusNotFound, unknown.Code)
	dead := func(name, linkToken string) {
		t.Helper()
		rec := e.viewSchedule(t, linkToken)
		require.Equal(t, http.StatusNotFound, rec.Code, name)
		require.Equal(t, unknown.Body.String(), rec.Body.String(), name)
	}
	alive := func(name, linkToken string) {
		t.Helper()
		require.Equal(t, http.StatusOK, e.viewSchedule(t, linkToken).Code, name)
	}
	setClass := func(assignment string, args ...any) {
		t.Helper()
		require.NoError(t, e.db.Exec("UPDATE classes SET "+assignment+" WHERE id = ?", append(args, class.ID)...).Error)
	}

	dead("malformed", "abc")

	first := e.issueScheduleLink(t, ownerTok, class.ID)
	alive("fresh link", first)

	// Read back: the same URL, and no expiry while the class has no end date.
	var read scheduleLinkBody
	require.NoError(t, json.Unmarshal(e.get(t, scheduleLinkPath(class.ID), ownerTok).Body.Bytes(), &read))
	require.True(t, strings.HasSuffix(*read.Data.URL, "/lich/"+first))
	require.Nil(t, read.Data.ExpiresOn)
	require.True(t, read.Data.Active)

	second := e.issueScheduleLink(t, ownerTok, class.ID)
	require.NotEqual(t, first, second)
	dead("rotated away", first)
	alive("rotated to", second)
	var rows int64
	require.NoError(t, e.db.Raw("SELECT count(*) FROM class_schedule_links WHERE class_id = ?", class.ID).Scan(&rows).Error)
	require.EqualValues(t, 1, rows, "a class keeps one link")

	// The last grace day still opens; the day after does not.
	setClass("end_date = ?", today.AddDate(0, 0, -3))
	alive("end date + 3 days", second)
	require.NoError(t, json.Unmarshal(e.get(t, scheduleLinkPath(class.ID), ownerTok).Body.Bytes(), &read))
	require.Equal(t, today.Format("2006-01-02"), *read.Data.ExpiresOn)
	setClass("end_date = ?", today.AddDate(0, 0, -4))
	dead("end date + 4 days", second)
	require.Equal(t, http.StatusConflict, e.send(t, http.MethodPost, scheduleLinkPath(class.ID), ownerTok, "").Code,
		"a class that long over cannot be shared again")
	require.NoError(t, json.Unmarshal(e.get(t, scheduleLinkPath(class.ID), ownerTok).Body.Bytes(), &read))
	require.False(t, read.Data.Active)

	// Extending the class reopens the same link.
	setClass("end_date = NULL")
	alive("end date cleared", second)

	setClass("status = ?", classes.StatusArchived)
	dead("archived", second)
	require.Equal(t, http.StatusConflict, e.send(t, http.MethodPost, scheduleLinkPath(class.ID), ownerTok, "").Code)
	setClass("status = ?", classes.StatusActive)
	alive("restored", second)

	require.Equal(t, http.StatusNoContent, e.send(t, http.MethodDelete, scheduleLinkPath(class.ID), ownerTok, "").Code)
	require.Equal(t, http.StatusNoContent, e.send(t, http.MethodDelete, scheduleLinkPath(class.ID), ownerTok, "").Code)
	dead("revoked", second)
	require.NoError(t, json.Unmarshal(e.get(t, scheduleLinkPath(class.ID), ownerTok).Body.Bytes(), &read))
	require.Nil(t, read.Data.URL)

	third := e.issueScheduleLink(t, ownerTok, class.ID)
	alive("reissued", third)
	setClass("deleted_at = now()")
	dead("deleted class", third)
}
