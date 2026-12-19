package sessions

import (
	"testing"
	"time"

	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/shared/id"
)

// The calendar cases share one class: opened Tuesday 2026-12-01, meeting
// Wednesday and Friday at 18:00 for 90 minutes. The window read is the two
// weeks from Monday 2026-12-14.
func calendarSchedules() []classes.Schedule {
	return []classes.Schedule{
		{Weekday: 5, StartTime: "18:00", DurationMin: 90, EffectiveFrom: d("2026-12-01")},
		{Weekday: 3, StartTime: "18:00", DurationMin: 90, EffectiveFrom: d("2026-12-01")},
	}
}

func calendarEntryOn(t *testing.T, w *CalendarWindow, date string) CalendarEntry {
	t.Helper()
	for _, e := range w.Entries {
		if e.Date.Equal(d(date)) {
			return e
		}
	}
	t.Fatalf("no calendar entry on %s", date)
	return CalendarEntry{}
}

func calendarDates(w *CalendarWindow) []string {
	out := make([]string, 0, len(w.Entries))
	for _, e := range w.Entries {
		out = append(out, e.Date.Format("2006-01-02"))
	}
	return out
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestCalendarWindowProjectsTimetableDatesWithTimeAndDuration(t *testing.T) {
	w := calendarWindow(ClassWindow{StartDate: d("2026-12-01")}, calendarSchedules(), nil,
		d("2026-12-14"), d("2026-12-27"), time.UTC)

	want := []string{"2026-12-16", "2026-12-18", "2026-12-23", "2026-12-25"}
	if got := calendarDates(w); !sameStrings(got, want) {
		t.Fatalf("dates: want %v, got %v", want, got)
	}
	e := calendarEntryOn(t, w, "2026-12-16")
	if e.Status != StatusPlanned || e.OffSchedule {
		t.Fatalf("projected date: want planned on-schedule, got %+v", e)
	}
	if e.StartTime == nil || *e.StartTime != "18:00" || e.DurationMin == nil || *e.DurationMin != 90 {
		t.Fatalf("projected date: want 18:00 for 90 minutes, got %+v", e)
	}
}

func TestCalendarWindowKeepsStoredStatusAndOwnStartTime(t *testing.T) {
	cancelled := storedSession("2026-12-16", StatusCancelled)
	reason := "Giáo viên ốm"
	cancelled.CancelReason = &reason
	moved := storedSession("2026-12-18", StatusHeld)
	own := classes.TimeOfDay("19:30")
	moved.StartTime = &own

	w := calendarWindow(ClassWindow{StartDate: d("2026-12-01")}, calendarSchedules(), []Session{cancelled, moved},
		d("2026-12-14"), d("2026-12-27"), time.UTC)

	if e := calendarEntryOn(t, w, "2026-12-16"); e.Status != StatusCancelled || e.StartTime == nil || *e.StartTime != "18:00" {
		t.Fatalf("cancelled date: want cancelled at the timetable's 18:00, got %+v", e)
	}
	e := calendarEntryOn(t, w, "2026-12-18")
	if e.Status != StatusHeld || e.StartTime == nil || *e.StartTime != "19:30" {
		t.Fatalf("stored row with its own time: want held at 19:30, got %+v", e)
	}
	if e.DurationMin == nil || *e.DurationMin != 90 {
		t.Fatalf("stored row on a timetable date keeps the timetable duration, got %+v", e)
	}
	// A cancelled date must not push the window past its end.
	if got := calendarDates(w); len(got) != 4 {
		t.Fatalf("want the four timetable dates, got %v", got)
	}
}

func TestCalendarWindowFlagsAMakeupSessionOffTheTimetable(t *testing.T) {
	makeup := storedSession("2026-12-19", StatusPlanned) // a Saturday
	own := classes.TimeOfDay("09:00")
	makeup.StartTime = &own
	untimed := storedSession("2026-12-20", StatusPlanned) // a Sunday, no time recorded

	w := calendarWindow(ClassWindow{StartDate: d("2026-12-01")}, calendarSchedules(), []Session{makeup, untimed},
		d("2026-12-14"), d("2026-12-27"), time.UTC)

	e := calendarEntryOn(t, w, "2026-12-19")
	if !e.OffSchedule || e.StartTime == nil || *e.StartTime != "09:00" || e.DurationMin != nil {
		t.Fatalf("makeup: want off-schedule at 09:00 with no duration, got %+v", e)
	}
	if e := calendarEntryOn(t, w, "2026-12-20"); !e.OffSchedule || e.StartTime != nil || e.DurationMin != nil {
		t.Fatalf("untimed makeup: want no time and no duration, got %+v", e)
	}
}

func TestCalendarWindowStopsAtTheWindowAndTheClassEnd(t *testing.T) {
	beyond := storedSession("2026-12-30", StatusPlanned)
	deleted := storedSession("2026-12-21", StatusPlanned)
	deleted.DeletedAt.Valid = true
	deleted.DeletedAt.Time = time.Now()

	w := calendarWindow(ClassWindow{StartDate: d("2026-12-01")}, calendarSchedules(), []Session{beyond, deleted},
		d("2026-12-14"), d("2026-12-27"), time.UTC)
	want := []string{"2026-12-16", "2026-12-18", "2026-12-23", "2026-12-25"}
	if got := calendarDates(w); !sameStrings(got, want) {
		t.Fatalf("window end: want %v, got %v", want, got)
	}

	ended := calendarWindow(ClassWindow{StartDate: d("2026-12-01"), EndDate: ptrDate("2026-12-18")},
		calendarSchedules(), nil, d("2026-12-14"), d("2026-12-27"), time.UTC)
	if got := calendarDates(ended); !sameStrings(got, []string{"2026-12-16", "2026-12-18"}) {
		t.Fatalf("class end inside the window: got %v", got)
	}

	over := calendarWindow(ClassWindow{StartDate: d("2026-12-01"), EndDate: ptrDate("2026-12-11")},
		calendarSchedules(), nil, d("2026-12-14"), d("2026-12-27"), time.UTC)
	if over.Entries == nil || len(over.Entries) != 0 {
		t.Fatalf("class ended before the window: want an empty list, got %v", over.Entries)
	}
}

func TestCalendarWindowListsEffectiveTimetableMondayFirst(t *testing.T) {
	retired := classes.Schedule{ID: id.New(), Weekday: 1, StartTime: "17:00", DurationMin: 60,
		EffectiveFrom: d("2026-12-01"), EffectiveTo: ptrDate("2026-12-13")}
	upcoming := classes.Schedule{ID: id.New(), Weekday: 2, StartTime: "17:00", DurationMin: 60, EffectiveFrom: d("2026-12-28")}
	sunday := classes.Schedule{ID: id.New(), Weekday: 0, StartTime: "08:00", DurationMin: 120, EffectiveFrom: d("2026-12-01")}
	schedules := append(calendarSchedules(), retired, upcoming, sunday)

	w := calendarWindow(ClassWindow{StartDate: d("2026-12-01")}, schedules, nil,
		d("2026-12-14"), d("2026-12-27"), time.UTC)

	got := make([]int16, 0, len(w.Timetable))
	for _, row := range w.Timetable {
		got = append(got, row.Weekday)
	}
	want := []int16{3, 5, 0}
	if len(got) != len(want) {
		t.Fatalf("timetable weekdays: want %v, got %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("timetable weekdays: want %v, got %v", want, got)
		}
	}
}
