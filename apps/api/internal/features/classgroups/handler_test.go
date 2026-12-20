package classgroups

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"teka/apps/api/internal/config"
	"teka/apps/api/internal/middleware"
	"teka/apps/api/internal/shared/authctx"
)

const handlerTestSecret = "classgroups-test-secret-0123456789abcdef"

// fakeScopeResolver resolves the owner id as the owner of the center and
// everyone else as a plain member of it.
type fakeScopeResolver struct {
	center  uuid.UUID
	ownerID uuid.UUID
}

func (f fakeScopeResolver) ResolveScope(_ context.Context, teacherID uuid.UUID) (authctx.Scope, error) {
	return authctx.Scope{TeacherID: teacherID, CenterID: f.center, IsOwner: teacherID == f.ownerID}, nil
}

// syncBuffer lets the request logger write while the test reads.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func newHTTPTest(t *testing.T, listLimit int) (*gin.Engine, *testDeps, *syncBuffer) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	svc, deps := newTestService()
	logs := &syncBuffer{}
	r := gin.New()
	r.Use(middleware.Logger(slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))))
	jwtCfg := config.JWTConfig{Secret: handlerTestSecret, AccessTTL: 15 * time.Minute}
	RegisterRoutes(r.Group("/api/v1"), NewHandler(svc),
		middleware.RateLimit(middleware.TeacherKey(), listLimit, time.Minute),
		middleware.RateLimit(middleware.TeacherKey(), 10, time.Minute),
		middleware.RequireAuth(jwtCfg),
		middleware.ResolveScope(fakeScopeResolver{center: deps.center, ownerID: deps.ownerID}))
	return r, deps, logs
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
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

type envelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *struct {
		Code    string          `json:"code"`
		Details json.RawMessage `json:"details"`
	} `json:"error"`
}

func decode(t *testing.T, w *httptest.ResponseRecorder) envelope {
	t.Helper()
	var env envelope
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode %q: %v", w.Body.String(), err)
	}
	return env
}

func TestHTTPCandidatesAreNeverCachedOrLoggedByName(t *testing.T) {
	r, d, logs := newHTTPTest(t, 10)
	w := do(r, http.MethodGet, "/api/v1/classes/"+d.classA.String()+"/zalo-group/candidates", "", bearer(t, d.ownerID))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", w.Code, w.Body)
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	var list CandidatesResponse
	if err := json.Unmarshal(decode(t, w).Data, &list); err != nil || len(list.Groups) != 3 {
		t.Fatalf("groups = %+v (%v)", list, err)
	}

	out := logs.String()
	if !strings.Contains(out, "groups=3") {
		t.Fatalf("the handler logs the count: %s", out)
	}
	for _, g := range d.zalo.groups {
		if strings.Contains(out, g.Name) || strings.Contains(out, g.ID) {
			t.Fatalf("log names a candidate group: %s", out)
		}
	}
}

func TestHTTPCandidatesRateLimitIsNotCachedEither(t *testing.T) {
	r, d, _ := newHTTPTest(t, 1)
	path := "/api/v1/classes/" + d.classA.String() + "/zalo-group/candidates"
	token := bearer(t, d.ownerID)
	if w := do(r, http.MethodGet, path, "", token); w.Code != http.StatusOK {
		t.Fatalf("first = %d", w.Code)
	}
	w := do(r, http.MethodGet, path, "", token)
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("second = %d, Cache-Control %q", w.Code, w.Header().Get("Cache-Control"))
	}
}

func TestHTTPBindConflictCarriesTheHoldingClass(t *testing.T) {
	r, d, _ := newHTTPTest(t, 10)
	token := bearer(t, d.ownerID)
	body := `{"group_id":"g-parents-6a"}`
	if w := do(r, http.MethodPut, "/api/v1/classes/"+d.classA.String()+"/zalo-group", body, token); w.Code != http.StatusOK {
		t.Fatalf("bind = %d: %s", w.Code, w.Body)
	}

	w := do(r, http.MethodPut, "/api/v1/classes/"+d.classB.String()+"/zalo-group", body, token)
	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", w.Code)
	}
	env := decode(t, w)
	var details BoundClassDetails
	if env.Error == nil || env.Error.Code != CodeGroupBound || json.Unmarshal(env.Error.Details, &details) != nil ||
		details.BoundClass.ID != d.classA || details.BoundClass.Name != "Toán 6A" {
		t.Fatalf("error = %s", w.Body)
	}
}

func TestHTTPBindValidatesTheBody(t *testing.T) {
	r, d, _ := newHTTPTest(t, 10)
	token := bearer(t, d.ownerID)
	path := "/api/v1/classes/" + d.classA.String() + "/zalo-group"
	for _, body := range []string{`{}`, `{"group_id":"` + strings.Repeat("9", 51) + `"}`, `not json`} {
		if w := do(r, http.MethodPut, path, body, token); w.Code < 400 || w.Code >= 500 {
			t.Fatalf("body %q: status = %d, want a 4xx", body, w.Code)
		}
	}
	if len(d.repo.bindings) != 0 {
		t.Fatal("nothing may be stored")
	}
}

func TestHTTPMalformedClassIDReadsAsNotFound(t *testing.T) {
	r, d, _ := newHTTPTest(t, 10)
	if w := do(r, http.MethodGet, "/api/v1/classes/not-a-uuid/zalo-group", "", bearer(t, d.ownerID)); w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
}

func TestHTTPStaffReadTheNameButCannotChangeIt(t *testing.T) {
	r, d, _ := newHTTPTest(t, 10)
	owner, staff := bearer(t, d.ownerID), bearer(t, d.staffID)
	path := "/api/v1/classes/" + d.classA.String() + "/zalo-group"
	if w := do(r, http.MethodPut, path, `{"group_id":"g-parents-6a"}`, owner); w.Code != http.StatusOK {
		t.Fatalf("bind = %d", w.Code)
	}

	w := do(r, http.MethodGet, path, "", staff)
	if w.Code != http.StatusOK {
		t.Fatalf("staff get = %d", w.Code)
	}
	var data map[string]any
	if err := json.Unmarshal(decode(t, w).Data, &data); err != nil {
		t.Fatal(err)
	}
	if len(data) != 2 || data["group_name"] != "Phụ huynh 6A" || data["picked_at"] == nil {
		t.Fatalf("staff view = %v, want only group_name and picked_at", data)
	}

	if w := do(r, http.MethodDelete, path, "", staff); w.Code != http.StatusForbidden {
		t.Fatalf("staff delete = %d, want 403", w.Code)
	}
	if w := do(r, http.MethodDelete, path, "", owner); w.Code != http.StatusNoContent {
		t.Fatalf("owner delete = %d, want 204", w.Code)
	}
}
