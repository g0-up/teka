package billing

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
)

// lockingStrengthKeyShare is the row lock a foreign-key check takes on the
// referenced row: it blocks only FOR UPDATE, never another key-share, share
// or non-key update of the row.
const lockingStrengthKeyShare = "KEY SHARE"

// ClassCycleFree holds the class row FOR KEY SHARE for the rest of the
// caller's transaction, then reports whether the class has no live cycle,
// frozen chains included. Opening, retiring or switching a class's cycles
// takes the class FOR UPDATE, so none of them can interleave with the
// caller's write once this returns true: such a write needs neither the
// exclusive class lock nor SessionCountChanged. The check is a separate
// statement after the lock so it sees a cycle committed while the lock
// waited. A class gone from the center is free; the write answers for it.
func (s *CycleService) ClassCycleFree(ctx context.Context, centerID, classID uuid.UUID) (bool, error) {
	if _, err := s.repo.loadClass(ctx, centerID, classID, lockingStrengthKeyShare); err != nil {
		if errors.Is(err, ErrClassNotFound) {
			return true, nil
		}
		return false, apperror.Internal(err)
	}
	cycled, err := s.repo.hasLiveCycles(ctx, centerID, classID)
	if err != nil {
		return false, apperror.Internal(err)
	}
	return !cycled, nil
}

// SessionCountChanged keeps a cycle class's chain in step with a session
// write — cancel, uncancel, delete or a new session — dated date. It runs
// inside the session write's transaction, after it. A date inside a frozen
// chain is refused (409 CYCLE_CHAIN_FROZEN): those cycles were billed and
// closed on their snapshot. A date in the active chain refreshes the cycles'
// stored dates. A class without cycles passes through untouched. The
// returned func publishes the audit event; call it after the commit.
func (s *CycleService) SessionCountChanged(ctx context.Context, sc authctx.Scope, classID uuid.UUID, date time.Time, cause string) (func(), error) {
	class, cycles, err := s.lockClassAndCycles(ctx, sc.CenterID, classID)
	if errors.Is(err, ErrClassNotFound) {
		return noop, nil
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	if len(cycles) == 0 {
		return noop, nil
	}
	for _, c := range cycles {
		if c.CoverageUntil != nil && !date.Before(c.AnchorStart) && !date.After(*c.CoverageUntil) {
			return nil, errChainFrozen("the session belongs to cycles the class has already closed; correct the amount with an adjustment instead")
		}
	}
	active := activeCycles(cycles)
	if len(active) == 0 || date.Before(active[0].AnchorStart) {
		return noop, nil
	}
	v, err := s.buildView(ctx, class, cycles, 0)
	if err != nil {
		return nil, mapCycleErr(err)
	}
	changed, err := s.refreshSnapshots(ctx, v)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	d := date
	return s.boundaryEvent(sc.TeacherID, sc.CenterID, classID, cause, &d, changed), nil
}

// TimetableChanged refreshes the active chain's stored dates after a
// schedule, end-date or other timetable edit of the class, inside the
// edit's transaction. It answers like SessionCountChanged.
func (s *CycleService) TimetableChanged(ctx context.Context, actorID uuid.UUID, a authctx.Anchor, classID uuid.UUID) (func(), error) {
	class, cycles, err := s.lockClassAndCycles(ctx, a.CenterID, classID)
	if errors.Is(err, ErrClassNotFound) {
		return noop, nil
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	if len(activeCycles(cycles)) == 0 {
		return noop, nil
	}
	v, err := s.buildView(ctx, class, cycles, 0)
	if err != nil {
		return nil, mapCycleErr(err)
	}
	changed, err := s.refreshSnapshots(ctx, v)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return s.boundaryEvent(actorID, a.CenterID, classID, BoundaryCauseTimetable, nil, changed), nil
}

func noop() {}

// boundaryEvent is the publish of CycleBoundaryMoved for the cycles whose
// dates changed, or noop when none did.
func (s *CycleService) boundaryEvent(actorID, centerID, classID uuid.UUID, cause string, date *time.Time, changed []int) func() {
	if len(changed) == 0 {
		return noop
	}
	event := CycleBoundaryMoved{
		OccurredAt: time.Now().UTC(),
		CenterID:   centerID,
		ActorID:    actorID,
		ClassID:    classID,
		Cause:      cause,
		Date:       date,
		CycleNos:   changed,
	}
	return func() { s.publish(event) }
}
