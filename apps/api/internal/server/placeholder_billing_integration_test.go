//go:build integration

package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/features/teachers"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/testutil"
)

// openPeriod posts a billing period for March 2026, for teacherID when set.
func (e *policyEnv) openPeriod(t *testing.T, token string, teacherID *uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	body := `{"year":2026,"month":3}`
	if teacherID != nil {
		body = fmt.Sprintf(`{"year":2026,"month":3,"teacher_id":%q}`, *teacherID)
	}
	return e.send(t, http.MethodPost, "/api/v1/billing-periods", token, body)
}

type periodBody struct {
	ID        uuid.UUID `json:"id"`
	TeacherID uuid.UUID `json:"teacher_id"`
	Status    string    `json:"status"`
}

func decodePeriod(t *testing.T, rec *httptest.ResponseRecorder, want int) periodBody {
	t.Helper()
	require.Equal(t, want, rec.Code, rec.Body.String())
	var body struct {
		Data periodBody `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	return body.Data
}

func (e *policyEnv) classTeacherPlaceholder(t *testing.T, token string, classID uuid.UUID) bool {
	t.Helper()
	rec := e.get(t, "/api/v1/classes/"+classID.String(), token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var body struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	flag, ok := body.Data["teacher_placeholder"].(bool)
	require.True(t, ok, "class detail must carry teacher_placeholder: %s", rec.Body.String())
	return flag
}

// A placeholder cannot sign in, so its classes would never bill. The owner
// opens the period on its behalf; the period belongs to the placeholder, so
// once the invitation is accepted the teacher finds and works it as its own.
func TestOwnerOpensAPlaceholdersBillingPeriodOverHTTP(t *testing.T) {
	t.Parallel()
	e := newPolicyEnv(t)
	ownerAcct, owner := testutil.Teacher(t, e.db)
	ownerTok := e.token(t, ownerAcct.ID)
	const local, phone = "0900000303", "+84900000303"

	require.Equal(t, []string{phone}, importedPlaceholders(t, e.importRoster(t, ownerTok, oneClassRoster(t, local))))
	placeholder := e.accountsByPhone(t, phone)[0]
	require.Equal(t, teachers.StatusPlaceholder, placeholder.Status)
	var importedClass uuid.UUID
	for id := range e.activeGiaoVien(t, owner.CenterID) {
		importedClass = id
	}
	require.True(t, e.classTeacherPlaceholder(t, ownerTok, importedClass))

	// A March class taught by the placeholder, one attended session.
	classStart := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	class := testutil.Class(t, e.db, placeholder.ID, testutil.WithClassStartDate(classStart), testutil.WithClassUnitPrice(120_000))
	session := testutil.Session(t, e.db, placeholder.ID, class.ID, classStart.AddDate(0, 0, 1),
		testutil.WithSessionAttendanceConfirmed(time.Now()))
	contact := testutil.Contact(t, e.db, placeholder.ID)
	student := testutil.Student(t, e.db, placeholder.ID, contact.ID)
	enrollment := testutil.Enrollment(t, e.db, placeholder.ID, student.ID, class.ID, classStart)
	testutil.AttendanceRecord(t, e.db, placeholder.ID, session.ID, student.ID, enrollment.ID)

	opened := decodePeriod(t, e.openPeriod(t, ownerTok, &placeholder.ID), http.StatusCreated)
	require.Equal(t, placeholder.ID, opened.TeacherID)
	again := decodePeriod(t, e.openPeriod(t, ownerTok, &placeholder.ID), http.StatusCreated)
	require.Equal(t, opened.ID, again.ID, "opening the same month twice returns the same period")
	own := decodePeriod(t, e.openPeriod(t, ownerTok, nil), http.StatusCreated)
	require.Equal(t, ownerAcct.ID, own.TeacherID, "without teacher_id the owner opens its own period")
	require.NotEqual(t, opened.ID, own.ID)
	self := decodePeriod(t, e.openPeriod(t, ownerTok, &ownerAcct.ID), http.StatusCreated)
	require.Equal(t, own.ID, self.ID, "teacher_id naming the caller is the same as omitting it")

	periodPath := "/api/v1/billing-periods/" + opened.ID.String()
	require.Equal(t, http.StatusOK, e.send(t, http.MethodPost, periodPath+"/draft", ownerTok, "").Code)

	// Activation keeps the period with the account.
	rec := e.accept(t, e.invite(t, ownerTok, local), "matkhau-moi-123")
	require.Less(t, rec.Code, 300, rec.Body.String())
	rec = e.login(t, local, "matkhau-moi-123")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var sess struct {
		Data struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &sess))
	teacherTok := sess.Data.AccessToken
	require.False(t, e.classTeacherPlaceholder(t, ownerTok, importedClass), "an activated teacher is no placeholder")

	rec = e.get(t, "/api/v1/billing-periods", teacherTok)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), opened.ID.String(), "the activated teacher lists the period the owner opened")
	rec = e.send(t, http.MethodPost, periodPath+"/draft", teacherTok, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = e.send(t, http.MethodPost, periodPath+"/close", ownerTok, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var invoices []struct {
		TeacherID uuid.UUID
		CenterID  uuid.UUID
	}
	require.NoError(t, e.db.Raw(
		"SELECT teacher_id, center_id FROM invoices WHERE period_id = ? AND status <> 'void'", opened.ID,
	).Scan(&invoices).Error)
	require.Len(t, invoices, 1)
	require.Equal(t, placeholder.ID, invoices[0].TeacherID, "invoices belong to the class's teacher, not to the owner")
	require.Equal(t, owner.CenterID, invoices[0].CenterID)
}

// Only the owner opens a period for someone else, and only for a placeholder
// of its own center. Every other target reads as one unknown teacher, so the
// endpoint cannot be used to probe who exists where.
func TestOpeningAnotherTeachersPeriodIsOwnerAndPlaceholderOnly(t *testing.T) {
	t.Parallel()
	e := newPolicyEnv(t)
	ownerAcct, owner := testutil.Teacher(t, e.db)
	ownerTok := e.token(t, ownerAcct.ID)
	const local, phone = "0900000404", "+84900000404"
	require.Equal(t, []string{phone}, importedPlaceholders(t, e.importRoster(t, ownerTok, oneClassRoster(t, local))))
	placeholder := e.accountsByPhone(t, phone)[0]

	memberAcct, member := testutil.Teacher(t, e.db)
	testutil.JoinCenter(t, e.db, member.ID, owner.CenterID)
	e.giaoVien(t, member.ID, owner.CenterID)
	e.override(t, member.ID, owner.CenterID, authctx.PermBillingCreate, true)
	memberTok := e.token(t, memberAcct.ID)

	_, outsider := testutil.Teacher(t, e.db)
	_, outsidePlaceholder := testutil.Teacher(t, e.db, testutil.WithStatus(teachers.StatusPlaceholder))
	_, formerPlaceholder := testutil.Teacher(t, e.db, testutil.WithStatus(teachers.StatusPlaceholder))
	testutil.JoinCenter(t, e.db, formerPlaceholder.ID, owner.CenterID)
	require.NoError(t, e.db.Exec(
		"UPDATE center_members SET left_at = now() WHERE teacher_id = ? AND center_id = ?",
		formerPlaceholder.ID, owner.CenterID).Error)

	leftClass := testutil.Class(t, e.db, formerPlaceholder.ID)
	require.False(t, e.classTeacherPlaceholder(t, ownerTok, leftClass.ID),
		"no shortcut for a teacher the period endpoint would refuse")

	unknown := e.openPeriod(t, ownerTok, new(uuid.New()))
	require.Equal(t, http.StatusNotFound, unknown.Code, unknown.Body.String())
	for name, target := range map[string]uuid.UUID{
		"an active member":             member.ID,
		"another center's teacher":     outsider.ID,
		"another center's placeholder": outsidePlaceholder.ID,
		"a placeholder that left":      formerPlaceholder.ID,
	} {
		rec := e.openPeriod(t, ownerTok, new(target))
		require.Equal(t, http.StatusNotFound, rec.Code, name+": "+rec.Body.String())
		require.Equal(t, unknown.Body.String(), rec.Body.String(), name+" must look like an unknown teacher")
	}

	for name, target := range map[string]uuid.UUID{
		"the center's placeholder": placeholder.ID,
		"the owner":                ownerAcct.ID,
		"an unknown id":            uuid.New(),
	} {
		rec := e.openPeriod(t, memberTok, new(target))
		require.Equal(t, http.StatusForbidden, rec.Code, name+": "+rec.Body.String())
	}
	own := decodePeriod(t, e.openPeriod(t, memberTok, nil), http.StatusCreated)
	require.Equal(t, memberAcct.ID, own.TeacherID)
	self := decodePeriod(t, e.openPeriod(t, memberTok, &memberAcct.ID), http.StatusCreated)
	require.Equal(t, own.ID, self.ID)

	var periods int64
	require.NoError(t, e.db.Raw("SELECT count(*) FROM billing_periods WHERE center_id = ?", owner.CenterID).
		Scan(&periods).Error)
	require.EqualValues(t, 1, periods, "no refused request may leave a period behind")
}
