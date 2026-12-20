package groupnotice

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/classgroups"
	"teka/apps/api/internal/features/notifications"
	"teka/apps/api/internal/features/zalo"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/id"
)

// BindingReader reads the class's bound Zalo group; classgroups.ErrNoBinding
// when there is none. *classgroups.Service satisfies it.
type BindingReader interface {
	Binding(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*classgroups.Binding, error)
}

// ZaloGroupSender is the slice of the Zalo service a group send needs.
// *zalo.Service satisfies it.
type ZaloGroupSender interface {
	EnsureSession(ctx context.Context, teacherID uuid.UUID) error
	SendGroup(ctx context.Context, teacherID uuid.UUID, expectedUID, groupID, text string, mentions []Mention) (string, error)
}

// SlotReserver claims the teacher's Zalo slot, the one direct-message runs
// hold, for one group send. *notifications.Service satisfies it; it must be
// the same instance the DM runs use.
type SlotReserver interface {
	ReserveZaloSlot(teacherID, centerID uuid.UUID) (release func(), err error)
}

// Time limits of a send. They are fields of Sender so tests can shrink them.
const (
	// warmSessionBudget is how long restoring the owner's Zalo session may
	// take before the send is refused with ZALO_SLOW_TRY_AGAIN: a cold
	// restore plus the pre-flight and the send would not fit under the
	// server's 30s write timeout.
	warmSessionBudget = 5 * time.Second
	// staleSendAfter is how old a sending row of a live process must be to
	// be called unknown: the request that wrote it is long gone.
	staleSendAfter = 60 * time.Second
	// finalWriteTimeout bounds the write of a send's outcome, which runs
	// detached from the request so a client that gave up cannot lose it.
	finalWriteTimeout = 10 * time.Second
)

// Sender sends a class's notice into its Zalo group and keeps the record of
// every send. It renders through Service, so the owner rule and the period
// checks are the same as for the preview.
//
// Neither the text nor the group name is ever logged.
type Sender struct {
	notices  *Service
	sends    SendRepository
	bindings BindingReader
	zalo     ZaloGroupSender
	slots    SlotReserver
	log      *slog.Logger

	warmBudget   time.Duration
	staleAfter   time.Duration
	writeTimeout time.Duration
}

// NewSender builds the sender. A nil logger falls back to slog.Default.
func NewSender(notices *Service, sends SendRepository, bindings BindingReader, zaloSender ZaloGroupSender, slots SlotReserver, log *slog.Logger) *Sender {
	if log == nil {
		log = slog.Default()
	}
	return &Sender{
		notices:      notices,
		sends:        sends,
		bindings:     bindings,
		zalo:         zaloSender,
		slots:        slots,
		log:          log,
		warmBudget:   warmSessionBudget,
		staleAfter:   staleSendAfter,
		writeTimeout: finalWriteTimeout,
	}
}

// Send sends the class's notice for the period into its bound group and
// records the attempt. Each refusal has its own code (see the Code
// constants); every one from the render on carries the rendered text in
// error.details, so the owner can paste it by hand. A send that went out
// returns its record.
func (s *Sender) Send(ctx context.Context, sc authctx.Scope, classID uuid.UUID, req SendRequest) (*NoticeRecord, error) {
	class, m, err := s.notices.ownedClass(ctx, sc, classID)
	if err != nil {
		return nil, err
	}
	binding, err := s.binding(ctx, sc, class.ID)
	if err != nil {
		return nil, err
	}
	if err := s.warmSession(ctx, sc.TeacherID); err != nil {
		return nil, err
	}
	notice, tooLong, err := s.render(ctx, sc, class, m, req.PeriodID)
	if err != nil {
		return nil, err
	}
	text := notice.Rendered.Text

	if _, err := s.sends.MarkStale(ctx, sc, class.ID, notice.Key, s.staleAfter); err != nil {
		return nil, apperror.Internal(err)
	}
	if err := s.checkState(ctx, sc, class.ID, notice.Key, req.Resend, text); err != nil {
		return nil, err
	}
	if tooLong != nil {
		return nil, tooLongFailure(tooLong, text)
	}

	release, err := s.slots.ReserveZaloSlot(sc.TeacherID, sc.CenterID)
	if err != nil {
		return nil, busyFailure(err, text)
	}
	defer release()

	if err := s.checkState(ctx, sc, class.ID, notice.Key, req.Resend, text); err != nil {
		return nil, err
	}
	rec := newSendRecord(sc, class.ID, notice, binding, ChannelZaloGroup, StatusSending)
	rec.ZaloUID = &binding.ZaloUID
	if err := s.sends.Insert(ctx, sc, rec); err != nil {
		if errors.Is(err, ErrSendInProgress) {
			return nil, withText(errSendInProgress(), text)
		}
		return nil, apperror.Internal(err)
	}

	// From the sending row on, the pre-flight and the send run detached from
	// the request: a browser closed mid-send must not turn a delivered notice
	// into an unknown one. SendGroup bounds its own steps (the session
	// restore, the pre-flight and the send each have a timeout), so the call
	// still ends without the caller's cancellation.
	started := time.Now()
	msgID, sendErr := s.zalo.SendGroup(context.WithoutCancel(ctx), sc.TeacherID, binding.ZaloUID, binding.GroupID, text, notice.Rendered.Mentions)
	status, code := sendOutcome(sendErr)
	s.finish(ctx, sc, rec, status, msgID, code, started)

	switch status {
	case StatusSent:
		return s.recordView(ctx, sc, rec), nil
	case StatusUnknown:
		return nil, withRecord(errOutcomeUnknown(), text, rec.ID)
	default:
		return nil, withRecord(sendFailure(code), text, rec.ID)
	}
}

// RecordManual records that the owner pasted the class's notice for the
// period into the group by hand. It renders the notice now and stores it as
// sent, which also answers a send whose outcome was left unknown. A notice
// over the length limit may still be recorded: the owner may have split it.
// While a send of the notice runs it is refused with SEND_IN_PROGRESS, as a
// send would be; after a sent, unknown or failed one it is allowed.
func (s *Sender) RecordManual(ctx context.Context, sc authctx.Scope, classID uuid.UUID, req ManualSendRequest) (*NoticeRecord, error) {
	class, m, err := s.notices.ownedClass(ctx, sc, classID)
	if err != nil {
		return nil, err
	}
	binding, err := s.binding(ctx, sc, class.ID)
	if err != nil {
		return nil, err
	}
	notice, _, err := s.render(ctx, sc, class, m, req.PeriodID)
	if err != nil {
		return nil, err
	}
	if _, err := s.sends.MarkStale(ctx, sc, class.ID, notice.Key, s.staleAfter); err != nil {
		return nil, apperror.Internal(err)
	}
	// resend is true: only a running send refuses a manual record, which is
	// how the owner answers a finished one.
	if err := s.checkState(ctx, sc, class.ID, notice.Key, true, notice.Rendered.Text); err != nil {
		return nil, err
	}
	started := time.Now()
	rec := newSendRecord(sc, class.ID, notice, binding, ChannelZaloManual, StatusSent)
	if err := s.sends.Insert(ctx, sc, rec); err != nil {
		return nil, apperror.Internal(err)
	}
	s.logSend(rec, "", started)
	s.publish(sc, rec, "")
	return s.recordView(ctx, sc, rec), nil
}

// History lists every send of the class's notice about the period, newest
// first.
func (s *Sender) History(ctx context.Context, sc authctx.Scope, classID, periodID uuid.UUID) (*NoticeHistory, error) {
	class, _, err := s.notices.ownedClass(ctx, sc, classID)
	if err != nil {
		return nil, err
	}
	facts, err := s.notices.facts.GroupNoticeFacts(ctx, sc, class.ID, periodID)
	if err != nil {
		return nil, err
	}
	key := NoticeKey(periodID, facts)
	rows, err := s.sends.History(ctx, sc, class.ID, key)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	out := &NoticeHistory{NoticeKey: key, Records: make([]NoticeRecord, 0, len(rows))}
	for _, row := range rows {
		out.Records = append(out.Records, noticeRecord(row))
	}
	return out, nil
}

func (s *Sender) binding(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*classgroups.Binding, error) {
	b, err := s.bindings.Binding(ctx, sc, classID)
	if errors.Is(err, classgroups.ErrNoBinding) {
		return nil, errGroupNotBound()
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return b, nil
}

// warmSession makes sure the owner's Zalo session is live before anything
// is recorded. A restore slower than warmBudget refuses the send: the
// session is warm now, so the next try fits the time budget.
func (s *Sender) warmSession(ctx context.Context, teacherID uuid.UUID) error {
	started := time.Now()
	err := s.zalo.EnsureSession(ctx, teacherID)
	switch {
	case errors.Is(err, zalo.ErrNotLinked):
		return errZaloNotLinked()
	case errors.Is(err, zalo.ErrLinkExpired):
		return errZaloLinkExpired()
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return errZaloSlow()
	case err != nil:
		return apperror.Internal(err)
	}
	if time.Since(started) > s.warmBudget {
		s.log.Info("group notice: send refused after a slow Zalo session restore",
			"teacher_id", teacherID, "duration_ms", time.Since(started).Milliseconds())
		return errZaloSlow()
	}
	return nil
}

// render renders the notice and checks the period has something to
// announce. A notice over the length limit comes back with its
// *TooLongError, for the caller to refuse at its own step.
func (s *Sender) render(ctx context.Context, sc authctx.Scope, class *classes.Class, m Model, periodID uuid.UUID) (*Notice, *TooLongError, error) {
	notice, err := s.notices.renderClassNotice(ctx, sc, class, m, periodID)
	var tooLong *TooLongError
	if err != nil && !errors.As(err, &tooLong) {
		return nil, nil, err
	}
	if notice.Facts.IsCycle() && !notice.Facts.Issued {
		return nil, nil, errNothingIssued()
	}
	if !notice.Facts.IsCycle() && !notice.Facts.Closed {
		return nil, nil, errMonthNotClosed()
	}
	return notice, tooLong, nil
}

// checkState refuses a send while another one of the notice runs, and asks
// for confirmation before sending again after one went out or may have.
func (s *Sender) checkState(ctx context.Context, sc authctx.Scope, classID uuid.UUID, key string, resend bool, text string) error {
	state, err := s.sends.State(ctx, sc, classID, key)
	if err != nil {
		return apperror.Internal(err)
	}
	if state.Sending {
		return withText(errSendInProgress(), text)
	}
	last := state.LastFinished
	if last == nil || resend {
		return nil
	}
	var app *apperror.AppError
	switch last.Status {
	case StatusSent:
		app = errAlreadySent()
	case StatusUnknown:
		app = errOutcomeUnknown()
	default:
		return nil
	}
	failure := withText(app, text)
	if last.FinishedAt != nil {
		at := last.FinishedAt.UTC().Format(time.RFC3339)
		failure.Details.PreviousAt = &at
	}
	return failure
}

// finish records the send's outcome on a context the request's end cannot
// cancel, then logs it and publishes the audit event. A write that fails
// leaves the row sending; the next send's lazy check, or the next boot, calls
// it unknown.
func (s *Sender) finish(ctx context.Context, sc authctx.Scope, rec *SendRecord, status, msgID, code string, started time.Time) {
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.writeTimeout)
	defer cancel()
	var providerMsgID, errorCode *string
	if msgID != "" {
		providerMsgID = &msgID
	}
	if code != "" {
		errorCode = &code
	}
	if err := s.sends.Finish(writeCtx, sc, rec.ID, status, providerMsgID, errorCode); err != nil {
		s.log.Error("group notice: recording the send outcome failed",
			"record_id", rec.ID, "class_id", rec.ClassID, "status", status, "error", err)
	}
	now := time.Now()
	rec.Status, rec.ProviderMsgID, rec.ErrorCode, rec.FinishedAt = status, providerMsgID, errorCode, &now
	s.logSend(rec, code, started)
	s.publish(sc, rec, code)
}

// logSend writes the one line every send leaves. The text and the group
// name stay out of it.
func (s *Sender) logSend(rec *SendRecord, code string, started time.Time) {
	s.log.Info("group notice: send",
		"record_id", rec.ID,
		"class_id", rec.ClassID,
		"period_id", rec.BillingPeriodID,
		"notice_key", rec.NoticeKey,
		"channel", rec.Channel,
		"status", rec.Status,
		"error_code", code,
		"duration_ms", time.Since(started).Milliseconds())
}

func (s *Sender) publish(sc authctx.Scope, rec *SendRecord, code string) {
	if s.notices.bus == nil {
		return
	}
	s.notices.bus.Publish(ClassGroupNoticeSent{
		OccurredAt: s.notices.now(),
		CenterID:   sc.CenterID,
		ClassID:    rec.ClassID,
		PeriodID:   rec.BillingPeriodID,
		ActorID:    sc.TeacherID,
		RecordID:   rec.ID,
		NoticeKey:  rec.NoticeKey,
		Channel:    rec.Channel,
		Status:     rec.Status,
		ErrorCode:  code,
	})
}

// recordView is the record as the history lists it, with the sender's name;
// the in-memory record stands in if the read fails.
func (s *Sender) recordView(ctx context.Context, sc authctx.Scope, rec *SendRecord) *NoticeRecord {
	rows, err := s.sends.History(ctx, sc, rec.ClassID, rec.NoticeKey)
	if err == nil {
		for _, row := range rows {
			if row.ID == rec.ID {
				view := noticeRecord(row)
				return &view
			}
		}
	}
	view := noticeRecord(*rec)
	return &view
}

// newSendRecord is the row of one attempt at the notice in the class's bound
// group, sent by the caller.
func newSendRecord(sc authctx.Scope, classID uuid.UUID, notice *Notice, binding *classgroups.Binding, channel, status string) *SendRecord {
	return &SendRecord{
		ID:              id.New(),
		ClassID:         classID,
		BillingPeriodID: notice.PeriodID,
		NoticeKey:       notice.Key,
		GroupID:         binding.GroupID,
		GroupName:       binding.GroupName,
		Channel:         channel,
		Status:          status,
		TemplateBody:    notice.TemplateBody,
		RenderedText:    notice.Rendered.Text,
		SentBy:          &sc.TeacherID,
	}
}

// sendOutcome maps SendGroup's result onto the row's status and error code.
// Only zalo.ErrOutcomeUnknown can follow a request Zalo may have received;
// every other error is a send that did not go out.
func sendOutcome(err error) (status, code string) {
	switch {
	case err == nil:
		return StatusSent, ""
	case errors.Is(err, zalo.ErrOutcomeUnknown):
		return StatusUnknown, ""
	case errors.Is(err, zalo.ErrAccountChanged):
		return StatusFailed, CodeZaloAccountChanged
	case errors.Is(err, zalo.ErrGroupUnavailable):
		return StatusFailed, CodeGroupUnavailable
	case errors.Is(err, zalo.ErrGroupE2EE):
		return StatusFailed, CodeGroupE2EE
	case errors.Is(err, zalo.ErrGroupLocked):
		return StatusFailed, CodeGroupLocked
	case errors.Is(err, zalo.ErrMentionNotAllowed):
		return StatusFailed, CodeMentionNotAllowed
	case errors.Is(err, zalo.ErrLinkExpired):
		return StatusFailed, CodeZaloLinkExpired
	case errors.Is(err, zalo.ErrNotLinked):
		return StatusFailed, CodeZaloNotLinked
	default:
		return StatusFailed, CodeZaloNotDelivered
	}
}

func busyFailure(err error, text string) error {
	switch {
	case errors.Is(err, notifications.ErrZaloBusyDMRun):
		return withText(errZaloBusyDMRun(), text)
	case errors.Is(err, notifications.ErrRunBusy):
		return withText(errZaloBusyGroup(), text)
	default:
		return apperror.Internal(err)
	}
}

func tooLongFailure(e *TooLongError, text string) error {
	failure := withText(e.app(), text)
	units, maxUnits := e.Units, e.Max
	failure.Details.Units, failure.Details.MaxUnits = &units, &maxUnits
	return failure
}

func withText(app *apperror.AppError, text string) *SendError {
	return &SendError{App: app, Details: SendErrorDetails{RenderedText: text}}
}

func withRecord(app *apperror.AppError, text string, recordID uuid.UUID) *SendError {
	failure := withText(app, text)
	rid := recordID.String()
	failure.Details.RecordID = &rid
	return failure
}
