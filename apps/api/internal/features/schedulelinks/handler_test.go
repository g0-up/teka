package schedulelinks

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"teka/apps/api/internal/config"
	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/sessions"
	"teka/apps/api/internal/middleware"
	"teka/apps/api/internal/shared/authctx"
)

const handlerTestSecret = "schedulelinks-test-secret-0123456789abcdef"

// fakeScopeResolver resolves the owner id as the owner of the shared center
// and everyone else as a plain member of it.
type fakeScopeResolver struct {
	center  uuid.UUID
	ownerID uuid.UUID
}

func (f fakeScopeResolver) ResolveScope(_ context.Context, teacherID uuid.UUID) (authctx.Scope, error) {
	return authctx.Scope{TeacherID: teacherID, CenterID: f.center, IsOwner: teacherID == f.ownerID}, nil
}

func newHTTPTest(t *testing.T) (*gin.Engine, *testDeps) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	svc, deps := newTestService()
	r := gin.New()
	h := NewHandler(svc)
	jwtCfg := config.JWTConfig{Secret: handlerTestSecret, AccessTTL: 15 * time.Minute}
	v1 := r.Group("/api/v1")
	RegisterRoutes(v1, h,
		middleware.RequireAuth(jwtCfg),
		middleware.ResolveScope(fakeScopeResolver{center: deps.center, ownerID: deps.ownerID}))
	RegisterPublicRoutes(v1, h, middleware.RateLimit(middleware.JSONBodyKey("token"), 120, time.Minute))
	return r, deps
}

func bearer(t *testing.T, subject uuid.UUID) string {
	t.Helper()
	claims := authctx.AccessClaims{
		Role: authctx.RoleTeacher,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   subject.String(),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(15 * time.Minute)),
		},
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(handlerTestSecret))
	if err != nil {
		t.Fatalf("sign test token: %v", err)
	}
	return signed
}

func do(r *gin.Engine, method, path, body, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func view(r *gin.Engine, token string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(ViewRequest{Token: token})
	return do(r, http.MethodPost, "/api/v1/schedule-links/view", string(body), "")
}

func linkPath(classID uuid.UUID) string {
	return "/api/v1/classes/" + classID.String() + "/schedule-link"
}

func issueOverHTTP(t *testing.T, r *gin.Engine, d *testDeps) string {
	t.Helper()
	w := do(r, http.MethodPost, linkPath(d.classID), "", bearer(t, d.ownerID))
	if w.Code != http.StatusOK {
		t.Fatalf("issue: want 200, got %d %s", w.Code, w.Body.String())
	}
	var body struct {
		Data LinkResponse `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode issue response: %v", err)
	}
	return tokenOf(t, &body.Data)
}

func keysOf(t *testing.T, raw json.RawMessage) []string {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("not a JSON object: %v\n%s", err, raw)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func requireKeys(t *testing.T, what string, raw json.RawMessage, want ...string) {
	t.Helper()
	sort.Strings(want)
	got := keysOf(t, raw)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("%s: want exactly the fields %v, got %v", what, want, got)
	}
}

func TestOwnerRoutesRequireAuth(t *testing.T) {
	r, d := newHTTPTest(t)
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
		if w := do(r, method, linkPath(d.classID), "", ""); w.Code != http.StatusUnauthorized {
			t.Fatalf("%s without a session: want 401, got %d", method, w.Code)
		}
	}
}

func TestOwnerRoutesRefuseAMember(t *testing.T) {
	r, d := newHTTPTest(t)
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
		if w := do(r, method, linkPath(d.classID), "", bearer(t, d.memberID)); w.Code != http.StatusForbidden {
			t.Fatalf("%s as a member: want 403, got %d %s", method, w.Code, w.Body.String())
		}
	}
}

func TestOwnerRoutesHideAnotherCentersClass(t *testing.T) {
	r, d := newHTTPTest(t)
	foreign := uuid.New()
	d.classes.byID[foreign] = &classes.Class{ID: foreign, CenterID: uuid.New(), Name: "Lớp khác", Status: classes.StatusActive}
	for _, path := range []string{linkPath(foreign), "/api/v1/classes/not-a-uuid/schedule-link"} {
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
			if w := do(r, method, path, "", bearer(t, d.ownerID)); w.Code != http.StatusNotFound {
				t.Fatalf("%s %s: want 404, got %d %s", method, path, w.Code, w.Body.String())
			}
		}
	}
}

func TestOwnerLinkLifecycleOverHTTP(t *testing.T) {
	r, d := newHTTPTest(t)
	owner := bearer(t, d.ownerID)

	token := issueOverHTTP(t, r, d)
	got := do(r, http.MethodGet, linkPath(d.classID), "", owner)
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), token) {
		t.Fatalf("get after issue: %d %s", got.Code, got.Body.String())
	}
	for i := 0; i < 2; i++ {
		w := do(r, http.MethodDelete, linkPath(d.classID), "", owner)
		if w.Code != http.StatusNoContent || w.Body.Len() != 0 {
			t.Fatalf("revoke #%d: want an empty 204, got %d %q", i+1, w.Code, w.Body.String())
		}
	}
	var body struct {
		Data json.RawMessage `json:"data"`
	}
	got = do(r, http.MethodGet, linkPath(d.classID), "", owner)
	if err := json.Unmarshal(got.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if string(body.Data) != `{"url":null,"created_at":null,"expires_on":null,"active":false}` {
		t.Fatalf("get after revoke: %s", body.Data)
	}
}

func TestViewReturnsOnlyTheAllowedFields(t *testing.T) {
	r, d := newHTTPTest(t)
	token := issueOverHTTP(t, r, d)
	start := classes.TimeOfDay("18:00")
	duration := int16(90)
	d.calendar.window = &sessions.CalendarWindow{
		Timetable: []classes.Schedule{{ID: uuid.New(), TeacherID: d.ownerID, Weekday: 3, StartTime: "18:00", DurationMin: 90}},
		Entries: []sessions.CalendarEntry{
			{Date: day("2026-12-16"), StartTime: &start, DurationMin: &duration, Status: sessions.StatusCancelled},
		},
	}

	w := view(r, token)
	if w.Code != http.StatusOK {
		t.Fatalf("view: want 200, got %d %s", w.Code, w.Body.String())
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control: want no-store, got %q", got)
	}
	if len(w.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("the public read must not set a cookie")
	}
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v", err)
	}
	requireKeys(t, "schedule", envelope.Data,
		"center_name", "class_name", "room", "month", "min_month", "max_month", "today",
		"from", "to", "timetable", "sessions")
	var data struct {
		Timetable []json.RawMessage `json:"timetable"`
		Sessions  []json.RawMessage `json:"sessions"`
	}
	if err := json.Unmarshal(envelope.Data, &data); err != nil {
		t.Fatalf("decode data: %v", err)
	}
	if len(data.Timetable) != 1 || len(data.Sessions) != 1 {
		t.Fatalf("want one timetable row and one session, got %s", envelope.Data)
	}
	requireKeys(t, "timetable row", data.Timetable[0], "weekday", "start_time", "duration_min")
	requireKeys(t, "session", data.Sessions[0], "date", "start_time", "duration_min", "status", "makeup")
	for _, secret := range []string{d.ownerID.String(), d.classID.String(), d.center.String()} {
		if strings.Contains(w.Body.String(), secret) {
			t.Fatalf("the response leaks an internal id: %s", w.Body.String())
		}
	}
}

func TestViewGivesEveryDeadTokenTheSameBytes(t *testing.T) {
	r, d := newHTTPTest(t)
	rotatedAway := issueOverHTTP(t, r, d)
	live := issueOverHTTP(t, r, d)
	unknown, _ := newToken()

	want := view(r, unknown)
	if want.Code != http.StatusNotFound {
		t.Fatalf("unknown token: want 404, got %d", want.Code)
	}
	same := func(name string, w *httptest.ResponseRecorder) {
		t.Helper()
		if w.Code != want.Code || w.Body.String() != want.Body.String() {
			t.Fatalf("%s: want %d %s, got %d %s", name, want.Code, want.Body.String(), w.Code, w.Body.String())
		}
		if got := w.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("%s: Cache-Control %q", name, got)
		}
	}
	same("malformed token", view(r, "abc"))
	same("rotated-away token", view(r, rotatedAway))
	same("missing token", do(r, http.MethodPost, "/api/v1/schedule-links/view", `{}`, ""))
	same("unreadable body", do(r, http.MethodPost, "/api/v1/schedule-links/view", `{"token":`, ""))
	same("non-string token", do(r, http.MethodPost, "/api/v1/schedule-links/view", `{"token":12}`, ""))
	viewPath := "/api/v1/schedule-links/view"
	for _, month := range []string{`"2027-01"`, `"2030-01"`, `"2026-13"`, `"abc"`, `5`} {
		same("unknown token with month "+month,
			do(r, http.MethodPost, viewPath, `{"token":"`+unknown+`","month":`+month+`}`, ""))
	}
	same("live token with a non-string month", do(r, http.MethodPost, viewPath, `{"token":"`+live+`","month":5}`, ""))

	d.class().EndDate = dayPtr("2026-12-15") // today is the 19th
	same("expired class", view(r, live))
	d.class().EndDate = nil
	d.class().Status = classes.StatusArchived
	same("archived class", view(r, live))
	d.class().Status = classes.StatusActive
	d.classes.deleted[d.classID] = true
	same("deleted class", view(r, live))
	d.classes.deleted[d.classID] = false
	if w := do(r, http.MethodDelete, linkPath(d.classID), "", bearer(t, d.ownerID)); w.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d", w.Code)
	}
	same("revoked token", view(r, live))
}

func TestViewIsRateLimitedPerToken(t *testing.T) {
	r, d := newHTTPTest(t)
	token := issueOverHTTP(t, r, d)
	for i := 1; i <= 120; i++ {
		if w := view(r, token); w.Code != http.StatusOK {
			t.Fatalf("request %d: want 200, got %d", i, w.Code)
		}
	}
	w := view(r, token)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("request 121: want 429, got %d", w.Code)
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("a refused request must not be cacheable either, got Cache-Control %q", got)
	}
	// Another class's link is not held back by this one's traffic.
	other, _ := newToken()
	if w := view(r, other); w.Code != http.StatusNotFound {
		t.Fatalf("a different token: want its own 404, got %d", w.Code)
	}
}
