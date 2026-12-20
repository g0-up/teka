package groupnotice

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/schedulelinks"
	"teka/apps/api/internal/features/statements"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/events"
)

// ClassReader resolves a class through the caller's write gate.
type ClassReader interface {
	Get(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*classes.Class, error)
}

// FactsReader is the statements entry point for what a notice may print
// about a billing period.
type FactsReader interface {
	GroupNoticeFacts(ctx context.Context, sc authctx.Scope, classID, periodID uuid.UUID) (statements.GroupNoticeFacts, error)
	LatestGroupNoticePeriod(ctx context.Context, sc authctx.Scope, classID uuid.UUID, model string) (uuid.UUID, bool, error)
}

// ScheduleLinkReader reads the class's public schedule link.
type ScheduleLinkReader interface {
	Get(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*schedulelinks.LinkResponse, error)
}

// CenterReader reads the center's monthly due day (nil when unset).
type CenterReader interface {
	MonthlyDueDay(ctx context.Context, centerID uuid.UUID) (*int, error)
}

// Publisher is the slice of the event bus the service needs.
type Publisher interface {
	Publish(e events.Event)
}

// Service owns group notice templates and their rendering. Every route is
// the owner's: the notice speaks for the center to every family of a class.
type Service struct {
	repo    Repository
	classes ClassReader
	facts   FactsReader
	links   ScheduleLinkReader
	centers CenterReader
	bus     Publisher
	now     func() time.Time
	// today is the business date (Vietnam) the class schedule is read on
	// when no period is known.
	today func() time.Time
}

// NewService builds the service. bus may be nil, which drops the audit
// events.
func NewService(repo Repository, classReader ClassReader, facts FactsReader, links ScheduleLinkReader, centerReader CenterReader, bus Publisher) *Service {
	return &Service{
		repo:    repo,
		classes: classReader,
		facts:   facts,
		links:   links,
		centers: centerReader,
		bus:     bus,
		now:     time.Now,
		today:   classes.Today,
	}
}

// Notice is a class's group notice for one period, rendered from the
// template that applies to the class now.
type Notice struct {
	Rendered Rendered
	// TemplateBody is the normalised template the text was rendered from.
	TemplateBody string
	Level        string
	Model        Model
	PeriodID     uuid.UUID
	Facts        statements.GroupNoticeFacts
	// Key identifies the notice across retries: see NoticeKey.
	Key string
}

// NoticeKey is the key of the notice about a period: "cycle:<period_id>" for
// a cycle, "month:YYYY-MM" for a month, so the periods of two teachers in
// one month share one notice.
func NoticeKey(periodID uuid.UUID, f statements.GroupNoticeFacts) string {
	if f.IsCycle() {
		return "cycle:" + periodID.String()
	}
	return fmt.Sprintf("month:%04d-%02d", f.Year, f.Month)
}

// CenterTemplates returns the center's templates of both models with their
// defaults and variables, the length limit, and the monthly due day.
func (s *Service) CenterTemplates(ctx context.Context, sc authctx.Scope) (*CenterTemplatesResponse, error) {
	if err := requireOwner(sc); err != nil {
		return nil, err
	}
	stored, err := s.repo.CenterTemplates(ctx, sc)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	dueDay, err := s.centers.MonthlyDueDay(ctx, sc.CenterID)
	if err != nil {
		return nil, err
	}
	resp := &CenterTemplatesResponse{MaxUnits: MaxNoticeUnits, MonthlyDueDay: dueDay}
	for _, m := range Models {
		var t *Template
		if row, ok := stored[m]; ok {
			t = &row
		}
		mt := modelTemplates(m, t)
		if m == ModelCycle {
			resp.Cycle = mt
		} else {
			resp.PerSession = mt
		}
	}
	return resp, nil
}

// SaveCenterTemplate stores the center's template for model. A body with
// any problem answers 422 TEMPLATE_INVALID with all of them.
func (s *Service) SaveCenterTemplate(ctx context.Context, sc authctx.Scope, model string, req TemplateRequest) (*ModelTemplates, error) {
	if err := requireOwner(sc); err != nil {
		return nil, err
	}
	m, ok := ParseModel(model)
	if !ok {
		return nil, errInvalidModel()
	}
	body, err := validBody(m, req.Body)
	if err != nil {
		return nil, err
	}
	before, err := s.repo.Upsert(ctx, sc, nil, m, body, sc.TeacherID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	s.publishChange(sc, uuid.Nil, LevelCenter, m, ActionUpdate, before, body)
	return s.centerModel(ctx, sc, m)
}

// ResetCenterTemplate removes the center's template for model, so the system
// default applies again. Resetting a model with no template succeeds.
func (s *Service) ResetCenterTemplate(ctx context.Context, sc authctx.Scope, model string) (*ModelTemplates, error) {
	if err := requireOwner(sc); err != nil {
		return nil, err
	}
	m, ok := ParseModel(model)
	if !ok {
		return nil, errInvalidModel()
	}
	before, err := s.repo.Delete(ctx, sc, nil, m)
	switch {
	case errors.Is(err, ErrNoTemplate):
	case err != nil:
		return nil, apperror.Internal(err)
	default:
		s.publishChange(sc, uuid.Nil, LevelCenter, m, ActionReset, before, "")
	}
	return s.centerModel(ctx, sc, m)
}

// ClassTemplate returns the template that applies to the class for its
// current billing model and the level it comes from.
func (s *Service) ClassTemplate(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*ClassTemplateResponse, error) {
	class, m, err := s.ownedClass(ctx, sc, classID)
	if err != nil {
		return nil, err
	}
	return s.classTemplate(ctx, sc, class.ID, m)
}

// SaveClassTemplate stores the class's own template for its current billing
// model. A template stored for the other model is kept and applies again if
// the class switches back.
func (s *Service) SaveClassTemplate(ctx context.Context, sc authctx.Scope, classID uuid.UUID, req TemplateRequest) (*ClassTemplateResponse, error) {
	class, m, err := s.ownedClass(ctx, sc, classID)
	if err != nil {
		return nil, err
	}
	body, err := validBody(m, req.Body)
	if err != nil {
		return nil, err
	}
	before, err := s.repo.Upsert(ctx, sc, &class.ID, m, body, sc.TeacherID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	s.publishChange(sc, class.ID, LevelClass, m, ActionUpdate, before, body)
	return s.classTemplate(ctx, sc, class.ID, m)
}

// ResetClassTemplate removes the class's own template for its current
// billing model, so the center's (or the system default) applies again.
func (s *Service) ResetClassTemplate(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*ClassTemplateResponse, error) {
	class, m, err := s.ownedClass(ctx, sc, classID)
	if err != nil {
		return nil, err
	}
	before, err := s.repo.Delete(ctx, sc, &class.ID, m)
	switch {
	case errors.Is(err, ErrNoTemplate):
	case err != nil:
		return nil, apperror.Internal(err)
	default:
		s.publishChange(sc, class.ID, LevelClass, m, ActionReset, before, "")
	}
	return s.classTemplate(ctx, sc, class.ID, m)
}

// Preview renders req.Body, or the class's effective template, for the
// named period or else the class's latest one. A named period must belong
// to the class (404) and match its billing model (422). Template problems
// come back in the response rather than as an error, so an editor can show
// them while the owner types.
func (s *Service) Preview(ctx context.Context, sc authctx.Scope, classID uuid.UUID, req PreviewRequest) (*PreviewResponse, error) {
	class, m, err := s.ownedClass(ctx, sc, classID)
	if err != nil {
		return nil, err
	}
	resp := &PreviewResponse{MaxUnits: MaxNoticeUnits, Model: m}
	var body string
	if req.Body != nil {
		body = Normalize(*req.Body)
	} else {
		var level string
		body, level, _, err = s.effective(ctx, sc, class.ID, m)
		if err != nil {
			return nil, err
		}
		resp.Level = level
	}

	periodID, facts, err := s.previewPeriod(ctx, sc, class.ID, m, req.PeriodID)
	if err != nil {
		return nil, err
	}
	if facts != nil {
		resp.Period = previewPeriod(periodID, *facts)
	}
	values, err := s.values(ctx, sc, class, facts)
	if err != nil {
		return nil, err
	}

	resp.Problems = Validate(m, body)
	rendered, err := Render(m, body, values)
	var tooLong *TooLongError
	switch {
	case errors.As(err, &tooLong):
		if !hasProblem(resp.Problems, ProblemTooLong) {
			resp.Problems = append(resp.Problems, Problem{Code: ProblemTooLong,
				Message: fmt.Sprintf("Thông báo dài %d ký tự, tối đa %d", tooLong.Units, tooLong.Max)})
		}
	case errors.Is(err, ErrInvalidTemplate):
		// The problems are already listed; there is no text to show.
	case err != nil:
		return nil, apperror.Internal(err)
	}
	resp.Text = rendered.Text
	resp.Units = rendered.Units
	resp.Dropped = rendered.Dropped
	resp.Mentions = make([]MentionView, 0, len(rendered.Mentions))
	for _, mention := range rendered.Mentions {
		resp.Mentions = append(resp.Mentions, MentionView{Pos: mention.Pos, Len: mention.Len})
	}
	return resp, nil
}

// RenderForClass renders the class's notice for periodID with the template
// that applies to the class now. The period must belong to the class (404)
// and match its billing model (422 PERIOD_MODEL_MISMATCH); whether a cycle
// is issued or a month closed is left to the caller, through Notice.Facts.
// A notice over MaxNoticeUnits returns the Notice together with a
// *TooLongError (errors.Is ErrTooLong), so the caller can still offer the
// text for copying.
func (s *Service) RenderForClass(ctx context.Context, sc authctx.Scope, classID, periodID uuid.UUID) (*Notice, error) {
	class, m, err := s.ownedClass(ctx, sc, classID)
	if err != nil {
		return nil, err
	}
	return s.renderClassNotice(ctx, sc, class, m, periodID)
}

// renderClassNotice is RenderForClass for a class already resolved through
// ownedClass.
func (s *Service) renderClassNotice(ctx context.Context, sc authctx.Scope, class *classes.Class, m Model, periodID uuid.UUID) (*Notice, error) {
	facts, err := s.facts.GroupNoticeFacts(ctx, sc, class.ID, periodID)
	if err != nil {
		return nil, err
	}
	if err := checkPeriodModel(m, facts); err != nil {
		return nil, err
	}
	body, level, _, err := s.effective(ctx, sc, class.ID, m)
	if err != nil {
		return nil, err
	}
	values, err := s.values(ctx, sc, class, &facts)
	if err != nil {
		return nil, err
	}
	rendered, err := Render(m, body, values)
	notice := &Notice{
		Rendered:     rendered,
		TemplateBody: body,
		Level:        level,
		Model:        m,
		PeriodID:     periodID,
		Facts:        facts,
		Key:          NoticeKey(periodID, facts),
	}
	if err != nil {
		if errors.Is(err, ErrTooLong) {
			return notice, err
		}
		return nil, err
	}
	return notice, nil
}

// previewPeriod resolves the period a preview speaks about: the named one,
// else the class's latest. facts is nil when the class has none yet.
func (s *Service) previewPeriod(ctx context.Context, sc authctx.Scope, classID uuid.UUID, m Model, named *uuid.UUID) (uuid.UUID, *statements.GroupNoticeFacts, error) {
	var periodID uuid.UUID
	if named != nil {
		periodID = *named
	} else {
		latest, found, err := s.facts.LatestGroupNoticePeriod(ctx, sc, classID, string(m))
		if err != nil {
			return uuid.Nil, nil, err
		}
		if !found {
			return uuid.Nil, nil, nil
		}
		periodID = latest
	}
	facts, err := s.facts.GroupNoticeFacts(ctx, sc, classID, periodID)
	if err != nil {
		return uuid.Nil, nil, err
	}
	if err := checkPeriodModel(m, facts); err != nil {
		return uuid.Nil, nil, err
	}
	return periodID, &facts, nil
}

// values loads what the variables print. The schedule link counts only
// while it is active; the monthly due day is read for a month only.
func (s *Service) values(ctx context.Context, sc authctx.Scope, class *classes.Class, facts *statements.GroupNoticeFacts) (Values, error) {
	in := valueInput{class: class, facts: facts, today: s.today()}
	link, err := s.links.Get(ctx, sc, class.ID)
	if err != nil {
		return Values{}, err
	}
	if link != nil && link.Active && link.URL != nil {
		in.scheduleLink = *link.URL
	}
	if facts != nil && !facts.IsCycle() {
		day, err := s.centers.MonthlyDueDay(ctx, sc.CenterID)
		if err != nil {
			return Values{}, err
		}
		in.monthlyDueDay = day
	}
	return buildValues(in), nil
}

// effective resolves the template that applies to the class for model:
// the class's own, else the center's, else the system default.
func (s *Service) effective(ctx context.Context, sc authctx.Scope, classID uuid.UUID, m Model) (string, string, *Template, error) {
	t, err := s.repo.Find(ctx, sc, &classID, m)
	if err == nil {
		return t.Body, LevelClass, t, nil
	}
	if !errors.Is(err, ErrNoTemplate) {
		return "", "", nil, apperror.Internal(err)
	}
	t, err = s.repo.Find(ctx, sc, nil, m)
	if err == nil {
		return t.Body, LevelCenter, t, nil
	}
	if !errors.Is(err, ErrNoTemplate) {
		return "", "", nil, apperror.Internal(err)
	}
	return DefaultTemplate(m), LevelSystem, nil, nil
}

func (s *Service) classTemplate(ctx context.Context, sc authctx.Scope, classID uuid.UUID, m Model) (*ClassTemplateResponse, error) {
	body, level, t, err := s.effective(ctx, sc, classID, m)
	if err != nil {
		return nil, err
	}
	return &ClassTemplateResponse{
		ClassID:  classID,
		Model:    m,
		Level:    level,
		Body:     body,
		Stored:   storedTemplate(t),
		MaxUnits: MaxNoticeUnits,
		Catalog:  Catalog(m),
	}, nil
}

func (s *Service) centerModel(ctx context.Context, sc authctx.Scope, m Model) (*ModelTemplates, error) {
	t, err := s.repo.Find(ctx, sc, nil, m)
	if err != nil && !errors.Is(err, ErrNoTemplate) {
		return nil, apperror.Internal(err)
	}
	mt := modelTemplates(m, t)
	return &mt, nil
}

// ownedClass resolves the class for the owner and its billing model.
func (s *Service) ownedClass(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*classes.Class, Model, error) {
	if err := requireOwner(sc); err != nil {
		return nil, "", err
	}
	class, err := s.classes.Get(ctx, sc, classID)
	if errors.Is(err, classes.ErrNotFound) {
		return nil, "", apperror.NotFound("class")
	}
	if err != nil {
		return nil, "", err
	}
	m, ok := ParseModel(class.TuitionModel)
	if !ok {
		return nil, "", apperror.Internal(fmt.Errorf("class %s has tuition model %q", class.ID, class.TuitionModel))
	}
	return class, m, nil
}

func (s *Service) publishChange(sc authctx.Scope, classID uuid.UUID, level string, m Model, action, before, after string) {
	if s.bus == nil {
		return
	}
	s.bus.Publish(TemplateChanged{
		OccurredAt: s.now(),
		CenterID:   sc.CenterID,
		ClassID:    classID,
		ActorID:    sc.TeacherID,
		Level:      level,
		Model:      m,
		Action:     action,
		BeforeBody: before,
		AfterBody:  after,
	})
}

func requireOwner(sc authctx.Scope) error {
	if !sc.IsOwner {
		return apperror.Forbidden("chỉ chủ trung tâm được soạn thông báo nhóm")
	}
	return nil
}

// validBody normalises body and refuses it with every problem it has.
func validBody(m Model, body string) (string, error) {
	body = Normalize(body)
	if problems := Validate(m, body); len(problems) > 0 {
		return "", &TemplateError{Problems: problems}
	}
	return body, nil
}

func modelTemplates(m Model, t *Template) ModelTemplates {
	return ModelTemplates{
		Model:    m,
		Template: storedTemplate(t),
		Default:  DefaultTemplate(m),
		Catalog:  Catalog(m),
	}
}

func storedTemplate(t *Template) *StoredTemplate {
	if t == nil {
		return nil
	}
	return &StoredTemplate{Body: t.Body, UpdatedAt: t.UpdatedAt, UpdatedBy: t.UpdatedBy}
}

func previewPeriod(periodID uuid.UUID, f statements.GroupNoticeFacts) *PreviewPeriod {
	p := &PreviewPeriod{ID: periodID, Issued: f.Issued, Closed: f.Closed}
	if f.IsCycle() {
		p.Kind = "cycle"
		p.Label = fmt.Sprintf("Đợt %d", f.CycleNo)
	} else {
		p.Kind = "month"
		p.Label = "Tháng " + FormatMonth(f.Year, f.Month)
	}
	return p
}

func hasProblem(problems []Problem, code string) bool {
	return slices.ContainsFunc(problems, func(p Problem) bool { return p.Code == code })
}

// checkPeriodModel refuses a period of the other billing model: a cycle for
// a class billed per session, or a month for a class billed by cycle.
func checkPeriodModel(m Model, f statements.GroupNoticeFacts) error {
	if (m == ModelCycle) != f.IsCycle() {
		return errPeriodModelMismatch()
	}
	return nil
}
