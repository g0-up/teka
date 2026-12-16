package billing

import (
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/features/classes"
)

// chainCycle is one cycle of a chain as the boundary maths sees it: its
// number and the session count frozen when it was opened.
type chainCycle struct {
	No           int
	SessionCount int
}

// cycleSpan is one cycle laid over the class's projected calendar. Counted
// holds the dates of its own counted sessions in order; Complete is false
// when the timetable runs out before the cycle has all of them, so Last is
// nil then. Passed counts the counted dates on or before today, and
// Remaining is what is left of the frozen count, unscheduled sessions
// included.
type cycleSpan struct {
	No           int
	SessionCount int
	Counted      []time.Time
	First        *time.Time
	Last         *time.Time
	Complete     bool
	Passed       int
	Remaining    int
}

// chainSlot is one projected date with its place in the chain. CycleNo is 0
// for a date after the chain's last session; Position is the 1-based rank of
// a counted session within its cycle and 0 for a cancelled one.
type chainSlot struct {
	Date         time.Time
	CycleNo      int
	Position     int
	SessionCount int
	Status       string
	Counted      bool
	OffSchedule  bool
	CancelReason *string
	SessionID    *uuid.UUID
}

// layoutChain walks the projection of a chain, entries ordered by date from
// the chain anchor, and hands the counted sessions out to the cycles in
// order: cycle k takes counted sessions ΣN(<k)+1 … ΣN(≤k). A cancelled date
// belongs to the cycle still filling when it occurs, so a cancellation
// between two cycles is the later one's; it never takes a place, which is
// what moves every later boundary by one session. Attendance plays no part.
// Dates after the chain's last session come back with CycleNo 0. The
// function is pure: the projection already carries every fact it needs.
func layoutChain(entries []classes.ProjectedSession, cycles []chainCycle, today time.Time) ([]cycleSpan, []chainSlot) {
	spans := make([]cycleSpan, len(cycles))
	for i, c := range cycles {
		spans[i] = cycleSpan{No: c.No, SessionCount: c.SessionCount}
	}
	slots := make([]chainSlot, 0, len(entries))
	cur := 0
	for _, e := range entries {
		slot := chainSlot{
			Date:         e.Date,
			Status:       e.Status,
			Counted:      e.Counted,
			OffSchedule:  e.OffSchedule,
			CancelReason: e.CancelReason,
			SessionID:    e.SessionID,
		}
		if cur < len(spans) {
			span := &spans[cur]
			slot.CycleNo = span.No
			slot.SessionCount = span.SessionCount
			if e.Counted {
				span.Counted = append(span.Counted, e.Date)
				slot.Position = len(span.Counted)
				if len(span.Counted) == span.SessionCount {
					cur++
				}
			}
		}
		slots = append(slots, slot)
	}
	for i := range spans {
		finishSpan(&spans[i], today)
	}
	return spans, slots
}

// finishSpan derives the dates and progress of a span from its counted
// dates.
func finishSpan(span *cycleSpan, today time.Time) {
	if n := len(span.Counted); n > 0 {
		first := span.Counted[0]
		span.First = &first
	}
	span.Complete = len(span.Counted) == span.SessionCount
	if span.Complete {
		last := span.Counted[span.SessionCount-1]
		span.Last = &last
	}
	for _, d := range span.Counted {
		if !d.After(today) {
			span.Passed++
		}
	}
	span.Remaining = span.SessionCount - span.Passed
}

// countedBefore is how many of the span's counted sessions fall strictly
// before day: the sessions a student joining on day has missed.
func (s cycleSpan) countedBefore(day time.Time) int {
	n := 0
	for _, d := range s.Counted {
		if d.Before(day) {
			n++
		}
	}
	return n
}

// chainTotal is ΣN over the chain: how many counted sessions it needs.
func chainTotal(cycles []chainCycle) int {
	total := 0
	for _, c := range cycles {
		total += c.SessionCount
	}
	return total
}

// countedAfter lists the counted dates of entries strictly after day, in
// order, at most limit of them: where a successor cycle would fall.
func countedAfter(entries []classes.ProjectedSession, day time.Time, limit int) []time.Time {
	out := make([]time.Time, 0, limit)
	for _, e := range entries {
		if len(out) == limit {
			break
		}
		if e.Counted && e.Date.After(day) {
			out = append(out, e.Date)
		}
	}
	return out
}
