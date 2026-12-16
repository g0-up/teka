package billing

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm/clause"

	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
)

// switchCheck is what a return to per-session tuition would do to the
// class: the coverage it would stamp, what blocks it, and the open
// enrollments priced other than the class.
type switchCheck struct {
	view          *chainView
	coverageUntil *time.Time
	runningNo     *int
	blocking      []time.Time
	mismatches    []PriceMismatch
}

func (c switchCheck) allowed() bool { return c.runningNo == nil && len(c.blocking) == 0 }

// checkSwitch works out switchCheck for a cycle class at newPrice. cycles
// are the class's live cycles, locked by the caller when it will write.
func (s *CycleService) checkSwitch(ctx context.Context, sc authctx.Scope, class *classes.Class, cycles []Cycle, newPrice int64) (*switchCheck, error) {
	v, err := s.buildView(ctx, class, cycles, 0)
	if err != nil {
		return nil, err
	}
	out := &switchCheck{view: v, blocking: []time.Time{}, mismatches: []PriceMismatch{}}
	if latest, sp, ok := v.latest(); ok {
		if v.modelLocked() {
			no := latest.CycleNo
			out.runningNo = &no
		} else {
			// Every cycle of the chain has passed all its sessions, so the
			// latest one is complete and has a last date.
			out.coverageUntil = sp.Last
			blocked, err := s.repo.closedMonthDates(ctx, class.CenterID, class.ID, *sp.Last, true)
			if err != nil {
				return nil, err
			}
			out.blocking = blocked
		}
	}
	rows, err := s.pricing.OpenOnClassPricedOtherThan(ctx, sc, class.ID, newPrice)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, len(rows))
	for i, e := range rows {
		ids[i] = e.ID
	}
	named, err := s.repo.enrollees(ctx, class.CenterID, class.ID, ids)
	if err != nil {
		return nil, err
	}
	for _, e := range named {
		out.mismatches = append(out.mismatches, PriceMismatch{
			EnrollmentID: e.EnrollmentID,
			StudentID:    e.StudentID,
			StudentName:  e.StudentName,
			UnitPrice:    e.UnitPrice,
		})
	}
	return out, nil
}

// SwitchPreview answers whether the class can return to per-session tuition
// now, at its stored price or q.DefaultUnitPrice. Owner only.
func (s *CycleService) SwitchPreview(ctx context.Context, sc authctx.Scope, classID uuid.UUID, q SwitchPreviewQuery) (*SwitchPreviewResponse, error) {
	if !sc.IsOwner {
		return nil, errCycleOwnerOnly()
	}
	class, err := s.repo.loadClass(ctx, sc.CenterID, classID, "")
	if err != nil {
		return nil, mapCycleErr(err)
	}
	if class.TuitionModel != classes.TuitionCycle {
		return nil, errClassNotCycle()
	}
	price := class.DefaultUnitPrice
	if q.DefaultUnitPrice != nil {
		price = *q.DefaultUnitPrice
	}
	cycles, err := s.repo.liveCycles(ctx, sc.CenterID, classID, false)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	chk, err := s.checkSwitch(ctx, sc, class, cycles, price)
	if err != nil {
		return nil, mapCycleErr(err)
	}
	return &SwitchPreviewResponse{
		Allowed:          chk.allowed(),
		CoverageUntil:    formatDatePtr(chk.coverageUntil),
		RunningCycleNo:   chk.runningNo,
		BlockingDates:    formatDates(chk.blocking),
		ClassUnitPrice:   price,
		PriceMismatches:  chk.mismatches,
		PriceModeOptions: []string{PriceModeApplyClassPrice, PriceModeKeep},
	}, nil
}

// BeginTuitionChange takes, inside the caller's transaction and before it
// locks the class row, the locks a return to per-session tuition needs in
// the order every cycle write takes them: the center's billing lock, then
// the teacher months holding sessions of the class's active chain.
func (s *CycleService) BeginTuitionChange(ctx context.Context, sc authctx.Scope, classID uuid.UUID) error {
	if err := s.repo.lockCenter(ctx, sc.CenterID); err != nil {
		return apperror.Internal(err)
	}
	cycles, err := s.repo.liveCycles(ctx, sc.CenterID, classID, false)
	if err != nil {
		return apperror.Internal(err)
	}
	if active := activeCycles(cycles); len(active) > 0 {
		if err := s.repo.lockMonthsHoldingClass(ctx, sc.CenterID, classID, active[0].AnchorStart); err != nil {
			return apperror.Internal(err)
		}
	}
	return nil
}

// SwitchToPerSession freezes the class's active chain as it returns to
// per-session tuition at newPrice, inside the caller's transaction after
// BeginTuitionChange and the class row lock. It refuses while the latest
// cycle has sessions to come (409 CYCLE_RUNNING) and while a closed month
// holds sessions after the chain's last one (409 CYCLE_CLOSED_MONTH): those
// would be billed by nobody. Open enrollments priced other than newPrice
// need priceMode (422 ENROLLMENT_PRICE_MODE_REQUIRED). The returned func
// publishes the audit event; call it after the commit.
func (s *CycleService) SwitchToPerSession(ctx context.Context, sc authctx.Scope, class *classes.Class, newPrice int64, priceMode *string) (func(), error) {
	if !sc.IsOwner {
		return nil, errCycleOwnerOnly()
	}
	if priceMode != nil && *priceMode != PriceModeApplyClassPrice && *priceMode != PriceModeKeep {
		return nil, errInvalidField("enrollment_price_mode", "must be one of: apply_class_price, keep")
	}
	cycles, err := s.repo.liveCycles(ctx, sc.CenterID, class.ID, true)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	chk, err := s.checkSwitch(ctx, sc, class, cycles, newPrice)
	if err != nil {
		return nil, mapCycleErr(err)
	}
	if chk.runningNo != nil {
		return nil, apperror.New(CodeCycleRunning, http.StatusConflict,
			fmt.Sprintf("cycle %d still has sessions to come; switch once it has ended", *chk.runningNo))
	}
	if len(chk.blocking) > 0 {
		return nil, errClosedMonth(
			"closed monthly periods hold sessions after the class's last cycle; open one more cycle for them, then switch",
			chk.blocking, nil)
	}
	if len(chk.mismatches) > 0 && priceMode == nil {
		appErr := apperror.New(CodeEnrollmentPriceModeRequired, http.StatusUnprocessableEntity,
			"enrolled students pay another price than the class; choose enrollment_price_mode")
		appErr.Fields = map[string]string{"enrollment_price_mode": "is required"}
		return nil, &DetailedError{App: appErr, Details: PriceMismatchDetails{Enrollments: chk.mismatches}}
	}

	if chk.coverageUntil != nil {
		if _, err := s.refreshSnapshots(ctx, chk.view); err != nil {
			return nil, apperror.Internal(err)
		}
		ids := make([]uuid.UUID, len(chk.view.active))
		for i, c := range chk.view.active {
			ids[i] = c.ID
		}
		if err := s.repo.stampCoverage(ctx, sc.CenterID, ids, *chk.coverageUntil); err != nil {
			return nil, apperror.Internal(err)
		}
	}

	var realigned int64
	if len(chk.mismatches) > 0 && *priceMode == PriceModeApplyClassPrice {
		if realigned, err = s.pricing.RealignOpenUnitPrice(ctx, sc, class.ID, newPrice); err != nil {
			return nil, err
		}
	}
	if realigned == 0 {
		return noop, nil
	}
	event := EnrollmentPricesRealigned{
		OccurredAt: time.Now().UTC(),
		CenterID:   sc.CenterID,
		ActorID:    sc.TeacherID,
		ClassID:    class.ID,
		UnitPrice:  newPrice,
		Count:      realigned,
	}
	return func() { s.publish(event) }, nil
}

// lockClassAndCycles locks the class row FOR UPDATE, then its live cycles:
// the order the session hook and every cycle write share.
func (s *CycleService) lockClassAndCycles(ctx context.Context, centerID, classID uuid.UUID) (*classes.Class, []Cycle, error) {
	class, err := s.repo.loadClass(ctx, centerID, classID, clause.LockingStrengthUpdate)
	if err != nil {
		return nil, nil, err
	}
	cycles, err := s.repo.liveCycles(ctx, centerID, classID, true)
	if err != nil {
		return nil, nil, err
	}
	return class, cycles, nil
}
