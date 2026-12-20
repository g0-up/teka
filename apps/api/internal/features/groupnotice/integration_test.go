//go:build integration

package groupnotice_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"teka/apps/api/internal/config"
	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/attendance"
	"teka/apps/api/internal/features/audit"
	"teka/apps/api/internal/features/auth"
	"teka/apps/api/internal/features/billing"
	"teka/apps/api/internal/features/centers"
	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/classstaff"
	"teka/apps/api/internal/features/enrollments"
	"teka/apps/api/internal/features/notifications"
	"teka/apps/api/internal/features/sessions"
	"teka/apps/api/internal/features/statements"
	"teka/apps/api/internal/features/teachers"
	"teka/apps/api/internal/features/zalo"
	"teka/apps/api/internal/server"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/events"
	"teka/apps/api/internal/shared/secrets"
	"teka/apps/api/internal/testutil"
)

// testCredKey protects nothing real; the router needs a Zalo service.
var testCredKey = []byte("groupnotice-test-zalo-cred-key-32")

// logSink collects every log line the router writes.
type logSink struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (s *logSink) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *logSink) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

type env struct {
	db            *gorm.DB
	router        http.Handler
	issuer        *auth.TokenIssuer
	logs          *logSink
	cipher        *secrets.Cipher
	notifications *notifications.Service
}

// newEnv is the production router on a real database with the audit
// subscriber on a synchronous bus, so a request's audit rows exist by the
// time it returns.
func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvWithZalo(t, zalo.ServiceOptions{})
}

// newEnvWithZalo is newEnv with the Zalo service faked at the protocol edge
// by opts; its Logger is always the env's log sink.
func newEnvWithZalo(t *testing.T, opts zalo.ServiceOptions) *env {
	t.Helper()
	db := testutil.StartPostgres(t)
	cfg := &config.Config{
		Env:         config.EnvTest,
		LogLevel:    "debug",
		CORSOrigins: []string{"http://localhost:5173"},
		HTTP:        config.HTTPConfig{MaxBodyBytes: 1 << 20, LoginRateLimitPerMinute: 10},
		JWT:         config.JWTConfig{Secret: testutil.JWTSecret, AccessTTL: 15 * time.Minute, RefreshTTL: time.Hour},
		Database:    config.DatabaseConfig{ConnMaxLifetime: time.Minute},
		Onboarding:  config.OnboardingConfig{InviteTTL: 72 * time.Hour, ResetTTL: 48 * time.Hour, ResetCooldown: 15 * time.Minute},
	}
	logs := &logSink{}
	log := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))

	cipher, err := secrets.New(testCredKey)
	require.NoError(t, err)
	opts.Logger = log
	zaloSvc := zalo.NewService(zalo.NewRepository(db), cipher, opts)
	t.Cleanup(zaloSvc.Close)

	bus := events.NewSync()
	auditSub := audit.NewSubscriber(audit.NewRepository(db), log, 1, time.Hour)
	bus.Subscribe("audit", 1, auditSub.Handle)
	t.Cleanup(auditSub.Close)

	txMgr := database.NewTxManager(db)
	statementsSvc := statements.NewService(statements.NewRepository(db), txMgr)
	notificationsSvc := notifications.NewService(notifications.NewRepository(db), txMgr,
		statementsSvc, zaloSvc, log, cfg.Notifications)
	t.Cleanup(notificationsSvc.Close)
	teachersSvc := teachers.NewService(teachers.NewRepository(db))
	centersSvc := centers.NewService(centers.NewRepository(db), txMgr, bus)
	authSvc := auth.NewService(teachersSvc, auth.NewRepository(db), auth.NewTokenIssuer(cfg.JWT), txMgr,
		centersSvc, zaloSvc, cfg.Onboarding, cfg.Statements.PublicBaseURL, bus)
	centersSvc.SetAccountDisabler(authSvc)
	teachersSvc.SetTokenRevoker(authSvc)

	return &env{
		db:            db,
		router:        server.NewRouter(cfg, log, db, zaloSvc, statementsSvc, notificationsSvc, teachersSvc, centersSvc, authSvc, bus),
		issuer:        auth.NewTokenIssuer(cfg.JWT),
		logs:          logs,
		cipher:        cipher,
		notifications: notificationsSvc,
	}
}

func (e *env) token(t *testing.T, accountID uuid.UUID) string {
	t.Helper()
	tok, err := e.issuer.IssueAccess(accountID, authctx.RoleTeacher)
	require.NoError(t, err)
	return tok
}

func (e *env) do(t *testing.T, method, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

// closeMonth closes the teacher's month through the billing service, as the
// owner's close does.
func (e *env) closeMonth(t *testing.T, teacherID uuid.UUID, year, month int) uuid.UUID {
	t.Helper()
	txMgr := database.NewTxManager(e.db)
	classesSvc := classes.NewService(classes.NewRepository(e.db), txMgr, classstaff.NewRepository(e.db))
	teachersSvc := teachers.NewService(teachers.NewRepository(e.db))
	enrollmentsSvc := enrollments.NewService(enrollments.NewRepository(e.db), nil)
	sessionsSvc := sessions.NewService(sessions.NewRepository(e.db), classesSvc, teachersSvc, enrollmentsSvc)
	attendanceSvc := attendance.NewService(attendance.NewRepository(e.db), enrollmentsSvc, sessionsSvc, txMgr)
	billingSvc := billing.NewService(billing.NewRepository(e.db, attendanceSvc), txMgr, sessionsSvc, enrollmentsSvc)
	ctx := context.Background()
	sc := testutil.ScopeFor(t, e.db, teacherID)
	period, err := billingSvc.EnsurePeriod(ctx, sc, year, month)
	require.NoError(t, err)
	_, err = billingSvc.Close(ctx, sc, period.ID)
	require.NoError(t, err)
	return period.ID
}

func centerPath(model string) string { return "/api/v1/centers/me/group-notice-templates/" + model }

func classPath(classID uuid.UUID) string {
	return "/api/v1/classes/" + classID.String() + "/group-notice-template"
}

func previewPath(classID uuid.UUID) string {
	return "/api/v1/classes/" + classID.String() + "/group-notice/preview"
}

func bodyJSON(t *testing.T, body string) string {
	t.Helper()
	raw, err := json.Marshal(map[string]string{"body": body})
	require.NoError(t, err)
	return string(raw)
}

type envelope struct {
	Data  json.RawMessage `json:"data"`
	Error struct {
		Code string `json:"code"`
	} `json:"error"`
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var env envelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env), rec.Body.String())
	var out T
	require.NoError(t, json.Unmarshal(env.Data, &out), rec.Body.String())
	return out
}

func errCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var env envelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env), rec.Body.String())
	return env.Error.Code
}

type classTemplate struct {
	Level string `json:"level"`
	Model string `json:"model"`
	Body  string `json:"body"`
}

type preview struct {
	Text   string `json:"text"`
	Model  string `json:"model"`
	Level  string `json:"level"`
	Period *struct {
		ID    uuid.UUID `json:"id"`
		Kind  string    `json:"kind"`
		Label string    `json:"label"`
	} `json:"period"`
	Problems []struct {
		Code string `json:"code"`
	} `json:"problems"`
}

// Templates, the preview and the monthly due day are the owner's alone: a
// secretary and the class's own teacher get 403 on every route.
func TestOnlyTheOwnerReachesGroupNotices(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, owner := testutil.Teacher(t, e.db)
	class := testutil.Class(t, e.db, owner.ID)
	secAcct, _ := testutil.Secretary(t, e.db, owner.CenterID)
	teacherAcct, teacher := testutil.Teacher(t, e.db)
	testutil.JoinCenter(t, e.db, teacher.ID, owner.CenterID)
	testutil.StaffAssignment(t, e.db, class, teacher.ID, "tro_giang")

	body := bodyJSON(t, "Lớp {ten_lop}")
	for _, tok := range []string{e.token(t, secAcct.ID), e.token(t, teacherAcct.ID)} {
		for _, call := range []struct{ method, path, body string }{
			{http.MethodGet, "/api/v1/centers/me/group-notice-templates", ""},
			{http.MethodPut, centerPath("cycle"), body},
			{http.MethodDelete, centerPath("cycle"), ""},
			{http.MethodGet, classPath(class.ID), ""},
			{http.MethodPut, classPath(class.ID), body},
			{http.MethodDelete, classPath(class.ID), ""},
			{http.MethodPost, previewPath(class.ID), "{}"},
			{http.MethodPut, "/api/v1/centers/me/monthly-due-day", `{"day":5}`},
		} {
			rec := e.do(t, call.method, call.path, tok, call.body)
			require.Equal(t, http.StatusForbidden, rec.Code, "%s %s: %s", call.method, call.path, rec.Body.String())
		}
	}
	var stored int64
	require.NoError(t, e.db.Table("group_notice_templates").Count(&stored).Error)
	require.Zero(t, stored)
}

// A class uses its own template, else the center's for its model, else the
// system default; deleting a level falls back to the next. Each change is
// audited with both bodies, an invalid body stores nothing, and no body
// reaches the logs.
func TestTemplatesResolveAndAreAudited(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ownerAcct, owner := testutil.Teacher(t, e.db)
	tok := e.token(t, ownerAcct.ID)
	class := testutil.Class(t, e.db, owner.ID, testutil.WithClassCycleTuition(8, 7, 2))
	other := testutil.Class(t, e.db, owner.ID)

	levelOf := func(classID uuid.UUID) classTemplate {
		rec := e.do(t, http.MethodGet, classPath(classID), tok, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		return decode[classTemplate](t, rec)
	}
	require.Equal(t, classTemplate{Level: "system", Model: "cycle", Body: levelOf(class.ID).Body}, levelOf(class.ID))
	require.Equal(t, "per_session", levelOf(other.ID).Model)

	const centerBody = "Trung tâm báo học phí lớp {ten_lop} đợt {dot_so} mã-đánh-dấu-trung-tâm"
	const classBody = "Lớp {ten_lop} riêng mã-đánh-dấu-lớp\n@All"
	rec := e.do(t, http.MethodPut, centerPath("cycle"), tok, bodyJSON(t, centerBody))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got := levelOf(class.ID)
	require.Equal(t, "center", got.Level)
	require.Equal(t, centerBody, got.Body)
	require.Equal(t, "system", levelOf(other.ID).Level, "the center's cycle template is not a per-session class's")

	rec = e.do(t, http.MethodPut, classPath(class.ID), tok, bodyJSON(t, classBody))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got = levelOf(class.ID)
	require.Equal(t, "class", got.Level)
	require.Equal(t, classBody, got.Body)

	rec = e.do(t, http.MethodPut, classPath(class.ID), tok, bodyJSON(t, "Lớp {ten_hoc_sinh}"))
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	require.Equal(t, "TEMPLATE_INVALID", errCode(t, rec))
	require.Equal(t, classBody, levelOf(class.ID).Body, "an invalid body stores nothing")

	require.Equal(t, http.StatusOK, e.do(t, http.MethodDelete, classPath(class.ID), tok, "").Code)
	require.Equal(t, "center", levelOf(class.ID).Level)
	require.Equal(t, http.StatusOK, e.do(t, http.MethodDelete, centerPath("cycle"), tok, "").Code)
	require.Equal(t, "system", levelOf(class.ID).Level)
	require.Equal(t, http.StatusOK, e.do(t, http.MethodPut, "/api/v1/centers/me/monthly-due-day", tok, `{"day":10}`).Code)

	var rows []audit.Log
	require.NoError(t, e.db.Where("(action LIKE '%.group_notice_template.%' OR action = 'center.monthly_due_day.update') AND method = ''").
		Order("occurred_at, action").Find(&rows).Error)
	type entry struct {
		Action, EntityType, EntityID string
		Meta                         audit.Metadata
	}
	var entries []entry
	for _, r := range rows {
		entries = append(entries, entry{r.Action, r.EntityType, r.EntityID, r.Metadata})
	}
	center, classID := owner.CenterID.String(), class.ID.String()
	require.Equal(t, []entry{
		{"center.group_notice_template.update", "center", center, audit.Metadata{"level": "center", "model": "cycle", "before_body": "", "after_body": centerBody}},
		{"class.group_notice_template.update", "class", classID, audit.Metadata{"level": "class", "model": "cycle", "before_body": "", "after_body": classBody, "class_id": classID}},
		{"class.group_notice_template.reset", "class", classID, audit.Metadata{"level": "class", "model": "cycle", "before_body": classBody, "after_body": "", "class_id": classID}},
		{"center.group_notice_template.reset", "center", center, audit.Metadata{"level": "center", "model": "cycle", "before_body": centerBody, "after_body": ""}},
		{"center.monthly_due_day.update", "center", center, audit.Metadata{"before_day": "", "after_day": "10"}},
	}, entries)

	logs := e.logs.String()
	require.NotContains(t, logs, "mã-đánh-dấu-trung-tâm", "a log line carries a template body")
	require.NotContains(t, logs, "mã-đánh-dấu-lớp", "a log line carries a template body")
}

// The preview renders a class's own period with class facts only: another
// class's cycle is 404, a period of the other billing model is 422, a month
// in which the class has no invoice line is 404, and no student or contact
// name ever reaches the text.
func TestPreviewSpeaksOnlyAboutTheClass(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ownerAcct, owner := testutil.Teacher(t, e.db)
	tok := e.token(t, ownerAcct.ID)

	start := time.Date(2026, time.April, 1, 0, 0, 0, 0, time.UTC)
	cycleClass := testutil.Class(t, e.db, owner.ID, testutil.WithClassName("Toán 6A"), testutil.WithClassStartDate(start),
		testutil.WithClassUnitPrice(200_000), testutil.WithClassCycleTuition(8, 7, 2))
	testutil.Schedule(t, e.db, cycleClass, int16(time.Monday), "18:00")
	contact := testutil.Contact(t, e.db, owner.ID, testutil.WithContactFullName("Phụ Huynh Bí Mật"))
	student := testutil.Student(t, e.db, owner.ID, contact.ID, testutil.WithStudentFullName("Học Sinh Bí Mật"))
	enrollment := testutil.Enrollment(t, e.db, owner.ID, student.ID, cycleClass.ID, start)
	cycle := testutil.Cycle(t, e.db, cycleClass.ID, 1, start)
	testutil.CycleInvoice(t, e.db, cycle, enrollment, billing.InvoiceIssued)
	otherCycleClass := testutil.Class(t, e.db, owner.ID, testutil.WithClassStartDate(start), testutil.WithClassCycleTuition(8, 7, 2))
	otherCycle := testutil.Cycle(t, e.db, otherCycleClass.ID, 1, start)

	rec := e.do(t, http.MethodPost, previewPath(cycleClass.ID), tok, "{}")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	p := decode[preview](t, rec)
	require.Equal(t, "cycle", p.Model)
	require.Equal(t, "system", p.Level)
	require.NotNil(t, p.Period, "the latest cycle is used when none is named")
	require.Equal(t, cycle.ID, p.Period.ID)
	require.Contains(t, p.Text, "8 buổi tiếp theo")
	require.Contains(t, p.Text, "01/04/2026")
	require.Contains(t, p.Text, "@All")
	require.NotContains(t, p.Text, "Bí Mật")

	rec = e.do(t, http.MethodPost, previewPath(cycleClass.ID), tok, `{"period_id":"`+otherCycle.ID.String()+`"}`)
	require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())

	monthClass := testutil.Class(t, e.db, owner.ID, testutil.WithClassName("Văn 7"), testutil.WithClassStartDate(start))
	testutil.Schedule(t, e.db, monthClass, int16(time.Tuesday), "18:00")
	idleClass := testutil.Class(t, e.db, owner.ID, testutil.WithClassStartDate(start))
	monthEnrollment := testutil.Enrollment(t, e.db, owner.ID, student.ID, monthClass.ID, start)
	sessionDay := time.Date(2026, time.April, 7, 0, 0, 0, 0, time.UTC)
	sess := testutil.Session(t, e.db, owner.ID, monthClass.ID, sessionDay, testutil.WithSessionAttendanceConfirmed(time.Now()))
	testutil.AttendanceRecord(t, e.db, owner.ID, sess.ID, student.ID, monthEnrollment.ID)
	april := e.closeMonth(t, owner.ID, 2026, 4)

	rec = e.do(t, http.MethodPost, previewPath(monthClass.ID), tok, `{"period_id":"`+april.String()+`"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	p = decode[preview](t, rec)
	require.Equal(t, "per_session", p.Model)
	require.Equal(t, "month", p.Period.Kind)
	require.Contains(t, p.Text, "4/2026")
	require.Contains(t, p.Text, "Văn 7")
	require.NotContains(t, p.Text, "Bí Mật")

	rec = e.do(t, http.MethodPost, previewPath(idleClass.ID), tok, `{"period_id":"`+april.String()+`"}`)
	require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())

	rec = e.do(t, http.MethodPost, previewPath(monthClass.ID), tok, `{"period_id":"`+cycle.ID.String()+`"}`)
	require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())

	// A class that has since moved to cycle billing keeps its old month, but
	// a cycle notice cannot be rendered from it.
	require.NoError(t, e.db.Exec(`UPDATE classes SET tuition_model = ?, cycle_session_count = 8,
		cycle_due_days = 7, cycle_remind_at = 2 WHERE id = ?`, classes.TuitionCycle, monthClass.ID).Error)
	rec = e.do(t, http.MethodPost, previewPath(monthClass.ID), tok, `{"period_id":"`+april.String()+`"}`)
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	require.Equal(t, "PERIOD_MODEL_MISMATCH", errCode(t, rec))

	rec = e.do(t, http.MethodPost, previewPath(cycleClass.ID), tok, `{"body":"Lớp {ten_lop} {so_du}"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	p = decode[preview](t, rec)
	require.Empty(t, p.Text, "a draft with an unknown variable renders nothing")
	require.NotEmpty(t, p.Problems)
}
