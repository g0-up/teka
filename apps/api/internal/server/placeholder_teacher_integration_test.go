//go:build integration

package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"

	"teka/apps/api/internal/features/imports"
	"teka/apps/api/internal/features/teachers"
	"teka/apps/api/internal/testutil"
)

// rosterFile fills the shipped import template; row 1 is the header.
func rosterFile(t *testing.T, classRows, studentRows [][]string) []byte {
	t.Helper()
	tpl, err := imports.BuildTemplate()
	require.NoError(t, err)
	f, err := excelize.OpenReader(bytes.NewReader(tpl))
	require.NoError(t, err)
	defer func() { _ = f.Close() }()
	write := func(sheet string, rows [][]string) {
		for i, row := range rows {
			for c, v := range row {
				cell, err := excelize.CoordinatesToCellName(c+1, i+2)
				require.NoError(t, err)
				require.NoError(t, f.SetCellStr(sheet, cell, v))
			}
		}
	}
	write(imports.SheetClasses, classRows)
	write(imports.SheetStudents, studentRows)
	buf, err := f.WriteToBuffer()
	require.NoError(t, err)
	return buf.Bytes()
}

// oneClassRoster is a class taught by teacherPhone, started four weeks ago on
// Mondays so it already has past sessions, with one enrolled student.
func oneClassRoster(t *testing.T, teacherPhone string) []byte {
	t.Helper()
	start := time.Now().AddDate(0, 0, -28).Format("02/01/2006")
	return rosterFile(t,
		[][]string{{"Toán 9A", teacherPhone, start, "150000", "2", "18:00", "90", ""}},
		[][]string{{"Học Sinh Một", "Phụ Huynh Một", "0911000001", "Toán 9A", teacherPhone, "", ""}})
}

func (e *policyEnv) importRoster(t *testing.T, token string, file []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "roster.xlsx")
	require.NoError(t, err)
	_, err = part.Write(file)
	require.NoError(t, err)
	require.NoError(t, mw.WriteField("dry_run", "false"))
	require.NoError(t, mw.Close())

	req := httptest.NewRequest(http.MethodPost, "/api/v1/imports/roster", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

func importedPlaceholders(t *testing.T, rec *httptest.ResponseRecorder) []string {
	t.Helper()
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var body struct {
		Data imports.Report `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	return body.Data.Placeholders
}

// invite creates an invitation for phone in the token holder's center and
// returns the plaintext token from its link.
func (e *policyEnv) invite(t *testing.T, token, phone string) string {
	t.Helper()
	rec := e.send(t, http.MethodPost, "/api/v1/centers/me/invitations", token, fmt.Sprintf(`{"phone":%q}`, phone))
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var body struct {
		Data struct {
			Link string `json:"link"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	return body.Data.Link[strings.LastIndex(body.Data.Link, "/")+1:]
}

func (e *policyEnv) accept(t *testing.T, inviteToken, password string) *httptest.ResponseRecorder {
	t.Helper()
	return e.send(t, http.MethodPost, "/api/v1/invitations/accept", "",
		fmt.Sprintf(`{"token":%q,"full_name":"Giáo Viên Mới","password":%q}`, inviteToken, password))
}

func (e *policyEnv) login(t *testing.T, phone, password string) *httptest.ResponseRecorder {
	t.Helper()
	return e.send(t, http.MethodPost, "/api/v1/auth/login", "",
		fmt.Sprintf(`{"phone":%q,"password":%q}`, phone, password))
}

type phoneAccount struct {
	ID           uuid.UUID
	Status       string
	PasswordHash *string
}

// accountsByPhone lists every live account holding phone: the invariant under
// test is that there is never more than one.
func (e *policyEnv) accountsByPhone(t *testing.T, phone string) []phoneAccount {
	t.Helper()
	var rows []phoneAccount
	require.NoError(t, e.db.Raw(
		"SELECT id, status, password_hash FROM user_accounts WHERE phone = ? AND deleted_at IS NULL", phone,
	).Scan(&rows).Error)
	return rows
}

// activeGiaoVien counts the open giao_vien stints per class of the center.
func (e *policyEnv) activeGiaoVien(t *testing.T, centerID uuid.UUID) map[uuid.UUID][]uuid.UUID {
	t.Helper()
	var rows []struct{ ClassID, TeacherID uuid.UUID }
	require.NoError(t, e.db.Raw(`
		SELECT cs.class_id, cs.teacher_id FROM class_staff cs
		JOIN classes c ON c.id = cs.class_id AND c.deleted_at IS NULL
		WHERE cs.center_id = ? AND cs.role_key = 'giao_vien' AND cs.ended_at IS NULL`, centerID,
	).Scan(&rows).Error)
	out := map[uuid.UUID][]uuid.UUID{}
	for _, r := range rows {
		out[r.ClassID] = append(out[r.ClassID], r.TeacherID)
	}
	return out
}

// An imported teacher's phone becomes one placeholder account that holds the
// class but cannot be used for anything until the center invites the phone;
// accepting that invitation claims the same account, classes included.
func TestPlaceholderTeacherLifecycleOverHTTP(t *testing.T) {
	t.Parallel()
	e := newPolicyEnv(t)
	ownerAcct, owner := testutil.Teacher(t, e.db)
	ownerTok := e.token(t, ownerAcct.ID)
	const local, phone = "0900000101", "+84900000101"

	require.Equal(t, []string{phone}, importedPlaceholders(t, e.importRoster(t, ownerTok, oneClassRoster(t, local))))
	accts := e.accountsByPhone(t, phone)
	require.Len(t, accts, 1)
	placeholder := accts[0]
	require.Equal(t, teachers.StatusPlaceholder, placeholder.Status)
	require.Nil(t, placeholder.PasswordHash)

	stints := e.activeGiaoVien(t, owner.CenterID)
	require.Len(t, stints, 1)
	var classID uuid.UUID
	for id, teachersOf := range stints {
		classID = id
		require.Equal(t, []uuid.UUID{placeholder.ID}, teachersOf)
	}

	// Re-importing reuses the account and its stint.
	require.Empty(t, importedPlaceholders(t, e.importRoster(t, ownerTok, oneClassRoster(t, local))))
	require.Len(t, e.accountsByPhone(t, phone), 1)
	require.Equal(t, stints, e.activeGiaoVien(t, owner.CenterID))

	// Unusable before activation.
	rec := e.login(t, phone, "matkhau-bat-ky-1")
	require.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
	unknown := e.login(t, "0900000999", "matkhau-bat-ky-1")
	require.Equal(t, unknown.Body.String(), rec.Body.String(), "a placeholder must look like an unknown phone")

	rec = e.send(t, http.MethodPost, "/api/v1/auth/forgot-password", "", fmt.Sprintf(`{"phone":%q}`, local))
	require.Less(t, rec.Code, 300, rec.Body.String())
	var resetTokens int64
	require.NoError(t, e.db.Raw("SELECT count(*) FROM password_reset_tokens WHERE user_id = ?", placeholder.ID).
		Scan(&resetTokens).Error)
	require.Zero(t, resetTokens)

	for _, path := range []string{"/api/v1/centers/me", "/api/v1/centers/me/members/directory", "/api/v1/centers/dashboard/teachers"} {
		rec = e.get(t, path, ownerTok)
		require.Equal(t, http.StatusOK, rec.Code, path+": "+rec.Body.String())
		require.NotContains(t, rec.Body.String(), placeholder.ID.String(), path)
	}
	rec = e.get(t, "/api/v1/classes/availability?slot=3-08:00-60", ownerTok)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var avail struct {
		Data struct {
			Teachers []struct {
				TeacherID uuid.UUID `json:"teacher_id"`
			} `json:"teachers"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &avail))
	require.NotEmpty(t, avail.Data.Teachers)
	for _, tc := range avail.Data.Teachers {
		require.NotEqual(t, placeholder.ID, tc.TeacherID, "the class-owner picker offers active members only")
	}
	rec = e.send(t, http.MethodPost, "/api/v1/tasks", ownerTok,
		fmt.Sprintf(`{"title":"Gọi phụ huynh","assignee_id":%q}`, placeholder.ID))
	require.GreaterOrEqual(t, rec.Code, 400, rec.Body.String())
	require.Less(t, rec.Code, 500, rec.Body.String())

	// Activation claims the same account.
	rec = e.accept(t, e.invite(t, ownerTok, local), "matkhau-moi-123")
	require.Less(t, rec.Code, 300, rec.Body.String())
	accts = e.accountsByPhone(t, phone)
	require.Len(t, accts, 1)
	require.Equal(t, placeholder.ID, accts[0].ID)
	require.Equal(t, teachers.StatusActive, accts[0].Status)
	require.Equal(t, stints, e.activeGiaoVien(t, owner.CenterID), "activation keeps the imported stints")

	rec = e.login(t, local, "matkhau-moi-123")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var sess struct {
		Data struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &sess))
	teacherTok := sess.Data.AccessToken
	require.NotEmpty(t, teacherTok)

	rec = e.get(t, "/api/v1/centers/me/members/directory", ownerTok)
	require.Contains(t, rec.Body.String(), placeholder.ID.String(), "an activated teacher is a member")

	// The activated teacher works the imported class.
	today := time.Now()
	sessionsPath := fmt.Sprintf("/api/v1/classes/%s/sessions?from=%s&to=%s", classID,
		today.AddDate(0, 0, -28).Format(time.DateOnly), today.AddDate(0, 0, -1).Format(time.DateOnly))
	rec = e.get(t, sessionsPath, teacherTok)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var past struct {
		Data []struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &past))
	require.NotEmpty(t, past.Data, "a class started four weeks ago has past sessions")
	rec = e.send(t, http.MethodPost, fmt.Sprintf("/api/v1/sessions/%s/attendance", past.Data[0].ID), teacherTok,
		`{"marks":[],"absent_student_ids":[]}`)
	require.Less(t, rec.Code, 300, rec.Body.String())

	rec = e.send(t, http.MethodPut, fmt.Sprintf("/api/v1/classes/%s", classID), teacherTok,
		fmt.Sprintf(`{"name":"Toán 9A (sáng)","start_date":%q,"default_unit_price":150000}`,
			today.AddDate(0, 0, -28).Format(time.DateOnly)))
	require.Less(t, rec.Code, 300, rec.Body.String())
	require.Equal(t, stints, e.activeGiaoVien(t, owner.CenterID))
}

// A placeholder reserves its phone for the center that imported it: another
// center can neither import that phone nor claim it with an invitation.
func TestPlaceholderStaysInsideItsCenterOverHTTP(t *testing.T) {
	t.Parallel()
	e := newPolicyEnv(t)
	aAcct, _ := testutil.Teacher(t, e.db)
	bAcct, b := testutil.Teacher(t, e.db)
	aTok, bTok := e.token(t, aAcct.ID), e.token(t, bAcct.ID)
	const local, phone = "0900000202", "+84900000202"

	require.Equal(t, []string{phone}, importedPlaceholders(t, e.importRoster(t, aTok, oneClassRoster(t, local))))
	placeholder := e.accountsByPhone(t, phone)[0]

	rec := e.importRoster(t, bTok, oneClassRoster(t, local))
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), imports.CodeTeacherNotInCenter)
	var bClasses int64
	require.NoError(t, e.db.Raw("SELECT count(*) FROM classes WHERE center_id = ?", b.CenterID).Scan(&bClasses).Error)
	require.Zero(t, bClasses)

	// Same rejection body as a spent token: no hint that the phone is held.
	rec = e.accept(t, e.invite(t, bTok, local), "matkhau-moi-123")
	spent := e.accept(t, "khong-ton-tai", "matkhau-moi-123")
	require.GreaterOrEqual(t, rec.Code, 400)
	require.Equal(t, spent.Code, rec.Code)
	require.Equal(t, spent.Body.String(), rec.Body.String())

	accts := e.accountsByPhone(t, phone)
	require.Len(t, accts, 1)
	require.Equal(t, placeholder.ID, accts[0].ID)
	require.Equal(t, teachers.StatusPlaceholder, accts[0].Status)
}

// An import that plans a placeholder and an invitation accept for the same new
// phone race on the global phone index. Whichever wins, the loser fails
// cleanly (or adopts the winner) and the phone never ends up on two accounts.
func TestImportRacingAcceptNeverDuplicatesTheAccount(t *testing.T) {
	t.Parallel()
	e := newPolicyEnv(t)
	ownerAcct, _ := testutil.Teacher(t, e.db)
	ownerTok := e.token(t, ownerAcct.ID)

	for i := range 6 {
		local := fmt.Sprintf("09000003%02d", i)
		phone := "+84" + local[1:]
		inviteTok := e.invite(t, ownerTok, local)
		file := oneClassRoster(t, local)

		var wg sync.WaitGroup
		var importRec, acceptRec *httptest.ResponseRecorder
		wg.Add(2)
		go func() { defer wg.Done(); importRec = e.importRoster(t, ownerTok, file) }()
		go func() { defer wg.Done(); acceptRec = e.accept(t, inviteTok, "matkhau-moi-123") }()
		wg.Wait()

		require.Contains(t, []int{http.StatusOK, http.StatusConflict}, importRec.Code, importRec.Body.String())
		require.True(t, acceptRec.Code < 300 || acceptRec.Code == http.StatusConflict, acceptRec.Body.String())
		require.False(t, importRec.Code == http.StatusConflict && acceptRec.Code == http.StatusConflict,
			"one side always wins the phone")
		require.Len(t, e.accountsByPhone(t, phone), 1, "iteration %d", i)
	}
}
