package classes

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
)

// Tuition models, mirroring the CHECK constraint on classes.tuition_model. A
// per-session class bills attended sessions at the period close; a cycle
// class collects N sessions' tuition up front.
const (
	TuitionPerSession = "per_session"
	TuitionCycle      = "cycle"
)

// Cycle parameter bounds, mirroring the CHECK constraints on classes.
const (
	minCycleSessions = 1
	maxCycleSessions = 60
	maxCycleDueDays  = 60
)

// Preview result statuses: a cycle fits the timetable, or the timetable has
// fewer counted dates left than one cycle needs.
const (
	PreviewOK               = "ok"
	PreviewScheduleTooShort = "schedule_too_short"
)

// ProjectedSession is one date on a class's projected calendar. Counted is
// false only for a cancelled session: attendance never matters. OffSchedule
// marks a stored session on a date the timetable does not produce (a makeup
// class); SessionID is nil for a projected date that has no row yet. The
// sessions feature builds these (classes cannot import it), and the type
// lives here so the projection's consumers in this package need no mapping.
type ProjectedSession struct {
	Date         time.Time
	Status       string
	Counted      bool
	OffSchedule  bool
	CancelReason *string
	SessionID    *uuid.UUID
}

// SessionProjector is the read-only projection of a class's calendar.
// *sessions.Service satisfies it — declared here because sessions already
// imports classes.
type SessionProjector interface {
	// Today is teacherID's current calendar day at UTC midnight.
	Today(ctx context.Context, teacherID uuid.UUID) (time.Time, error)
	// ProjectClass lists a stored class's calendar from `from` on, ending at
	// its count-th counted date or when the timetable and the stored
	// sessions run out. It never writes.
	ProjectClass(ctx context.Context, sc authctx.Scope, class *Class, from time.Time, count int) ([]ProjectedSession, error)
	// ProjectDraft is ProjectClass for a class that is not saved yet: only
	// the timetable counts, since no session exists.
	ProjectDraft(ctx context.Context, teacherID uuid.UUID, class *Class, schedules []Schedule, from time.Time, count int) ([]ProjectedSession, error)
}

// SetSessionProjector wires the projection in after the sessions service
// exists; the tuition previews answer 500 while it is unset.
func (s *Service) SetSessionProjector(p SessionProjector) {
	s.projector = p
}

// TuitionRequest is the "tuition" group of POST /classes. The price is the
// class's default_unit_price; the cycle fields are required for "cycle" and
// ignored for "per_session". Model is required whenever the group is sent.
// It carries no binding tags: the service validates the group so every
// error is keyed "tuition.<field>".
type TuitionRequest struct {
	Model        string `json:"model" enums:"per_session,cycle"`
	SessionCount *int   `json:"session_count"`
	DueDays      *int   `json:"due_days"`
	RemindAt     *int   `json:"remind_at"`
}

// UpdateTuitionRequest is the body of PUT /classes/{id}/tuition: the whole
// tuition setting of the class, price included.
type UpdateTuitionRequest struct {
	Model            string `json:"model" binding:"required,oneof=per_session cycle" enums:"per_session,cycle"`
	DefaultUnitPrice *int64 `json:"default_unit_price" binding:"required,min=0"`
	SessionCount     *int   `json:"session_count"`
	DueDays          *int   `json:"due_days"`
	RemindAt         *int   `json:"remind_at"`
	// EnrollmentPriceMode answers a switch from cycle to per-session tuition
	// while open enrollments carry a price other than default_unit_price:
	// apply_class_price sets them to it, keep leaves them. Required only
	// then; ignored otherwise.
	EnrollmentPriceMode *string `json:"enrollment_price_mode" enums:"apply_class_price,keep"`
}

// TuitionResponse is the class's tuition setting. The cycle fields are null
// for a per-session class; the price is the class's default_unit_price.
type TuitionResponse struct {
	Model        string `json:"model" enums:"per_session,cycle"`
	SessionCount *int   `json:"session_count"`
	DueDays      *int   `json:"due_days"`
	RemindAt     *int   `json:"remind_at"`
}

// TuitionPreviewQuery holds the GET preview's overrides; each absent value
// falls back to what the class stores.
type TuitionPreviewQuery struct {
	SessionCount     *int   `form:"session_count"`
	DefaultUnitPrice *int64 `form:"default_unit_price"`
	DueDays          *int   `form:"due_days"`
	RemindAt         *int   `form:"remind_at"`
}

// DraftTuitionPreviewRequest previews a cycle for a class that is not saved
// yet, from the create form's dates and timetable.
type DraftTuitionPreviewRequest struct {
	StartDate        string            `json:"start_date" binding:"required,datetime=2006-01-02"`
	EndDate          string            `json:"end_date" binding:"omitempty,datetime=2006-01-02"`
	Schedules        []ScheduleRequest `json:"schedules" binding:"required,min=1,dive"`
	DefaultUnitPrice *int64            `json:"default_unit_price"`
	SessionCount     *int              `json:"session_count"`
	DueDays          *int              `json:"due_days"`
	RemindAt         *int              `json:"remind_at"`
}

// TuitionPreviewResponse describes the next cycle the setting would open.
// With status "schedule_too_short" the timetable has only available_sessions
// counted dates left: projected_end, due_date and prompt_date are null, and
// first_day is null too when no date is left at all. prompt_date is the
// session after which remind_at sessions remain; it is null when remind_at is
// absent. tuition_per_cycle = session_count × default_unit_price.
type TuitionPreviewResponse struct {
	Status            string  `json:"status" enums:"ok,schedule_too_short"`
	From              string  `json:"from"`
	SessionCount      int     `json:"session_count"`
	AvailableSessions int     `json:"available_sessions"`
	FirstDay          *string `json:"first_day"`
	ProjectedEnd      *string `json:"projected_end"`
	DueDate           *string `json:"due_date"`
	PromptDate        *string `json:"prompt_date"`
	DefaultUnitPrice  int64   `json:"default_unit_price"`
	TuitionPerCycle   int64   `json:"tuition_per_cycle"`
}

// tuitionSetting is a validated tuition configuration; the cycle fields are
// nil for a per-session class.
type tuitionSetting struct {
	model        string
	sessionCount *int
	dueDays      *int
	remindAt     *int
}

func (t tuitionSetting) cycle() bool { return t.model == TuitionCycle }

// apply writes the setting onto the class row.
func (t tuitionSetting) apply(class *Class) {
	class.TuitionModel = t.model
	class.CycleSessionCount = t.sessionCount
	class.CycleDueDays = t.dueDays
	class.CycleRemindAt = t.remindAt
}

// tuitionOf maps a class onto its wire tuition setting. A row read before the
// column existed in a fixture carries "", which is the per-session default.
func tuitionOf(class *Class) TuitionResponse {
	model := class.TuitionModel
	if model == "" {
		model = TuitionPerSession
	}
	return TuitionResponse{
		Model:        model,
		SessionCount: class.CycleSessionCount,
		DueDays:      class.CycleDueDays,
		RemindAt:     class.CycleRemindAt,
	}
}

// cycleFieldErrors checks the cycle parameters against the bounds every
// surface shares: N in 1–60, due days in 0–60, and 1 ≤ k < N. Keys carry
// prefix so a nested group reports "tuition.session_count". With requireAll
// false, an absent due_days or remind_at is accepted (a preview shows what
// it can); session_count is always required.
func cycleFieldErrors(prefix string, n, due, k *int, requireAll bool) map[string]string {
	fields := map[string]string{}
	switch {
	case n == nil:
		fields[prefix+"session_count"] = "is required for cycle tuition"
	case *n < minCycleSessions || *n > maxCycleSessions:
		fields[prefix+"session_count"] = fmt.Sprintf("must be between %d and %d", minCycleSessions, maxCycleSessions)
	}
	switch {
	case due == nil && requireAll:
		fields[prefix+"due_days"] = "is required for cycle tuition"
	case due != nil && (*due < 0 || *due > maxCycleDueDays):
		fields[prefix+"due_days"] = fmt.Sprintf("must be between 0 and %d", maxCycleDueDays)
	}
	switch {
	case k == nil && requireAll:
		fields[prefix+"remind_at"] = "is required for cycle tuition"
	case k != nil && *k < 1:
		fields[prefix+"remind_at"] = "must be at least 1"
	case k != nil && n != nil && *k >= *n:
		fields[prefix+"remind_at"] = "must be less than session_count"
	}
	return fields
}

// checkCyclePrice is the price rule of a cycle: above zero, and small enough
// that one cycle's tuition fits in BIGINT.
func checkCyclePrice(fields map[string]string, field string, price int64, n *int) {
	switch {
	case price <= 0:
		fields[field] = "must be greater than 0 for cycle tuition"
	case n != nil && *n > 0 && price > math.MaxInt64/int64(*n):
		fields[field] = "is too large"
	}
}

// parseTuition validates a requested model and cycle fields, the price
// aside: callers check it once it is resolved.
func parseTuition(prefix, model string, n, due, k *int) (tuitionSetting, error) {
	switch model {
	case TuitionPerSession:
		return tuitionSetting{model: TuitionPerSession}, nil
	case "":
		return tuitionSetting{}, apperror.Invalid("validation failed",
			map[string]string{prefix + "model": "is required"})
	case TuitionCycle:
	default:
		return tuitionSetting{}, apperror.Invalid("validation failed",
			map[string]string{prefix + "model": "must be one of: per_session, cycle"})
	}
	if fields := cycleFieldErrors(prefix, n, due, k, true); len(fields) > 0 {
		return tuitionSetting{}, apperror.Invalid("validation failed", fields)
	}
	return tuitionSetting{model: TuitionCycle, sessionCount: intCopy(n), dueDays: intCopy(due), remindAt: intCopy(k)}, nil
}

func intCopy(v *int) *int {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}

// tuitionForCreate resolves POST /classes' tuition group. Choosing cycle
// tuition is an owner decision, so a member who sends it gets 403 even
// though they may create the class itself.
func tuitionForCreate(sc authctx.Scope, req *TuitionRequest) error {
	if req != nil && req.Model == TuitionCycle && !sc.IsOwner {
		return apperror.Forbidden("only the center owner can set cycle tuition")
	}
	return nil
}

// UpdateTuition replaces the class's tuition setting and price. It is owner
// only, and a cycle needs a scheduled class: a self-paced class has no
// timetable to count sessions on. The setting creates no cycle and no
// invoice. Leaving cycle tuition freezes the class's cycle chain in the same
// transaction, or is refused while a cycle is running.
func (s *Service) UpdateTuition(ctx context.Context, sc authctx.Scope, classID uuid.UUID, req UpdateTuitionRequest) (*Class, error) {
	if !sc.IsOwner {
		return nil, apperror.Forbidden("only the center owner can change a class's tuition")
	}
	setting, err := parseTuition("", req.Model, req.SessionCount, req.DueDays, req.RemindAt)
	if err != nil {
		return nil, err
	}
	if req.DefaultUnitPrice == nil {
		return nil, apperror.Invalid("validation failed", map[string]string{"default_unit_price": "is required"})
	}
	price := *req.DefaultUnitPrice
	if price < 0 {
		return nil, apperror.Invalid("validation failed", map[string]string{"default_unit_price": "must be at least 0"})
	}
	if setting.cycle() {
		fields := map[string]string{}
		checkCyclePrice(fields, "default_unit_price", price, setting.sessionCount)
		if len(fields) > 0 {
			return nil, apperror.Invalid("validation failed", fields)
		}
	}

	var class *Class
	err = s.withinTx(ctx, sc.TeacherID, func(ctx context.Context) error {
		if s.cycles != nil {
			if err := s.cycles.BeginTuitionChange(ctx, sc, classID); err != nil {
				return err
			}
		}
		if _, err := s.repo.LockScoped(ctx, sc, classID); err != nil {
			return err
		}
		var err error
		if class, err = s.repo.GetByID(ctx, sc, classID); err != nil {
			return err
		}
		if setting.cycle() && class.StudyMode != StudyModeScheduled {
			return tuitionCycleNeedsScheduleError()
		}
		if s.cycles != nil && class.TuitionModel == TuitionCycle && !setting.cycle() {
			publish, err := s.cycles.SwitchToPerSession(ctx, sc, class, price, req.EnrollmentPriceMode)
			if err != nil {
				return err
			}
			notices, _ := ctx.Value(afterCommitKey{}).(*afterCommit)
			notices.fns = append(notices.fns, publish)
		}
		setting.apply(class)
		class.DefaultUnitPrice = price
		return s.repo.Update(ctx, class)
	})
	if err != nil {
		return nil, translate(err)
	}
	return class, nil
}

// PreviewTuition previews the next cycle of a stored class. Each query value
// overrides the stored setting, so the config card can preview an unsaved
// edit; the price falls back to default_unit_price. The cycle starts on the
// first counted date on or after the later of the class start and the class
// teacher's today.
func (s *Service) PreviewTuition(ctx context.Context, sc authctx.Scope, classID uuid.UUID, q TuitionPreviewQuery) (*TuitionPreviewResponse, error) {
	class, err := s.GetReadable(ctx, sc, classID)
	if err != nil {
		return nil, err
	}
	in := previewInput{
		sessionCount: firstInt(q.SessionCount, class.CycleSessionCount),
		dueDays:      firstInt(q.DueDays, class.CycleDueDays),
		remindAt:     firstInt(q.RemindAt, class.CycleRemindAt),
		price:        class.DefaultUnitPrice,
	}
	if q.DefaultUnitPrice != nil {
		in.price = *q.DefaultUnitPrice
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	projector, err := s.sessionProjector()
	if err != nil {
		return nil, err
	}
	today, err := projector.Today(ctx, class.TeacherID)
	if err != nil {
		return nil, err
	}
	from := laterDate(dateOnly(class.StartDate), today)
	entries, err := projector.ProjectClass(ctx, sc, class, from, *in.sessionCount)
	if err != nil {
		return nil, err
	}
	resp := buildTuitionPreview(entries, in, from)
	return &resp, nil
}

// PreviewDraftTuition previews the first cycle of a class the caller is
// about to create, from the form's dates and timetable. "Today" is the
// caller's own, since the class will be theirs.
func (s *Service) PreviewDraftTuition(ctx context.Context, sc authctx.Scope, req DraftTuitionPreviewRequest) (*TuitionPreviewResponse, error) {
	startDate, err := parseDate("start_date", req.StartDate)
	if err != nil {
		return nil, err
	}
	endDate, err := parseDatePtr("end_date", req.EndDate)
	if err != nil {
		return nil, err
	}
	if err := validateDateRange(startDate, endDate); err != nil {
		return nil, err
	}
	in := previewInput{sessionCount: req.SessionCount, dueDays: req.DueDays, remindAt: req.RemindAt}
	if req.DefaultUnitPrice != nil {
		in.price = *req.DefaultUnitPrice
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	schedules := make([]Schedule, len(req.Schedules))
	for i, sr := range req.Schedules {
		schedule, err := scheduleFromRequest(sc.TeacherID, sc.CenterID, uuid.Nil, startDate, sr)
		if err != nil {
			return nil, err
		}
		schedules[i] = *schedule
	}
	projector, err := s.sessionProjector()
	if err != nil {
		return nil, err
	}
	today, err := projector.Today(ctx, sc.TeacherID)
	if err != nil {
		return nil, err
	}
	from := laterDate(dateOnly(startDate), today)
	draft := &Class{StartDate: startDate, EndDate: endDate, StudyMode: StudyModeScheduled}
	entries, err := projector.ProjectDraft(ctx, sc.TeacherID, draft, schedules, from, *in.sessionCount)
	if err != nil {
		return nil, err
	}
	resp := buildTuitionPreview(entries, in, from)
	return &resp, nil
}

func (s *Service) sessionProjector() (SessionProjector, error) {
	if s.projector == nil {
		return nil, apperror.Internal(errors.New("classes: session projector is not wired"))
	}
	return s.projector, nil
}

// previewInput is the cycle a preview describes. Only the session count and
// a positive price are required: due date and prompt date are shown when
// their parameter is given.
type previewInput struct {
	sessionCount *int
	dueDays      *int
	remindAt     *int
	price        int64
}

func (in previewInput) validate() error {
	fields := cycleFieldErrors("", in.sessionCount, in.dueDays, in.remindAt, false)
	checkCyclePrice(fields, "default_unit_price", in.price, in.sessionCount)
	if len(fields) > 0 {
		return apperror.Invalid("validation failed", fields)
	}
	return nil
}

// buildTuitionPreview reads the cycle off the projected calendar: its first
// day is the first counted date, its end the N-th, the due date falls due
// days after the first day, and the prompt comes after the (N−k)-th counted
// date, when k sessions remain. Fewer than N counted dates is the typed
// "schedule too short" result rather than an error, so the form can say why.
func buildTuitionPreview(entries []ProjectedSession, in previewInput, from time.Time) TuitionPreviewResponse {
	n := *in.sessionCount
	counted := make([]time.Time, 0, n)
	for _, e := range entries {
		if e.Counted && len(counted) < n {
			counted = append(counted, e.Date)
		}
	}
	resp := TuitionPreviewResponse{
		Status:            PreviewOK,
		From:              from.Format(dateLayout),
		SessionCount:      n,
		AvailableSessions: len(counted),
		DefaultUnitPrice:  in.price,
		TuitionPerCycle:   int64(n) * in.price,
	}
	if len(counted) > 0 {
		resp.FirstDay = formatDatePtr(&counted[0])
	}
	if len(counted) < n {
		resp.Status = PreviewScheduleTooShort
		return resp
	}
	resp.ProjectedEnd = formatDatePtr(&counted[n-1])
	if in.dueDays != nil {
		due := counted[0].AddDate(0, 0, *in.dueDays)
		resp.DueDate = formatDatePtr(&due)
	}
	if in.remindAt != nil && *in.remindAt >= 1 && *in.remindAt < n {
		resp.PromptDate = formatDatePtr(&counted[n-*in.remindAt-1])
	}
	return resp
}

func firstInt(override, stored *int) *int {
	if override != nil {
		return override
	}
	return stored
}

func laterDate(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// tuitionCycleNeedsScheduleError refuses cycle tuition on a self-paced class.
func tuitionCycleNeedsScheduleError() error {
	appErr := apperror.New(CodeTuitionCycleNeedsSchedule, http.StatusConflict,
		"cycle tuition needs a scheduled class")
	appErr.Fields = map[string]string{"model": "cycle tuition needs a scheduled class"}
	appErr.Err = ErrTuitionCycleNeedsSchedule
	return appErr
}

// tuitionLockedError refuses a PUT /classes/{id} change that would break a
// cycle class: its price moves only with its tuition setting, and it must
// stay scheduled.
func tuitionLockedError(code, field, msg string, cause error) error {
	appErr := apperror.New(code, http.StatusConflict, msg)
	appErr.Fields = map[string]string{field: msg}
	appErr.Err = cause
	return appErr
}
