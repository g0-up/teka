//go:build integration

package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/testutil"
)

// listRows decodes a list or object envelope's data into generic rows, so a
// JSON null stays distinguishable from a missing key or an empty string.
func listRows(t *testing.T, rec *httptest.ResponseRecorder, path string) []map[string]any {
	t.Helper()
	require.Equal(t, http.StatusOK, rec.Code, path+": "+rec.Body.String())
	var body struct {
		Data []map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), path)
	return body.Data
}

// requireNullField asserts every row carries key as an explicit JSON null.
func requireNullField(t *testing.T, rows []map[string]any, key, path string) {
	t.Helper()
	require.NotEmpty(t, rows, path)
	for _, row := range rows {
		v, ok := row[key]
		require.True(t, ok, "%s: %q must be present", path, key)
		require.Nil(t, v, "%s: %q must be null for a parent without a phone", path, key)
	}
}

// Two families whose parents share a name and have no phone: every reader
// returns "phone": null rather than "", and billing keeps the families apart
// because it keys on the contact, never on the phone.
func TestPhonelessParentsReadAsNullAndBillApart(t *testing.T) {
	t.Parallel()
	e := newPolicyEnv(t)
	ownerAcct, owner := testutil.Teacher(t, e.db)
	tok := e.token(t, ownerAcct.ID)

	classStart := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	class := testutil.Class(t, e.db, owner.ID, testutil.WithClassStartDate(classStart), testutil.WithClassUnitPrice(100_000))
	session := testutil.Session(t, e.db, owner.ID, class.ID, classStart.AddDate(0, 0, 1),
		testutil.WithSessionAttendanceConfirmed(time.Now()))
	for _, child := range []string{"Trần Gia Bảo", "Lê Minh"} {
		parent := testutil.Contact(t, e.db, owner.ID, testutil.WithContactFullName("Nguyễn Thị Lan"), testutil.WithoutContactPhone())
		student := testutil.Student(t, e.db, owner.ID, parent.ID, testutil.WithStudentFullName(child))
		enrollment := testutil.Enrollment(t, e.db, owner.ID, student.ID, class.ID, classStart)
		testutil.AttendanceRecord(t, e.db, owner.ID, session.ID, student.ID, enrollment.ID)
	}

	contacts := listRows(t, e.get(t, "/api/v1/contacts", tok), "contacts")
	require.Len(t, contacts, 2, "two parents without a phone are two contacts, same name or not")
	requireNullField(t, contacts, "phone", "contacts")
	requireNullField(t, listRows(t, e.get(t, "/api/v1/students", tok), "students"), "contact_phone", "students")

	rec := e.send(t, http.MethodPost, "/api/v1/billing-periods", tok, `{"year":2026,"month":3}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var period struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &period))
	periodPath := "/api/v1/billing-periods/" + period.Data.ID
	require.Equal(t, http.StatusOK, e.send(t, http.MethodPost, periodPath+"/close", tok, "").Code)
	require.Equal(t, http.StatusOK, e.send(t, http.MethodPost, periodPath+"/statements/generate", tok, "").Code)

	statements := listRows(t, e.get(t, periodPath+"/statements", tok), "statements")
	requireNullField(t, statements, "phone", "statements")
	require.Len(t, statements, 2, "one statement per family")
	seen := map[any]bool{}
	for _, s := range statements {
		require.EqualValues(t, 100_000, s["total_due"], "a family is billed for its own child only")
		seen[s["contact_id"]] = true
	}
	require.Len(t, seen, 2)

	rec = e.send(t, http.MethodPost, periodPath+"/notifications/bulk", tok, `{"purpose":"statement","channel":"zalo_manual"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var bulk struct {
		Data struct {
			QueuedCount int              `json:"queued_count"`
			Rows        []map[string]any `json:"rows"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &bulk))
	require.Equal(t, 2, bulk.Data.QueuedCount, "a parent without a phone still gets a manual message")
	requireNullField(t, bulk.Data.Rows, "phone", "notifications/bulk")
	requireNullField(t, listRows(t, e.get(t, periodPath+"/notifications", tok), "notifications"), "phone", "notifications")

	collections := listRows(t, e.get(t, periodPath+"/collections", tok), "collections")
	require.Len(t, collections, 2)
	requireNullField(t, collections, "phone", "collections")
}
