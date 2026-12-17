package classes

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"teka/apps/api/internal/config"
	"teka/apps/api/internal/middleware"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
)

func intPtr(v int) *int { return &v }

func day(s string) time.Time {
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		panic(err)
	}
	return t
}

// fakeProjector records what the previews ask for and answers with a fixed
// calendar.
type fakeProjector struct {
	today   time.Time
	entries []ProjectedSession
	err     error

	gotTeacher   uuid.UUID
	gotFrom      time.Time
	gotCount     int
	gotClass     *Class
	gotSchedules []Schedule
	draft        bool
}

func (f *fakeProjector) Today(_ context.Context, teacherID uuid.UUID) (time.Time, error) {
	f.gotTeacher = teacherID
	return f.today, f.err
}

func (f *fakeProjector) ProjectClass(_ context.Context, _ authctx.Scope, class *Class, from time.Time, count int) ([]ProjectedSession, error) {
	f.gotClass, f.gotFrom, f.gotCount = class, from, count
	return f.entries, f.err
}

func (f *fakeProjector) ProjectDraft(_ context.Context, teacherID uuid.UUID, class *Class, schedules []Schedule, from time.Time, count int) ([]ProjectedSession, error) {
	f.draft = true
	f.gotTeacher, f.gotClass, f.gotSchedules, f.gotFrom, f.gotCount = teacherID, class, schedules, from, count
	return f.entries, f.err
}

// counted builds a calendar of counted planned dates.
func counted(dates ...string) []ProjectedSession {
	out := make([]ProjectedSession, len(dates))
	for i, s := range dates {
		out[i] = ProjectedSession{Date: day(s), Status: "planned", Counted: true}
	}
	return out
}

func appErrOf(t *testing.T, err error) *apperror.AppError {
	t.Helper()
	var appErr *apperror.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("want an *apperror.AppError, got %v", err)
	}
	return appErr
}

func cycleTuition(n, due, k int) UpdateTuitionRequest {
	return UpdateTuitionRequest{
		Model: TuitionCycle, DefaultUnitPrice: int64Ptr(150_000),
		SessionCount: intPtr(n), DueDays: intPtr(due), RemindAt: intPtr(k),
	}
}

// ownedClass creates a scheduled per-session class in the owner's center.
func ownedClass(t *testing.T, svc *Service, sc authctx.Scope) *Class {
	t.Helper()
	class, err := svc.Create(context.Background(), sc, validCreateRequest())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	return class
}

func TestUpdateTuitionIsOwnerOnly(t *testing.T) {
	svc, _ := newTestService()
	sc := memberScope()
	class := ownedClass(t, svc, sc)

	_, err := svc.UpdateTuition(context.Background(), sc, class.ID, cycleTuition(20, 7, 2))
	if appErr := appErrOf(t, err); appErr.Status != http.StatusForbidden {
		t.Fatalf("a member setting tuition must get 403, got %v", err)
	}
}

func TestUpdateTuitionSetsAndClearsTheCycle(t *testing.T) {
	svc, repo := newTestService()
	sc := ownerScope()
	class := ownedClass(t, svc, sc)

	req := cycleTuition(20, 7, 2)
	req.DefaultUnitPrice = int64Ptr(180_000)
	got, err := svc.UpdateTuition(context.Background(), sc, class.ID, req)
	if err != nil {
		t.Fatalf("set cycle: %v", err)
	}
	stored := repo.classes[class.ID].Class
	if stored.TuitionModel != TuitionCycle || *stored.CycleSessionCount != 20 || *stored.CycleDueDays != 7 ||
		*stored.CycleRemindAt != 2 || stored.DefaultUnitPrice != 180_000 {
		t.Fatalf("the cycle setting and price must be stored, got %+v", stored)
	}
	if resp := FromModel(got).Tuition; resp.Model != TuitionCycle || *resp.SessionCount != 20 || *resp.DueDays != 7 || *resp.RemindAt != 2 {
		t.Fatalf("the response must carry the cycle setting, got %+v", resp)
	}

	back := UpdateTuitionRequest{Model: TuitionPerSession, DefaultUnitPrice: int64Ptr(0),
		SessionCount: intPtr(99), DueDays: intPtr(99), RemindAt: intPtr(99)}
	if _, err := svc.UpdateTuition(context.Background(), sc, class.ID, back); err != nil {
		t.Fatalf("back to per session: %v", err)
	}
	stored = repo.classes[class.ID].Class
	if stored.TuitionModel != TuitionPerSession || stored.CycleSessionCount != nil || stored.CycleDueDays != nil ||
		stored.CycleRemindAt != nil || stored.DefaultUnitPrice != 0 {
		t.Fatalf("per session ignores and clears the cycle fields and may be free, got %+v", stored)
	}
}

func TestUpdateTuitionValidatesTheCycle(t *testing.T) {
	cases := []struct {
		name  string
		edit  func(*UpdateTuitionRequest)
		field string
	}{
		{"session count missing", func(r *UpdateTuitionRequest) { r.SessionCount = nil }, "session_count"},
		{"session count zero", func(r *UpdateTuitionRequest) { r.SessionCount = intPtr(0) }, "session_count"},
		{"session count above 60", func(r *UpdateTuitionRequest) { r.SessionCount = intPtr(61) }, "session_count"},
		{"due days missing", func(r *UpdateTuitionRequest) { r.DueDays = nil }, "due_days"},
		{"due days negative", func(r *UpdateTuitionRequest) { r.DueDays = intPtr(-1) }, "due_days"},
		{"due days above 60", func(r *UpdateTuitionRequest) { r.DueDays = intPtr(61) }, "due_days"},
		{"remind at missing", func(r *UpdateTuitionRequest) { r.RemindAt = nil }, "remind_at"},
		{"remind at zero", func(r *UpdateTuitionRequest) { r.RemindAt = intPtr(0) }, "remind_at"},
		{"remind at equals the count", func(r *UpdateTuitionRequest) { r.RemindAt = intPtr(20) }, "remind_at"},
		{"free cycle", func(r *UpdateTuitionRequest) { r.DefaultUnitPrice = int64Ptr(0) }, "default_unit_price"},
		{"price overflowing a cycle", func(r *UpdateTuitionRequest) { r.DefaultUnitPrice = int64Ptr(1 << 62) }, "default_unit_price"},
		{"unknown model", func(r *UpdateTuitionRequest) { r.Model = "monthly" }, "model"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo := newTestService()
			sc := ownerScope()
			class := ownedClass(t, svc, sc)
			req := cycleTuition(20, 7, 2)
			tc.edit(&req)

			_, err := svc.UpdateTuition(context.Background(), sc, class.ID, req)
			appErr := appErrOf(t, err)
			if appErr.Code != apperror.CodeValidation || appErr.Fields[tc.field] == "" {
				t.Fatalf("want 422 on %s, got %v (%v)", tc.field, err, appErr.Fields)
			}
			if repo.classes[class.ID].TuitionModel == TuitionCycle {
				t.Fatal("a rejected setting must not be stored")
			}
		})
	}
}

func TestUpdateTuitionCycleNeedsAScheduledClass(t *testing.T) {
	svc, repo := newTestService()
	sc := ownerScope()
	req := validCreateRequest()
	req.StudyMode = StudyModeSelfPaced
	req.Schedules = nil
	class, err := svc.Create(context.Background(), sc, req)
	if err != nil {
		t.Fatalf("create self-paced: %v", err)
	}

	_, err = svc.UpdateTuition(context.Background(), sc, class.ID, cycleTuition(20, 7, 2))
	appErr := appErrOf(t, err)
	if appErr.Status != http.StatusConflict || appErr.Code != CodeTuitionCycleNeedsSchedule || !errors.Is(err, ErrTuitionCycleNeedsSchedule) {
		t.Fatalf("want 409 %s, got %v", CodeTuitionCycleNeedsSchedule, err)
	}
	if repo.classes[class.ID].TuitionModel == TuitionCycle {
		t.Fatal("a self-paced class must stay per session")
	}
}

func TestCreateTuitionGroup(t *testing.T) {
	cycle := &TuitionRequest{Model: TuitionCycle, SessionCount: intPtr(20), DueDays: intPtr(7), RemindAt: intPtr(2)}

	t.Run("absent means per session", func(t *testing.T) {
		svc, _ := newTestService()
		class, err := svc.Create(context.Background(), memberScope(), validCreateRequest())
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		if resp := FromModel(class).Tuition; resp.Model != TuitionPerSession || resp.SessionCount != nil {
			t.Fatalf("want per session without cycle fields, got %+v", resp)
		}
	})

	t.Run("a member choosing cycle is forbidden", func(t *testing.T) {
		svc, repo := newTestService()
		req := validCreateRequest()
		req.Tuition = cycle
		_, err := svc.Create(context.Background(), memberScope(), req)
		if appErr := appErrOf(t, err); appErr.Status != http.StatusForbidden {
			t.Fatalf("want 403, got %v", err)
		}
		if len(repo.classes) != 0 {
			t.Fatal("no class may be created")
		}
	})

	t.Run("a member may state per session", func(t *testing.T) {
		svc, _ := newTestService()
		req := validCreateRequest()
		req.Tuition = &TuitionRequest{Model: TuitionPerSession, SessionCount: intPtr(5)}
		class, err := svc.Create(context.Background(), memberScope(), req)
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		if class.TuitionModel != TuitionPerSession || class.CycleSessionCount != nil {
			t.Fatalf("per session stores no cycle fields, got %+v", class)
		}
	})

	t.Run("the owner creates a cycle class", func(t *testing.T) {
		svc, repo := newTestService()
		req := validCreateRequest()
		req.Tuition = cycle
		class, err := svc.Create(context.Background(), ownerScope(), req)
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		stored := repo.classes[class.ID].Class
		if stored.TuitionModel != TuitionCycle || *stored.CycleSessionCount != 20 || *stored.CycleDueDays != 7 || *stored.CycleRemindAt != 2 {
			t.Fatalf("the cycle setting must be stored, got %+v", stored)
		}
	})

	t.Run("cycle fields are validated under the group", func(t *testing.T) {
		svc, _ := newTestService()
		req := validCreateRequest()
		req.Tuition = &TuitionRequest{Model: TuitionCycle, SessionCount: intPtr(5), DueDays: intPtr(7), RemindAt: intPtr(5)}
		_, err := svc.Create(context.Background(), ownerScope(), req)
		if appErr := appErrOf(t, err); appErr.Code != apperror.CodeValidation || appErr.Fields["tuition.remind_at"] == "" {
			t.Fatalf("want 422 on tuition.remind_at, got %v", err)
		}
	})

	t.Run("the group needs a known model", func(t *testing.T) {
		for _, model := range []string{"", "monthly"} {
			svc, _ := newTestService()
			req := validCreateRequest()
			req.Tuition = &TuitionRequest{Model: model}
			_, err := svc.Create(context.Background(), ownerScope(), req)
			if appErr := appErrOf(t, err); appErr.Code != apperror.CodeValidation || appErr.Fields["tuition.model"] == "" {
				t.Fatalf("model %q: want 422 on tuition.model, got %v", model, err)
			}
		}
	})

	t.Run("a cycle class needs a timetable", func(t *testing.T) {
		svc, _ := newTestService()
		req := validCreateRequest()
		req.StudyMode = StudyModeSelfPaced
		req.Schedules = nil
		req.Tuition = cycle
		_, err := svc.Create(context.Background(), ownerScope(), req)
		if appErr := appErrOf(t, err); appErr.Code != apperror.CodeValidation || appErr.Fields["tuition.model"] == "" {
			t.Fatalf("want 422 on tuition.model, got %v", err)
		}
	})

	t.Run("a cycle class cannot be free", func(t *testing.T) {
		svc, repo := newTestService()
		req := validCreateRequest()
		req.DefaultUnitPrice = int64Ptr(0)
		req.Tuition = cycle
		_, err := svc.Create(context.Background(), ownerScope(), req)
		if appErr := appErrOf(t, err); appErr.Code != apperror.CodeValidation || appErr.Fields["default_unit_price"] == "" {
			t.Fatalf("want 422 on default_unit_price, got %v", err)
		}
		if len(repo.classes) != 0 {
			t.Fatal("no class may be created")
		}
	})
}

func TestUpdateClassGuardsACycleClass(t *testing.T) {
	svc, repo := newTestService()
	sc := ownerScope()
	class := ownedClass(t, svc, sc)
	if _, err := svc.UpdateTuition(context.Background(), sc, class.ID, cycleTuition(20, 7, 2)); err != nil {
		t.Fatalf("set cycle: %v", err)
	}
	base := UpdateClassRequest{Name: "Toán 8", StartDate: "2026-01-05", DefaultUnitPrice: int64Ptr(150_000)}

	priced := base
	priced.DefaultUnitPrice = int64Ptr(200_000)
	_, err := svc.Update(context.Background(), sc, class.ID, priced)
	if appErr := appErrOf(t, err); appErr.Status != http.StatusConflict || appErr.Code != CodeTuitionPriceLocked {
		t.Fatalf("a price change on a cycle class must be 409 %s, got %v", CodeTuitionPriceLocked, err)
	}

	selfPaced := base
	selfPaced.StudyMode = strPtr(StudyModeSelfPaced)
	_, err = svc.Update(context.Background(), sc, class.ID, selfPaced)
	if appErr := appErrOf(t, err); appErr.Status != http.StatusConflict || appErr.Code != CodeTuitionStudyModeLocked {
		t.Fatalf("leaving the scheduled mode must be 409 %s, got %v", CodeTuitionStudyModeLocked, err)
	}

	same := base
	same.Name = "Toán 8A"
	same.StudyMode = strPtr(StudyModeScheduled)
	if _, err := svc.Update(context.Background(), sc, class.ID, same); err != nil {
		t.Fatalf("an edit keeping the price and mode must pass: %v", err)
	}
	stored := repo.classes[class.ID].Class
	if stored.Name != "Toán 8A" || stored.TuitionModel != TuitionCycle || *stored.CycleSessionCount != 20 {
		t.Fatalf("the edit must keep the cycle setting, got %+v", stored)
	}
}

func TestUpdateClassKeepsThePerSessionPriceEditable(t *testing.T) {
	svc, repo := newTestService()
	sc := memberScope()
	class := ownedClass(t, svc, sc)

	upd := UpdateClassRequest{Name: "Toán 8", StartDate: "2026-01-05", DefaultUnitPrice: int64Ptr(200_000)}
	if _, err := svc.Update(context.Background(), sc, class.ID, upd); err != nil {
		t.Fatalf("update: %v", err)
	}
	if got := repo.classes[class.ID].DefaultUnitPrice; got != 200_000 {
		t.Fatalf("per-session price must change, got %d", got)
	}
}

func TestBuildTuitionPreview(t *testing.T) {
	calendar := []ProjectedSession{
		{Date: day("2026-09-23"), Status: "held", Counted: true},
		{Date: day("2026-09-25"), Status: "cancelled"},
		{Date: day("2026-09-30"), Status: "planned", Counted: true},
		{Date: day("2026-10-03"), Status: "planned", Counted: true, OffSchedule: true},
		{Date: day("2026-10-07"), Status: "planned", Counted: true},
	}
	in := previewInput{sessionCount: intPtr(4), dueDays: intPtr(7), remindAt: intPtr(1), price: 150_000}

	got := buildTuitionPreview(calendar, in, day("2026-09-20"))
	want := TuitionPreviewResponse{
		Status: PreviewOK, From: "2026-09-20", SessionCount: 4, AvailableSessions: 4,
		FirstDay: strPtr("2026-09-23"), ProjectedEnd: strPtr("2026-10-07"),
		DueDate: strPtr("2026-09-30"), PromptDate: strPtr("2026-10-03"),
		DefaultUnitPrice: 150_000, TuitionPerCycle: 600_000,
	}
	assertPreview(t, got, want)

	in.dueDays, in.remindAt = nil, nil
	got = buildTuitionPreview(calendar, in, day("2026-09-20"))
	want.DueDate, want.PromptDate = nil, nil
	assertPreview(t, got, want)

	in.sessionCount = intPtr(6)
	got = buildTuitionPreview(calendar, in, day("2026-09-20"))
	want = TuitionPreviewResponse{
		Status: PreviewScheduleTooShort, From: "2026-09-20", SessionCount: 6, AvailableSessions: 4,
		FirstDay: strPtr("2026-09-23"), DefaultUnitPrice: 150_000, TuitionPerCycle: 900_000,
	}
	assertPreview(t, got, want)

	got = buildTuitionPreview(nil, in, day("2026-09-20"))
	if got.Status != PreviewScheduleTooShort || got.AvailableSessions != 0 || got.FirstDay != nil {
		t.Fatalf("an empty calendar is too short with no first day, got %+v", got)
	}
}

func assertPreview(t *testing.T, got, want TuitionPreviewResponse) {
	t.Helper()
	str := func(p *string) string {
		if p == nil {
			return "<nil>"
		}
		return *p
	}
	if got.Status != want.Status || got.From != want.From || got.SessionCount != want.SessionCount ||
		got.AvailableSessions != want.AvailableSessions || str(got.FirstDay) != str(want.FirstDay) ||
		str(got.ProjectedEnd) != str(want.ProjectedEnd) || str(got.DueDate) != str(want.DueDate) ||
		str(got.PromptDate) != str(want.PromptDate) || got.DefaultUnitPrice != want.DefaultUnitPrice ||
		got.TuitionPerCycle != want.TuitionPerCycle {
		t.Fatalf("preview mismatch\n got  %+v\n want %+v", got, want)
	}
}

func TestPreviewTuitionStartsAtTheLaterOfStartAndToday(t *testing.T) {
	svc, _ := newTestService()
	sc := ownerScope()
	class := ownedClass(t, svc, sc) // starts 2026-01-05
	projector := &fakeProjector{today: day("2026-09-22"), entries: counted("2026-09-22", "2026-09-29")}
	svc.SetSessionProjector(projector)

	got, err := svc.PreviewTuition(context.Background(), sc, class.ID, TuitionPreviewQuery{SessionCount: intPtr(2)})
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if projector.gotTeacher != class.TeacherID {
		t.Fatalf("today must follow the class teacher, asked for %s", projector.gotTeacher)
	}
	if !projector.gotFrom.Equal(day("2026-09-22")) || projector.gotCount != 2 || got.From != "2026-09-22" {
		t.Fatalf("a running class previews from today, got from %s count %d", projector.gotFrom, projector.gotCount)
	}
	if got.Status != PreviewOK || got.TuitionPerCycle != 300_000 || got.DefaultUnitPrice != 150_000 {
		t.Fatalf("the price falls back to the class price, got %+v", got)
	}

	projector.today = day("2025-12-01")
	if _, err := svc.PreviewTuition(context.Background(), sc, class.ID, TuitionPreviewQuery{SessionCount: intPtr(2)}); err != nil {
		t.Fatalf("preview: %v", err)
	}
	if !projector.gotFrom.Equal(day("2026-01-05")) {
		t.Fatalf("a class not started yet previews from its start, got %s", projector.gotFrom)
	}
}

func TestPreviewTuitionFallsBackToTheStoredSetting(t *testing.T) {
	svc, _ := newTestService()
	sc := ownerScope()
	class := ownedClass(t, svc, sc)
	projector := &fakeProjector{today: day("2026-01-05"), entries: counted("2026-01-05", "2026-01-12", "2026-01-19")}
	svc.SetSessionProjector(projector)

	_, err := svc.PreviewTuition(context.Background(), sc, class.ID, TuitionPreviewQuery{})
	if appErr := appErrOf(t, err); appErr.Code != apperror.CodeValidation || appErr.Fields["session_count"] == "" {
		t.Fatalf("a per-session class without session_count must be 422, got %v", err)
	}

	if _, err := svc.UpdateTuition(context.Background(), sc, class.ID, cycleTuition(3, 7, 1)); err != nil {
		t.Fatalf("set cycle: %v", err)
	}
	got, err := svc.PreviewTuition(context.Background(), sc, class.ID, TuitionPreviewQuery{})
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if got.SessionCount != 3 || *got.ProjectedEnd != "2026-01-19" || *got.DueDate != "2026-01-12" || *got.PromptDate != "2026-01-12" {
		t.Fatalf("the stored setting drives the preview, got %+v", got)
	}

	got, err = svc.PreviewTuition(context.Background(), sc, class.ID,
		TuitionPreviewQuery{SessionCount: intPtr(2), DefaultUnitPrice: int64Ptr(100_000), DueDays: intPtr(0)})
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if got.SessionCount != 2 || got.TuitionPerCycle != 200_000 || *got.DueDate != "2026-01-05" || *got.PromptDate != "2026-01-05" {
		t.Fatalf("query values override the stored setting, got %+v", got)
	}

	_, err = svc.PreviewTuition(context.Background(), sc, class.ID, TuitionPreviewQuery{SessionCount: intPtr(2), RemindAt: intPtr(2)})
	if appErr := appErrOf(t, err); appErr.Fields["remind_at"] == "" {
		t.Fatalf("an override is validated against the count, got %v", err)
	}
}

func TestPreviewTuitionHidesClassesTheCallerCannotRead(t *testing.T) {
	svc, _ := newTestService()
	class := ownedClass(t, svc, ownerScope())
	svc.SetSessionProjector(&fakeProjector{})

	_, err := svc.PreviewTuition(context.Background(), ownerScope(), class.ID, TuitionPreviewQuery{SessionCount: intPtr(2)})
	if appErr := appErrOf(t, err); appErr.Status != http.StatusNotFound {
		t.Fatalf("another center's class must read as not found, got %v", err)
	}
}

func TestPreviewWithoutAProjectorIsAnInternalError(t *testing.T) {
	svc, _ := newTestService()
	sc := ownerScope()
	class := ownedClass(t, svc, sc)

	_, err := svc.PreviewTuition(context.Background(), sc, class.ID, TuitionPreviewQuery{SessionCount: intPtr(2)})
	if appErr := appErrOf(t, err); appErr.Status != http.StatusInternalServerError {
		t.Fatalf("want 500, got %v", err)
	}
}

func TestPreviewDraftTuition(t *testing.T) {
	svc, _ := newTestService()
	sc := memberScope()
	projector := &fakeProjector{today: day("2026-09-22"), entries: counted("2026-09-23", "2026-09-25")}
	svc.SetSessionProjector(projector)
	req := DraftTuitionPreviewRequest{
		StartDate: "2026-09-01",
		EndDate:   "2026-12-31",
		Schedules: []ScheduleRequest{
			{Weekday: int16Ptr(3), StartTime: "18:00", DurationMin: 90},
			{Weekday: int16Ptr(5), StartTime: "18:00", DurationMin: 90},
		},
		DefaultUnitPrice: int64Ptr(150_000),
		SessionCount:     intPtr(2),
		DueDays:          intPtr(3),
	}

	got, err := svc.PreviewDraftTuition(context.Background(), sc, req)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if !projector.draft || projector.gotTeacher != sc.TeacherID || len(projector.gotSchedules) != 2 {
		t.Fatalf("the draft must be projected for the caller with its timetable, got %+v", projector)
	}
	if !projector.gotFrom.Equal(day("2026-09-22")) || projector.gotClass.EndDate == nil ||
		projector.gotClass.EndDate.Format(dateLayout) != "2026-12-31" {
		t.Fatalf("the draft window must reach the projection, from %s class %+v", projector.gotFrom, projector.gotClass)
	}
	if got.Status != PreviewOK || *got.ProjectedEnd != "2026-09-25" || *got.DueDate != "2026-09-26" || got.PromptDate != nil {
		t.Fatalf("unexpected preview %+v", got)
	}

	invalid := []struct {
		name  string
		edit  func(*DraftTuitionPreviewRequest)
		field string
	}{
		{"price missing", func(r *DraftTuitionPreviewRequest) { r.DefaultUnitPrice = nil }, "default_unit_price"},
		{"price zero", func(r *DraftTuitionPreviewRequest) { r.DefaultUnitPrice = int64Ptr(0) }, "default_unit_price"},
		{"count missing", func(r *DraftTuitionPreviewRequest) { r.SessionCount = nil }, "session_count"},
		{"end before start", func(r *DraftTuitionPreviewRequest) { r.EndDate = "2026-08-01" }, "end_date"},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			bad := req
			tc.edit(&bad)
			_, err := svc.PreviewDraftTuition(context.Background(), sc, bad)
			if appErr := appErrOf(t, err); appErr.Code != apperror.CodeValidation || appErr.Fields[tc.field] == "" {
				t.Fatalf("want 422 on %s, got %v (%v)", tc.field, err, appErr.Fields)
			}
		})
	}
}

// memberScopeResolver resolves every caller as a non-owning member of a
// center shared by all callers, so tuition's owner gates can be exercised
// over HTTP.
type memberScopeResolver struct{ center uuid.UUID }

func (m memberScopeResolver) ResolveScope(_ context.Context, teacherID uuid.UUID) (authctx.Scope, error) {
	return authctx.Scope{TeacherID: teacherID, CenterID: m.center}, nil
}

func newTuitionHTTPTest(t *testing.T, resolver middleware.ScopeResolver, projector SessionProjector) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	svc := NewService(newFakeRepository(), noopTx{}, noopStaffSeeder{})
	svc.SetSessionProjector(projector)
	r := gin.New()
	jwtCfg := config.JWTConfig{Secret: handlerTestSecret, AccessTTL: 15 * time.Minute}
	RegisterRoutes(r.Group("/api/v1"), NewHandler(svc), middleware.RequireAuth(jwtCfg), middleware.ResolveScope(resolver))
	return r
}

func TestTuitionOverHTTP(t *testing.T) {
	projector := &fakeProjector{today: day("2026-01-05"), entries: counted("2026-01-06", "2026-01-13", "2026-01-20")}
	r := newTuitionHTTPTest(t, fakeScopeResolver{}, projector)
	token := mintToken(t, uuid.New())

	created := createClass(t, r, token, `{
		"name": "Toán 8", "start_date": "2026-01-05", "default_unit_price": 150000,
		"schedules": [{"weekday": 2, "start_time": "18:00", "duration_min": 90}],
		"tuition": {"model": "cycle", "session_count": 3, "due_days": 7, "remind_at": 1}
	}`)
	if created.Tuition.Model != TuitionCycle || *created.Tuition.SessionCount != 3 || *created.Tuition.DueDays != 7 || *created.Tuition.RemindAt != 1 {
		t.Fatalf("create must echo the tuition group, got %+v", created.Tuition)
	}
	base := "/api/v1/classes/" + created.ID.String()

	w, env := do(t, r, http.MethodGet, base+"/tuition-preview", "", token)
	if w.Code != http.StatusOK {
		t.Fatalf("preview: %d %+v", w.Code, env)
	}
	var preview TuitionPreviewResponse
	if err := json.Unmarshal(env.Data, &preview); err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if preview.Status != PreviewOK || *preview.FirstDay != "2026-01-06" || *preview.ProjectedEnd != "2026-01-20" ||
		*preview.DueDate != "2026-01-13" || *preview.PromptDate != "2026-01-13" || preview.TuitionPerCycle != 450_000 {
		t.Fatalf("unexpected preview %+v", preview)
	}

	w, env = do(t, r, http.MethodGet, base+"/tuition-preview?session_count=abc", "", token)
	if w.Code != http.StatusUnprocessableEntity || env.Error == nil || env.Error.Code != apperror.CodeValidation {
		t.Fatalf("a non-numeric override must be 422, got %d %+v", w.Code, env)
	}

	w, env = do(t, r, http.MethodPut, base+"/tuition", `{"model": "cycle", "default_unit_price": 150000, "session_count": 3, "due_days": 7, "remind_at": 3}`, token)
	if w.Code != http.StatusUnprocessableEntity || env.Error.Fields["remind_at"] == "" {
		t.Fatalf("remind_at = session_count must be 422 on remind_at, got %d %+v", w.Code, env)
	}
	w, env = do(t, r, http.MethodPut, base+"/tuition", `{"model": "cycle", "session_count": 3}`, token)
	if w.Code != http.StatusUnprocessableEntity || env.Error.Fields["default_unit_price"] == "" {
		t.Fatalf("a missing price must be 422 on default_unit_price, got %d %+v", w.Code, env)
	}

	w, env = do(t, r, http.MethodPut, base, `{"name": "Toán 8", "start_date": "2026-01-05", "default_unit_price": 200000}`, token)
	if w.Code != http.StatusConflict || env.Error.Code != CodeTuitionPriceLocked || env.Error.Fields["default_unit_price"] == "" {
		t.Fatalf("a price change on a cycle class must be 409 %s, got %d %+v", CodeTuitionPriceLocked, w.Code, env)
	}

	w, env = do(t, r, http.MethodPut, base+"/tuition", `{"model": "per_session", "default_unit_price": 200000}`, token)
	if w.Code != http.StatusOK {
		t.Fatalf("back to per session: %d %+v", w.Code, env)
	}
	var updated ClassResponse
	if err := json.Unmarshal(env.Data, &updated); err != nil {
		t.Fatalf("decode class: %v", err)
	}
	if updated.Tuition.Model != TuitionPerSession || updated.Tuition.SessionCount != nil || updated.DefaultUnitPrice != 200_000 {
		t.Fatalf("unexpected class after per-session update: %+v", updated)
	}

	w, env = do(t, r, http.MethodPost, "/api/v1/classes/tuition-preview", `{
		"start_date": "2026-01-05",
		"schedules": [{"weekday": 2, "start_time": "18:00", "duration_min": 90}],
		"default_unit_price": 150000, "session_count": 5
	}`, token)
	if w.Code != http.StatusOK {
		t.Fatalf("draft preview: %d %+v", w.Code, env)
	}
	if err := json.Unmarshal(env.Data, &preview); err != nil {
		t.Fatalf("decode draft preview: %v", err)
	}
	if preview.Status != PreviewScheduleTooShort || preview.AvailableSessions != 3 || preview.ProjectedEnd != nil {
		t.Fatalf("three dates for five sessions is too short, got %+v", preview)
	}

	w, env = do(t, r, http.MethodPost, "/api/v1/classes/tuition-preview", `{"start_date": "2026-01-05", "schedules": []}`, token)
	if w.Code != http.StatusUnprocessableEntity || env.Error.Fields["schedules"] == "" {
		t.Fatalf("a draft without a timetable must be 422 on schedules, got %d %+v", w.Code, env)
	}
}

func TestTuitionOwnerGatesOverHTTP(t *testing.T) {
	r := newTuitionHTTPTest(t, memberScopeResolver{center: uuid.New()}, &fakeProjector{})
	token := mintToken(t, uuid.New())

	w, env := do(t, r, http.MethodPost, "/api/v1/classes", `{
		"name": "Toán 8", "start_date": "2026-01-05", "default_unit_price": 150000,
		"schedules": [{"weekday": 2, "start_time": "18:00", "duration_min": 90}],
		"tuition": {"model": "cycle", "session_count": 3, "due_days": 7, "remind_at": 1}
	}`, token)
	if w.Code != http.StatusForbidden || env.Error.Code != apperror.CodeForbidden {
		t.Fatalf("a member creating a cycle class must get 403, got %d %+v", w.Code, env)
	}

	created := createClass(t, r, token, validCreateBody)
	w, env = do(t, r, http.MethodPut, "/api/v1/classes/"+created.ID.String()+"/tuition",
		`{"model": "per_session", "default_unit_price": 100000}`, token)
	if w.Code != http.StatusForbidden || env.Error.Code != apperror.CodeForbidden {
		t.Fatalf("a member setting tuition must get 403, got %d %+v", w.Code, env)
	}
}
