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
	require.Equal(t, []string{"center_name", "class_name", "from", "room", "sessions", "timetable", "to"},
		jsonKeys(t, envelope.Data))
	var data struct {
		CenterName string            `json:"center_name"`
		ClassName  string            `json:"class_name"`
		Room       string            `json:"room"`
		Timetable  []json.RawMessage `json:"timetable"`
		Sessions   []json.RawMessage `json:"sessions"`
	}
	require.NoError(t, json.Unmarshal(envelope.Data, &data))
	require.Equal(t, "Trung tâm Sao Mai", data.CenterName)
	require.Equal(t, "Toán 9A", data.ClassName)
	require.Equal(t, "P.201", data.Room)
	require.Len(t, data.Timetable, 1)
	require.Equal(t, []string{"duration_min", "start_time", "weekday"}, jsonKeys(t, data.Timetable[0]))
	// One weekly slot over a nine-week window that starts this week.
	require.Len(t, data.Sessions, 9)
	for _, s := range data.Sessions {
		require.Equal(t, []string{"date", "duration_min", "makeup", "start_time", "status"}, jsonKeys(t, s))
	}

	// A cancelled session and a makeup class show up on the next load, the
	// cancellation without its reason.
	testutil.Session(t, e.db, owner.ID, class.ID, today,
		testutil.WithSessionStatus(sessions.StatusCancelled), testutil.WithSessionCancelReason("Giáo viên ốm nặng"))
	testutil.Session(t, e.db, owner.ID, class.ID, today.AddDate(0, 0, 1), testutil.WithSessionStartTime("09:15"))

	rec = e.viewSchedule(t, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var listed struct {
		Data struct {
			Sessions []struct {
				Date        string  `json:"date"`
				StartTime   *string `json:"start_time"`
				DurationMin *int    `json:"duration_min"`
				Status      string  `json:"status"`
				Makeup      bool    `json:"makeup"`
			} `json:"sessions"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &listed))
	byDate := map[string]int{}
	for i, s := range listed.Data.Sessions {
		byDate[s.Date] = i
	}
	cancelled := listed.Data.Sessions[byDate[today.Format("2006-01-02")]]
	require.Equal(t, sessions.StatusCancelled, cancelled.Status)
	require.False(t, cancelled.Makeup)
	require.Equal(t, "18:00", *cancelled.StartTime)
	require.Equal(t, 90, *cancelled.DurationMin)
	makeupIdx, ok := byDate[today.AddDate(0, 0, 1).Format("2006-01-02")]
	require.True(t, ok, "the makeup session is listed")
	makeup := listed.Data.Sessions[makeupIdx]
	require.True(t, makeup.Makeup)
	require.Equal(t, "09:15", *makeup.StartTime)
	require.Nil(t, makeup.DurationMin)

	body := rec.Body.String()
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
