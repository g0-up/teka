package sessions

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
)

// CalendarEntry is one date of a class's calendar as a reader outside the
// classbook sees it: when, and whether it happens. It carries no session id,
// no cancel reason and nothing about who attends.
type CalendarEntry struct {
	Date time.Time
	// StartTime is the stored session's own time when it has one, else the
	// timetable's time for that date; nil when neither names one.
	StartTime *classes.TimeOfDay
	// DurationMin comes from the timetable row covering the date; nil for a
	// date the timetable does not produce.
	DurationMin *int16
	Status      string
	// OffSchedule marks a stored session on a date the timetable does not
	// produce — a makeup class.
	OffSchedule bool
}

// CalendarWindow is a class's calendar between two dates, with the timetable
// rows that are effective inside them.
type CalendarWindow struct {
	Timetable []classes.Schedule
	Entries   []CalendarEntry
}

// CalendarWindowAnchored reads a class's calendar for [from, to] without
// generating anything: timetable dates that have no stored session are
// projected, never inserted. That is what makes it safe behind a caller with
// no session of their own, where ListRange (which materialises rows) is not.
//
// Like ProjectClassAnchored it reads under the class's own anchor, so the
// caller must already have resolved class through a gate of its own and pass
// the row it read. The class's center bounds every read.
func (s *Service) CalendarWindowAnchored(ctx context.Context, class *classes.Class, from, to time.Time) (*CalendarWindow, error) {
	start := dateOnly(from, time.UTC)
	end := dateOnly(to, time.UTC)
	if end.Before(start) {
		return &CalendarWindow{Entries: []CalendarEntry{}, Timetable: []classes.Schedule{}}, nil
	}
	loc, err := s.teacherLocation(ctx, class.TeacherID)
	if err != nil {
		return nil, err
	}
	anchor := authctx.Anchor{TeacherID: class.TeacherID, CenterID: class.CenterID}
	schedules, err := s.classes.ListSchedulesAnchored(ctx, anchor, class.ID)
	if err != nil {
		return nil, err
	}
	stored, err := s.repo.ListClassSessionsBetween(ctx, anchor, class.ID, start, end)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return calendarWindow(ClassWindow{StartDate: class.StartDate, EndDate: class.EndDate}, schedules, stored, start, end, loc), nil
}

// calendarWindow is the pure half of CalendarWindowAnchored.
func calendarWindow(class ClassWindow, schedules []classes.Schedule, stored []Session, start, end time.Time, loc *time.Location) *CalendarWindow {
	windows := scheduleWindows(schedules)
	byID := make(map[uuid.UUID]Session, len(stored))
	for _, row := range stored {
		byID[row.ID] = row
	}

	// Project stops at a count of counted dates, not at a date, so the window
	// is closed on both sides before the call: the class is treated as ending
	// at `end` and later stored rows are left out. A date holds at most one
	// entry, so a count of every day in the window never cuts it short.
	bounded := class
	if bounded.EndDate == nil || dateOnly(*bounded.EndDate, time.UTC).After(end) {
		bounded.EndDate = &end
	}
	inWindow := make([]Session, 0, len(stored))
	for _, row := range stored {
		if !dateOnly(row.SessionDate, time.UTC).After(end) {
			inWindow = append(inWindow, row)
		}
	}
	days := int(end.Sub(start).Hours()/24) + 1
	out := &CalendarWindow{Entries: []CalendarEntry{}, Timetable: []classes.Schedule{}}
	for _, projected := range Project(bounded, windows, inWindow, start, days, loc) {
		entry := CalendarEntry{Date: projected.Date, Status: projected.Status, OffSchedule: projected.OffSchedule}
		if sw, ok := ScheduleFor(windows, projected.Date); ok && !projected.OffSchedule {
			duration := sw.DurationMin
			entry.DurationMin = &duration
			entry.StartTime = startTimeFor(windows, projected.Date)
		}
		if projected.SessionID != nil {
			if row, ok := byID[*projected.SessionID]; ok && row.StartTime != nil {
				own := *row.StartTime
				entry.StartTime = &own
			}
		}
		out.Entries = append(out.Entries, entry)
	}

	for _, sched := range schedules {
		if dateOnly(sched.EffectiveFrom, time.UTC).After(end) {
			continue
		}
		if sched.EffectiveTo != nil && dateOnly(*sched.EffectiveTo, time.UTC).Before(start) {
			continue
		}
		out.Timetable = append(out.Timetable, sched)
	}
	sort.SliceStable(out.Timetable, func(i, j int) bool {
		a, b := out.Timetable[i], out.Timetable[j]
		// Monday first: weekday 0 is Sunday and sorts last.
		wa, wb := (int(a.Weekday)+6)%7, (int(b.Weekday)+6)%7
		if wa != wb {
			return wa < wb
		}
		return a.StartTime < b.StartTime
	})
	return out
}
