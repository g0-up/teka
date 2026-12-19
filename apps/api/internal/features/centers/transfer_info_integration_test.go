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

func account(bin, number, holder string) centers.TransferAccountRequest {
	return centers.TransferAccountRequest{BankBIN: ptr(bin), AccountNumber: ptr(number), AccountHolder: ptr(holder)}
}

// TestTransferAccountIsOwnerOnlyAndAudited pins the transfer account
// contract: only the owner writes it, fields are trimmed and spaces leave the
// account number, three empty fields clear it, a partial or invalid account
// is refused per field without touching the row, every write stamps its
// update time, and every change is published with the account before and
// after it.
func TestTransferAccountIsOwnerOnlyAndAudited(t *testing.T) {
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
	_, err = svc.SetTransferAccount(ctx, memberScope, account("970436", "0123456789", "Hoa"))
	require.Equal(t, apperror.CodeForbidden, apperror.From(err).Code)
	_, err = svc.TransferBanks(memberScope)
	require.Equal(t, apperror.CodeForbidden, apperror.From(err).Code)
	require.Empty(t, changes)

	list, err := svc.TransferBanks(ownerScope)
	require.NoError(t, err)
	require.NotEmpty(t, list)

	before := time.Now().Add(-time.Minute)
	got, err := svc.SetTransferAccount(ctx, ownerScope, account(" 970436 ", " 0123 456 789 ", "  Nguyễn Thị Hoa  "))
	require.NoError(t, err)
	want := centers.TransferAccount{BankBIN: "970436", AccountNumber: "0123456789", AccountHolder: "Nguyễn Thị Hoa"}
	require.Equal(t, &centers.TransferAccountResponse{
		BankBIN: "970436", BankName: "Vietcombank", AccountNumber: "0123456789", AccountHolder: "Nguyễn Thị Hoa",
	}, got.TransferAccount)
	require.NotNil(t, got.TransferInfoUpdatedAt)
	require.True(t, got.TransferInfoUpdatedAt.After(before))
	require.Len(t, changes, 1)
	require.Nil(t, changes[0].Before)
	require.Equal(t, &want, changes[0].After)
	require.Equal(t, ownerTeacher.CenterID, changes[0].CenterID)
	require.Equal(t, owner.ID, changes[0].ActorID)

	// The owner's read model carries the account; a member's does not.
	me, err := svc.Me(ctx, ownerScope)
	require.NoError(t, err)
	ownerMe := me.(*centers.MeResponse)
	require.Equal(t, got.TransferAccount, ownerMe.Center.TransferAccount)
	require.NotNil(t, ownerMe.Center.TransferInfoUpdatedAt)

	// Refused values leave the stored account and its time alone, and each
	// bad field is named.
	for name, tc := range map[string]struct {
		req    centers.TransferAccountRequest
		fields []string
	}{
		"bank only":        {account("970436", "", ""), []string{"account_number", "account_holder"}},
		"holder only":      {account("", "", "Hoa"), []string{"bank_bin", "account_number"}},
		"unknown bank":     {account("000000", "0123456789", "Hoa"), []string{"bank_bin"}},
		"short number":     {account("970436", "123", "Hoa"), []string{"account_number"}},
		"symbol in number": {account("970436", "0123-456789", "Hoa"), []string{"account_number"}},
		"long number":      {account("970436", strings.Repeat("1", 31), "Hoa"), []string{"account_number"}},
		"two-line holder":  {account("970436", "0123456789", "Hoa\nMai"), []string{"account_holder"}},
		"separator holder": {account("970436", "0123456789", "Hoa\u2028Mai"), []string{"account_holder"}},
		"tab holder":       {account("970436", "0123456789", "Hoa\tMai"), []string{"account_holder"}},
		"long holder": {
			account("970436", "0123456789", strings.Repeat("ă", centers.MaxTransferAccountHolderLen+1)),
			[]string{"account_holder"},
		},
		"missing field": {
			centers.TransferAccountRequest{BankBIN: ptr("970436"), AccountNumber: ptr("0123456789")},
			[]string{"account_holder"},
		},
	} {
		_, err := svc.SetTransferAccount(ctx, ownerScope, tc.req)
		appErr := apperror.From(err)
		require.Equal(t, apperror.CodeValidation, appErr.Code, name)
		fields := appErr.Fields
		require.Len(t, fields, len(tc.fields), name)
		for _, f := range tc.fields {
			require.Contains(t, fields, f, name)
		}
	}
	var stored centers.Center
	require.NoError(t, db.First(&stored, "id = ?", ownerTeacher.CenterID).Error)
	require.Equal(t, &want, stored.TransferAccount())
	require.WithinDuration(t, *got.TransferInfoUpdatedAt, *stored.TransferInfoUpdatedAt, time.Millisecond)
	require.Len(t, changes, 1)

	// Exactly the holder limit in characters (not bytes) is accepted, and
	// letters are allowed in the account number.
	atLimit := account("970407", "TCB2026", strings.Repeat("ă", centers.MaxTransferAccountHolderLen))
	_, err = svc.SetTransferAccount(ctx, ownerScope, atLimit)
	require.NoError(t, err)

	// Blank clears the account and still records the change.
	cleared, err := svc.SetTransferAccount(ctx, ownerScope, account(" ", "", "  "))
	require.NoError(t, err)
	require.Nil(t, cleared.TransferAccount)
	require.NoError(t, db.First(&stored, "id = ?", ownerTeacher.CenterID).Error)
	require.Nil(t, stored.TransferAccount())
	require.Nil(t, stored.TransferBankBIN)
	require.NotNil(t, stored.TransferInfoUpdatedAt)
	require.Len(t, changes, 3)
	require.Equal(t, "TCB2026", changes[2].Before.AccountNumber)
	require.Nil(t, changes[2].After)
}

// TestTransferInfoRouteEndToEnd covers the HTTP surface: the owner reads the
// bank list, sets and reads back the account, a member gets 403 on both
// routes and never sees the account in GET /centers/me, and a missing or
// partial account is a 422 naming its fields.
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

	const vcb = `{"bank_bin":"970436","account_number":"0123456789","account_holder":"Trung tam Binh Minh"}`
	w := do(member.ID, http.MethodPut, "/api/v1/centers/me/transfer-info", vcb)
	require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
	w = do(member.ID, http.MethodGet, "/api/v1/centers/me/transfer-info/banks", "")
	require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())

	w = do(owner.ID, http.MethodGet, "/api/v1/centers/me/transfer-info/banks", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var list struct {
		Data []centers.BankResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &list))
	require.Contains(t, list.Data, centers.BankResponse{
		BIN: "970436", ShortName: "Vietcombank", Name: "Ngân hàng TMCP Ngoại Thương Việt Nam",
	})

	w = do(owner.ID, http.MethodPut, "/api/v1/centers/me/transfer-info", `{}`)
	require.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())

	w = do(owner.ID, http.MethodPut, "/api/v1/centers/me/transfer-info",
		`{"bank_bin":"970436","account_number":"","account_holder":""}`)
	require.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), "account_number")
	require.Contains(t, w.Body.String(), "account_holder")

	w = do(owner.ID, http.MethodPut, "/api/v1/centers/me/transfer-info", vcb)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var put struct {
		Data centers.TransferInfoResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &put))
	wantAccount := &centers.TransferAccountResponse{
		BankBIN: "970436", BankName: "Vietcombank", AccountNumber: "0123456789", AccountHolder: "Trung tam Binh Minh",
	}
	require.Equal(t, wantAccount, put.Data.TransferAccount)
	require.NotNil(t, put.Data.TransferInfoUpdatedAt)

	w = do(owner.ID, http.MethodGet, "/api/v1/centers/me", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var me struct {
		Data centers.MeResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &me))
	require.Equal(t, wantAccount, me.Data.Center.TransferAccount)

	w = do(member.ID, http.MethodGet, "/api/v1/centers/me", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.NotContains(t, w.Body.String(), "0123456789")
	require.NotContains(t, w.Body.String(), "transfer_account")
	require.NotContains(t, w.Body.String(), "transfer_info")

	// Three empty strings are a valid request that clears the account.
	w = do(owner.ID, http.MethodPut, "/api/v1/centers/me/transfer-info",
		`{"bank_bin":"","account_number":"","account_holder":""}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"transfer_account":null`)
}
