//go:build integration

package classgroups_test

import (
	"context"
	"encoding/json"
	"errors"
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
	"teka/apps/api/internal/features/audit"
	"teka/apps/api/internal/features/auth"
	"teka/apps/api/internal/features/centers"
	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/classgroups"
	"teka/apps/api/internal/features/notifications"
	"teka/apps/api/internal/features/statements"
	"teka/apps/api/internal/features/teachers"
	"teka/apps/api/internal/features/zalo"
	"teka/apps/api/internal/features/zalo/protocol"
	"teka/apps/api/internal/server"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/events"
	"teka/apps/api/internal/shared/secrets"
	"teka/apps/api/internal/testutil"
)

// testCredKey protects nothing real; it only lets the fixtures seal a link
// the Zalo service can open.
var testCredKey = []byte("classgroups-test-zalo-cred-key-32b")

// sessionUID is what the faked cookie login reports as the account's uid; a
// link whose imei is rejectedIMEI fails that login the way a dead link does.
const (
	sessionUID   = "uid-session-owner"
	rejectedIMEI = "rejected"
)

// zaloGroups is the account's group list as the faked protocol reports it.
// Names are distinctive so a log line carrying one is easy to spot.
var zaloGroups = map[string]protocol.GroupInfo{
	"g-6a":     {GroupID: "g-6a", Name: "Nhóm phụ huynh Toán 6A bí mật", TotalMember: 31, CreatorID: sessionUID},
	"g-7":      {GroupID: "g-7", Name: "Nhóm phụ huynh Văn 7 bí mật", TotalMember: 22},
	"g-shared": {GroupID: "g-shared", Name: "Nhóm liên trung tâm bí mật", TotalMember: 12},
	"g-e2ee":   {GroupID: "g-e2ee", Name: "Nhóm mã hoá bí mật", TotalMember: 4, E2EE: 1},
}

// logSink collects every log line the router and the Zalo service write.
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
	db     *gorm.DB
	router http.Handler
	issuer *auth.TokenIssuer
	cipher *secrets.Cipher
	logs   *logSink
}

// newEnv is the production router on a real database, with Zalo faked at the
// protocol edge and the audit subscriber on a synchronous bus, so a request's
// audit rows exist by the time it returns.
func newEnv(t *testing.T) *env {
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
	zaloSvc := zalo.NewService(zalo.NewRepository(db), cipher, zalo.ServiceOptions{
		Logger: log,
		Relogin: func(_ context.Context, sess *protocol.Session, cred protocol.Credentials) error {
			if cred.IMEI == rejectedIMEI {
				return errors.New("zalo refused the cookie")
			}
			sess.UID = sessionUID
			return nil
		},
		GroupIDs: func(context.Context, *protocol.Session) ([]string, error) {
			return []string{"g-6a", "g-7", "g-shared", "g-e2ee"}, nil
		},
		GroupInfo: func(_ context.Context, _ *protocol.Session, ids []string) (map[string]protocol.GroupInfo, []string, error) {
			out := map[string]protocol.GroupInfo{}
			for _, id := range ids {
				if g, ok := zaloGroups[id]; ok {
					out[id] = g
				}
			}
			return out, nil, nil
		},
		Pace: func(context.Context) {},
	})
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
		db:     db,
		router: server.NewRouter(cfg, log, db, zaloSvc, statementsSvc, notificationsSvc, teachersSvc, centersSvc, authSvc, bus),
		issuer: auth.NewTokenIssuer(cfg.JWT),
		cipher: cipher,
		logs:   logs,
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

// link stores a sealed Zalo link for the teacher as the QR flow would.
func (e *env) link(t *testing.T, teacherID uuid.UUID, uid, imei string) {
	t.Helper()
	sealed, err := e.cipher.Seal([]byte(`{"imei":"` + imei + `","userAgent":"ua"}`))
	require.NoError(t, err)
	name := "Cô Lan"
	require.NoError(t, zalo.NewRepository(e.db).Upsert(context.Background(), &zalo.Account{
		TeacherID:            teacherID,
		EncryptedCredentials: sealed,
		ZaloUID:              &uid,
		DisplayName:          &name,
		Status:               zalo.StatusLinked,
		ConsentVersion:       "2026-08-06",
	}))
}

func groupPath(classID uuid.UUID) string {
	return "/api/v1/classes/" + classID.String() + "/zalo-group"
}

func bindBody(groupID string) string { return `{"group_id":"` + groupID + `"}` }

type errBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Details struct {
			BoundClass struct {
				ID   uuid.UUID `json:"id"`
				Name string    `json:"name"`
			} `json:"bound_class"`
		} `json:"details"`
	} `json:"error"`
}

func decodeErr(t *testing.T, rec *httptest.ResponseRecorder) errBody {
	t.Helper()
	var body errBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), rec.Body.String())
	return body
}

func data(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), rec.Body.String())
	return body.Data
}

func (e *env) bindingRows(t *testing.T, groupID string) []classgroups.Binding {
	t.Helper()
	var rows []classgroups.Binding
	require.NoError(t, e.db.Where("group_id = ?", groupID).Find(&rows).Error)
	return rows
}

// A secretary and an assigned teacher read the bound group's name and when it
// was picked, and nothing else; only the owner lists, binds and unbinds.
func TestOnlyTheOwnerChangesAndStaffReadTheName(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ownerAcct, owner := testutil.Teacher(t, e.db)
	e.link(t, owner.ID, sessionUID, "imei-owner")
	class := testutil.Class(t, e.db, owner.ID, testutil.WithClassName("Toán 6A"))
	secAcct, _ := testutil.Secretary(t, e.db, owner.CenterID)
	teacherAcct, teacher := testutil.Teacher(t, e.db)
	testutil.JoinCenter(t, e.db, teacher.ID, owner.CenterID)
	testutil.StaffAssignment(t, e.db, class, teacher.ID, "tro_giang")
	ownerTok := e.token(t, ownerAcct.ID)

	for _, tok := range []string{e.token(t, secAcct.ID), e.token(t, teacherAcct.ID)} {
		require.Equal(t, http.StatusForbidden, e.do(t, http.MethodGet, groupPath(class.ID)+"/candidates", tok, "").Code)
		require.Equal(t, http.StatusForbidden, e.do(t, http.MethodPut, groupPath(class.ID), tok, bindBody("g-6a")).Code)
		require.Equal(t, http.StatusForbidden, e.do(t, http.MethodDelete, groupPath(class.ID), tok, "").Code)
	}

	rec := e.do(t, http.MethodPut, groupPath(class.ID), ownerTok, bindBody("g-6a"))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	owned := data(t, rec)
	require.Equal(t, "g-6a", owned["group_id"])
	require.Equal(t, classgroups.StateOK, owned["state"])

	staffTok := e.token(t, teacherAcct.ID)
	rec = e.do(t, http.MethodGet, groupPath(class.ID), staffTok, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	staff := data(t, rec)
	require.Len(t, staff, 2, "staff see group_name and picked_at only: %v", staff)
	require.Equal(t, zaloGroups["g-6a"].Name, staff["group_name"])
	require.NotEmpty(t, staff["picked_at"])
}

// The name and uid stored with a binding come from Zalo: the name from the
// group's info, the uid from the live session. A group the account is not in
// is refused, as is an end-to-end encrypted one.
func TestBindStoresWhatZaloReports(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ownerAcct, owner := testutil.Teacher(t, e.db)
	e.link(t, owner.ID, sessionUID, "imei-owner")
	class := testutil.Class(t, e.db, owner.ID)
	tok := e.token(t, ownerAcct.ID)

	rec := e.do(t, http.MethodPut, groupPath(class.ID), tok, bindBody("g-not-a-member"))
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	require.Equal(t, classgroups.CodeGroupNotFound, decodeErr(t, rec).Error.Code)

	rec = e.do(t, http.MethodPut, groupPath(class.ID), tok, bindBody("g-e2ee"))
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	require.Equal(t, classgroups.CodeGroupE2EE, decodeErr(t, rec).Error.Code)

	rec = e.do(t, http.MethodPut, groupPath(class.ID), tok, bindBody("g-7"))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rows := e.bindingRows(t, "g-7")
	require.Len(t, rows, 1)
	require.Equal(t, zaloGroups["g-7"].Name, rows[0].GroupName)
	require.Equal(t, sessionUID, rows[0].ZaloUID)
	require.Equal(t, owner.CenterID, rows[0].CenterID)
	require.NotNil(t, rows[0].PickedBy)
	require.Equal(t, owner.ID, *rows[0].PickedBy)
}

// Within a center a group belongs to one class: a second class is told which
// class holds it, and gets it once that class lets go. Another center binding
// the same group is unaffected.
func TestAGroupBelongsToOneClassPerCenter(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ownerAcct, owner := testutil.Teacher(t, e.db)
	e.link(t, owner.ID, sessionUID, "imei-owner")
	classA := testutil.Class(t, e.db, owner.ID, testutil.WithClassName("Toán 6A"))
	classB := testutil.Class(t, e.db, owner.ID, testutil.WithClassName("Văn 7"))
	tok := e.token(t, ownerAcct.ID)

	require.Equal(t, http.StatusOK, e.do(t, http.MethodPut, groupPath(classA.ID), tok, bindBody("g-shared")).Code)

	rec := e.do(t, http.MethodPut, groupPath(classB.ID), tok, bindBody("g-shared"))
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	body := decodeErr(t, rec)
	require.Equal(t, classgroups.CodeGroupBound, body.Error.Code)
	require.Equal(t, classA.ID, body.Error.Details.BoundClass.ID)
	require.Equal(t, "Toán 6A", body.Error.Details.BoundClass.Name)
	require.Contains(t, body.Error.Message, "Toán 6A")

	rec = e.do(t, http.MethodGet, groupPath(classB.ID)+"/candidates", tok, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var list struct {
		Data classgroups.CandidatesResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &list))
	require.Len(t, list.Data.Groups, 4)
	for _, g := range list.Data.Groups {
		switch g.GroupID {
		case "g-shared":
			require.NotNil(t, g.BoundClass)
			require.Equal(t, classA.ID, g.BoundClass.ID)
		case "g-e2ee":
			require.NotNil(t, g.DisabledReason)
		default:
			require.Nil(t, g.BoundClass, g.GroupID)
			require.Nil(t, g.DisabledReason, g.GroupID)
		}
	}

	require.Equal(t, http.StatusNoContent, e.do(t, http.MethodDelete, groupPath(classA.ID), tok, "").Code)
	require.Equal(t, http.StatusOK, e.do(t, http.MethodPut, groupPath(classB.ID), tok, bindBody("g-shared")).Code)

	otherAcct, other := testutil.Teacher(t, e.db)
	e.link(t, other.ID, sessionUID, "imei-other")
	otherClass := testutil.Class(t, e.db, other.ID)
	rec = e.do(t, http.MethodPut, groupPath(otherClass.ID), e.token(t, otherAcct.ID), bindBody("g-shared"))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Len(t, e.bindingRows(t, "g-shared"), 2, "one binding in each center")
}

// A soft-deleted class does not keep its group forever: binding the group to
// another class releases it.
func TestADeletedClassReleasesItsGroup(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ownerAcct, owner := testutil.Teacher(t, e.db)
	e.link(t, owner.ID, sessionUID, "imei-owner")
	gone := testutil.Class(t, e.db, owner.ID)
	next := testutil.Class(t, e.db, owner.ID)
	tok := e.token(t, ownerAcct.ID)

	require.Equal(t, http.StatusOK, e.do(t, http.MethodPut, groupPath(gone.ID), tok, bindBody("g-6a")).Code)
	require.NoError(t, e.db.Exec("UPDATE classes SET deleted_at = now() WHERE id = ?", gone.ID).Error)

	rec := e.do(t, http.MethodPut, groupPath(next.ID), tok, bindBody("g-6a"))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rows := e.bindingRows(t, "g-6a")
	require.Len(t, rows, 1)
	require.Equal(t, next.ID, rows[0].ClassID)
}

// A bind Zalo refuses changes nothing: a deleted class keeps the group it
// held until a bind of that group succeeds.
func TestAFailedBindLeavesADeletedClassesGroupInPlace(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ownerAcct, owner := testutil.Teacher(t, e.db)
	e.link(t, owner.ID, sessionUID, "imei-owner")
	next := testutil.Class(t, e.db, owner.ID)
	tok := e.token(t, ownerAcct.ID)

	// "g-left" is a group the account is no longer in; "g-e2ee" one it may
	// not bind. Each is held by a deleted class.
	for _, groupID := range []string{"g-left", "g-e2ee"} {
		gone := testutil.Class(t, e.db, owner.ID)
		require.NoError(t, e.db.Exec(
			`INSERT INTO class_zalo_groups (class_id, center_id, group_id, group_name, zalo_uid)
			 VALUES (?, ?, ?, 'Nhóm cũ', ?)`, gone.ID, gone.CenterID, groupID, sessionUID).Error)
		require.NoError(t, e.db.Exec("UPDATE classes SET deleted_at = now() WHERE id = ?", gone.ID).Error)

		rec := e.do(t, http.MethodPut, groupPath(next.ID), tok, bindBody(groupID))
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
		rows := e.bindingRows(t, groupID)
		require.Len(t, rows, 1, groupID)
		require.Equal(t, gone.ID, rows[0].ClassID, groupID)
	}
}

// Two binds of one group racing in one center leave exactly one row; the
// loser is told the group is taken.
func TestConcurrentBindsLeaveOneBinding(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ownerAcct, owner := testutil.Teacher(t, e.db)
	e.link(t, owner.ID, sessionUID, "imei-owner")
	tok := e.token(t, ownerAcct.ID)
	racers := []*classes.Class{testutil.Class(t, e.db, owner.ID), testutil.Class(t, e.db, owner.ID)}
	// Warm the session so both binds race on the database, not on the login.
	require.Equal(t, http.StatusOK, e.do(t, http.MethodGet, groupPath(racers[0].ID)+"/candidates", tok, "").Code)

	codes := make([]int, len(racers))
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i, c := range racers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			codes[i] = e.do(t, http.MethodPut, groupPath(c.ID), tok, bindBody("g-6a")).Code
		}()
	}
	close(start)
	wg.Wait()

	require.ElementsMatch(t, []int{http.StatusOK, http.StatusConflict}, codes)
	require.Len(t, e.bindingRows(t, "g-6a"), 1)
}

// The owner's link decides what the picker can do: no link, a dead link and
// a link to another account each say so.
func TestTheOwnersLinkStateIsReported(t *testing.T) {
	t.Parallel()
	e := newEnv(t)

	unlinkedAcct, unlinked := testutil.Teacher(t, e.db)
	unlinkedClass := testutil.Class(t, e.db, unlinked.ID)
	rec := e.do(t, http.MethodGet, groupPath(unlinkedClass.ID)+"/candidates", e.token(t, unlinkedAcct.ID), "")
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	require.Equal(t, classgroups.CodeZaloNotLinked, decodeErr(t, rec).Error.Code)
	rec = e.do(t, http.MethodGet, groupPath(unlinkedClass.ID), e.token(t, unlinkedAcct.ID), "")
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, classgroups.StateNotLinked, data(t, rec)["state"])

	deadAcct, dead := testutil.Teacher(t, e.db)
	e.link(t, dead.ID, sessionUID, rejectedIMEI)
	deadClass := testutil.Class(t, e.db, dead.ID)
	rec = e.do(t, http.MethodGet, groupPath(deadClass.ID)+"/candidates", e.token(t, deadAcct.ID), "")
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	require.Equal(t, classgroups.CodeZaloLinkExpired, decodeErr(t, rec).Error.Code)

	ownerAcct, owner := testutil.Teacher(t, e.db)
	e.link(t, owner.ID, sessionUID, "imei-owner")
	class := testutil.Class(t, e.db, owner.ID)
	tok := e.token(t, ownerAcct.ID)
	require.Equal(t, http.StatusOK, e.do(t, http.MethodPut, groupPath(class.ID), tok, bindBody("g-6a")).Code)
	e.link(t, owner.ID, "uid-another-account", "imei-owner-2")
	rec = e.do(t, http.MethodGet, groupPath(class.ID), tok, "")
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, classgroups.StateAccountChanged, data(t, rec)["state"])
}

// Each owner gets ten group listings a minute.
func TestCandidatesAreRateLimited(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ownerAcct, owner := testutil.Teacher(t, e.db)
	e.link(t, owner.ID, sessionUID, "imei-owner")
	class := testutil.Class(t, e.db, owner.ID)
	tok := e.token(t, ownerAcct.ID)

	for i := range 10 {
		rec := e.do(t, http.MethodGet, groupPath(class.ID)+"/candidates", tok, "")
		require.Equal(t, http.StatusOK, rec.Code, "call %d: %s", i+1, rec.Body.String())
	}
	rec := e.do(t, http.MethodGet, groupPath(class.ID)+"/candidates", tok, "")
	require.Equal(t, http.StatusTooManyRequests, rec.Code)
	require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
}

// Bind and unbind each leave audit rows on the class carrying group names,
// never group ids; listing leaves none. No log line names a candidate group.
func TestBindingIsAuditedByNameAndCandidatesNeverLogged(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ownerAcct, owner := testutil.Teacher(t, e.db)
	e.link(t, owner.ID, sessionUID, "imei-owner")
	class := testutil.Class(t, e.db, owner.ID)
	tok := e.token(t, ownerAcct.ID)

	require.Equal(t, http.StatusOK, e.do(t, http.MethodGet, groupPath(class.ID)+"/candidates", tok, "").Code)
	require.Equal(t, http.StatusOK, e.do(t, http.MethodPut, groupPath(class.ID), tok, bindBody("g-6a")).Code)
	require.Equal(t, http.StatusOK, e.do(t, http.MethodPut, groupPath(class.ID), tok, bindBody("g-7")).Code)
	require.Equal(t, http.StatusNoContent, e.do(t, http.MethodDelete, groupPath(class.ID), tok, "").Code)

	var rows []audit.Log
	require.NoError(t, e.db.Where("action LIKE 'class.zalo_group.%'").Order("occurred_at, action").Find(&rows).Error)
	named := map[string][]audit.Metadata{}
	for _, r := range rows {
		require.Equal(t, "class", r.EntityType)
		require.Equal(t, class.ID.String(), r.EntityID)
		raw, err := json.Marshal(r.Metadata)
		require.NoError(t, err)
		for id := range zaloGroups {
			require.NotContains(t, string(raw), `"`+id+`"`, "audit metadata carries a group id")
		}
		if _, ok := r.Metadata["after_group_name"]; ok {
			named[r.Action] = append(named[r.Action], r.Metadata)
		}
	}
	require.Equal(t, []audit.Metadata{
		{"before_group_name": "", "after_group_name": zaloGroups["g-6a"].Name},
		{"before_group_name": zaloGroups["g-6a"].Name, "after_group_name": zaloGroups["g-7"].Name},
	}, named["class.zalo_group.bind"])
	require.Equal(t, []audit.Metadata{
		{"before_group_name": zaloGroups["g-7"].Name, "after_group_name": ""},
	}, named["class.zalo_group.unbind"])

	var requestRows int64
	require.NoError(t, e.db.Model(&audit.Log{}).
		Where("action LIKE 'class.zalo_group.%' AND method <> ''").Count(&requestRows).Error)
	require.EqualValues(t, 3, requestRows, "each bind and unbind request is audited")

	logs := e.logs.String()
	require.Contains(t, logs, "classgroups: listed candidate groups")
	for _, g := range zaloGroups {
		require.NotContains(t, logs, g.Name, "a log line names a candidate group")
	}
}
