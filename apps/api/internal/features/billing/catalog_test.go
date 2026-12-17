package billing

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
	"teka/apps/api/internal/middleware"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/id"
)

// fakeCatalogRepository mirrors the table's rules that the service relies
// on: center scoping, live rows only, and one live name per (center, kind)
// case aside.
type fakeCatalogRepository struct {
	items map[uuid.UUID]*CatalogItem
}

func newFakeCatalogRepository() *fakeCatalogRepository {
	return &fakeCatalogRepository{items: map[uuid.UUID]*CatalogItem{}}
}

func (f *fakeCatalogRepository) live(sc authctx.Scope, itemID uuid.UUID) (*CatalogItem, bool) {
	it, ok := f.items[itemID]
	if !ok || it.CenterID != sc.CenterID || it.DeletedAt != nil {
		return nil, false
	}
	return it, true
}

func (f *fakeCatalogRepository) clash(it *CatalogItem) bool {
	for _, other := range f.items {
		if other.ID != it.ID && other.DeletedAt == nil && other.CenterID == it.CenterID &&
			other.Kind == it.Kind && strings.EqualFold(other.Name, it.Name) {
			return true
		}
	}
	return false
}

func (f *fakeCatalogRepository) ListCatalog(_ context.Context, sc authctx.Scope, kind string) ([]CatalogItem, error) {
	out := []CatalogItem{}
	for _, it := range f.items {
		if it.CenterID == sc.CenterID && it.DeletedAt == nil && (kind == "" || it.Kind == kind) {
			out = append(out, *it)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func (f *fakeCatalogRepository) GetCatalog(_ context.Context, sc authctx.Scope, itemID uuid.UUID) (*CatalogItem, error) {
	it, ok := f.live(sc, itemID)
	if !ok {
		return nil, ErrCatalogItemNotFound
	}
	cp := *it
	return &cp, nil
}

func (f *fakeCatalogRepository) CreateCatalog(_ context.Context, sc authctx.Scope, item *CatalogItem) error {
	item.ID, item.CenterID = id.New(), sc.CenterID
	if f.clash(item) {
		return ErrDuplicateCatalogName
	}
	cp := *item
	f.items[item.ID] = &cp
	return nil
}

func (f *fakeCatalogRepository) UpdateCatalog(_ context.Context, sc authctx.Scope, item *CatalogItem) error {
	stored, ok := f.live(sc, item.ID)
	if !ok {
		return ErrCatalogItemNotFound
	}
	if f.clash(item) {
		return ErrDuplicateCatalogName
	}
	stored.Name, stored.DefaultAmount, stored.UpdatedAt = item.Name, item.DefaultAmount, item.UpdatedAt
	return nil
}

func (f *fakeCatalogRepository) DeleteCatalog(_ context.Context, sc authctx.Scope, itemID uuid.UUID, at time.Time) error {
	stored, ok := f.live(sc, itemID)
	if !ok {
		return ErrCatalogItemNotFound
	}
	stored.DeletedAt = &at
	return nil
}

func amountPtr(v int64) *int64 { return &v }

// appErrBody is the client-visible part of an AppError.
type appErrBody struct {
	Code   string
	Fields map[string]string
}

// wantStatus fails unless err is an AppError with the given HTTP status.
func wantStatus(t *testing.T, err error, status int) appErrBody {
	t.Helper()
	if err == nil {
		t.Fatalf("want HTTP %d error, got nil", status)
	}
	appErr := apperror.From(err)
	if appErr.Status != status {
		t.Fatalf("status %d (%v), want %d", appErr.Status, err, status)
	}
	return appErrBody{Code: appErr.Code, Fields: appErr.Fields}
}

func TestNormalizeCatalogFields(t *testing.T) {
	long := strings.Repeat("á", CatalogNameMaxLen)
	cases := []struct {
		name      string
		kind      string
		rawName   string
		amount    *int64
		wantName  string
		badFields []string
	}{
		{"trims and folds spaces", CatalogOtherCharge, "  Giáo   trình \t", amountPtr(150000), "Giáo trình", nil},
		{"hundred characters fit", CatalogRefundReason, long, nil, long, nil},
		{"blank name", CatalogRefundReason, "   ", nil, "", []string{"name"}},
		{"name too long", CatalogRefundReason, long + "a", nil, "", []string{"name"}},
		{"charge without amount", CatalogOtherCharge, "Đồng phục", nil, "", []string{"default_amount"}},
		{"charge with zero amount", CatalogOtherCharge, "Đồng phục", amountPtr(0), "", []string{"default_amount"}},
		{"charge with negative amount", CatalogOtherCharge, "Đồng phục", amountPtr(-5), "", []string{"default_amount"}},
		{"reason with amount", CatalogRefundReason, "Chuyển lớp", amountPtr(1000), "", []string{"default_amount"}},
		{"both fields wrong", CatalogOtherCharge, "", nil, "", []string{"name", "default_amount"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, amount, err := normalizeCatalogFields(tc.kind, tc.rawName, tc.amount)
			if len(tc.badFields) == 0 {
				if err != nil {
					t.Fatalf("unexpected error %v", err)
				}
				if got != tc.wantName || amount != tc.amount {
					t.Fatalf("got (%q, %v), want (%q, %v)", got, amount, tc.wantName, tc.amount)
				}
				return
			}
			fields := wantStatus(t, err, http.StatusUnprocessableEntity).Fields
			if len(fields) != len(tc.badFields) {
				t.Fatalf("fields %v, want keys %v", fields, tc.badFields)
			}
			for _, k := range tc.badFields {
				if fields[k] == "" {
					t.Fatalf("fields %v miss %q", fields, k)
				}
			}
		})
	}
}

func TestCatalogServiceWritesAreOwnerOnly(t *testing.T) {
	svc := NewCatalogService(newFakeCatalogRepository())
	ctx := context.Background()
	member := authctx.Scope{TeacherID: id.New(), CenterID: id.New()}

	_, err := svc.Create(ctx, member, CreateCatalogItemRequest{Kind: CatalogRefundReason, Name: "Chuyển lớp"})
	wantStatus(t, err, http.StatusForbidden)
	_, err = svc.Update(ctx, member, id.New(), UpdateCatalogItemRequest{Name: "x"})
	wantStatus(t, err, http.StatusForbidden)
	wantStatus(t, svc.Delete(ctx, member, id.New()), http.StatusForbidden)

	items, err := svc.List(ctx, member, "")
	if err != nil || len(items) != 0 {
		t.Fatalf("a member lists the catalog: got %v, %v", items, err)
	}
}

func TestCatalogServiceLifecycle(t *testing.T) {
	repo := newFakeCatalogRepository()
	svc := NewCatalogService(repo)
	ctx := context.Background()
	owner := authctx.Scope{TeacherID: id.New(), CenterID: id.New(), IsOwner: true}
	other := authctx.Scope{TeacherID: id.New(), CenterID: id.New(), IsOwner: true}

	_, err := svc.Create(ctx, owner, CreateCatalogItemRequest{Kind: "discount", Name: "Anh em"})
	if fields := wantStatus(t, err, http.StatusUnprocessableEntity).Fields; fields["kind"] == "" {
		t.Fatalf("an unknown kind must be named, got %v", fields)
	}

	book, err := svc.Create(ctx, owner, CreateCatalogItemRequest{Kind: CatalogOtherCharge, Name: " Giáo trình ", DefaultAmount: amountPtr(150000)})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if book.Name != "Giáo trình" || *book.DefaultAmount != 150000 {
		t.Fatalf("stored %+v", book)
	}
	if _, err := svc.Create(ctx, owner, CreateCatalogItemRequest{Kind: CatalogRefundReason, Name: "Giáo trình"}); err != nil {
		t.Fatalf("the same name under the other kind must be allowed: %v", err)
	}
	_, err = svc.Create(ctx, owner, CreateCatalogItemRequest{Kind: CatalogOtherCharge, Name: "GIÁO  TRÌNH", DefaultAmount: amountPtr(1)})
	if appErr := wantStatus(t, err, http.StatusConflict); appErr.Code != CodeCatalogNameTaken {
		t.Fatalf("code %q, want %q", appErr.Code, CodeCatalogNameTaken)
	}

	_, err = svc.Update(ctx, owner, book.ID, UpdateCatalogItemRequest{Name: "Sách"})
	if fields := wantStatus(t, err, http.StatusUnprocessableEntity).Fields; fields["default_amount"] == "" {
		t.Fatalf("an other charge keeps needing its amount on update, got %v", fields)
	}
	updated, err := svc.Update(ctx, owner, book.ID, UpdateCatalogItemRequest{Name: "Sách", DefaultAmount: amountPtr(90000)})
	if err != nil || updated.Name != "Sách" || *updated.DefaultAmount != 90000 || updated.Kind != CatalogOtherCharge {
		t.Fatalf("update: %+v, %v", updated, err)
	}

	_, err = svc.Update(ctx, other, book.ID, UpdateCatalogItemRequest{Name: "x", DefaultAmount: amountPtr(1)})
	wantStatus(t, err, http.StatusNotFound)
	wantStatus(t, svc.Delete(ctx, other, book.ID), http.StatusNotFound)

	if err := svc.Delete(ctx, owner, book.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	wantStatus(t, svc.Delete(ctx, owner, book.ID), http.StatusNotFound)
	if _, err := svc.Create(ctx, owner, CreateCatalogItemRequest{Kind: CatalogOtherCharge, Name: "sách", DefaultAmount: amountPtr(1)}); err != nil {
		t.Fatalf("a deleted name must be free again: %v", err)
	}

	charges, err := svc.List(ctx, owner, CatalogOtherCharge)
	if err != nil || len(charges) != 1 || charges[0].Name != "sách" {
		t.Fatalf("list charges: %+v, %v", charges, err)
	}
	_, err = svc.List(ctx, owner, "discount")
	wantStatus(t, err, http.StatusUnprocessableEntity)
}

// --- HTTP ---

const catalogTestSecret = "billing-catalog-test-secret-0123456789"

// catalogScopeResolver resolves every caller into one shared center; owner
// decides whether that caller owns it.
type catalogScopeResolver struct {
	center uuid.UUID
	owner  uuid.UUID
}

func (r catalogScopeResolver) ResolveScope(_ context.Context, teacherID uuid.UUID) (authctx.Scope, error) {
	return authctx.Scope{TeacherID: teacherID, CenterID: r.center, IsOwner: teacherID == r.owner}, nil
}

type catalogEnvelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *struct {
		Code   string            `json:"code"`
		Fields map[string]string `json:"fields"`
	} `json:"error"`
}

type catalogHTTP struct {
	r     *gin.Engine
	owner uuid.UUID
}

func newCatalogHTTP(t *testing.T) catalogHTTP {
	t.Helper()
	gin.SetMode(gin.TestMode)
	owner := id.New()
	r := gin.New()
	RegisterCatalogRoutes(r.Group("/api/v1"),
		NewCatalogHandler(NewCatalogService(newFakeCatalogRepository())),
		middleware.RequireAuth(config.JWTConfig{Secret: catalogTestSecret, AccessTTL: 15 * time.Minute}),
		middleware.ResolveScope(catalogScopeResolver{center: id.New(), owner: owner}))
	return catalogHTTP{r: r, owner: owner}
}

func (h catalogHTTP) do(t *testing.T, caller uuid.UUID, method, path, body string) (int, catalogEnvelope) {
	t.Helper()
	claims := authctx.AccessClaims{
		Role: authctx.RoleTeacher,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   caller.String(),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(15 * time.Minute)),
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(catalogTestSecret))
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.r.ServeHTTP(rec, req)
	var env catalogEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode %s %s: %v (%s)", method, path, err, rec.Body.String())
	}
	return rec.Code, env
}

func TestCatalogHTTPOwnerGate(t *testing.T) {
	h := newCatalogHTTP(t)
	member := id.New()

	code, env := h.do(t, h.owner, "POST", "/api/v1/billing-catalog", `{"kind":"other_charge","name":"Giáo trình","default_amount":150000}`)
	if code != http.StatusCreated {
		t.Fatalf("owner create: %d %+v", code, env.Error)
	}
	var created CatalogItemResponse
	if err := json.Unmarshal(env.Data, &created); err != nil {
		t.Fatal(err)
	}
	itemPath := "/api/v1/billing-catalog/" + created.ID.String()

	for _, tc := range []struct{ method, path, body string }{
		{"POST", "/api/v1/billing-catalog", `{"kind":"refund_reason","name":"Chuyển lớp"}`},
		{"PUT", itemPath, `{"name":"Sách","default_amount":1}`},
		{"DELETE", itemPath, ""},
	} {
		if code, _ := h.do(t, member, tc.method, tc.path, tc.body); code != http.StatusForbidden {
			t.Fatalf("member %s %s: %d, want 403", tc.method, tc.path, code)
		}
	}

	code, env = h.do(t, member, "GET", "/api/v1/billing-catalog?kind=other_charge", "")
	var listed []CatalogItemResponse
	if code != http.StatusOK || json.Unmarshal(env.Data, &listed) != nil || len(listed) != 1 || listed[0].Name != "Giáo trình" {
		t.Fatalf("member list: %d %s", code, env.Data)
	}

	if code, _ := h.do(t, h.owner, "DELETE", itemPath, ""); code != http.StatusOK {
		t.Fatalf("owner delete: %d", code)
	}
	if code, _ := h.do(t, h.owner, "DELETE", itemPath, ""); code != http.StatusNotFound {
		t.Fatalf("second delete: %d, want 404", code)
	}
	if code, _ := h.do(t, h.owner, "PUT", "/api/v1/billing-catalog/not-a-uuid", `{"name":"x"}`); code != http.StatusNotFound {
		t.Fatalf("malformed id: %d, want 404", code)
	}
}

func TestCatalogHTTPKindValidation(t *testing.T) {
	h := newCatalogHTTP(t)
	for _, tc := range []struct {
		body  string
		field string
	}{
		{`{"kind":"discount","name":"Anh em"}`, "kind"},
		{`{"name":"Anh em"}`, "kind"},
		{`{"kind":"other_charge","name":"Đồng phục"}`, "default_amount"},
		{`{"kind":"other_charge","name":"Đồng phục","default_amount":0}`, "default_amount"},
		{`{"kind":"refund_reason","name":"Chuyển lớp","default_amount":5000}`, "default_amount"},
		{`{"kind":"refund_reason","name":"  "}`, "name"},
	} {
		code, env := h.do(t, h.owner, "POST", "/api/v1/billing-catalog", tc.body)
		if code != http.StatusUnprocessableEntity || env.Error == nil || env.Error.Fields[tc.field] == "" {
			t.Fatalf("%s: %d %+v, want 422 on %s", tc.body, code, env.Error, tc.field)
		}
	}

	code, env := h.do(t, h.owner, "POST", "/api/v1/billing-catalog", `{"kind":"refund_reason","name":"Chuyển lớp","default_amount":null}`)
	if code != http.StatusCreated {
		t.Fatalf("refund reason with null amount: %d %+v", code, env.Error)
	}
	code, env = h.do(t, h.owner, "POST", "/api/v1/billing-catalog", `{"kind":"refund_reason","name":"chuyển LỚP"}`)
	if code != http.StatusConflict || env.Error == nil || env.Error.Code != CodeCatalogNameTaken {
		t.Fatalf("duplicate: %d %+v", code, env.Error)
	}
	if code, _ := h.do(t, h.owner, "GET", "/api/v1/billing-catalog?kind=discount", ""); code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown kind filter: %d, want 422", code)
	}
}
