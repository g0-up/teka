package groupnotice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/features/classgroups"
	"teka/apps/api/internal/features/notifications"
	"teka/apps/api/internal/features/zalo"
	"teka/apps/api/internal/shared/authctx"
)

// memSends is an in-memory SendRepository with the table's one-sending rule.
type memSends struct {
	mu        sync.Mutex
	rows      []*SendRecord
	finishErr error
	now       func() time.Time
}

func (m *memSends) clock() time.Time {
	if m.now != nil {
		return m.now()
	}
	return time.Now()
}

func (m *memSends) MarkStale(_ context.Context, _ authctx.Scope, classID uuid.UUID, key string, olderThan time.Duration) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var n int64
	for _, r := range m.rows {
		if r.ClassID == classID && r.NoticeKey == key && r.Status == StatusSending && m.clock().Sub(r.CreatedAt) > olderThan {
			at := m.clock()
			r.Status, r.FinishedAt = StatusUnknown, &at
			n++
		}
	}
	return n, nil
}

func (m *memSends) State(_ context.Context, _ authctx.Scope, classID uuid.UUID, key string) (SendState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var state SendState
	for _, r := range m.rows {
		if r.ClassID != classID || r.NoticeKey != key {
			continue
		}
		if r.Status == StatusSending {
			state.Sending = true
			continue
		}
		if state.LastFinished == nil || !r.CreatedAt.Before(state.LastFinished.CreatedAt) {
			c := *r
			state.LastFinished = &c
		}
	}
	return state, nil
}

func (m *memSends) Insert(_ context.Context, sc authctx.Scope, rec *SendRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if rec.Status == StatusSending {
		for _, r := range m.rows {
			if r.ClassID == rec.ClassID && r.NoticeKey == rec.NoticeKey && r.Status == StatusSending {
				return ErrSendInProgress
			}
		}
	}
	rec.CenterID = sc.CenterID
	rec.CreatedAt = m.clock()
	if rec.Status != StatusSending {
		at := m.clock()
		rec.FinishedAt = &at
	}
	c := *rec
	m.rows = append(m.rows, &c)
	return nil
}

func (m *memSends) Finish(_ context.Context, _ authctx.Scope, id uuid.UUID, status string, msgID, code *string) error {
	if m.finishErr != nil {
		return m.finishErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rows {
		if r.ID == id {
			at := m.clock()
			r.Status, r.ProviderMsgID, r.ErrorCode, r.FinishedAt = status, msgID, code, &at
			return nil
		}
	}
	return errors.New("no such row")
}

func (m *memSends) History(_ context.Context, _ authctx.Scope, classID uuid.UUID, key string) ([]SendRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []SendRecord
	for _, r := range m.rows {
		if r.ClassID == classID && r.NoticeKey == key {
			out = append(out, *r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (m *memSends) MarkAbandoned(context.Context) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var n int64
	for _, r := range m.rows {
		if r.Status == StatusSending {
			r.Status = StatusUnknown
			n++
		}
	}
	return n, nil
}

func (m *memSends) all() []SendRecord {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]SendRecord, 0, len(m.rows))
	for _, r := range m.rows {
		out = append(out, *r)
	}
	return out
}

type fakeBindings map[uuid.UUID]*classgroups.Binding

func (f fakeBindings) Binding(_ context.Context, _ authctx.Scope, classID uuid.UUID) (*classgroups.Binding, error) {
	b, ok := f[classID]
	if !ok {
		return nil, classgroups.ErrNoBinding
	}
	return b, nil
}

type groupCall struct {
	expectedUID, groupID, text string
	mentions                   []Mention
}

type fakeZalo struct {
	mu         sync.Mutex
	ensureErr  error
	ensureWait time.Duration
	sendErr    error
	sendHook   func(ctx context.Context) error
	calls      []groupCall
}

func (f *fakeZalo) EnsureSession(context.Context, uuid.UUID) error {
	time.Sleep(f.ensureWait)
	return f.ensureErr
}

func (f *fakeZalo) SendGroup(ctx context.Context, _ uuid.UUID, expectedUID, groupID, text string, mentions []Mention) (string, error) {
	f.mu.Lock()
	f.calls = append(f.calls, groupCall{expectedUID, groupID, text, mentions})
	hook, err := f.sendHook, f.sendErr
	f.mu.Unlock()
	if hook != nil {
		if hookErr := hook(ctx); hookErr != nil {
			return "", hookErr
		}
	}
	if err != nil {
		return "", err
	}
	return "msg-1", nil
}

func (f *fakeZalo) sent() []groupCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]groupCall(nil), f.calls...)
}

type fakeSlots struct {
	err      error
	held     int
	released int
}

func (f *fakeSlots) ReserveZaloSlot(uuid.UUID, uuid.UUID) (func(), error) {
	if f.err != nil {
		return nil, f.err
	}
	f.held++
	return func() { f.released++ }, nil
}

type sendFixture struct {
	*fixture
	sender *Sender
	sends  *memSends
	zalo   *fakeZalo
	slots  *fakeSlots
	logs   *bytes.Buffer
}

const sendGroupName = "Phụ huynh TA2 bí mật"

func newSendFixture(t *testing.T) *sendFixture {
	t.Helper()
	fx := newFixture(t)
	closed := *december()
	closed.Closed = true
	fx.facts.periods[fx.monthID] = closed
	sf := &sendFixture{
		fixture: fx,
		sends:   &memSends{},
		zalo:    &fakeZalo{},
		slots:   &fakeSlots{},
		logs:    &bytes.Buffer{},
	}
	bindings := fakeBindings{
		fx.cycle.ID:    {ClassID: fx.cycle.ID, GroupID: "g-cycle", GroupName: sendGroupName, ZaloUID: "uid-owner"},
		fx.perMonth.ID: {ClassID: fx.perMonth.ID, GroupID: "g-month", GroupName: sendGroupName, ZaloUID: "uid-owner"},
	}
	log := slog.New(slog.NewJSONHandler(sf.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	sf.sender = NewSender(fx.svc, sf.sends, bindings, sf.zalo, sf.slots, log)
	return sf
}

func sendErrorOf(t *testing.T, err error) *SendError {
	t.Helper()
	var se *SendError
	require.ErrorAs(t, err, &se)
	return se
}

func TestSendRecordsASentNoticeWithItsMentions(t *testing.T) {
	sf := newSendFixture(t)
	ctx := context.Background()

	rec, err := sf.sender.Send(ctx, sf.owner, sf.cycle.ID, SendRequest{PeriodID: sf.cycleID})
	require.NoError(t, err)
	require.Equal(t, StatusSent, rec.Status)
	require.Equal(t, ChannelZaloGroup, rec.Channel)
	require.Equal(t, "cycle:"+sf.cycleID.String(), rec.NoticeKey)

	notice, err := sf.svc.RenderForClass(ctx, sf.owner, sf.cycle.ID, sf.cycleID)
	require.NoError(t, err)
	calls := sf.zalo.sent()
	require.Len(t, calls, 1)
	require.Equal(t, groupCall{"uid-owner", "g-cycle", notice.Rendered.Text, notice.Rendered.Mentions}, calls[0])
	require.NotEmpty(t, calls[0].mentions)

	rows := sf.sends.all()
	require.Len(t, rows, 1)
	require.Equal(t, StatusSent, rows[0].Status)
	require.Equal(t, "msg-1", *rows[0].ProviderMsgID)
	require.Equal(t, notice.TemplateBody, rows[0].TemplateBody)
	require.Equal(t, 1, sf.slots.held)
	require.Equal(t, 1, sf.slots.released)

	require.Len(t, sf.bus.events, 1)
	ev, ok := sf.bus.events[0].(ClassGroupNoticeSent)
	require.True(t, ok)
	require.Equal(t, rec.ID, ev.RecordID)
	require.Equal(t, StatusSent, ev.Status)
}

func TestSendRecordsEachOutcomeByWhatIsProven(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		status string
		code   string
	}{
		{"unknown after the write", fmt.Errorf("%w: EOF", zalo.ErrOutcomeUnknown), StatusUnknown, CodeOutcomeUnknown},
		{"not delivered", fmt.Errorf("%w: never left", zalo.ErrNotDelivered), StatusFailed, CodeZaloNotDelivered},
		{"account changed", zalo.ErrAccountChanged, StatusFailed, CodeZaloAccountChanged},
		{"group gone", zalo.ErrGroupUnavailable, StatusFailed, CodeGroupUnavailable},
		{"e2ee", zalo.ErrGroupE2EE, StatusFailed, CodeGroupE2EE},
		{"locked", zalo.ErrGroupLocked, StatusFailed, CodeGroupLocked},
		{"mention refused", zalo.ErrMentionNotAllowed, StatusFailed, CodeMentionNotAllowed},
		{"link expired", zalo.ErrLinkExpired, StatusFailed, CodeZaloLinkExpired},
		{"not linked", zalo.ErrNotLinked, StatusFailed, CodeZaloNotLinked},
		{"anything else", errors.New("boom"), StatusFailed, CodeZaloNotDelivered},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sf := newSendFixture(t)
			sf.zalo.sendErr = c.err

			_, err := sf.sender.Send(context.Background(), sf.owner, sf.cycle.ID, SendRequest{PeriodID: sf.cycleID})
			requireStatus(t, err, http.StatusConflict, c.code)
			se := sendErrorOf(t, err)
			require.NotEmpty(t, se.Details.RenderedText)
			require.NotNil(t, se.Details.RecordID)

			rows := sf.sends.all()
			require.Len(t, rows, 1)
			require.Equal(t, c.status, rows[0].Status)
			require.Equal(t, rows[0].ID.String(), *se.Details.RecordID)
			if c.status == StatusFailed {
				require.Equal(t, c.code, *rows[0].ErrorCode)
			} else {
				require.Nil(t, rows[0].ErrorCode)
			}
			require.Equal(t, 1, sf.slots.released)
		})
	}
}

func TestSendRefusesBeforeSendingAndWritesNothing(t *testing.T) {
	cases := []struct {
		name   string
		setup  func(sf *sendFixture) (uuid.UUID, uuid.UUID)
		status int
		code   string
	}{
		{"not bound", func(sf *sendFixture) (uuid.UUID, uuid.UUID) {
			sf.sender.bindings = fakeBindings{}
			return sf.cycle.ID, sf.cycleID
		}, http.StatusConflict, CodeGroupNotBound},
		{"not linked", func(sf *sendFixture) (uuid.UUID, uuid.UUID) {
			sf.zalo.ensureErr = zalo.ErrNotLinked
			return sf.cycle.ID, sf.cycleID
		}, http.StatusConflict, CodeZaloNotLinked},
		{"link expired", func(sf *sendFixture) (uuid.UUID, uuid.UUID) {
			sf.zalo.ensureErr = zalo.ErrLinkExpired
			return sf.cycle.ID, sf.cycleID
		}, http.StatusConflict, CodeZaloLinkExpired},
		{"slow session", func(sf *sendFixture) (uuid.UUID, uuid.UUID) {
			sf.sender.warmBudget = 10 * time.Millisecond
			sf.zalo.ensureWait = 30 * time.Millisecond
			return sf.cycle.ID, sf.cycleID
		}, http.StatusServiceUnavailable, CodeZaloSlow},
		{"session restore timed out", func(sf *sendFixture) (uuid.UUID, uuid.UUID) {
			sf.zalo.ensureErr = context.DeadlineExceeded
			return sf.cycle.ID, sf.cycleID
		}, http.StatusServiceUnavailable, CodeZaloSlow},
		{"nothing issued", func(sf *sendFixture) (uuid.UUID, uuid.UUID) {
			f := *secondCycle()
			f.Issued = false
			sf.facts.periods[sf.cycleID] = f
			return sf.cycle.ID, sf.cycleID
		}, http.StatusConflict, CodeNothingIssued},
		{"month not closed", func(sf *sendFixture) (uuid.UUID, uuid.UUID) {
			sf.facts.periods[sf.monthID] = *december()
			return sf.perMonth.ID, sf.monthID
		}, http.StatusConflict, CodeMonthNotClosed},
		{"period of another class", func(sf *sendFixture) (uuid.UUID, uuid.UUID) {
			return sf.cycle.ID, uuid.New()
		}, http.StatusNotFound, ""},
		{"busy with a DM run", func(sf *sendFixture) (uuid.UUID, uuid.UUID) {
			sf.slots.err = notifications.ErrZaloBusyDMRun
			return sf.cycle.ID, sf.cycleID
		}, http.StatusConflict, CodeZaloBusyDMRun},
		{"busy with a group send", func(sf *sendFixture) (uuid.UUID, uuid.UUID) {
			sf.slots.err = notifications.ErrZaloBusyGroup
			return sf.cycle.ID, sf.cycleID
		}, http.StatusConflict, CodeZaloBusyGroup},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sf := newSendFixture(t)
			classID, periodID := c.setup(sf)
			_, err := sf.sender.Send(context.Background(), sf.owner, classID, SendRequest{PeriodID: periodID})
			requireStatus(t, err, c.status, c.code)
			require.Empty(t, sf.zalo.sent())
			require.Empty(t, sf.sends.all())
			require.Empty(t, sf.bus.events)
		})
	}
}

func TestSendRefusesAnOverlongNoticeWithItsText(t *testing.T) {
	sf := newSendFixture(t)
	ctx := context.Background()
	sf.cycle.Name = strings.Repeat("Đ", MaxNoticeUnits)
	_, err := sf.svc.SaveClassTemplate(ctx, sf.owner, sf.cycle.ID, TemplateRequest{Body: "{ten_lop} đợt {dot_so}"})
	require.NoError(t, err)

	_, err = sf.sender.Send(ctx, sf.owner, sf.cycle.ID, SendRequest{PeriodID: sf.cycleID})
	requireStatus(t, err, http.StatusUnprocessableEntity, CodeNoticeTooLong)
	se := sendErrorOf(t, err)
	require.Equal(t, sf.cycle.Name+" đợt 2", se.Details.RenderedText)
	require.NotNil(t, se.Details.Units)
	require.Equal(t, MaxNoticeUnits, *se.Details.MaxUnits)
	require.Greater(t, *se.Details.Units, MaxNoticeUnits)
	require.Empty(t, sf.zalo.sent())
	require.Empty(t, sf.sends.all())
	require.Zero(t, sf.slots.held)

	// The owner may still paste it in parts and record that.
	rec, err := sf.sender.RecordManual(ctx, sf.owner, sf.cycle.ID, ManualSendRequest{PeriodID: sf.cycleID})
	require.NoError(t, err)
	require.Equal(t, ChannelZaloManual, rec.Channel)
}

func TestSendAsksBeforeSendingAgain(t *testing.T) {
	sf := newSendFixture(t)
	ctx := context.Background()
	req := SendRequest{PeriodID: sf.cycleID}

	_, err := sf.sender.Send(ctx, sf.owner, sf.cycle.ID, req)
	require.NoError(t, err)
	_, err = sf.sender.Send(ctx, sf.owner, sf.cycle.ID, req)
	requireStatus(t, err, http.StatusConflict, CodeAlreadySent)
	se := sendErrorOf(t, err)
	require.NotNil(t, se.Details.PreviousAt)
	require.NotEmpty(t, se.Details.RenderedText)
	require.Len(t, sf.zalo.sent(), 1)

	sf.zalo.sendErr = zalo.ErrOutcomeUnknown
	_, err = sf.sender.Send(ctx, sf.owner, sf.cycle.ID, SendRequest{PeriodID: sf.cycleID, Resend: true})
	requireStatus(t, err, http.StatusConflict, CodeOutcomeUnknown)
	require.Len(t, sf.zalo.sent(), 2)

	sf.zalo.sendErr = nil
	_, err = sf.sender.Send(ctx, sf.owner, sf.cycle.ID, req)
	requireStatus(t, err, http.StatusConflict, CodeOutcomeUnknown)
	require.Len(t, sf.zalo.sent(), 2)

	_, err = sf.sender.Send(ctx, sf.owner, sf.cycle.ID, SendRequest{PeriodID: sf.cycleID, Resend: true})
	require.NoError(t, err)
	require.Len(t, sf.zalo.sent(), 3)
}

func TestSendAfterAFailureNeedsNoConfirmation(t *testing.T) {
	sf := newSendFixture(t)
	ctx := context.Background()
	sf.zalo.sendErr = zalo.ErrGroupLocked
	_, err := sf.sender.Send(ctx, sf.owner, sf.cycle.ID, SendRequest{PeriodID: sf.cycleID})
	requireStatus(t, err, http.StatusConflict, CodeGroupLocked)

	sf.zalo.sendErr = nil
	_, err = sf.sender.Send(ctx, sf.owner, sf.cycle.ID, SendRequest{PeriodID: sf.cycleID})
	require.NoError(t, err)
}

func TestSendRefusesWhileAnotherSendOfTheNoticeRuns(t *testing.T) {
	sf := newSendFixture(t)
	ctx := context.Background()
	require.NoError(t, sf.sends.Insert(ctx, sf.owner, &SendRecord{
		ID: uuid.New(), ClassID: sf.cycle.ID, NoticeKey: "cycle:" + sf.cycleID.String(), Status: StatusSending,
	}))

	_, err := sf.sender.Send(ctx, sf.owner, sf.cycle.ID, SendRequest{PeriodID: sf.cycleID, Resend: true})
	requireStatus(t, err, http.StatusConflict, CodeSendInProgress)
	require.NotEmpty(t, sendErrorOf(t, err).Details.RenderedText)
	require.Empty(t, sf.zalo.sent())
}

func TestSendCallsAStaleSendingRowUnknown(t *testing.T) {
	sf := newSendFixture(t)
	ctx := context.Background()
	start := time.Now()
	sf.sends.now = func() time.Time { return start }
	require.NoError(t, sf.sends.Insert(ctx, sf.owner, &SendRecord{
		ID: uuid.New(), ClassID: sf.cycle.ID, NoticeKey: "cycle:" + sf.cycleID.String(), Status: StatusSending,
	}))
	sf.sends.now = func() time.Time { return start.Add(61 * time.Second) }

	_, err := sf.sender.Send(ctx, sf.owner, sf.cycle.ID, SendRequest{PeriodID: sf.cycleID})
	requireStatus(t, err, http.StatusConflict, CodeOutcomeUnknown)
	require.Equal(t, StatusUnknown, sf.sends.all()[0].Status)
	require.Empty(t, sf.zalo.sent())
}

func TestSendRecordsTheOutcomeAfterTheRequestIsCancelled(t *testing.T) {
	sf := newSendFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	sf.zalo.sendHook = func(context.Context) error {
		cancel()
		return nil
	}
	sf.sends.finishErr = nil

	_, err := sf.sender.Send(ctx, sf.owner, sf.cycle.ID, SendRequest{PeriodID: sf.cycleID})
	require.NoError(t, err)
	rows := sf.sends.all()
	require.Len(t, rows, 1)
	require.Equal(t, StatusSent, rows[0].Status)
}

// The browser closing after the sending row is written must not reach the
// Zalo call: a send Zalo completes is recorded sent, not unknown.
func TestSendGoesOnWhenTheCallerGivesUpAfterTheRowIsWritten(t *testing.T) {
	sf := newSendFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sf.zalo.sendHook = func(zaloCtx context.Context) error {
		require.Len(t, sf.sends.all(), 1, "the sending row is written first")
		cancel()
		if err := zaloCtx.Err(); err != nil {
			return fmt.Errorf("%w: %w", zalo.ErrOutcomeUnknown, err)
		}
		return nil
	}

	rec, err := sf.sender.Send(ctx, sf.owner, sf.cycle.ID, SendRequest{PeriodID: sf.cycleID})
	require.NoError(t, err)
	require.Equal(t, StatusSent, rec.Status)
	rows := sf.sends.all()
	require.Len(t, rows, 1)
	require.Equal(t, StatusSent, rows[0].Status)
	require.Equal(t, "msg-1", *rows[0].ProviderMsgID)
}

func TestSendThatCannotRecordItsOutcomeStillReleasesTheSlot(t *testing.T) {
	sf := newSendFixture(t)
	sf.sends.finishErr = errors.New("connection reset")

	_, err := sf.sender.Send(context.Background(), sf.owner, sf.cycle.ID, SendRequest{PeriodID: sf.cycleID})
	require.NoError(t, err)
	require.Equal(t, 1, sf.slots.released)
	require.Equal(t, StatusSending, sf.sends.all()[0].Status)
	require.Contains(t, sf.logs.String(), "recording the send outcome failed")
}

func TestOnlyTheOwnerSendsRecordsAndReadsHistory(t *testing.T) {
	sf := newSendFixture(t)
	ctx := context.Background()
	staff := authctx.Scope{TeacherID: uuid.New(), CenterID: sf.owner.CenterID}

	_, err := sf.sender.Send(ctx, staff, sf.cycle.ID, SendRequest{PeriodID: sf.cycleID})
	requireStatus(t, err, http.StatusForbidden, "")
	_, err = sf.sender.RecordManual(ctx, staff, sf.cycle.ID, ManualSendRequest{PeriodID: sf.cycleID})
	requireStatus(t, err, http.StatusForbidden, "")
	_, err = sf.sender.History(ctx, staff, sf.cycle.ID, sf.cycleID)
	requireStatus(t, err, http.StatusForbidden, "")
	require.Empty(t, sf.zalo.sent())
	require.Empty(t, sf.sends.all())
}

func TestRecordManualAnswersAnUnknownSend(t *testing.T) {
	sf := newSendFixture(t)
	ctx := context.Background()
	sf.zalo.sendErr = zalo.ErrOutcomeUnknown
	_, err := sf.sender.Send(ctx, sf.owner, sf.cycle.ID, SendRequest{PeriodID: sf.cycleID})
	requireStatus(t, err, http.StatusConflict, CodeOutcomeUnknown)

	rec, err := sf.sender.RecordManual(ctx, sf.owner, sf.cycle.ID, ManualSendRequest{PeriodID: sf.cycleID})
	require.NoError(t, err)
	require.Equal(t, StatusSent, rec.Status)
	require.Equal(t, ChannelZaloManual, rec.Channel)
	require.Len(t, sf.zalo.sent(), 1)

	_, err = sf.sender.Send(ctx, sf.owner, sf.cycle.ID, SendRequest{PeriodID: sf.cycleID})
	requireStatus(t, err, http.StatusConflict, CodeAlreadySent)

	hist, err := sf.sender.History(ctx, sf.owner, sf.cycle.ID, sf.cycleID)
	require.NoError(t, err)
	require.Equal(t, "cycle:"+sf.cycleID.String(), hist.NoticeKey)
	require.Len(t, hist.Records, 2)
	require.Len(t, sf.bus.events, 2)
	require.Equal(t, ChannelZaloManual, sf.bus.events[1].(ClassGroupNoticeSent).Channel)
}

func TestRecordManualWaitsForARunningSend(t *testing.T) {
	sf := newSendFixture(t)
	ctx := context.Background()
	key := "cycle:" + sf.cycleID.String()
	start := time.Now()
	sf.sends.now = func() time.Time { return start }
	require.NoError(t, sf.sends.Insert(ctx, sf.owner, &SendRecord{
		ID: uuid.New(), ClassID: sf.cycle.ID, NoticeKey: key, Status: StatusSending,
	}))

	_, err := sf.sender.RecordManual(ctx, sf.owner, sf.cycle.ID, ManualSendRequest{PeriodID: sf.cycleID})
	requireStatus(t, err, http.StatusConflict, CodeSendInProgress)
	require.NotEmpty(t, sendErrorOf(t, err).Details.RenderedText)
	require.Len(t, sf.sends.all(), 1, "nothing is recorded while the send runs")

	// A sending row left behind long enough is called unknown, which a
	// manual record answers.
	sf.sends.now = func() time.Time { return start.Add(61 * time.Second) }
	rec, err := sf.sender.RecordManual(ctx, sf.owner, sf.cycle.ID, ManualSendRequest{PeriodID: sf.cycleID})
	require.NoError(t, err)
	require.Equal(t, StatusSent, rec.Status)
	require.Equal(t, ChannelZaloManual, rec.Channel)
	rows := sf.sends.all()
	require.Len(t, rows, 2)
	require.Equal(t, StatusUnknown, rows[0].Status)

	// A manual record after one that went out is still allowed.
	_, err = sf.sender.RecordManual(ctx, sf.owner, sf.cycle.ID, ManualSendRequest{PeriodID: sf.cycleID})
	require.NoError(t, err)
}

func TestRecordManualRefusesWhatSendRefuses(t *testing.T) {
	sf := newSendFixture(t)
	ctx := context.Background()
	sf.facts.periods[sf.monthID] = *december()
	_, err := sf.sender.RecordManual(ctx, sf.owner, sf.perMonth.ID, ManualSendRequest{PeriodID: sf.monthID})
	requireStatus(t, err, http.StatusConflict, CodeMonthNotClosed)

	sf.sender.bindings = fakeBindings{}
	_, err = sf.sender.RecordManual(ctx, sf.owner, sf.cycle.ID, ManualSendRequest{PeriodID: sf.cycleID})
	requireStatus(t, err, http.StatusConflict, CodeGroupNotBound)
	require.Empty(t, sf.sends.all())
}

func TestSendLogsNeitherTheTextNorTheGroupName(t *testing.T) {
	sf := newSendFixture(t)
	ctx := context.Background()
	_, err := sf.sender.Send(ctx, sf.owner, sf.cycle.ID, SendRequest{PeriodID: sf.cycleID})
	require.NoError(t, err)
	sf.zalo.sendErr = zalo.ErrGroupLocked
	_, err = sf.sender.Send(ctx, sf.owner, sf.perMonth.ID, SendRequest{PeriodID: sf.monthID})
	requireStatus(t, err, http.StatusConflict, CodeGroupLocked)
	_, err = sf.sender.RecordManual(ctx, sf.owner, sf.perMonth.ID, ManualSendRequest{PeriodID: sf.monthID})
	require.NoError(t, err)

	logs := sf.logs.String()
	require.Equal(t, 3, strings.Count(logs, `"msg":"group notice: send"`))
	require.NotContains(t, logs, sendGroupName)
	require.NotContains(t, logs, "Tiếng Anh 2")
	require.NotContains(t, logs, "Toán 6A")
	for _, row := range sf.sends.all() {
		require.NotContains(t, logs, row.RenderedText)
	}
	require.Contains(t, logs, `"error_code":"GROUP_LOCKED"`)
}

func TestReconcileAbandonedCallsEverySendingRowUnknown(t *testing.T) {
	sends := &memSends{}
	sc := authctx.Scope{CenterID: uuid.New()}
	ctx := context.Background()
	require.NoError(t, sends.Insert(ctx, sc, &SendRecord{ID: uuid.New(), ClassID: uuid.New(), NoticeKey: "k", Status: StatusSending}))
	require.NoError(t, sends.Insert(ctx, sc, &SendRecord{ID: uuid.New(), ClassID: uuid.New(), NoticeKey: "k", Status: StatusSent}))

	require.NoError(t, ReconcileAbandoned(ctx, sends, slog.New(slog.DiscardHandler)))
	rows := sends.all()
	require.Equal(t, StatusUnknown, rows[0].Status)
	require.Equal(t, StatusSent, rows[1].Status)
}
