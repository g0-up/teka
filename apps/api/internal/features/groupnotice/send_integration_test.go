//go:build integration

package groupnotice_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/attendance"
	"teka/apps/api/internal/features/audit"
	"teka/apps/api/internal/features/billing"
	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/classgroups"
	"teka/apps/api/internal/features/classstaff"
	"teka/apps/api/internal/features/enrollments"
	"teka/apps/api/internal/features/groupnotice"
	"teka/apps/api/internal/features/notifications"
	"teka/apps/api/internal/features/sessions"
	"teka/apps/api/internal/features/teachers"
	"teka/apps/api/internal/features/zalo"
	"teka/apps/api/internal/features/zalo/protocol"
	"teka/apps/api/internal/testutil"
)

const (
	ownerUID = "uid-owner"
	// boundGroupName is distinctive so a log line carrying it is easy to spot.
	boundGroupName = "Nhóm phụ huynh lớp bí mật"
)

// sentToGroup is one call that reached the faked group send.
type sentToGroup struct {
	GroupID  string
	Text     string
	Mentions []protocol.Mention
}

// fakeZalo is the owner's Zalo account at the protocol edge: the session
// uid a relogin reports, the groups the pre-flight reads, and the group and
// direct sends.
type fakeZalo struct {
	mu          sync.Mutex
	uid         string
	reloginWait time.Duration
	groups      map[string]protocol.GroupInfo
	missing     map[string]bool
	removed     []string
	groupSend   func(ctx context.Context) (string, error)
	groupSent   []sentToGroup
	dmEntered   chan struct{}
	dmRelease   chan struct{}
}

func newFakeZalo() *fakeZalo {
	return &fakeZalo{uid: ownerUID, groups: map[string]protocol.GroupInfo{}, missing: map[string]bool{}}
}

func (f *fakeZalo) options() zalo.ServiceOptions {
	return zalo.ServiceOptions{
		Relogin: func(ctx context.Context, sess *protocol.Session, _ protocol.Credentials) error {
			f.mu.Lock()
			wait, uid := f.reloginWait, f.uid
			f.mu.Unlock()
			select {
			case <-time.After(wait):
			case <-ctx.Done():
				return ctx.Err()
			}
			sess.UID = uid
			return nil
		},
		GroupInfo: func(_ context.Context, _ *protocol.Session, ids []string) (map[string]protocol.GroupInfo, []string, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			out := map[string]protocol.GroupInfo{}
			for _, id := range ids {
				if f.missing[id] || slices.Contains(f.removed, id) {
					continue
				}
				if g, ok := f.groups[id]; ok {
					out[id] = g
					continue
				}
				// Unless a test says otherwise, the owner created the group.
				out[id] = protocol.GroupInfo{GroupID: id, Name: boundGroupName, TotalMember: 30, CreatorID: ownerUID}
			}
			return out, f.removed, nil
		},
		SendGroup: func(ctx context.Context, _ *protocol.Session, groupID, text string, mentions []protocol.Mention) (string, error) {
			f.mu.Lock()
			f.groupSent = append(f.groupSent, sentToGroup{groupID, text, mentions})
			hook := f.groupSend
			f.mu.Unlock()
			if hook != nil {
				return hook(ctx)
			}
			return "zalo-msg-1", nil
		},
		Send: func(context.Context, *protocol.Session, string, string) (string, error) {
			f.mu.Lock()
			entered, release := f.dmEntered, f.dmRelease
			f.mu.Unlock()
			if entered != nil {
				entered <- struct{}{}
				<-release
			}
			return "dm-1", nil
		},
		Pace: func(context.Context) {},
	}
}

func (f *fakeZalo) set(fn func(f *fakeZalo)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

func (f *fakeZalo) sent() []sentToGroup {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]sentToGroup(nil), f.groupSent...)
}

// sendEnv is the production router with Zalo faked and an owner whose cycle
// class has an issued invoice and a bound group.
type sendEnv struct {
	*env
	zalo    *fakeZalo
	ownerID uuid.UUID
	center  uuid.UUID
	tok     string
	class   *classes.Class
	cycleID uuid.UUID
	groupID string
}

func newSendEnv(t *testing.T) *sendEnv {
	t.Helper()
	fz := newFakeZalo()
	e := newEnvWithZalo(t, fz.options())
	acct, owner := testutil.Teacher(t, e.db)
	se := &sendEnv{env: e, zalo: fz, ownerID: owner.ID, center: owner.CenterID, tok: e.token(t, acct.ID)}
	se.link(t, owner.ID, ownerUID)
	se.class, se.cycleID = se.issuedCycleClass(t, "Tiếng Anh bí mật")
	se.groupID = se.bind(t, se.class.ID, ownerUID)
	return se
}

// issuedCycleClass seeds a cycle class of the owner with one issued invoice
// for its first cycle.
func (e *sendEnv) issuedCycleClass(t *testing.T, name string) (*classes.Class, uuid.UUID) {
	t.Helper()
	start := time.Date(2026, time.April, 1, 0, 0, 0, 0, time.UTC)
	class := testutil.Class(t, e.db, e.ownerID, testutil.WithClassName(name), testutil.WithClassStartDate(start),
		testutil.WithClassUnitPrice(200_000), testutil.WithClassCycleTuition(8, 7, 2))
	testutil.Schedule(t, e.db, class, int16(time.Monday), "18:00")
	contact := testutil.Contact(t, e.db, e.ownerID)
	student := testutil.Student(t, e.db, e.ownerID, contact.ID)
	enrollment := testutil.Enrollment(t, e.db, e.ownerID, student.ID, class.ID, start)
	cycle := testutil.Cycle(t, e.db, class.ID, 1, start)
	testutil.CycleInvoice(t, e.db, cycle, enrollment, billing.InvoiceIssued)
	return class, cycle.ID
}

// link stores a sealed Zalo link for the teacher as the QR flow would.
func (e *sendEnv) link(t *testing.T, teacherID uuid.UUID, uid string) {
	t.Helper()
	sealed, err := e.cipher.Seal([]byte(`{"imei":"imei-1","userAgent":"ua"}`))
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

// bind binds the class to a group of its own, since a center binds a group
// to one class only, and returns the group id.
func (e *sendEnv) bind(t *testing.T, classID uuid.UUID, uid string) string {
	t.Helper()
	groupID := "g-" + classID.String()
	require.NoError(t, e.db.Create(&classgroups.Binding{
		ClassID: classID, CenterID: e.center, GroupID: groupID, GroupName: boundGroupName,
		ZaloUID: uid, PickedBy: &e.ownerID, PickedAt: time.Now(),
	}).Error)
	return groupID
}

func (e *sendEnv) send(t *testing.T, classID, periodID uuid.UUID, resend bool) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(map[string]any{"period_id": periodID, "resend": resend})
	require.NoError(t, err)
	return e.do(t, http.MethodPost, sendsPath(classID), e.tok, string(body))
}

func (e *sendEnv) manual(t *testing.T, classID, periodID uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	return e.do(t, http.MethodPost, sendsPath(classID)+"/manual", e.tok, `{"period_id":"`+periodID.String()+`"}`)
}

func (e *sendEnv) rows(t *testing.T, classID uuid.UUID) []groupnotice.SendRecord {
	t.Helper()
	var rows []groupnotice.SendRecord
	require.NoError(t, e.db.Where("class_id = ?", classID).Order("created_at").Find(&rows).Error)
	return rows
}

func (e *sendEnv) accountStatus(t *testing.T) string {
	t.Helper()
	var status string
	require.NoError(t, e.db.Table("zalo_accounts").Select("status").Where("teacher_id = ?", e.ownerID).Take(&status).Error)
	return status
}

func sendsPath(classID uuid.UUID) string {
	return "/api/v1/classes/" + classID.String() + "/group-notices"
}

type noticeRecord struct {
	ID           uuid.UUID  `json:"id"`
	PeriodID     uuid.UUID  `json:"period_id"`
	NoticeKey    string     `json:"notice_key"`
	Channel      string     `json:"channel"`
	Status       string     `json:"status"`
	ErrorCode    *string    `json:"error_code"`
	GroupName    string     `json:"group_name"`
	RenderedText string     `json:"rendered_text"`
	SentBy       *uuid.UUID `json:"sent_by"`
	SentByName   *string    `json:"sent_by_name"`
	FinishedAt   *time.Time `json:"finished_at"`
}

type sendFailure struct {
	Code    string `json:"code"`
	Details struct {
		RenderedText string  `json:"rendered_text"`
		RecordID     *string `json:"record_id"`
		PreviousAt   *string `json:"previous_at"`
		Units        *int    `json:"units"`
		MaxUnits     *int    `json:"max_units"`
	} `json:"details"`
}

func failureOf(t *testing.T, rec *httptest.ResponseRecorder) sendFailure {
	t.Helper()
	var env struct {
		Error sendFailure `json:"error"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env), rec.Body.String())
	return env.Error
}

func requireFailure(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) sendFailure {
	t.Helper()
	require.Equal(t, status, rec.Code, rec.Body.String())
	f := failureOf(t, rec)
	require.Equal(t, code, f.Code, rec.Body.String())
	return f
}

// A send goes to the stored group with one mention per template @All at the
// renderer's offsets, and is recorded sent with Zalo's message id.
func TestSendGoesToTheBoundGroupAndIsRecorded(t *testing.T) {
	t.Parallel()
	e := newSendEnv(t)

	preview := e.do(t, http.MethodPost, previewPath(e.class.ID), e.tok, `{"period_id":"`+e.cycleID.String()+`"}`)
	require.Equal(t, http.StatusOK, preview.Code, preview.Body.String())
	text := decode[struct {
		Text string `json:"text"`
	}](t, preview).Text

	rec := e.send(t, e.class.ID, e.cycleID, false)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	got := decode[noticeRecord](t, rec)
	require.Equal(t, "sent", got.Status)
	require.Equal(t, "zalo_group", got.Channel)
	require.Equal(t, "cycle:"+e.cycleID.String(), got.NoticeKey)
	require.Equal(t, text, got.RenderedText)
	require.Equal(t, boundGroupName, got.GroupName)
	require.NotNil(t, got.SentByName)
	require.NotNil(t, got.FinishedAt)

	sent := e.zalo.sent()
	require.Len(t, sent, 1)
	require.Equal(t, e.groupID, sent[0].GroupID)
	require.Equal(t, text, sent[0].Text)
	want := protocol.MentionAllIn(text)
	require.NotEmpty(t, want)
	require.Equal(t, want, sent[0].Mentions)

	rows := e.rows(t, e.class.ID)
	require.Len(t, rows, 1)
	require.Equal(t, "sent", rows[0].Status)
	require.Equal(t, "zalo-msg-1", *rows[0].ProviderMsgID)
	require.Equal(t, ownerUID, *rows[0].ZaloUID)

	hist := e.do(t, http.MethodGet, sendsPath(e.class.ID)+"?period_id="+e.cycleID.String(), e.tok, "")
	require.Equal(t, http.StatusOK, hist.Code, hist.Body.String())
	h := decode[struct {
		NoticeKey string         `json:"notice_key"`
		Records   []noticeRecord `json:"records"`
	}](t, hist)
	require.Equal(t, got.NoticeKey, h.NoticeKey)
	require.Len(t, h.Records, 1)
	require.Equal(t, got.ID, h.Records[0].ID)
}

// Only a send Zalo cannot have received is failed; anything after the write
// that is not a proven rejection is unknown, and asks before sending again.
func TestSendOutcomesFollowWhatIsProven(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		err    error
		status string
		code   string
	}{
		{"not sent", protocol.ErrNotSent, "failed", "ZALO_NOT_DELIVERED"},
		{"connection dropped after the write", io.ErrUnexpectedEOF, "unknown", "OUTCOME_UNKNOWN"},
		{"a code nobody proved", &protocol.APIError{Op: "group send", Code: 114}, "unknown", "OUTCOME_UNKNOWN"},
		{"deadline after the write", context.DeadlineExceeded, "unknown", "OUTCOME_UNKNOWN"},
	}
	e := newSendEnv(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			class, cycleID := e.issuedCycleClass(t, "Lớp "+c.name)
			e.bind(t, class.ID, ownerUID)
			e.zalo.set(func(f *fakeZalo) {
				f.groupSend = func(context.Context) (string, error) { return "", c.err }
			})
			f := requireFailure(t, e.send(t, class.ID, cycleID, false), http.StatusConflict, c.code)
			require.NotEmpty(t, f.Details.RenderedText)
			require.NotNil(t, f.Details.RecordID)

			rows := e.rows(t, class.ID)
			require.Len(t, rows, 1)
			require.Equal(t, c.status, rows[0].Status)
			require.Equal(t, rows[0].ID.String(), *f.Details.RecordID)
			if c.status == "failed" {
				require.Equal(t, c.code, *rows[0].ErrorCode)
			} else {
				require.Nil(t, rows[0].ErrorCode)
			}

			e.zalo.set(func(f *fakeZalo) { f.groupSend = nil })
			again := e.send(t, class.ID, cycleID, false)
			if c.status == "unknown" {
				requireFailure(t, again, http.StatusConflict, "OUTCOME_UNKNOWN")
			} else {
				require.Equal(t, http.StatusCreated, again.Code, again.Body.String())
			}
		})
	}
}

// Zalo's not-logged-in code during the send marks the link expired.
func TestSendRejectedAsLoggedOutExpiresTheLink(t *testing.T) {
	t.Parallel()
	e := newSendEnv(t)
	e.zalo.set(func(f *fakeZalo) {
		f.groupSend = func(context.Context) (string, error) {
			return "", &protocol.APIError{Op: "group send", Code: protocol.ErrCodeNotLoggedIn}
		}
	})
	requireFailure(t, e.send(t, e.class.ID, e.cycleID, false), http.StatusConflict, "ZALO_LINK_EXPIRED")
	rows := e.rows(t, e.class.ID)
	require.Len(t, rows, 1)
	require.Equal(t, "failed", rows[0].Status)
	require.Equal(t, "ZALO_LINK_EXPIRED", *rows[0].ErrorCode)
	require.Equal(t, zalo.StatusExpired, e.accountStatus(t))
}

// The pre-flight refuses a group the send cannot reach without sending, and
// records the refusal.
func TestPreflightRefusesWithoutSending(t *testing.T) {
	t.Parallel()
	member := protocol.GroupInfo{Name: boundGroupName, TotalMember: 30, CreatorID: "uid-someone"}
	e2ee, locked, wide := member, member, member
	e2ee.CreatorID, e2ee.E2EE = ownerUID, 1
	locked.Setting.LockSendMsg = 1
	wide.Visibility = 1
	cases := []struct {
		name    string
		group   *protocol.GroupInfo
		removed bool
		code    string
	}{
		{"e2ee", &e2ee, false, "GROUP_E2EE"},
		{"removed", nil, true, "GROUP_UNAVAILABLE"},
		{"no longer listed", nil, false, "GROUP_UNAVAILABLE"},
		{"locked for a member", &locked, false, "GROUP_LOCKED"},
		{"@All not allowed for a member", &wide, false, "MENTION_NOT_ALLOWED"},
	}
	e := newSendEnv(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			class, cycleID := e.issuedCycleClass(t, "Lớp "+c.name)
			groupID := e.bind(t, class.ID, ownerUID)
			e.zalo.set(func(f *fakeZalo) {
				switch {
				case c.group != nil:
					g := *c.group
					g.GroupID = groupID
					f.groups[groupID] = g
				case c.removed:
					f.removed = append(f.removed, groupID)
				default:
					f.missing[groupID] = true
				}
			})
			f := requireFailure(t, e.send(t, class.ID, cycleID, false), http.StatusConflict, c.code)
			require.NotEmpty(t, f.Details.RenderedText)
			require.Empty(t, e.zalo.sent())
			rows := e.rows(t, class.ID)
			require.Len(t, rows, 1)
			require.Equal(t, "failed", rows[0].Status)
			require.Equal(t, c.code, *rows[0].ErrorCode)
		})
	}
}

// A group bound under another Zalo account is not sent to.
func TestSendRefusesAnotherZaloAccount(t *testing.T) {
	t.Parallel()
	e := newSendEnv(t)
	e.zalo.set(func(f *fakeZalo) { f.uid = "uid-new-account" })
	requireFailure(t, e.send(t, e.class.ID, e.cycleID, false), http.StatusConflict, "ZALO_ACCOUNT_CHANGED")
	require.Empty(t, e.zalo.sent())
	rows := e.rows(t, e.class.ID)
	require.Len(t, rows, 1)
	require.Equal(t, "failed", rows[0].Status)
	require.Equal(t, "ZALO_ACCOUNT_CHANGED", *rows[0].ErrorCode)
}

// Each refusal before the slot sends nothing and records nothing.
func TestRefusalsBeforeSendingRecordNothing(t *testing.T) {
	t.Parallel()
	e := newSendEnv(t)

	unbound, unboundCycle := e.issuedCycleClass(t, "Lớp chưa gắn nhóm")
	requireFailure(t, e.send(t, unbound.ID, unboundCycle, false), http.StatusConflict, "GROUP_NOT_BOUND")

	start := time.Date(2026, time.April, 1, 0, 0, 0, 0, time.UTC)
	draft := testutil.Class(t, e.db, e.ownerID, testutil.WithClassStartDate(start), testutil.WithClassCycleTuition(8, 7, 2))
	draftCycle := testutil.Cycle(t, e.db, draft.ID, 1, start)
	e.bind(t, draft.ID, ownerUID)
	requireFailure(t, e.send(t, draft.ID, draftCycle.ID, false), http.StatusConflict, "NOTHING_ISSUED")

	// The template fits; its text does not once the long class name fills
	// each placeholder.
	long, longCycle := e.issuedCycleClass(t, strings.Repeat("Lớp ", 25))
	e.bind(t, long.ID, ownerUID)
	rec := e.do(t, http.MethodPut, classPath(long.ID), e.tok, bodyJSON(t, strings.Repeat("{ten_lop}\n", 30)))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	f := requireFailure(t, e.send(t, long.ID, longCycle, false), http.StatusUnprocessableEntity, "NOTICE_TOO_LONG")
	require.Contains(t, f.Details.RenderedText, "Lớp Lớp")
	require.Equal(t, groupnotice.MaxNoticeUnits, *f.Details.MaxUnits)
	require.Greater(t, *f.Details.Units, groupnotice.MaxNoticeUnits)

	require.Empty(t, e.zalo.sent())
	var count int64
	require.NoError(t, e.db.Model(&groupnotice.SendRecord{}).Count(&count).Error)
	require.Zero(t, count)
}

// A month is announced only once it is closed.
func TestAMonthIsSentOnlyOnceClosed(t *testing.T) {
	t.Parallel()
	e := newSendEnv(t)
	class, _, billingSvc := e.monthClass(t)
	sc := testutil.ScopeFor(t, e.db, e.ownerID)
	april, err := billingSvc.EnsurePeriod(context.Background(), sc, 2026, 4)
	require.NoError(t, err)
	_, err = billingSvc.Draft(context.Background(), sc, april.ID)
	require.NoError(t, err)

	requireFailure(t, e.send(t, class.ID, april.ID, false), http.StatusConflict, "MONTH_NOT_CLOSED")
	requireFailure(t, e.manual(t, class.ID, april.ID), http.StatusConflict, "MONTH_NOT_CLOSED")
	require.Empty(t, e.zalo.sent())

	_, err = billingSvc.Close(context.Background(), sc, april.ID)
	require.NoError(t, err)
	rec := e.send(t, class.ID, april.ID, false)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	require.Equal(t, "month:2026-04", decode[noticeRecord](t, rec).NoticeKey)
}

// Two teacher periods of one month carry one notice: after it went out from
// one, the other asks before sending it again.
func TestTwoTeacherPeriodsOfAMonthShareTheNotice(t *testing.T) {
	t.Parallel()
	e := newSendEnv(t)
	class, classesSvc, billingSvc := e.monthClass(t)
	ctx := context.Background()
	ownerScope := testutil.ScopeFor(t, e.db, e.ownerID)
	_, successor := testutil.Teacher(t, e.db)
	testutil.JoinCenter(t, e.db, successor.ID, e.center)
	successorScope := testutil.ScopeFor(t, e.db, successor.ID)
	require.NoError(t, classesSvc.ReassignTeacher(ctx, ownerScope, class.ID, successor.ID))
	e.attend(t, successor.ID, class.ID, time.Date(2026, time.April, 16, 0, 0, 0, 0, time.UTC))

	ownerApril, err := billingSvc.EnsurePeriod(ctx, ownerScope, 2026, 4)
	require.NoError(t, err)
	_, err = billingSvc.Close(ctx, ownerScope, ownerApril.ID)
	require.NoError(t, err)
	successorApril, err := billingSvc.EnsurePeriod(ctx, successorScope, 2026, 4)
	require.NoError(t, err)
	_, err = billingSvc.Close(ctx, successorScope, successorApril.ID)
	require.NoError(t, err)

	rec := e.send(t, class.ID, ownerApril.ID, false)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	f := requireFailure(t, e.send(t, class.ID, successorApril.ID, false), http.StatusConflict, "ALREADY_SENT")
	require.NotNil(t, f.Details.PreviousAt)
	require.Len(t, e.zalo.sent(), 1)

	hist := e.do(t, http.MethodGet, sendsPath(class.ID)+"?period_id="+successorApril.ID.String(), e.tok, "")
	require.Equal(t, http.StatusOK, hist.Code, hist.Body.String())
	require.Len(t, decode[struct {
		Records []noticeRecord `json:"records"`
	}](t, hist).Records, 1)
}

// monthClass seeds a per-session class of the owner bound to g-other, with
// one attended session in April 2026.
func (e *sendEnv) monthClass(t *testing.T) (*classes.Class, *classes.Service, *billing.Service) {
	t.Helper()
	start := time.Date(2026, time.April, 1, 0, 0, 0, 0, time.UTC)
	class := testutil.Class(t, e.db, e.ownerID, testutil.WithClassName("Văn 7"), testutil.WithClassStartDate(start))
	testutil.Schedule(t, e.db, class, int16(time.Thursday), "18:00")
	e.attend(t, e.ownerID, class.ID, time.Date(2026, time.April, 2, 0, 0, 0, 0, time.UTC))
	e.bind(t, class.ID, ownerUID)

	txMgr := database.NewTxManager(e.db)
	classesSvc := classes.NewService(classes.NewRepository(e.db), txMgr, classstaff.NewRepository(e.db))
	teachersSvc := teachers.NewService(teachers.NewRepository(e.db))
	enrollmentsSvc := enrollments.NewService(enrollments.NewRepository(e.db), nil)
	sessionsSvc := sessions.NewService(sessions.NewRepository(e.db), classesSvc, teachersSvc, enrollmentsSvc)
	attendanceSvc := attendance.NewService(attendance.NewRepository(e.db), enrollmentsSvc, sessionsSvc, txMgr)
	billingSvc := billing.NewService(billing.NewRepository(e.db, attendanceSvc), txMgr, sessionsSvc, enrollmentsSvc)
	return class, classesSvc, billingSvc
}

func (e *sendEnv) attend(t *testing.T, teacherID, classID uuid.UUID, on time.Time) {
	t.Helper()
	contact := testutil.Contact(t, e.db, teacherID)
	student := testutil.Student(t, e.db, teacherID, contact.ID)
	enrollment := testutil.Enrollment(t, e.db, teacherID, student.ID, classID, time.Date(2026, time.April, 1, 0, 0, 0, 0, time.UTC))
	sess := testutil.Session(t, e.db, teacherID, classID, on, testutil.WithSessionAttendanceConfirmed(time.Now()))
	testutil.AttendanceRecord(t, e.db, teacherID, sess.ID, student.ID, enrollment.ID)
}

// A cold session that takes longer than the warm budget to restore answers
// ZALO_SLOW_TRY_AGAIN before anything is recorded; the next try finds the
// session warm and sends.
func TestASlowSessionRestoreAsksToTryAgain(t *testing.T) {
	t.Parallel()
	e := newSendEnv(t)
	e.zalo.set(func(f *fakeZalo) { f.reloginWait = 6 * time.Second })

	rec := e.send(t, e.class.ID, e.cycleID, false)
	require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
	require.Equal(t, "ZALO_SLOW_TRY_AGAIN", errCode(t, rec))
	require.Empty(t, e.rows(t, e.class.ID))
	require.Empty(t, e.zalo.sent())

	rec = e.send(t, e.class.ID, e.cycleID, false)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
}

// A notice that went out, or may have, is sent again only when confirmed.
func TestSendingAgainNeedsConfirmation(t *testing.T) {
	t.Parallel()
	e := newSendEnv(t)
	require.Equal(t, http.StatusCreated, e.send(t, e.class.ID, e.cycleID, false).Code)
	f := requireFailure(t, e.send(t, e.class.ID, e.cycleID, false), http.StatusConflict, "ALREADY_SENT")
	require.NotNil(t, f.Details.PreviousAt)
	require.NotEmpty(t, f.Details.RenderedText)
	require.Len(t, e.zalo.sent(), 1)

	e.zalo.set(func(f *fakeZalo) {
		f.groupSend = func(context.Context) (string, error) { return "", io.ErrUnexpectedEOF }
	})
	requireFailure(t, e.send(t, e.class.ID, e.cycleID, true), http.StatusConflict, "OUTCOME_UNKNOWN")
	e.zalo.set(func(f *fakeZalo) { f.groupSend = nil })
	requireFailure(t, e.send(t, e.class.ID, e.cycleID, false), http.StatusConflict, "OUTCOME_UNKNOWN")
	require.Len(t, e.zalo.sent(), 2)

	require.Equal(t, http.StatusCreated, e.send(t, e.class.ID, e.cycleID, true).Code)
	require.Len(t, e.zalo.sent(), 3)
}

// The owner's record of a manual send answers an unknown outcome.
func TestAManualRecordAnswersAnUnknownSend(t *testing.T) {
	t.Parallel()
	e := newSendEnv(t)
	e.zalo.set(func(f *fakeZalo) {
		f.groupSend = func(context.Context) (string, error) { return "", io.ErrUnexpectedEOF }
	})
	requireFailure(t, e.send(t, e.class.ID, e.cycleID, false), http.StatusConflict, "OUTCOME_UNKNOWN")

	rec := e.manual(t, e.class.ID, e.cycleID)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	got := decode[noticeRecord](t, rec)
	require.Equal(t, "zalo_manual", got.Channel)
	require.Equal(t, "sent", got.Status)

	requireFailure(t, e.send(t, e.class.ID, e.cycleID, false), http.StatusConflict, "ALREADY_SENT")
	require.Len(t, e.zalo.sent(), 1)
}

// A direct-message run and a group send share the owner's Zalo slot, and
// each refusal names its holder. One class and notice is sent once.
func TestTheZaloSlotIsSharedWithDirectMessages(t *testing.T) {
	t.Parallel()
	e := newSendEnv(t)
	ctx := context.Background()
	sc := testutil.ScopeFor(t, e.db, e.ownerID)

	// A direct-message run of the owner's closed month, held mid-send.
	monthClass, _, billingSvc := e.monthClass(t)
	april, err := billingSvc.EnsurePeriod(ctx, sc, 2026, 4)
	require.NoError(t, err)
	_, err = billingSvc.Close(ctx, sc, april.ID)
	require.NoError(t, err)
	require.NoError(t, e.db.Exec(`UPDATE contacts SET zalo_user_id = left(replace(id::text, '-', ''), 32), zalo_name = 'PH'
		WHERE teacher_id = ?`, e.ownerID).Error)
	entered, release := make(chan struct{}), make(chan struct{})
	e.zalo.set(func(f *fakeZalo) { f.dmEntered, f.dmRelease = entered, release })
	run, err := e.notifications.BulkSend(ctx, sc, april.ID, notifications.BulkSendRequest{
		Purpose: "statement", Channel: notifications.ChannelZaloPersonal,
	})
	require.NoError(t, err)
	require.NotNil(t, run.RunID)
	<-entered

	f := requireFailure(t, e.send(t, e.class.ID, e.cycleID, false), http.StatusConflict, "ZALO_BUSY_DM_RUN")
	require.NotEmpty(t, f.Details.RenderedText)
	require.Empty(t, e.rows(t, e.class.ID))
	close(release)
	e.zalo.set(func(f *fakeZalo) { f.dmEntered, f.dmRelease = nil, nil })
	require.Eventually(t, func() bool {
		return e.send(t, monthClass.ID, april.ID, false).Code == http.StatusCreated
	}, 10*time.Second, 20*time.Millisecond, "the slot is free once the run ends")

	// A group send held mid-send.
	inSend, letGo := make(chan struct{}), make(chan struct{})
	e.zalo.set(func(f *fakeZalo) {
		f.groupSend = func(context.Context) (string, error) {
			inSend <- struct{}{}
			<-letGo
			return "zalo-msg-2", nil
		}
	})
	first := make(chan *httptest.ResponseRecorder)
	go func() { first <- e.send(t, e.class.ID, e.cycleID, false) }()
	<-inSend

	requireFailure(t, e.send(t, e.class.ID, e.cycleID, false), http.StatusConflict, "SEND_IN_PROGRESS")
	other, otherCycle := e.issuedCycleClass(t, "Lớp khác")
	e.bind(t, other.ID, ownerUID)
	requireFailure(t, e.send(t, other.ID, otherCycle, false), http.StatusConflict, "ZALO_BUSY_GROUP")

	close(letGo)
	require.Equal(t, http.StatusCreated, (<-first).Code)
	e.zalo.set(func(f *fakeZalo) { f.groupSend = nil })
	require.Len(t, e.rows(t, e.class.ID), 1)
}

// Two sends of one notice racing end with one send.
func TestConcurrentSendsOfOneNoticeSendOnce(t *testing.T) {
	t.Parallel()
	e := newSendEnv(t)
	var wg sync.WaitGroup
	codes := make([]int, 2)
	errs := make([]string, 2)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := e.send(t, e.class.ID, e.cycleID, false)
			codes[i] = rec.Code
			if rec.Code != http.StatusCreated {
				errs[i] = errCode(t, rec)
			}
		}()
	}
	wg.Wait()
	require.Len(t, e.zalo.sent(), 1)
	require.Len(t, e.rows(t, e.class.ID), 1)
	require.ElementsMatch(t, []int{http.StatusCreated, http.StatusConflict}, codes)
	refused := errs[0] + errs[1]
	require.Contains(t, []string{"SEND_IN_PROGRESS", "ZALO_BUSY_GROUP", "ALREADY_SENT"}, refused)

	// The partial unique index stops a second sending row on its own.
	repo := groupnotice.NewSendRepository(e.db)
	sc := testutil.ScopeFor(t, e.db, e.ownerID)
	insert := func() error {
		return repo.Insert(context.Background(), sc, &groupnotice.SendRecord{
			ID: uuid.New(), ClassID: e.class.ID, BillingPeriodID: e.cycleID, NoticeKey: "cycle:" + e.cycleID.String(),
			GroupID: "g-class", GroupName: boundGroupName, Channel: groupnotice.ChannelZaloGroup,
			Status: groupnotice.StatusSending, TemplateBody: "x", RenderedText: "x",
		})
	}
	require.NoError(t, insert())
	require.ErrorIs(t, insert(), groupnotice.ErrSendInProgress)
}

// The outcome is recorded even when the request is gone by the time Zalo
// answers.
func TestACancelledRequestStillRecordsTheOutcome(t *testing.T) {
	t.Parallel()
	e := newSendEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	e.zalo.set(func(f *fakeZalo) {
		f.groupSend = func(context.Context) (string, error) {
			cancel()
			return "zalo-msg-late", nil
		}
	})
	req := httptest.NewRequest(http.MethodPost, sendsPath(e.class.ID),
		strings.NewReader(`{"period_id":"`+e.cycleID.String()+`"}`)).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+e.tok)
	e.router.ServeHTTP(httptest.NewRecorder(), req)

	rows := e.rows(t, e.class.ID)
	require.Len(t, rows, 1)
	require.Equal(t, "sent", rows[0].Status)
	require.Equal(t, "zalo-msg-late", *rows[0].ProviderMsgID)
}

// At boot every sending row is unknown; while running, only a row older
// than the stale age is.
func TestReconcileCallsAbandonedSendsUnknown(t *testing.T) {
	t.Parallel()
	e := newSendEnv(t)
	ctx := context.Background()
	key := "cycle:" + e.cycleID.String()
	seed := func(classID uuid.UUID, age time.Duration) uuid.UUID {
		id := uuid.New()
		require.NoError(t, e.db.Exec(`INSERT INTO class_group_notices
			(id, center_id, class_id, billing_period_id, notice_key, group_id, group_name, channel, status,
			 template_body, rendered_text, created_at)
			VALUES (?, ?, ?, ?, ?, 'g-class', ?, 'zalo_group', 'sending', 'x', 'x', now() - make_interval(secs => ?))`,
			id, e.center, classID, e.cycleID, key, boundGroupName, age.Seconds()).Error)
		return id
	}
	statusOf := func(id uuid.UUID) string {
		var s string
		require.NoError(t, e.db.Table("class_group_notices").Select("status").Where("id = ?", id).Take(&s).Error)
		return s
	}

	old := seed(e.class.ID, 61*time.Second)
	repo := groupnotice.NewSendRepository(e.db)
	sc := testutil.ScopeFor(t, e.db, e.ownerID)
	n, err := repo.MarkStale(ctx, sc, e.class.ID, key, 60*time.Second)
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	require.Equal(t, "unknown", statusOf(old))

	fresh := seed(e.class.ID, 5*time.Second)
	requireFailure(t, e.send(t, e.class.ID, e.cycleID, true), http.StatusConflict, "SEND_IN_PROGRESS")
	require.Equal(t, "sending", statusOf(fresh))

	require.NoError(t, groupnotice.ReconcileAbandoned(ctx, repo, nil))
	require.Equal(t, "unknown", statusOf(fresh))
	requireFailure(t, e.send(t, e.class.ID, e.cycleID, false), http.StatusConflict, "OUTCOME_UNKNOWN")
	require.Empty(t, e.zalo.sent())
}

// A secretary and the class's own teacher reach none of the three routes.
func TestOnlyTheOwnerSendsGroupNotices(t *testing.T) {
	t.Parallel()
	e := newSendEnv(t)
	secAcct, _ := testutil.Secretary(t, e.db, e.center)
	teacherAcct, teacher := testutil.Teacher(t, e.db)
	testutil.JoinCenter(t, e.db, teacher.ID, e.center)
	testutil.StaffAssignment(t, e.db, e.class, teacher.ID, "tro_giang")

	body := `{"period_id":"` + e.cycleID.String() + `"}`
	for _, tok := range []string{e.token(t, secAcct.ID), e.token(t, teacherAcct.ID)} {
		for _, call := range []struct{ method, path, body string }{
			{http.MethodPost, sendsPath(e.class.ID), body},
			{http.MethodPost, sendsPath(e.class.ID) + "/manual", body},
			{http.MethodGet, sendsPath(e.class.ID) + "?period_id=" + e.cycleID.String(), ""},
		} {
			rec := e.do(t, call.method, call.path, tok, call.body)
			require.Equal(t, http.StatusForbidden, rec.Code, "%s %s: %s", call.method, call.path, rec.Body.String())
		}
	}
	require.Empty(t, e.zalo.sent())
	require.Empty(t, e.rows(t, e.class.ID))
}

// Sending is budgeted per teacher: the eleventh send in a minute is refused.
func TestSendsAreRateLimited(t *testing.T) {
	t.Parallel()
	e := newSendEnv(t)
	unbound, unboundCycle := e.issuedCycleClass(t, "Lớp chưa gắn nhóm")
	for i := 0; i < 10; i++ {
		requireFailure(t, e.send(t, unbound.ID, unboundCycle, false), http.StatusConflict, "GROUP_NOT_BOUND")
	}
	rec := e.send(t, unbound.ID, unboundCycle, false)
	require.Equal(t, http.StatusTooManyRequests, rec.Code, rec.Body.String())
}

// Every send and manual record leaves an audit row with its outcome, and
// neither the text nor the group name reaches the logs.
func TestSendsAreAuditedAndNeverLogTheText(t *testing.T) {
	t.Parallel()
	e := newSendEnv(t)
	require.Equal(t, http.StatusCreated, e.send(t, e.class.ID, e.cycleID, false).Code)
	e.zalo.set(func(f *fakeZalo) {
		f.groupSend = func(context.Context) (string, error) { return "", protocol.ErrNotSent }
	})
	requireFailure(t, e.send(t, e.class.ID, e.cycleID, true), http.StatusConflict, "ZALO_NOT_DELIVERED")
	require.Equal(t, http.StatusCreated, e.manual(t, e.class.ID, e.cycleID).Code)

	var logs []audit.Log
	require.NoError(t, e.db.Where("entity_id = ? AND action LIKE 'class.group_notice.%'", e.class.ID.String()).
		Order("occurred_at").Find(&logs).Error)
	require.Len(t, logs, 3)
	rows := e.rows(t, e.class.ID)
	want := []struct{ action, status, code string }{
		{"class.group_notice.send", "sent", ""},
		{"class.group_notice.send", "failed", "ZALO_NOT_DELIVERED"},
		{"class.group_notice.record_manual", "sent", ""},
	}
	for i, w := range want {
		require.Equal(t, w.action, logs[i].Action)
		require.Equal(t, "class", logs[i].EntityType)
		require.Equal(t, w.status, logs[i].Metadata["status"])
		require.Equal(t, w.code, logs[i].Metadata["error_code"])
		require.Equal(t, rows[i].ID.String(), logs[i].Metadata["record_id"])
		require.NotNil(t, logs[i].ActorUserID)
	}
	var requestRows int64
	require.NoError(t, e.db.Model(&audit.Log{}).Where("path LIKE ?", "%/group-notices%").Count(&requestRows).Error)
	require.Zero(t, requestRows, "the service event is the only row of a send")

	out := e.logs.String()
	require.Equal(t, 3, strings.Count(out, `msg="group notice: send"`))
	require.NotContains(t, out, boundGroupName)
	require.NotContains(t, out, "Tiếng Anh bí mật")
	for _, row := range rows {
		require.NotContains(t, out, row.RenderedText)
	}
}
