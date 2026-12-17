package sessions

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/id"
)

// wedFri is the Wednesday/Friday timetable every projection case starts from,
// open-ended from the class start.
func wedFri(from time.Time, to *time.Time) []ScheduleWindow {
	return []ScheduleWindow{
		{Weekday: 3, StartTime: "18:00", EffectiveFrom: from, EffectiveTo: to},
		{Weekday: 5, StartTime: "18:00", EffectiveFrom: from, EffectiveTo: to},
	}
}

func ptrDate(s string) *time.Time {
	t := d(s)
	return &t
}

func storedSession(date, status string) Session {
	return Session{ID: id.New(), SessionDate: d(date), Status: status}
}

func countedEntries(entries []ProjectionEntry) []ProjectionEntry {
	var out []ProjectionEntry
	for _, e := range entries {
		if e.Counted {
			out = append(out, e)
		}
	}
	return out
}

func entryOn(t *testing.T, entries []ProjectionEntry, date string) ProjectionEntry {
	t.Helper()
	for _, e := range entries {
		if e.Date.Equal(d(date)) {
			return e
		}
	}
	t.Fatalf("no projection entry on %s", date)
	return ProjectionEntry{}
}

func lastCountedDate(t *testing.T, entries []ProjectionEntry) string {
	t.Helper()
	counted := countedEntries(entries)
	if len(counted) == 0 {
		t.Fatal("projection counted no session")
	}
	return counted[len(counted)-1].Date.Format(dateLayout)
}

func TestProjectCountsTwentySessionsOnTheTimetable(t *testing.T) {
	cancelReason := "Nghỉ lễ"
	cancelled := storedSession("2026-10-07", StatusCancelled)
	cancelled.CancelReason = &cancelReason
	makeup := storedSession("2026-10-10", StatusPlanned) // a Saturday
	held := storedSession("2026-09-23", StatusHeld)

	deletedCancel := storedSession("2026-10-07", StatusCancelled)
	deletedCancel.DeletedAt = gorm.DeletedAt{Time: d("2026-10-01"), Valid: true}
	deletedMakeup := storedSession("2026-10-17", StatusPlanned)
	deletedMakeup.DeletedAt = gorm.DeletedAt{Time: d("2026-10-01"), Valid: true}

	class := ClassWindow{StartDate: d("2026-09-01")}
	cases := []struct {
		name       string
		class      ClassWindow
		schedules  []ScheduleWindow
		stored     []Session
		wantLast   string
		wantCount  int
		wantLength int
	}{
		{
			name:      "plain Wednesday and Friday timetable",
			class:     class,
			schedules: wedFri(d("2026-09-01"), nil),
			wantLast:  "2026-11-27", wantCount: 20, wantLength: 20,
		},
		{
			name:      "a cancelled session pushes the cycle end by one class day",
			class:     class,
			schedules: wedFri(d("2026-09-01"), nil),
			stored:    []Session{cancelled},
			wantLast:  "2026-12-02", wantCount: 20, wantLength: 21,
		},
		{
			name:      "a makeup session off the timetable counts",
			class:     class,
			schedules: wedFri(d("2026-09-01"), nil),
			stored:    []Session{cancelled, makeup},
			wantLast:  "2026-11-27", wantCount: 20, wantLength: 21,
		},
		{
			name:      "a stored session on a timetable day keeps its row",
			class:     class,
			schedules: wedFri(d("2026-09-01"), nil),
			stored:    []Session{held},
			wantLast:  "2026-11-27", wantCount: 20, wantLength: 20,
		},
		{
			name:      "soft-deleted sessions neither count nor cancel",
			class:     class,
			schedules: wedFri(d("2026-09-01"), nil),
			stored:    []Session{deletedCancel, deletedMakeup},
			wantLast:  "2026-11-27", wantCount: 20, wantLength: 20,
		},
		{
			name:      "the class end date cuts the list short",
			class:     ClassWindow{StartDate: d("2026-09-01"), EndDate: ptrDate("2026-11-06")},
			schedules: wedFri(d("2026-09-01"), nil),
			wantLast:  "2026-11-06", wantCount: 14, wantLength: 14,
		},
		{
			name:  "a timetable change mid-range moves the remaining days",
			class: class,
			schedules: append(wedFri(d("2026-09-01"), ptrDate("2026-10-16")),
				ScheduleWindow{Weekday: 1, StartTime: "18:00", EffectiveFrom: d("2026-10-17")},
				ScheduleWindow{Weekday: 4, StartTime: "18:00", EffectiveFrom: d("2026-10-17")}),
			wantLast: "2026-11-26", wantCount: 20, wantLength: 20,
		},
		{
			name:      "a closed timetable runs out before the cycle fills",
			class:     class,
			schedules: wedFri(d("2026-09-01"), ptrDate("2026-10-16")),
			wantLast:  "2026-10-16", wantCount: 8, wantLength: 8,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Project(tc.class, tc.schedules, tc.stored, d("2026-09-23"), 20, time.UTC)
			if len(got) != tc.wantLength {
				t.Fatalf("want %d entries, got %d", tc.wantLength, len(got))
			}
			if n := len(countedEntries(got)); n != tc.wantCount {
				t.Fatalf("want %d counted sessions, got %d", tc.wantCount, n)
			}
			if last := lastCountedDate(t, got); last != tc.wantLast {
				t.Fatalf("want the last counted session on %s, got %s", tc.wantLast, last)
			}
			if first := got[0].Date.Format(dateLayout); first != "2026-09-23" {
				t.Fatalf("want the list to start on 2026-09-23, got %s", first)
			}
			for i := 1; i < len(got); i++ {
				if !got[i-1].Date.Before(got[i].Date) {
					t.Fatalf("entries must be strictly ordered by date: %s then %s",
						got[i-1].Date.Format(dateLayout), got[i].Date.Format(dateLayout))
				}
			}
		})
	}
}

func TestProjectEntryFields(t *testing.T) {
	cancelReason := "Nghỉ lễ"
	cancelled := storedSession("2026-10-07", StatusCancelled)
	cancelled.CancelReason = &cancelReason
	makeup := storedSession("2026-10-10", StatusPlanned)
	held := storedSession("2026-09-23", StatusHeld)

	got := Project(ClassWindow{StartDate: d("2026-09-01")}, wedFri(d("2026-09-01"), nil),
		[]Session{makeup, cancelled, held}, d("2026-09-23"), 20, time.UTC)

	c := entryOn(t, got, "2026-10-07")
	if c.Counted || c.Status != StatusCancelled || c.OffSchedule {
		t.Fatalf("a cancelled timetable day is listed, on schedule and not counted: %+v", c)
	}
	if c.CancelReason == nil || *c.CancelReason != cancelReason {
		t.Fatalf("the cancel reason must be carried, got %v", c.CancelReason)
	}
	if c.SessionID == nil || *c.SessionID != cancelled.ID {
		t.Fatalf("the cancelled row's id must be carried, got %v", c.SessionID)
	}

	m := entryOn(t, got, "2026-10-10")
	if !m.Counted || !m.OffSchedule || m.Status != StatusPlanned {
		t.Fatalf("a makeup session is counted and flagged off the timetable: %+v", m)
	}
	if m.SessionID == nil || *m.SessionID != makeup.ID {
		t.Fatalf("the makeup row's id must be carried, got %v", m.SessionID)
	}

	h := entryOn(t, got, "2026-09-23")
	if !h.Counted || h.OffSchedule || h.Status != StatusHeld || h.SessionID == nil || *h.SessionID != held.ID {
		t.Fatalf("a stored timetable session keeps its own status and id: %+v", h)
	}

	p := entryOn(t, got, "2026-09-25")
	if !p.Counted || p.OffSchedule || p.Status != StatusPlanned || p.SessionID != nil || p.CancelReason != nil {
		t.Fatalf("a projected day with no row is planned and has no id: %+v", p)
	}
}

func TestProjectStopsAtTheCountedSession(t *testing.T) {
	// The 19th Wed/Fri from 23/09 is 25/11; the cancelled 27/11 right after it
	// must not trail the list.
	cancelled := storedSession("2026-11-27", StatusCancelled)
	got := Project(ClassWindow{StartDate: d("2026-09-01")}, wedFri(d("2026-09-01"), nil),
		[]Session{cancelled}, d("2026-09-23"), 19, time.UTC)
	if last := got[len(got)-1]; !last.Counted || last.Date.Format(dateLayout) != "2026-11-25" {
		t.Fatalf("the list ends on the 19th counted session, not on a later cancelled day: %+v", last)
	}
}

func TestProjectIgnoresStoredSessionsBeforeFrom(t *testing.T) {
	early := storedSession("2026-09-12", StatusHeld)
	got := Project(ClassWindow{StartDate: d("2026-09-01")}, wedFri(d("2026-09-01"), nil),
		[]Session{early}, d("2026-09-23"), 2, time.UTC)
	if len(got) != 2 || got[0].Date.Format(dateLayout) != "2026-09-23" {
		t.Fatalf("a session before from must not be listed: %+v", got)
	}
}

// A weekly class needs more than one generation window to reach sixty
// sessions; the window seams must neither skip nor repeat a day.
func TestProjectIteratesAcrossTheRangeCap(t *testing.T) {
	schedules := []ScheduleWindow{{Weekday: 1, StartTime: "08:00", EffectiveFrom: d("2026-01-05")}}
	got := Project(ClassWindow{StartDate: d("2026-01-05")}, schedules, nil, d("2026-01-05"), 60, time.UTC)
	if len(got) != 60 {
		t.Fatalf("want 60 Mondays, got %d", len(got))
	}
	if span := got[59].Date.Sub(got[0].Date).Hours() / 24; span <= maxRangeDays {
		t.Fatalf("the fixture must span more than one window, spans %.0f days", span)
	}
	if last := got[59].Date.Format(dateLayout); last != "2027-02-22" {
		t.Fatalf("want the 60th Monday on 2027-02-22, got %s", last)
	}
	for i := 1; i < len(got); i++ {
		if got[i].Date.Sub(got[i-1].Date) != 7*24*time.Hour {
			t.Fatalf("consecutive Mondays must be a week apart: %s then %s",
				got[i-1].Date.Format(dateLayout), got[i].Date.Format(dateLayout))
		}
	}
}

// A makeup session placed after the timetable closed still counts, so the
// projection must look past the last schedule day when rows exist there.
func TestProjectReachesStoredSessionsAfterTheTimetableEnds(t *testing.T) {
	late := storedSession("2027-03-03", StatusPlanned)
	got := Project(ClassWindow{StartDate: d("2026-09-01")}, wedFri(d("2026-09-01"), ptrDate("2026-09-30")),
		[]Session{late}, d("2026-09-23"), 4, time.UTC)
	if n := len(countedEntries(got)); n != 4 {
		t.Fatalf("want 3 timetable days and the late makeup, got %d counted", n)
	}
	if last := got[len(got)-1]; last.Date.Format(dateLayout) != "2027-03-03" || !last.OffSchedule {
		t.Fatalf("the late makeup must close the list, flagged off the timetable: %+v", last)
	}
}

func TestProjectWithNothingToCount(t *testing.T) {
	if got := Project(ClassWindow{StartDate: d("2026-09-01")}, nil, nil, d("2026-09-23"), 20, time.UTC); len(got) != 0 {
		t.Fatalf("a class without timetable or sessions projects nothing, got %d", len(got))
	}
	if got := Project(ClassWindow{StartDate: d("2026-09-01")}, wedFri(d("2026-09-01"), nil), nil, d("2026-09-23"), 0, time.UTC); len(got) != 0 {
		t.Fatalf("a zero count projects nothing, got %d", len(got))
	}
}

// "Today" is the class teacher's calendar day. A teacher with no timezone
// falls back to UTC, which at 01:00 in Vietnam is still the previous day.
func TestTodayFollowsTheTeacherTimezone(t *testing.T) {
	svc, deps := newTestService()
	svc.now = func() time.Time { return time.Date(2026, 9, 22, 18, 0, 0, 0, time.UTC) }
	vietnam, utc := id.New(), id.New()
	deps.teachers.addTeacher(vietnam, "Asia/Ho_Chi_Minh")
	deps.teachers.addTeacher(utc, "")

	got, err := svc.Today(context.Background(), vietnam)
	if err != nil {
		t.Fatalf("today: %v", err)
	}
	if !got.Equal(d("2026-09-23")) {
		t.Fatalf("want 2026-09-23 in Vietnam, got %s", got.Format(dateLayout))
	}
	got, err = svc.Today(context.Background(), utc)
	if err != nil {
		t.Fatalf("today: %v", err)
	}
	if !got.Equal(d("2026-09-22")) {
		t.Fatalf("a teacher without a timezone falls back to UTC: want 2026-09-22, got %s", got.Format(dateLayout))
	}
	if _, err := svc.Today(context.Background(), id.New()); err == nil {
		t.Fatal("an unknown teacher must fail rather than guess a day")
	}
}

func TestProjectClassReadsStoredSessionsWithoutWriting(t *testing.T) {
	svc, deps := newTestService()
	ctx := context.Background()
	teacherID := id.New()
	sc := authctx.Scope{TeacherID: teacherID, CenterID: teacherID, IsOwner: true}
	deps.teachers.addTeacher(teacherID, "Asia/Ho_Chi_Minh")
	classID := deps.classes.addClass(teacherID, d("2026-09-01"), nil)
	deps.classes.addSchedule(classID, 3, "18:00", d("2026-09-01"), nil)
	deps.classes.addSchedule(classID, 5, "18:00", d("2026-09-01"), nil)
	class := deps.classes.rows[classID].class

	cancelled := addStoredSession(deps.repo, class, "2026-10-07", StatusCancelled, false)
	makeup := addStoredSession(deps.repo, class, "2026-10-10", StatusPlanned, false)
	addStoredSession(deps.repo, class, "2026-10-17", StatusPlanned, true)
	before := len(deps.repo.rows)

	got, err := svc.ProjectClass(ctx, sc, class, d("2026-09-23"), 20)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	if len(deps.repo.rows) != before {
		t.Fatalf("a projection must never insert sessions: %d rows before, %d after", before, len(deps.repo.rows))
	}
	if last := lastCountedDate(t, got); last != "2026-11-27" {
		t.Fatalf("one cancellation and one makeup keep the end on 2026-11-27, got %s", last)
	}
	if e := entryOn(t, got, "2026-10-07"); e.Counted || e.SessionID == nil || *e.SessionID != cancelled {
		t.Fatalf("the cancelled row must be listed and not counted: %+v", e)
	}
	if e := entryOn(t, got, "2026-10-10"); !e.Counted || !e.OffSchedule || e.SessionID == nil || *e.SessionID != makeup {
		t.Fatalf("the makeup row must count off the timetable: %+v", e)
	}
	for _, e := range got {
		if e.Date.Equal(d("2026-10-17")) {
			t.Fatal("a soft-deleted session must not be listed")
		}
	}
}

func TestProjectDraftNeedsNoStoredSessions(t *testing.T) {
	svc, deps := newTestService()
	teacherID := id.New()
	deps.teachers.addTeacher(teacherID, "Asia/Ho_Chi_Minh")
	draft := &classes.Class{StartDate: d("2026-09-23")}
	schedules := []classes.Schedule{
		{Weekday: 3, StartTime: "18:00", EffectiveFrom: d("2026-09-23")},
		{Weekday: 5, StartTime: "18:00", EffectiveFrom: d("2026-09-23")},
	}
	got, err := svc.ProjectDraft(context.Background(), teacherID, draft, schedules, d("2026-09-23"), 20)
	if err != nil {
		t.Fatalf("project draft: %v", err)
	}
	if last := lastCountedDate(t, got); last != "2026-11-27" {
		t.Fatalf("want 2026-11-27, got %s", last)
	}
}

func addStoredSession(repo *fakeRepository, class *classes.Class, date, status string, deleted bool) uuid.UUID {
	sessionID := id.New()
	repo.rows[sessionID] = &fakeSessionRow{
		Session: Session{
			ID: sessionID, TeacherID: class.TeacherID, CenterID: class.CenterID, ClassID: class.ID,
			SessionDate: d(date), Status: status,
		},
		deleted: deleted,
	}
	return sessionID
}
