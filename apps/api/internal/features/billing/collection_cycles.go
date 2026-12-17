package billing

import (
	"context"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/logger"
)

// CollectionCycle is one cycle on the center's collections page: a cycle
// whose issued invoices are not fully collected, or the running cycle of
// its class. Invoices sums the cycle's invoices as the class's cycle list
// does; Remaining is the count of sessions the cycle has left.
type CollectionCycle struct {
	ID           uuid.UUID         `json:"id"`
	ClassID      uuid.UUID         `json:"class_id"`
	ClassName    string            `json:"class_name"`
	No           int               `json:"no"`
	Label        string            `json:"label"`
	SessionCount int               `json:"session_count"`
	First        *string           `json:"first" format:"date"`
	Last         *string           `json:"last" format:"date"`
	Passed       int               `json:"passed"`
	Remaining    int               `json:"remaining"`
	DueOn        string            `json:"due_on" format:"date"`
	Running      bool              `json:"running"`
	EndingSoon   bool              `json:"ending_soon"`
	Frozen       bool              `json:"frozen"`
	Invoices     CycleInvoiceStats `json:"invoices"`
}

// CollectionCycles lists, class by class (name order) and cycle by number,
// every cycle of the center that still has money to collect on an issued
// invoice, plus each class's running cycle. Cycle money: CycleMoneyReadable
// or 404.
func (s *CycleService) CollectionCycles(ctx context.Context, sc authctx.Scope) ([]CollectionCycle, error) {
	if !CycleMoneyReadable(sc) {
		return nil, errCycleNotFound()
	}
	classRows, err := s.repo.cycleClasses(ctx, sc.CenterID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	all, err := s.repo.centerCycles(ctx, sc.CenterID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	byClass := make(map[uuid.UUID][]Cycle, len(classRows))
	for _, c := range all {
		byClass[c.ClassID] = append(byClass[c.ClassID], c)
	}
	stats, rows, err := s.invoiceStats(ctx, sc.CenterID, all)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	owing := make(map[uuid.UUID]bool)
	for _, r := range rows {
		if (r.Status == InvoiceIssued || r.Status == InvoicePartiallyPaid) && r.TotalDue > r.PaidAmount {
			owing[r.PeriodID] = true
		}
	}

	classIDs := make([]uuid.UUID, 0, len(classRows))
	for _, cr := range classRows {
		if !cr.Deleted {
			classIDs = append(classIDs, cr.ID)
		}
	}
	live, err := s.repo.liveClasses(ctx, sc.CenterID, classIDs)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	today := s.todayByTeacher(ctx)

	out := []CollectionCycle{}
	for _, cr := range classRows {
		cycles := byClass[cr.ID]
		v, err := s.collectionView(ctx, sc.CenterID, cr, cycles, live[cr.ID], today)
		if err != nil {
			return nil, mapCycleErr(err)
		}
		for _, c := range cycles {
			frozen := c.CoverageUntil != nil
			sp, isRunning, endingSoon := unscheduledSpan(c), false, false
			if v != nil {
				sp = v.span(c)
				isRunning = !frozen && running(sp)
				endingSoon = !frozen && v.endingSoon(c)
			} else if frozen {
				sp = frozenSpan(c)
			}
			if !owing[c.ID] && !isRunning {
				continue
			}
			out = append(out, CollectionCycle{
				ID:           c.ID,
				ClassID:      c.ClassID,
				ClassName:    cr.Name,
				No:           c.CycleNo,
				Label:        PeriodLabel(PeriodKindClassCycle, &c.CycleNo, nil, nil),
				SessionCount: c.SessionCount,
				First:        formatDatePtr(sp.First),
				Last:         formatDatePtr(sp.Last),
				Passed:       sp.Passed,
				Remaining:    sp.Remaining,
				DueOn:        c.DueOn.Format(dateLayout),
				Running:      isRunning,
				EndingSoon:   endingSoon,
				Frozen:       frozen,
				Invoices:     stats[c.ID],
			})
		}
	}
	return out, nil
}

// unscheduledSpan is a cycle whose dates cannot be read: no first or last
// session and nothing passed, the way a cycle the calendar has not reached
// yet reads.
func unscheduledSpan(c Cycle) cycleSpan {
	return cycleSpan{No: c.CycleNo, SessionCount: c.SessionCount, Remaining: c.SessionCount}
}

// todayByTeacher reads each teacher's calendar day once per call site, so a
// center's classes sharing a teacher share one read; a failed read is kept
// too and answered again without a retry.
func (s *CycleService) todayByTeacher(ctx context.Context) func(uuid.UUID) (time.Time, error) {
	type read struct {
		day time.Time
		err error
	}
	seen := map[uuid.UUID]read{}
	return func(teacherID uuid.UUID) (time.Time, error) {
		if r, ok := seen[teacherID]; ok {
			return r.day, r.err
		}
		day, err := s.calendar.Today(ctx, teacherID)
		seen[teacherID] = read{day, err}
		return day, err
	}
}

// collectionView lays a class's cycles over its calendar. A deleted class
// has no calendar left: its cycles read as their stored snapshots, never
// running, so only their unpaid invoices keep them on the list. A class
// whose calendar cannot be read does not fail the page: it returns no view
// and a warning is logged, and its cycles are listed without live dates.
// A cancelled request still fails.
func (s *CycleService) collectionView(ctx context.Context, centerID uuid.UUID, cr cycleClassRow, cycles []Cycle,
	class *classes.Class, today func(uuid.UUID) (time.Time, error)) (*chainView, error) {
	if cr.Deleted || class == nil {
		return &chainView{class: &classes.Class{ID: cr.ID, Name: cr.Name}, cycles: cycles}, nil
	}
	day, err := today(class.TeacherID)
	if err == nil {
		var v *chainView
		if v, err = s.buildViewOn(ctx, class, cycles, 0, day); err == nil {
			return v, nil
		}
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	logger.FromContext(ctx).Warn("class calendar unavailable; listing its cycles without live dates",
		"center_id", centerID, "class_id", cr.ID, "error", err)
	return nil, nil
}
