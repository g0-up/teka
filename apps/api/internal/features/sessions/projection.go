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

// ProjectionEntry is one date of a class's projected calendar. The type is
// declared by classes, the projection's consumer; see classes.ProjectedSession.
type ProjectionEntry = classes.ProjectedSession

// projectionHorizonDays bounds how far an open-ended timetable is followed
// when it never yields enough counted dates (every future session cancelled,
// say). Ten years is far beyond any cycle chain, and the walk still runs in
// windows of maxRangeDays.
const projectionHorizonDays = 3650

// Project lists a class's calendar from `from` on: every date the timetable
// produces (Expand) united with every live stored session. A stored session
// keeps its own status, cancel reason and id; one on a date the timetable
// does not produce (a makeup class, or a session the timetable moved away
// from) is flagged OffSchedule. Cancelled sessions are listed but not
// counted. The list ends at the count-th counted date, or earlier when the
// class end date, the timetable and the stored sessions all run out.
//
// stored must be the class's own sessions; soft-deleted rows are skipped, so
// a session a schedule reconcile removed neither counts nor cancels a date.
// Expand runs window by window under maxRangeDays, the same cap that bounds
// generation. Project performs no database access and writes nothing.
func Project(class ClassWindow, schedules []ScheduleWindow, stored []Session, from time.Time, count int, loc *time.Location) []ProjectionEntry {
	if count <= 0 {
		return nil
	}
	start := dateOnly(from, time.UTC)

	live := make([]Session, 0, len(stored))
	for i := range stored {
		row := stored[i]
		if row.DeletedAt.Valid {
			continue
		}
		row.SessionDate = dateOnly(row.SessionDate, time.UTC)
		if row.SessionDate.Before(start) {
			continue
		}
		live = append(live, row)
	}
	sort.Slice(live, func(i, j int) bool { return live[i].SessionDate.Before(live[j].SessionDate) })

	horizon := projectionHorizon(class, schedules, start)
	if n := len(live); n > 0 {
		horizon = latestOf(horizon, live[n-1].SessionDate)
	}

	var out []ProjectionEntry
	counted := 0
	next := 0 // index of the first stored row not yet emitted
	for lo := start; !lo.After(horizon); {
		hi := earliestOf(lo.AddDate(0, 0, maxRangeDays), horizon)
		onTimetable := map[time.Time]bool{}
		dates := Expand(class, schedules, lo, hi, loc)
		for _, day := range dates {
			onTimetable[day] = true
		}
		rows := map[time.Time]Session{}
		for next < len(live) && !live[next].SessionDate.After(hi) {
			day := live[next].SessionDate
			if _, dup := rows[day]; !dup {
				rows[day] = live[next]
				if !onTimetable[day] {
					dates = append(dates, day)
				}
			}
			next++
		}
		sort.Slice(dates, func(i, j int) bool { return dates[i].Before(dates[j]) })

		for _, day := range dates {
			entry := ProjectionEntry{Date: day, Status: StatusPlanned, OffSchedule: !onTimetable[day]}
			if row, ok := rows[day]; ok {
				sessionID := row.ID
				entry.Status = row.Status
				entry.CancelReason = row.CancelReason
				entry.SessionID = &sessionID
			}
			entry.Counted = entry.Status != StatusCancelled
			out = append(out, entry)
			if entry.Counted {
				counted++
				if counted == count {
					return out
				}
			}
		}
		lo = hi.AddDate(0, 0, 1)
	}
	return out
}

// projectionHorizon is the last date the timetable alone can produce from
// start: the class end date, else the last schedule's effective_to, else
// (an open-ended schedule) projectionHorizonDays ahead. A class with no
// timetable at all ends before start.
func projectionHorizon(class ClassWindow, schedules []ScheduleWindow, start time.Time) time.Time {
	capped := start.AddDate(0, 0, projectionHorizonDays)
	if class.EndDate != nil {
		return earliestOf(dateOnly(*class.EndDate, time.UTC), capped)
	}
	last := start.AddDate(0, 0, -1)
	for _, sw := range schedules {
		if sw.EffectiveTo == nil {
			return capped
		}
		last = latestOf(last, dateOnly(*sw.EffectiveTo, time.UTC))
	}
	return earliestOf(last, capped)
}

// Today is the teacher's current calendar day, at UTC midnight like every
// session_date. The zone comes from teacherLocation, so a teacher without
// one follows UTC.
func (s *Service) Today(ctx context.Context, teacherID uuid.UUID) (time.Time, error) {
	loc, err := s.teacherLocation(ctx, teacherID)
	if err != nil {
		return time.Time{}, err
	}
	return dateOnly(s.now().In(loc), time.UTC), nil
}

// ProjectClass projects a stored class's calendar from `from` until its
// count-th counted date. The caller must already have resolved class through
// a classes gate; the timetable is read through the caller's scope, and the
// sessions are read for the whole class within its center, whoever they are
// anchored to, so every viewer gets the same projection and a handed-off
// class keeps its history. The day boundaries follow the class teacher's
// timezone, as generation does. Nothing is generated or written.
func (s *Service) ProjectClass(ctx context.Context, sc authctx.Scope, class *classes.Class, from time.Time, count int) ([]ProjectionEntry, error) {
	if count <= 0 {
		return nil, nil
	}
	loc, err := s.teacherLocation(ctx, class.TeacherID)
	if err != nil {
		return nil, err
	}
	start := dateOnly(from, time.UTC)
	schedules, err := s.classes.ListEffectiveSchedules(ctx, sc, class.ID, start, start.AddDate(0, 0, projectionHorizonDays))
	if err != nil {
		return nil, err
	}
	return s.projectStored(ctx, class, schedules, start, count, loc)
}

// ProjectClassAnchored is ProjectClass for a reader the class timetable's
// read port would not serve in full — a cycle's money reader, or a teaching
// assistant who sees only their own schedule rows. The timetable is read
// under the class's own anchor, so every caller gets the same projection;
// the caller must already have resolved class through a gate of its own and
// pass the row it read. The class's center bounds every read. It runs on the
// context's transaction when there is one, so a projection inside a write
// sees that write.
func (s *Service) ProjectClassAnchored(ctx context.Context, class *classes.Class, from time.Time, count int) ([]ProjectionEntry, error) {
	if count <= 0 {
		return nil, nil
	}
	loc, err := s.teacherLocation(ctx, class.TeacherID)
	if err != nil {
		return nil, err
	}
	schedules, err := s.classes.ListSchedulesAnchored(ctx, authctx.Anchor{TeacherID: class.TeacherID, CenterID: class.CenterID}, class.ID)
	if err != nil {
		return nil, err
	}
	return s.projectStored(ctx, class, schedules, dateOnly(from, time.UTC), count, loc)
}

// projectStored projects a stored class from start over the given
// timetable and the class's live sessions.
func (s *Service) projectStored(ctx context.Context, class *classes.Class, schedules []classes.Schedule, start time.Time, count int, loc *time.Location) ([]ProjectionEntry, error) {
	stored, err := s.repo.ListClassSessionsFrom(ctx, authctx.Anchor{TeacherID: class.TeacherID, CenterID: class.CenterID}, class.ID, start)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	window := ClassWindow{StartDate: class.StartDate, EndDate: class.EndDate}
	return Project(window, scheduleWindows(schedules), stored, start, count, loc), nil
}

// ProjectDraft projects a class that is not saved yet from its timetable
// alone, in teacherID's timezone.
func (s *Service) ProjectDraft(ctx context.Context, teacherID uuid.UUID, class *classes.Class, schedules []classes.Schedule, from time.Time, count int) ([]ProjectionEntry, error) {
	if count <= 0 {
		return nil, nil
	}
	loc, err := s.teacherLocation(ctx, teacherID)
	if err != nil {
		return nil, err
	}
	window := ClassWindow{StartDate: class.StartDate, EndDate: class.EndDate}
	return Project(window, scheduleWindows(schedules), nil, from, count, loc), nil
}
