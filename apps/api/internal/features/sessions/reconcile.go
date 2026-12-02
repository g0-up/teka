package sessions

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
)

// ReconcileResult counts what one reconciliation changed (or, inside a
// rolled-back dry run, would change), with the ids behind each count so an
// operator can log and later restore them.
type ReconcileResult struct {
	Removed     []uuid.UUID
	Retimed     []Retime
	ClassActive bool
}

// Retime is one session whose start time reconciliation changed, with the
// time it had before so the change can be reverted. A nil time is a session
// without a start time.
type Retime struct {
	ID   uuid.UUID
	From *classes.TimeOfDay
	To   *classes.TimeOfDay
}

// ReconcileFutureSessions satisfies classes.SessionReconciler; see
// Reconcile for the rules.
func (s *Service) ReconcileFutureSessions(ctx context.Context, a authctx.Anchor, class classes.Class, schedules []classes.Schedule) error {
	_, err := s.Reconcile(ctx, a, class, schedules)
	return err
}

// Reconcile aligns the class's untouched sessions dated from tomorrow on
// with its current window and schedules, on the context's transaction.
//
// a must be the class's own anchor (its teacher and center), and the caller
// must already have reached the class through a scoped write or read — this
// method trusts both and applies no permission check of its own.
//
// Today and earlier are never touched: the web closes a replaced schedule row
// at yesterday, so a session planned for today may already have been taught
// without attendance being taken yet. "Untouched" means planned, attendance
// never confirmed, and no attendance record, note, mark or score. For an
// archived or deleted class every such session is removed; otherwise one
// whose date the timetable no longer produces is removed and one whose date
// it still produces takes the timetable's start time. Nothing is inserted —
// on-demand generation fills new dates the next time the range is read.
//
// Locks are taken in a fixed order — the class row FOR UPDATE, then the
// sessions by id. Generation takes the class row only. The attendance, note,
// mark and score writes take the same order through LockForRecord: the class
// row FOR KEY SHARE, which conflicts with this FOR UPDATE, then their one
// session row. A write therefore never holds a session this call wants while
// it waits for the class, which the score write's foreign key to classes
// would otherwise make it do. The score write's class-keyed advisory lock,
// taken before both, is one reconciliation never takes.
func (s *Service) Reconcile(ctx context.Context, a authctx.Anchor, class classes.Class, schedules []classes.Schedule) (ReconcileResult, error) {
	loc, err := s.teacherLocation(ctx, class.TeacherID)
	if err != nil {
		return ReconcileResult{}, err
	}
	// Today in the teacher's calendar, re-expressed at UTC midnight the way
	// session_date is stored; tomorrow is the first date reconciliation owns.
	tomorrow := dateOnly(s.now().In(loc), time.UTC).AddDate(0, 0, 1)

	var result ReconcileResult
	err = s.repo.WithinTx(ctx, func(ctx context.Context) error {
		lock, err := s.repo.LockClass(ctx, a, class.ID, true)
		if errors.Is(err, ErrNotFound) {
			return apperror.NotFound("class")
		}
		if err != nil {
			return err
		}
		// The locked row is the authority: it reflects an archive or delete
		// made earlier in this same transaction, and any committed by others.
		active := lock.Active() && class.Status == classes.StatusActive && !class.DeletedAt.Valid
		result.ClassActive = active

		candidates, err := s.repo.LockUntouchedFrom(ctx, a, class.ID, tomorrow)
		if err != nil {
			return err
		}
		if len(candidates) == 0 {
			return nil
		}

		var (
			remove  []uuid.UUID
			retimes []Retime
		)
		if !active {
			for _, c := range candidates {
				remove = append(remove, c.ID)
			}
		} else {
			maxDate := candidates[0].SessionDate
			for _, c := range candidates[1:] {
				if c.SessionDate.After(maxDate) {
					maxDate = c.SessionDate
				}
			}
			windows := scheduleWindows(schedules)
			want := make(map[time.Time]bool)
			for _, d := range Expand(ClassWindow{StartDate: class.StartDate, EndDate: class.EndDate}, windows, tomorrow, maxDate, loc) {
				want[d] = true
			}
			for _, c := range candidates {
				date := dateOnly(c.SessionDate, time.UTC)
				if !want[date] {
					remove = append(remove, c.ID)
					continue
				}
				desired := startTimeFor(windows, date)
				if sameStartTime(c.StartTime, desired) {
					continue
				}
				retimes = append(retimes, Retime{ID: c.ID, From: c.StartTime, To: desired})
			}
		}

		if _, err := s.repo.SoftDeleteByIDs(ctx, a, remove); err != nil {
			return err
		}
		result.Removed = remove
		for _, r := range retimes {
			if err := s.repo.SetStartTime(ctx, a, r.ID, r.To); err != nil {
				return err
			}
			result.Retimed = append(result.Retimed, r)
		}
		return nil
	})
	if err != nil {
		var appErr *apperror.AppError
		if errors.As(err, &appErr) {
			return ReconcileResult{}, err
		}
		return ReconcileResult{}, apperror.Internal(err)
	}
	return result, nil
}

// sameStartTime compares two optional start times by value.
func sameStartTime(a, b *classes.TimeOfDay) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
