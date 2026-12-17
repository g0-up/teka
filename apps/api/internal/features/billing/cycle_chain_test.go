package billing

import (
	"testing"
	"time"

	"teka/apps/api/internal/features/sessions"
	"teka/apps/api/internal/shared/id"
)

func chainDay(s string) time.Time {
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		panic(err)
	}
	return t
}

// wedFriFrom is a Wednesday/Friday timetable effective from start.
func wedFriFrom(start time.Time) []sessions.ScheduleWindow {
	return []sessions.ScheduleWindow{
		{Weekday: int16(time.Wednesday), StartTime: "18:00", EffectiveFrom: start},
		{Weekday: int16(time.Friday), StartTime: "18:00", EffectiveFrom: start},
	}
}

func storedSession(day, status string) sessions.Session {
	s := sessions.Session{ID: id.New(), SessionDate: chainDay(day), Status: status}
	if status == sessions.StatusCancelled {
		reason := "nghỉ lễ"
		s.CancelReason = &reason
	}
	return s
}

func projectWedFri(stored []sessions.Session, end *time.Time, count int) []sessionsEntry {
	window := sessions.ClassWindow{StartDate: chainDay("2026-09-01"), EndDate: end}
	return sessions.Project(window, wedFriFrom(chainDay("2026-09-01")), stored, chainDay("2026-09-23"), count, time.UTC)
}

type sessionsEntry = sessions.ProjectionEntry

func spanDates(t *testing.T, span cycleSpan) (string, string) {
	t.Helper()
	if span.First == nil || span.Last == nil {
		t.Fatalf("cycle %d is incomplete: %d of %d counted", span.No, len(span.Counted), span.SessionCount)
	}
	return span.First.Format(dateLayout), span.Last.Format(dateLayout)
}

func TestLayoutChainTwentySessionsEndOnNovember27(t *testing.T) {
	cycles := []chainCycle{{No: 1, SessionCount: 20}}
	spans, _ := layoutChain(projectWedFri(nil, nil, 20), cycles, chainDay("2026-09-22"))
	first, last := spanDates(t, spans[0])
	if first != "2026-09-23" || last != "2026-11-27" {
		t.Fatalf("want 2026-09-23 → 2026-11-27, got %s → %s", first, last)
	}
	if spans[0].Passed != 0 || spans[0].Remaining != 20 {
		t.Fatalf("nothing has passed before the first session: passed %d remaining %d", spans[0].Passed, spans[0].Remaining)
	}
}

func TestLayoutChainCancellationMovesTheEnd(t *testing.T) {
	stored := []sessions.Session{storedSession("2026-10-07", sessions.StatusCancelled)}
	cycles := []chainCycle{{No: 1, SessionCount: 20}}
	spans, slots := layoutChain(projectWedFri(stored, nil, 20), cycles, chainDay("2026-10-08"))
	if _, last := spanDates(t, spans[0]); last != "2026-12-02" {
		t.Fatalf("one cancellation moves the end to 2026-12-02, got %s", last)
	}
	// 23/9, 25/9, 30/9, 2/10 counted; 7/10 cancelled.
	if spans[0].Passed != 4 || spans[0].Remaining != 16 {
		t.Fatalf("passed counts counted sessions up to today only: passed %d remaining %d", spans[0].Passed, spans[0].Remaining)
	}
	for _, s := range slots {
		if s.Date.Equal(chainDay("2026-10-07")) {
			if s.Counted || s.Position != 0 || s.CycleNo != 1 || s.CancelReason == nil || s.SessionID == nil {
				t.Fatalf("the cancelled date belongs to cycle 1 without a position: %+v", s)
			}
			return
		}
	}
	t.Fatal("the cancelled date must stay on the track")
}

func TestLayoutChainMakeupCounts(t *testing.T) {
	// A Saturday makeup is off the timetable but counts like any session.
	stored := []sessions.Session{storedSession("2026-10-03", sessions.StatusPlanned)}
	cycles := []chainCycle{{No: 1, SessionCount: 20}}
	spans, slots := layoutChain(projectWedFri(stored, nil, 20), cycles, chainDay("2026-09-22"))
	if _, last := spanDates(t, spans[0]); last != "2026-11-25" {
		t.Fatalf("a makeup pulls the end one session earlier to 2026-11-25, got %s", last)
	}
	for _, s := range slots {
		if s.Date.Equal(chainDay("2026-10-03")) && (!s.OffSchedule || s.Position != 5) {
			t.Fatalf("the makeup is off-schedule at position 5: %+v", s)
		}
	}
}

func TestLayoutChainDifferentCountsPerCycle(t *testing.T) {
	cycles := []chainCycle{{No: 1, SessionCount: 8}, {No: 2, SessionCount: 4}, {No: 3, SessionCount: 10}}
	spans, _ := layoutChain(projectWedFri(nil, nil, chainTotal(cycles)), cycles, chainDay("2026-10-20"))
	want := [][2]string{{"2026-09-23", "2026-10-16"}, {"2026-10-21", "2026-10-30"}, {"2026-11-04", "2026-12-04"}}
	for i, w := range want {
		first, last := spanDates(t, spans[i])
		if first != w[0] || last != w[1] {
			t.Fatalf("cycle %d: want %s → %s, got %s → %s", spans[i].No, w[0], w[1], first, last)
		}
	}
	if spans[0].Remaining != 0 || spans[1].Passed != 0 {
		t.Fatalf("cycle 1 is done and cycle 2 not started: %+v %+v", spans[0], spans[1])
	}
}

func TestLayoutChainCancellationInFinishedCycleShiftsLaterCycles(t *testing.T) {
	// Cancelled after the fact inside cycle 1: cycle 1 takes one more
	// session and every later boundary moves by one, no cycle is short.
	stored := []sessions.Session{storedSession("2026-09-30", sessions.StatusCancelled)}
	cycles := []chainCycle{{No: 1, SessionCount: 4}, {No: 2, SessionCount: 4}}
	spans, _ := layoutChain(projectWedFri(stored, nil, chainTotal(cycles)), cycles, chainDay("2026-11-30"))
	got1, end1 := spanDates(t, spans[0])
	got2, end2 := spanDates(t, spans[1])
	if got1 != "2026-09-23" || end1 != "2026-10-07" || got2 != "2026-10-09" || end2 != "2026-10-21" {
		t.Fatalf("want 09-23→10-07 and 10-09→10-21, got %s→%s and %s→%s", got1, end1, got2, end2)
	}
	if spans[0].Passed != 4 || spans[1].Passed != 4 {
		t.Fatalf("both cycles are fully passed: %d %d", spans[0].Passed, spans[1].Passed)
	}
}

func TestLayoutChainNotEnoughSchedule(t *testing.T) {
	end := chainDay("2026-10-09")
	cycles := []chainCycle{{No: 1, SessionCount: 4}, {No: 2, SessionCount: 4}}
	spans, slots := layoutChain(projectWedFri(nil, &end, chainTotal(cycles)), cycles, chainDay("2026-09-22"))
	if !spans[0].Complete || spans[1].Complete {
		t.Fatalf("cycle 1 fits, cycle 2 does not: %+v %+v", spans[0], spans[1])
	}
	if spans[1].Last != nil || len(spans[1].Counted) != 2 || spans[1].Remaining != 4 {
		t.Fatalf("an incomplete cycle has no end and keeps its full remaining count: %+v", spans[1])
	}
	if len(slots) != 6 {
		t.Fatalf("the track lists the 6 dates the timetable has, got %d", len(slots))
	}
}

func TestLayoutChainDatesAfterTheChain(t *testing.T) {
	cycles := []chainCycle{{No: 1, SessionCount: 2}}
	entries := projectWedFri(nil, nil, 4)
	spans, slots := layoutChain(entries, cycles, chainDay("2026-09-22"))
	if slots[2].CycleNo != 0 || slots[3].CycleNo != 0 {
		t.Fatalf("dates after the chain carry no cycle: %+v", slots[2:])
	}
	next := countedAfter(entries, *spans[0].Last, 2)
	if len(next) != 2 || next[0].Format(dateLayout) != "2026-09-30" {
		t.Fatalf("a successor starts at the first counted session after the last one: %v", next)
	}
}

func TestCountedBeforeIsTheMidCycleShortfall(t *testing.T) {
	cycles := []chainCycle{{No: 1, SessionCount: 8}}
	spans, _ := layoutChain(projectWedFri(nil, nil, 8), cycles, chainDay("2026-09-22"))
	if got := spans[0].countedBefore(chainDay("2026-10-01")); got != 3 {
		t.Fatalf("a student joining 2026-10-01 missed 3 sessions, got %d", got)
	}
}
