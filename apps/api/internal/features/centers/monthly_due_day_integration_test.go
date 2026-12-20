//go:build integration

package centers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/config"
	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/auth"
	"teka/apps/api/internal/features/centers"
	"teka/apps/api/internal/middleware"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/events"
	"teka/apps/api/internal/testutil"
)

func dueDay(n int) *int { return &n }

// TestMonthlyDueDayIsOwnerOnlyAndPublished pins the due day contract: only
// the owner sets it, 1..28 or unset, a refused value leaves the stored day
// alone, and every change is published with the day before and after it.
func TestMonthlyDueDayIsOwnerOnlyAndPublished(t *testing.T) {
	t.Parallel()
	db := testutil.StartPostgres(t)
	bus := events.NewSync()
	var changes []centers.MonthlyDueDayChanged
	bus.Subscribe("test", 0, func(_ context.Context, e events.Event) {
		if ev, ok := e.(centers.MonthlyDueDayChanged); ok {
			changes = append(changes, ev)
		}
	})
	svc := centers.NewService(centers.NewRepository(db), database.NewTxManager(db), bus)
	ctx := context.Background()

	owner, ownerTeacher := testutil.Teacher(t, db)
	member, _ := testutil.Teacher(t, db)
	testutil.JoinCenter(t, db, member.ID, ownerTeacher.CenterID)
	ownerScope, err := svc.ResolveScope(ctx, owner.ID)
	require.NoError(t, err)
	memberScope, err := svc.ResolveScope(ctx, member.ID)
	require.NoError(t, err)

	stored, err := svc.MonthlyDueDay(ctx, ownerTeacher.CenterID)
	require.NoError(t, err)
	require.Nil(t, stored, "a new center has no due day")

	memberScope.Perms = authctx.BuildPermSet(nil, []string{authctx.PermCenterManage}, nil)
	_, err = svc.SetMonthlyDueDay(ctx, memberScope, centers.MonthlyDueDayRequest{Day: dueDay(5)})
	require.Equal(t, apperror.CodeForbidden, apperror.From(err).Code)

	got, err := svc.SetMonthlyDueDay(ctx, ownerScope, centers.MonthlyDueDayRequest{Day: dueDay(5)})
	require.NoError(t, err)
	require.Equal(t, dueDay(5), got.Day)

	for _, bad := range []int{0, 29, -1, 31} {
		_, err = svc.SetMonthlyDueDay(ctx, ownerScope, centers.MonthlyDueDayRequest{Day: dueDay(bad)})
		appErr := apperror.From(err)
		require.Equal(t, apperror.CodeValidation, appErr.Code, "day %d", bad)
		require.Contains(t, appErr.Fields, "day")
	}
	stored, err = svc.MonthlyDueDay(ctx, ownerTeacher.CenterID)
	require.NoError(t, err)
	require.Equal(t, dueDay(5), stored)

	_, err = svc.SetMonthlyDueDay(ctx, ownerScope, centers.MonthlyDueDayRequest{Day: dueDay(28)})
	require.NoError(t, err)
	_, err = svc.SetMonthlyDueDay(ctx, ownerScope, centers.MonthlyDueDayRequest{})
	require.NoError(t, err)
	stored, err = svc.MonthlyDueDay(ctx, ownerTeacher.CenterID)
	require.NoError(t, err)
	require.Nil(t, stored)

	require.Len(t, changes, 3)
	require.Nil(t, changes[0].Before)
	require.Equal(t, dueDay(5), changes[0].After)
	require.Equal(t, dueDay(5), changes[1].Before)
	require.Equal(t, dueDay(28), changes[1].After)
	require.Equal(t, dueDay(28), changes[2].Before)
	require.Nil(t, changes[2].After)
	require.Equal(t, ownerTeacher.CenterID, changes[0].CenterID)
	require.Equal(t, owner.ID, changes[0].ActorID)
}

// TestMonthlyDueDayRouteEndToEnd covers the HTTP surface: a member is
// refused, an out-of-range day is a 422 naming the field, and null clears.
func TestMonthlyDueDayRouteEndToEnd(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)
	e := newEnv(t)

	jwtCfg := config.JWTConfig{Secret: testutil.JWTSecret, AccessTTL: 15 * time.Minute}
	issuer := auth.NewTokenIssuer(jwtCfg)
	r := gin.New()
	centers.RegisterRoutes(r.Group("/api/v1"), centers.NewHandler(e.centersSvc),
		middleware.RequireAuth(jwtCfg), middleware.ResolveScope(e.centersSvc))

	owner, ownerTeacher := testutil.Teacher(t, e.db)
	member, _ := testutil.Teacher(t, e.db)
	e.join(t, member.ID, owner.ID)
	do := func(id uuid.UUID, body string) *httptest.ResponseRecorder {
		token, err := issuer.IssueAccess(id, authctx.RoleTeacher)
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodPut, "/api/v1/centers/me/monthly-due-day", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	w := do(member.ID, `{"day":5}`)
	require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())

	w = do(owner.ID, `{"day":29}`)
	require.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"day"`)

	w = do(owner.ID, `{"day":"5"}`)
	require.Equal(t, http.StatusBadRequest, w.Code, "a day that is not a number is a malformed body: %s", w.Body.String())

	w = do(owner.ID, `{"day":5}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, dueDay(5), dueDayOf(t, w))

	stored, err := e.centersSvc.MonthlyDueDay(context.Background(), ownerTeacher.CenterID)
	require.NoError(t, err)
	require.Equal(t, dueDay(5), stored)

	w = do(owner.ID, `{"day":null}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Nil(t, dueDayOf(t, w))
}

func dueDayOf(t *testing.T, w *httptest.ResponseRecorder) *int {
	t.Helper()
	var body struct {
		Data centers.MonthlyDueDayResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body), w.Body.String())
	return body.Data.Day
}
