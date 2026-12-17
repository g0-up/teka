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

func ptr(s string) *string { return &s }

// TestTransferInfoIsOwnerOnlyAndAudited pins the transfer line contract: only
// the owner writes it, the value is trimmed, an empty value clears it, a
// multi-line or over-long value is refused without touching the row, every
// write stamps its update time, and every change is published with the value
// before and after it.
func TestTransferInfoIsOwnerOnlyAndAudited(t *testing.T) {
	t.Parallel()
	db := testutil.StartPostgres(t)
	bus := events.NewSync()
	var changes []centers.TransferInfoChanged
	bus.Subscribe("test", 0, func(_ context.Context, e events.Event) {
		if ev, ok := e.(centers.TransferInfoChanged); ok {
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

	// A member holding center.manage is still refused: the setting is
	// owner-only, not part of center.manage.
	memberScope.Perms = authctx.BuildPermSet(nil, []string{authctx.PermCenterManage}, nil)
	_, err = svc.SetTransferInfo(ctx, memberScope, centers.TransferInfoRequest{TransferInfo: ptr("VCB 1")})
	require.Equal(t, apperror.CodeForbidden, apperror.From(err).Code)
	require.Empty(t, changes)

	before := time.Now().Add(-time.Minute)
	got, err := svc.SetTransferInfo(ctx, ownerScope, centers.TransferInfoRequest{
		TransferInfo: ptr("  VCB 0123456789 - Trung tam Binh Minh  "),
	})
	require.NoError(t, err)
	require.NotNil(t, got.TransferInfo)
	require.Equal(t, "VCB 0123456789 - Trung tam Binh Minh", *got.TransferInfo)
	require.NotNil(t, got.TransferInfoUpdatedAt)
	require.True(t, got.TransferInfoUpdatedAt.After(before))
	require.Len(t, changes, 1)
	require.Equal(t, "", changes[0].Before)
	require.Equal(t, "VCB 0123456789 - Trung tam Binh Minh", changes[0].After)
	require.Equal(t, ownerTeacher.CenterID, changes[0].CenterID)
	require.Equal(t, owner.ID, changes[0].ActorID)

	// The owner's read model carries the line; a member's does not.
	me, err := svc.Me(ctx, ownerScope)
	require.NoError(t, err)
	ownerMe := me.(*centers.MeResponse)
	require.Equal(t, got.TransferInfo, ownerMe.Center.TransferInfo)
	require.NotNil(t, ownerMe.Center.TransferInfoUpdatedAt)

	// Refused values leave the stored line and its time alone.
	for name, value := range map[string]string{
		"line break":      "VCB 1\nVCB 2",
		"carriage return": "VCB 1\rVCB 2",
		"too long":        strings.Repeat("ă", centers.MaxTransferInfoLen+1),
	} {
		_, err := svc.SetTransferInfo(ctx, ownerScope, centers.TransferInfoRequest{TransferInfo: ptr(value)})
		require.Equal(t, apperror.CodeValidation, apperror.From(err).Code, name)
	}
	var stored centers.Center
	require.NoError(t, db.First(&stored, "id = ?", ownerTeacher.CenterID).Error)
	require.Equal(t, "VCB 0123456789 - Trung tam Binh Minh", *stored.TransferInfo)
	require.WithinDuration(t, *got.TransferInfoUpdatedAt, *stored.TransferInfoUpdatedAt, time.Millisecond)
	require.Len(t, changes, 1)

	// Exactly the limit in characters (not bytes) is accepted.
	atLimit := strings.Repeat("ă", centers.MaxTransferInfoLen)
	_, err = svc.SetTransferInfo(ctx, ownerScope, centers.TransferInfoRequest{TransferInfo: ptr(atLimit)})
	require.NoError(t, err)

	// Blank clears the setting and still records the change.
	cleared, err := svc.SetTransferInfo(ctx, ownerScope, centers.TransferInfoRequest{TransferInfo: ptr("   ")})
	require.NoError(t, err)
	require.Nil(t, cleared.TransferInfo)
	require.NoError(t, db.First(&stored, "id = ?", ownerTeacher.CenterID).Error)
	require.Nil(t, stored.TransferInfo)
	require.NotNil(t, stored.TransferInfoUpdatedAt)
	require.Len(t, changes, 3)
	require.Equal(t, atLimit, changes[2].Before)
	require.Equal(t, "", changes[2].After)
}

// TestTransferInfoRouteEndToEnd covers the HTTP surface: the owner sets and
// reads back the line, a member gets 403 and never sees it in GET
// /centers/me, and a missing field is a 422.
func TestTransferInfoRouteEndToEnd(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)
	e := newEnv(t)

	jwtCfg := config.JWTConfig{Secret: testutil.JWTSecret, AccessTTL: 15 * time.Minute}
	issuer := auth.NewTokenIssuer(jwtCfg)
	r := gin.New()
	centers.RegisterRoutes(r.Group("/api/v1"), centers.NewHandler(e.centersSvc),
		middleware.RequireAuth(jwtCfg), middleware.ResolveScope(e.centersSvc))

	owner, _ := testutil.Teacher(t, e.db)
	member, _ := testutil.Teacher(t, e.db)
	e.join(t, member.ID, owner.ID)
	do := func(id uuid.UUID, method, path, body string) *httptest.ResponseRecorder {
		token, err := issuer.IssueAccess(id, authctx.RoleTeacher)
		require.NoError(t, err)
		var req *http.Request
		if body == "" {
			req = httptest.NewRequest(method, path, nil)
		} else {
			req = httptest.NewRequest(method, path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	w := do(member.ID, http.MethodPut, "/api/v1/centers/me/transfer-info", `{"transfer_info":"VCB 1"}`)
	require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())

	w = do(owner.ID, http.MethodPut, "/api/v1/centers/me/transfer-info", `{}`)
	require.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())

	w = do(owner.ID, http.MethodPut, "/api/v1/centers/me/transfer-info", `{"transfer_info":"VCB 0123456789"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var put struct {
		Data centers.TransferInfoResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &put))
	require.Equal(t, "VCB 0123456789", *put.Data.TransferInfo)
	require.NotNil(t, put.Data.TransferInfoUpdatedAt)

	w = do(owner.ID, http.MethodGet, "/api/v1/centers/me", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var me struct {
		Data centers.MeResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &me))
	require.Equal(t, "VCB 0123456789", *me.Data.Center.TransferInfo)

	w = do(member.ID, http.MethodGet, "/api/v1/centers/me", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.NotContains(t, w.Body.String(), "VCB 0123456789")
	require.NotContains(t, w.Body.String(), "transfer_info")

	// An empty string is a valid request that clears the line.
	w = do(owner.ID, http.MethodPut, "/api/v1/centers/me/transfer-info", `{"transfer_info":""}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"transfer_info":null`)
}
