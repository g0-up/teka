package billing

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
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

	out := []CollectionCycle{}
	for _, cr := range classRows {
		cycles := byClass[cr.ID]
		v, err := s.collectionView(ctx, sc.CenterID, cr, cycles)
		if err != nil {
			return nil, mapCycleErr(err)
		}
		for _, c := range cycles {
			sp := v.span(c)
			frozen := c.CoverageUntil != nil
			isRunning := !frozen && running(sp)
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
				EndingSoon:   !frozen && v.endingSoon(c),
				Frozen:       frozen,
				Invoices:     stats[c.ID],
			})
		}
	}
	return out, nil
}

// collectionView lays a class's cycles over its calendar. A deleted class
// has no calendar left: its cycles read as their stored snapshots, never
// running, so only their unpaid invoices keep them on the list.
func (s *CycleService) collectionView(ctx context.Context, centerID uuid.UUID, cr cycleClassRow, cycles []Cycle) (*chainView, error) {
	snapshot := func() *chainView {
		return &chainView{class: &classes.Class{ID: cr.ID, Name: cr.Name}, cycles: cycles}
	}
	if cr.Deleted {
		return snapshot(), nil
	}
	class, err := s.repo.loadClass(ctx, centerID, cr.ID, "")
	if errors.Is(err, ErrClassNotFound) {
		return snapshot(), nil
	}
	if err != nil {
		return nil, err
	}
	return s.buildView(ctx, class, cycles, 0)
}
