package groupnotice

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/schedulelinks"
	"teka/apps/api/internal/features/statements"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/events"
)

type templateKey struct {
	class uuid.UUID // uuid.Nil for the center's template
	model Model
}

type fakeRepo struct {
	rows map[templateKey]Template
	err  error
}

func newFakeRepo() *fakeRepo { return &fakeRepo{rows: map[templateKey]Template{}} }

func keyOf(classID *uuid.UUID, m Model) templateKey {
	if classID == nil {
		return templateKey{model: m}
	}
	return templateKey{class: *classID, model: m}
}

func (r *fakeRepo) CenterTemplates(_ context.Context, _ authctx.Scope) (map[Model]Template, error) {
	out := map[Model]Template{}
	for k, t := range r.rows {
		if k.class == uuid.Nil {
			out[k.model] = t
		}
	}
	return out, r.err
}

func (r *fakeRepo) Find(_ context.Context, _ authctx.Scope, classID *uuid.UUID, m Model) (*Template, error) {
	if r.err != nil {
		return nil, r.err
	}
	t, ok := r.rows[keyOf(classID, m)]
	if !ok {
		return nil, ErrNoTemplate
	}
	return &t, nil
}

func (r *fakeRepo) Upsert(_ context.Context, sc authctx.Scope, classID *uuid.UUID, m Model, body string, actorID uuid.UUID) (string, error) {
	if r.err != nil {
		return "", r.err
	}
	k := keyOf(classID, m)
	before := r.rows[k].Body
	r.rows[k] = Template{ID: uuid.New(), CenterID: sc.CenterID, ClassID: classID, Model: m, Body: body, UpdatedBy: &actorID, UpdatedAt: time.Now()}
	return before, nil
}

func (r *fakeRepo) Delete(_ context.Context, _ authctx.Scope, classID *uuid.UUID, m Model) (string, error) {
	if r.err != nil {
		return "", r.err
	}
	k := keyOf(classID, m)
	t, ok := r.rows[k]
	if !ok {
		return "", ErrNoTemplate
	}
	delete(r.rows, k)
	return t.Body, nil
}

type fakeClasses map[uuid.UUID]*classes.Class

func (f fakeClasses) Get(_ context.Context, _ authctx.Scope, id uuid.UUID) (*classes.Class, error) {
	c, ok := f[id]
	if !ok {
		return nil, classes.ErrNotFound
	}
	return c, nil
}

type fakeFacts struct {
	periods map[uuid.UUID]statements.GroupNoticeFacts
	latest  map[Model]uuid.UUID
}

func (f *fakeFacts) GroupNoticeFacts(_ context.Context, _ authctx.Scope, _, periodID uuid.UUID) (statements.GroupNoticeFacts, error) {
	facts, ok := f.periods[periodID]
	if !ok {
		return statements.GroupNoticeFacts{}, apperror.NotFound("billing period")
	}
	return facts, nil
}

func (f *fakeFacts) LatestGroupNoticePeriod(_ context.Context, _ authctx.Scope, _ uuid.UUID, model string) (uuid.UUID, bool, error) {
	id, ok := f.latest[Model(model)]
	return id, ok, nil
}

type fakeLinks struct{ link schedulelinks.LinkResponse }

func (f *fakeLinks) Get(context.Context, authctx.Scope, uuid.UUID) (*schedulelinks.LinkResponse, error) {
	link := f.link
	return &link, nil
}

type fakeCenters struct{ day *int }

func (f fakeCenters) MonthlyDueDay(context.Context, uuid.UUID) (*int, error) { return f.day, nil }

type busRecorder struct{ events []events.Event }

func (b *busRecorder) Publish(e events.Event) { b.events = append(b.events, e) }

type fixture struct {
	svc      *Service
	repo     *fakeRepo
	facts    *fakeFacts
	links    *fakeLinks
	bus      *busRecorder
	owner    authctx.Scope
	cycle    *classes.Class
	perMonth *classes.Class
	cycleID  uuid.UUID
	monthID  uuid.UUID
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	fx := &fixture{
		repo:     newFakeRepo(),
		links:    &fakeLinks{},
		bus:      &busRecorder{},
		owner:    authctx.Scope{TeacherID: uuid.New(), CenterID: uuid.New(), IsOwner: true},
		cycle:    &classes.Class{ID: uuid.New(), Name: "Tiếng Anh 2", Code: "TA2", TuitionModel: classes.TuitionCycle},
		perMonth: &classes.Class{ID: uuid.New(), Name: "Toán 6A", Code: "T6A", TuitionModel: classes.TuitionPerSession},
		cycleID:  uuid.New(),
		monthID:  uuid.New(),
	}
	fx.facts = &fakeFacts{
		periods: map[uuid.UUID]statements.GroupNoticeFacts{fx.cycleID: *secondCycle(), fx.monthID: *december()},
		latest:  map[Model]uuid.UUID{},
	}
	fx.svc = NewService(fx.repo, fakeClasses{fx.cycle.ID: fx.cycle, fx.perMonth.ID: fx.perMonth},
		fx.facts, fx.links, fakeCenters{day: ptr(5)}, fx.bus)
	fx.svc.today = func() time.Time { return day("2026-12-20") }
	return fx
}

func requireStatus(t *testing.T, err error, status int, code string) {
	t.Helper()
	var app *apperror.AppError
	require.ErrorAs(t, err, &app)
	require.Equal(t, status, app.Status, err.Error())
	if code != "" {
		require.Equal(t, code, app.Code)
	}
}

func TestOnlyTheOwnerReachesTemplates(t *testing.T) {
	fx := newFixture(t)
	staff := fx.owner
	staff.IsOwner = false
	ctx := context.Background()
	body := TemplateRequest{Body: "Lớp {ten_lop}"}

	_, err := fx.svc.CenterTemplates(ctx, staff)
	requireStatus(t, err, http.StatusForbidden, "")
	_, err = fx.svc.SaveCenterTemplate(ctx, staff, "cycle", body)
	requireStatus(t, err, http.StatusForbidden, "")
	_, err = fx.svc.ResetCenterTemplate(ctx, staff, "cycle")
	requireStatus(t, err, http.StatusForbidden, "")
	_, err = fx.svc.ClassTemplate(ctx, staff, fx.cycle.ID)
	requireStatus(t, err, http.StatusForbidden, "")
	_, err = fx.svc.SaveClassTemplate(ctx, staff, fx.cycle.ID, body)
	requireStatus(t, err, http.StatusForbidden, "")
	_, err = fx.svc.ResetClassTemplate(ctx, staff, fx.cycle.ID)
	requireStatus(t, err, http.StatusForbidden, "")
	_, err = fx.svc.Preview(ctx, staff, fx.cycle.ID, PreviewRequest{})
	requireStatus(t, err, http.StatusForbidden, "")
	_, err = fx.svc.RenderForClass(ctx, staff, fx.cycle.ID, fx.cycleID)
	requireStatus(t, err, http.StatusForbidden, "")

	require.Empty(t, fx.repo.rows)
	require.Empty(t, fx.bus.events)
}

func TestTheClassTemplateFallsBackToTheCenterThenTheSystem(t *testing.T) {
	fx := newFixture(t)
	ctx := context.Background()

	got, err := fx.svc.ClassTemplate(ctx, fx.owner, fx.cycle.ID)
	require.NoError(t, err)
	require.Equal(t, LevelSystem, got.Level)
	require.Equal(t, DefaultCycleTemplate, got.Body)
	require.Nil(t, got.Stored)

	_, err = fx.svc.SaveCenterTemplate(ctx, fx.owner, "cycle", TemplateRequest{Body: "Trung tâm {ten_lop}"})
	require.NoError(t, err)
	got, err = fx.svc.ClassTemplate(ctx, fx.owner, fx.cycle.ID)
	require.NoError(t, err)
	require.Equal(t, LevelCenter, got.Level)
	require.Equal(t, "Trung tâm {ten_lop}", got.Body)

	got, err = fx.svc.SaveClassTemplate(ctx, fx.owner, fx.cycle.ID, TemplateRequest{Body: "Lớp {ten_lop}\r\nĐợt {dot_so}"})
	require.NoError(t, err)
	require.Equal(t, LevelClass, got.Level)
	require.Equal(t, "Lớp {ten_lop}\nĐợt {dot_so}", got.Body, "stored normalised")
	require.NotNil(t, got.Stored)

	// The per-session class of the same center is untouched by the cycle
	// templates.
	other, err := fx.svc.ClassTemplate(ctx, fx.owner, fx.perMonth.ID)
	require.NoError(t, err)
	require.Equal(t, LevelSystem, other.Level)
	require.Equal(t, ModelPerSession, other.Model)

	got, err = fx.svc.ResetClassTemplate(ctx, fx.owner, fx.cycle.ID)
	require.NoError(t, err)
	require.Equal(t, LevelCenter, got.Level)

	_, err = fx.svc.ResetCenterTemplate(ctx, fx.owner, "cycle")
	require.NoError(t, err)
	got, err = fx.svc.ClassTemplate(ctx, fx.owner, fx.cycle.ID)
	require.NoError(t, err)
	require.Equal(t, LevelSystem, got.Level)
}

func TestSavingAnInvalidTemplateStoresNothing(t *testing.T) {
	fx := newFixture(t)
	ctx := context.Background()

	_, err := fx.svc.SaveClassTemplate(ctx, fx.owner, fx.perMonth.ID, TemplateRequest{Body: "Đợt {dot_so}\nHạn {han_dong"})
	requireStatus(t, err, http.StatusUnprocessableEntity, CodeTemplateInvalid)
	var te *TemplateError
	require.ErrorAs(t, err, &te)
	require.ElementsMatch(t, []string{ProblemOtherModel, ProblemUnclosedBrace}, problemCodes(te.Problems))

	_, err = fx.svc.SaveCenterTemplate(ctx, fx.owner, "cycle", TemplateRequest{Body: "  "})
	requireStatus(t, err, http.StatusUnprocessableEntity, CodeTemplateInvalid)

	_, err = fx.svc.SaveCenterTemplate(ctx, fx.owner, "monthly", TemplateRequest{Body: "Lớp {ten_lop}"})
	requireStatus(t, err, http.StatusUnprocessableEntity, apperror.CodeValidation)

	require.Empty(t, fx.repo.rows)
	require.Empty(t, fx.bus.events)
}

func TestAnUnknownClassIsNotFound(t *testing.T) {
	fx := newFixture(t)
	_, err := fx.svc.ClassTemplate(context.Background(), fx.owner, uuid.New())
	requireStatus(t, err, http.StatusNotFound, "")
}

func TestTemplateChangesPublishTheirBodies(t *testing.T) {
	fx := newFixture(t)
	ctx := context.Background()

	_, err := fx.svc.SaveClassTemplate(ctx, fx.owner, fx.cycle.ID, TemplateRequest{Body: "Một {ten_lop}"})
	require.NoError(t, err)
	_, err = fx.svc.SaveClassTemplate(ctx, fx.owner, fx.cycle.ID, TemplateRequest{Body: "Hai {ten_lop}"})
	require.NoError(t, err)
	_, err = fx.svc.ResetClassTemplate(ctx, fx.owner, fx.cycle.ID)
	require.NoError(t, err)
	_, err = fx.svc.ResetClassTemplate(ctx, fx.owner, fx.cycle.ID)
	require.NoError(t, err, "resetting with nothing stored succeeds")
	_, err = fx.svc.SaveCenterTemplate(ctx, fx.owner, "per_session", TemplateRequest{Body: "Tháng {thang}"})
	require.NoError(t, err)

	require.Len(t, fx.bus.events, 4, "a reset that removed nothing is not an event")
	changes := make([]TemplateChanged, 0, len(fx.bus.events))
	for _, e := range fx.bus.events {
		ev, ok := e.(TemplateChanged)
		require.True(t, ok, "%T", e)
		require.Equal(t, fx.owner.CenterID, ev.CenterID)
		require.Equal(t, fx.owner.TeacherID, ev.ActorID)
		changes = append(changes, ev)
	}
	require.Equal(t, [][3]string{
		{ActionUpdate, "", "Một {ten_lop}"},
		{ActionUpdate, "Một {ten_lop}", "Hai {ten_lop}"},
		{ActionReset, "Hai {ten_lop}", ""},
		{ActionUpdate, "", "Tháng {thang}"},
	}, [][3]string{
		{changes[0].Action, changes[0].BeforeBody, changes[0].AfterBody},
		{changes[1].Action, changes[1].BeforeBody, changes[1].AfterBody},
		{changes[2].Action, changes[2].BeforeBody, changes[2].AfterBody},
		{changes[3].Action, changes[3].BeforeBody, changes[3].AfterBody},
	})
	require.Equal(t, LevelClass, changes[0].Level)
	require.Equal(t, fx.cycle.ID, changes[0].ClassID)
	require.Equal(t, ModelCycle, changes[0].Model)
	require.Equal(t, LevelCenter, changes[3].Level)
	require.Equal(t, uuid.Nil, changes[3].ClassID)
	require.Equal(t, ModelPerSession, changes[3].Model)
}

func TestPreviewWithoutAPeriodPrintsTheClassOnly(t *testing.T) {
	fx := newFixture(t)
	fx.links.link = schedulelinks.LinkResponse{URL: ptr(scheduleURL), Active: true}

	got, err := fx.svc.Preview(context.Background(), fx.owner, fx.perMonth.ID, PreviewRequest{})
	require.NoError(t, err)
	require.Nil(t, got.Period)
	require.Equal(t, LevelSystem, got.Level)
	require.Empty(t, got.Problems)
	require.Equal(t, "Lịch học của lớp: "+scheduleURL+"\n\nTrung tâm cảm ơn @All ba mẹ và các bạn nhiều ạ!", got.Text)
	require.Len(t, got.Mentions, 1)
	require.Equal(t, MaxNoticeUnits, got.MaxUnits)
}

func TestPreviewUsesTheLatestPeriodAndAnActiveLinkOnly(t *testing.T) {
	fx := newFixture(t)
	fx.facts.latest[ModelPerSession] = fx.monthID
	fx.links.link = schedulelinks.LinkResponse{URL: ptr(scheduleURL), Active: false}

	got, err := fx.svc.Preview(context.Background(), fx.owner, fx.perMonth.ID, PreviewRequest{})
	require.NoError(t, err)
	require.Equal(t, &PreviewPeriod{ID: fx.monthID, Kind: "month", Label: "Tháng 12/2026"}, got.Period)
	require.Contains(t, got.Text, "trước ngày Thứ 3 (05/01/2027).")
	require.NotContains(t, got.Text, scheduleURL, "an expired link is not printed")
	require.Equal(t, []DroppedLine{{Line: 6, Variable: KeyLinkLichHoc}}, got.Dropped)
}

func TestPreviewOfADraftBodyListsItsProblems(t *testing.T) {
	fx := newFixture(t)
	ctx := context.Background()

	got, err := fx.svc.Preview(ctx, fx.owner, fx.cycle.ID, PreviewRequest{Body: ptr("Lớp {ten_lop}\n{thang}"), PeriodID: &fx.cycleID})
	require.NoError(t, err)
	require.Empty(t, got.Text)
	require.Equal(t, []string{ProblemOtherModel}, problemCodes(got.Problems))
	require.Empty(t, got.Level, "a draft body has no level")

	long := strings.Repeat("Đ", MaxNoticeUnits)
	got, err = fx.svc.Preview(ctx, fx.owner, fx.cycle.ID, PreviewRequest{Body: ptr(long + "\nĐợt {dot_so}"), PeriodID: &fx.cycleID})
	require.NoError(t, err)
	require.Equal(t, []string{ProblemTooLong}, problemCodes(got.Problems), "reported once")
	require.Equal(t, long+"\nĐợt 2", got.Text, "shown in full")
}

func TestPreviewRefusesAPeriodOfTheOtherModel(t *testing.T) {
	fx := newFixture(t)
	ctx := context.Background()

	_, err := fx.svc.Preview(ctx, fx.owner, fx.cycle.ID, PreviewRequest{PeriodID: &fx.monthID})
	requireStatus(t, err, http.StatusUnprocessableEntity, CodePeriodModelMismatch)
	_, err = fx.svc.RenderForClass(ctx, fx.owner, fx.perMonth.ID, fx.cycleID)
	requireStatus(t, err, http.StatusUnprocessableEntity, CodePeriodModelMismatch)

	missing := uuid.New()
	_, err = fx.svc.Preview(ctx, fx.owner, fx.cycle.ID, PreviewRequest{PeriodID: &missing})
	requireStatus(t, err, http.StatusNotFound, "")
}

func TestRenderForClassKeysTheNoticeByPeriod(t *testing.T) {
	fx := newFixture(t)
	ctx := context.Background()

	notice, err := fx.svc.RenderForClass(ctx, fx.owner, fx.cycle.ID, fx.cycleID)
	require.NoError(t, err)
	require.Equal(t, "cycle:"+fx.cycleID.String(), notice.Key)
	require.Equal(t, LevelSystem, notice.Level)
	require.Equal(t, DefaultCycleTemplate, notice.TemplateBody)
	require.Contains(t, notice.Rendered.Text, "THÁNG 9,10,11")
	require.Len(t, notice.Rendered.Mentions, 1)

	notice, err = fx.svc.RenderForClass(ctx, fx.owner, fx.perMonth.ID, fx.monthID)
	require.NoError(t, err)
	require.Equal(t, "month:2026-12", notice.Key)
}

func TestRenderForClassReturnsAnOverlongNoticeWithItsError(t *testing.T) {
	fx := newFixture(t)
	ctx := context.Background()
	fx.cycle.Name = strings.Repeat("Đ", MaxNoticeUnits)
	_, err := fx.svc.SaveClassTemplate(ctx, fx.owner, fx.cycle.ID, TemplateRequest{Body: "{ten_lop} đợt {dot_so}"})
	require.NoError(t, err)

	notice, err := fx.svc.RenderForClass(ctx, fx.owner, fx.cycle.ID, fx.cycleID)
	require.ErrorIs(t, err, ErrTooLong)
	requireStatus(t, err, http.StatusUnprocessableEntity, CodeNoticeTooLong)
	require.NotNil(t, notice)
	require.Equal(t, fx.cycle.Name+" đợt 2", notice.Rendered.Text)
}

func TestRepositoryFailuresAreInternal(t *testing.T) {
	fx := newFixture(t)
	fx.repo.err = errors.New("connection reset")
	_, err := fx.svc.ClassTemplate(context.Background(), fx.owner, fx.cycle.ID)
	requireStatus(t, err, http.StatusInternalServerError, "")
}
