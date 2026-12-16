package billing

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/enrollments"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/events"
	"teka/apps/api/internal/shared/id"
)

// Error codes of the refund endpoints.
const (
	// CodeRefundNoInvoice: the enrollment has no non-void class-cycle
	// invoice to refund.
	CodeRefundNoInvoice = "REFUND_NO_INVOICE"
	// CodeRefundDraftInvoice: the invoice the refund would reduce is still
	// a draft; details carry its invoice_id so it can be discarded instead.
	CodeRefundDraftInvoice = "REFUND_DRAFT_INVOICE"
	// CodeRefundExists: the invoice already carries a live refund of the
	// enrollment.
	CodeRefundExists = "REFUND_EXISTS"
	// CodeRefundInvoiceAmbiguous: the enrollment has two invoices in one
	// cycle, which the data model rules out; nothing is written.
	CodeRefundInvoiceAmbiguous = "REFUND_INVOICE_AMBIGUOUS"
	// CodeRefundCancelled: the refund was cancelled.
	CodeRefundCancelled = "REFUND_CANCELLED"
	// CodeRefundPayoutLive: the refund's payout stands; reverse it first.
	CodeRefundPayoutLive = "REFUND_PAYOUT_LIVE"
	// CodeRefundNotOverCollected: the invoice holds no more than it is
	// due, so there is nothing to pay out.
	CodeRefundNotOverCollected = "REFUND_NOT_OVER_COLLECTED"
	// CodeRefundInvoiceVoid: the refund's invoice was voided; its money
	// no longer moves.
	CodeRefundInvoiceVoid = "REFUND_INVOICE_VOID"
)

// RefundDraftDetails is error.details of REFUND_DRAFT_INVOICE.
type RefundDraftDetails struct {
	InvoiceID uuid.UUID `json:"invoice_id"`
}

// RefundExistsDetails is error.details of REFUND_EXISTS.
type RefundExistsDetails struct {
	InvoiceID uuid.UUID `json:"invoice_id"`
}

// EnrollmentEnder ends an enrollment on the context's transaction.
// *enrollments.Service satisfies it.
type EnrollmentEnder interface {
	End(ctx context.Context, sc authctx.Scope, enrollmentID uuid.UUID, req enrollments.EndRequest) (*enrollments.Row, error)
}

// RefundPayouts records the money paid back to a contact for one invoice,
// on the context's transaction. *payments.Service satisfies it.
type RefundPayouts interface {
	RecordRefundPayout(ctx context.Context, sc authctx.Scope, contactID, invoiceID uuid.UUID, amount int64, paidOn time.Time) (uuid.UUID, error)
}

// RefundRecorded records a refund: the enrollment ended, its cycle invoice
// reduced by Amount, and PayoutAmount paid back when the invoice held more
// than its new total. It carries amounts and ids, never contact details.
type RefundRecorded struct {
	OccurredAt        time.Time
	CenterID          uuid.UUID
	ActorID           uuid.UUID
	RefundID          uuid.UUID
	EnrollmentID      uuid.UUID
	InvoiceID         uuid.UUID
	CycleID           uuid.UUID
	EndedOn           time.Time
	RemainingSessions int
	SuggestedAmount   int64
	Amount            int64
	PayoutAmount      int64
	PayoutPaymentID   *uuid.UUID
}

// EventName implements events.Event.
func (RefundRecorded) EventName() string { return "billing.refund_recorded" }

// RefundPayoutRecorded records a payout written again after the previous
// one was reversed.
type RefundPayoutRecorded struct {
	OccurredAt      time.Time
	CenterID        uuid.UUID
	ActorID         uuid.UUID
	RefundID        uuid.UUID
	EnrollmentID    uuid.UUID
	InvoiceID       uuid.UUID
	PayoutPaymentID uuid.UUID
	PayoutAmount    int64
}

// EventName implements events.Event.
func (RefundPayoutRecorded) EventName() string { return "billing.refund_payout_recorded" }

// RefundCancelled records a refund undone: its adjustment reversed and its
// unique slot freed. The enrollment stays ended.
type RefundCancelled struct {
	OccurredAt   time.Time
	CenterID     uuid.UUID
	ActorID      uuid.UUID
	RefundID     uuid.UUID
	EnrollmentID uuid.UUID
	InvoiceID    uuid.UUID
	Amount       int64
}

// EventName implements events.Event.
func (RefundCancelled) EventName() string { return "billing.refund_cancelled" }

// RefundService refunds the tuition of an enrollment leaving a cycle
// class. Billing owns the transaction; the enrollment end and the payout go
// through EnrollmentEnder and RefundPayouts. Every endpoint is the center
// owner's alone.
type RefundService struct {
	repo     *gormRefundRepository
	invoices *gormRepository
	cycles   *CycleService
	tx       database.TxManager
	ender    EnrollmentEnder
	payouts  RefundPayouts
	bus      events.Bus
}

// NewRefundService builds the refund service. bus may be nil; nothing is
// published then.
func NewRefundService(db *gorm.DB, tx database.TxManager, cycles *CycleService, ender EnrollmentEnder, payouts RefundPayouts, bus events.Bus) *RefundService {
	return &RefundService{
		repo:     newRefundRepository(db),
		invoices: &gormRepository{db: db},
		cycles:   cycles,
		tx:       tx,
		ender:    ender,
		payouts:  payouts,
		bus:      bus,
	}
}

func (s *RefundService) publish(e events.Event) {
	if s.bus != nil {
		s.bus.Publish(e)
	}
}

func errRefundOwnerOnly() *apperror.AppError {
	return apperror.Forbidden("only the center owner can refund tuition")
}

// refundPlan is what a refund of the enrollment on endedOn would write.
type refundPlan struct {
	enrollment *refundEnrollment
	invoice    refundInvoiceRow
	cycle      Cycle
	today      time.Time
	endedOn    time.Time
	remaining  int
	suggested  int64
	maxAmount  int64
}

// plan picks the invoice a refund of the enrollment reduces and computes
// the suggestion. The invoice is the first by cycle number whose cycle
// still has sessions after endedOn and carries no live refund of the
// enrollment, or the latest invoice when every cycle ended by then. An
// empty rawEndedOn means the enrollment's end date, or today while it is
// open; an ended enrollment only takes its own end date.
func (s *RefundService) plan(ctx context.Context, centerID, enrollmentID uuid.UUID, rawEndedOn string) (*refundPlan, error) {
	e, err := s.repo.enrollment(ctx, centerID, enrollmentID)
	if err != nil {
		return nil, err
	}
	class, err := s.cycles.repo.loadClass(ctx, centerID, e.ClassID, "")
	if err != nil {
		return nil, err
	}
	cycles, err := s.cycles.repo.liveCycles(ctx, centerID, class.ID, false)
	if err != nil {
		return nil, err
	}
	view, err := s.cycles.buildView(ctx, class, cycles, 0)
	if err != nil {
		return nil, err
	}
	endedOn, err := refundEndDate(e, rawEndedOn, view.today)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.enrollmentInvoices(ctx, centerID, e.ID)
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]Cycle, len(cycles))
	for _, c := range cycles {
		byID[c.ID] = c
	}
	target, cycle, err := pickRefundInvoice(rows, byID, view, endedOn)
	if err != nil {
		return nil, err
	}
	if target.Status == InvoiceDraft {
		return nil, &DetailedError{
			App: apperror.New(CodeRefundDraftInvoice, http.StatusConflict,
				"the invoice is still a draft; discard it instead of refunding"),
			Details: RefundDraftDetails{InvoiceID: target.ID},
		}
	}
	counted, err := s.countedDates(ctx, view, cycle)
	if err != nil {
		return nil, err
	}
	p := &refundPlan{
		enrollment: e,
		invoice:    target,
		cycle:      cycle,
		today:      view.today,
		endedOn:    endedOn,
		remaining:  remainingSessions(cycle.SessionCount, target.BillableCount, counted, endedOn),
		maxAmount:  max(min(target.LineAmount, target.TotalDue), 0),
	}
	p.suggested = min(int64(p.remaining)*target.LineUnitPrice, p.maxAmount)
	return p, nil
}

// refundEndDate resolves the withdrawal date of a refund.
func refundEndDate(e *refundEnrollment, raw string, today time.Time) (time.Time, error) {
	parsed, err := parseDay("ended_on", raw)
	if err != nil {
		return time.Time{}, err
	}
	switch {
	case parsed == nil && e.EndedOn != nil:
		return *e.EndedOn, nil
	case parsed == nil:
		return today, nil
	case e.EndedOn != nil && !parsed.Equal(*e.EndedOn):
		return time.Time{}, errInvalidField("ended_on",
			"must be the enrollment's end date, "+e.EndedOn.Format(dateLayout))
	case parsed.Before(e.StartedOn):
		return time.Time{}, errInvalidField("ended_on", "must not be before started_on")
	}
	return *parsed, nil
}

// pickRefundInvoice chooses the invoice a refund reduces among the
// enrollment's cycle invoices, ordered by cycle number.
func pickRefundInvoice(rows []refundInvoiceRow, cycles map[uuid.UUID]Cycle, view *chainView, endedOn time.Time) (refundInvoiceRow, Cycle, error) {
	if len(rows) == 0 {
		return refundInvoiceRow{}, Cycle{}, apperror.New(CodeRefundNoInvoice, http.StatusConflict,
			"the enrollment has no class-cycle invoice to refund")
	}
	seen := make(map[uuid.UUID]bool, len(rows))
	for _, r := range rows {
		if seen[r.PeriodID] {
			return refundInvoiceRow{}, Cycle{}, apperror.New(CodeRefundInvoiceAmbiguous, http.StatusConflict,
				"the enrollment has two invoices in one cycle")
		}
		seen[r.PeriodID] = true
	}
	var refunded *refundInvoiceRow
	for i, r := range rows {
		c, ok := cycles[r.PeriodID]
		if !ok {
			continue
		}
		if last, closed := view.lastSession(c); closed && !last.After(endedOn) {
			continue
		}
		if r.Refunded {
			if refunded == nil {
				refunded = &rows[i]
			}
			continue
		}
		return r, c, nil
	}
	if refunded != nil {
		return refundInvoiceRow{}, Cycle{}, errRefundExists(refunded.ID)
	}
	latest := rows[len(rows)-1]
	c, ok := cycles[latest.PeriodID]
	if !ok {
		return refundInvoiceRow{}, Cycle{}, ErrCycleNotFound
	}
	if latest.Refunded {
		return refundInvoiceRow{}, Cycle{}, errRefundExists(latest.ID)
	}
	return latest, c, nil
}

func errRefundExists(invoiceID uuid.UUID) error {
	return &DetailedError{
		App: apperror.New(CodeRefundExists, http.StatusConflict,
			"the invoice already carries a refund of this enrollment"),
		Details: RefundExistsDetails{InvoiceID: invoiceID},
	}
}

// lastSession is the cycle's last session date; false while the active
// chain's projection has not placed all of its sessions yet.
func (v *chainView) lastSession(c Cycle) (time.Time, bool) {
	if c.CoverageUntil != nil {
		return c.PeriodEnd, true
	}
	sp := v.span(c)
	if !sp.Complete || sp.Last == nil {
		return time.Time{}, false
	}
	return *sp.Last, true
}

// countedDates lists the cycle's counted session dates: live for the
// active chain, re-projected over the stored snapshot for a frozen one.
func (s *RefundService) countedDates(ctx context.Context, v *chainView, c Cycle) ([]time.Time, error) {
	if c.CoverageUntil == nil {
		return v.span(c).Counted, nil
	}
	entries, err := s.cycles.projectWindow(ctx, v.class, c.PeriodStart, c.PeriodEnd)
	if err != nil {
		return nil, err
	}
	out := make([]time.Time, 0, c.SessionCount)
	for _, e := range entries {
		if e.Counted {
			out = append(out, e.Date)
		}
	}
	return out, nil
}

// remainingSessions is how many of the cycle's counted sessions fall after
// endedOn — a session on endedOn itself is the student's last — never more
// than the line billed.
func remainingSessions(sessionCount, billable int, counted []time.Time, endedOn time.Time) int {
	taught := 0
	for _, d := range counted {
		if !d.After(endedOn) {
			taught++
		}
	}
	return min(max(sessionCount-taught, 0), max(billable, 0))
}

// refundPayout is the money paid back once the invoice is reduced: what it
// holds beyond its new total, never more than the refund itself.
func refundPayout(amount, paid, newTotal int64) int64 {
	return min(amount, max(paid-newTotal, 0))
}

// refundNeedsNote: a note explains an amount other than the suggestion and
// a withdrawal recorded after the fact.
func refundNeedsNote(amount, suggested int64, endedOn, today time.Time) bool {
	return amount != suggested || endedOn.Before(today)
}

// Preview shows what a refund of the enrollment on q.EndedOn would write.
// It writes nothing.
func (s *RefundService) Preview(ctx context.Context, sc authctx.Scope, enrollmentID uuid.UUID, q RefundPreviewQuery) (*RefundPreviewResponse, error) {
	if !sc.IsOwner {
		return nil, errRefundOwnerOnly()
	}
	p, err := s.plan(ctx, sc.CenterID, enrollmentID, q.EndedOn)
	if err != nil {
		return nil, mapRefundErr(err)
	}
	return previewResponse(p), nil
}

// Refund ends the enrollment, reduces its cycle invoice by req.Amount and
// pays back what the invoice then holds beyond its total, in one
// transaction under the invoice's lock.
func (s *RefundService) Refund(ctx context.Context, sc authctx.Scope, enrollmentID uuid.UUID, req CreateRefundRequest) (*RefundResultResponse, error) {
	if !sc.IsOwner {
		return nil, errRefundOwnerOnly()
	}
	in, err := parseRefundRequest(req)
	if err != nil {
		return nil, err
	}
	var (
		ref     *Refund
		inv     *Invoice
		payout  int64
		payment *uuid.UUID
	)
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		first, err := s.plan(txCtx, sc.CenterID, enrollmentID, req.EndedOn)
		if err != nil {
			return err
		}
		anchor := sc.AnchorTo(first.invoice.TeacherID)
		if _, err := s.invoices.LockInvoice(txCtx, anchor, first.invoice.ID); err != nil {
			return err
		}
		// Planned again under the lock: a refund committed meanwhile moves
		// the target or marks it refunded.
		p, err := s.plan(txCtx, sc.CenterID, enrollmentID, req.EndedOn)
		if err != nil {
			return err
		}
		if p.invoice.ID != first.invoice.ID {
			return errRefundExists(first.invoice.ID)
		}
		reason, err := s.repo.refundReason(txCtx, sc.CenterID, in.reasonID)
		if err != nil {
			return err
		}
		if in.amount > p.maxAmount {
			return errInvalidField("amount", fmt.Sprintf("must be at most %d", p.maxAmount))
		}
		if in.note == nil && refundNeedsNote(in.amount, p.suggested, p.endedOn, p.today) {
			return errInvalidField("note", "is required when the amount differs from the suggestion or the end date is past")
		}
		if p.enrollment.EndedOn == nil {
			if _, err := s.ender.End(txCtx, sc, enrollmentID, enrollments.EndRequest{EndedOn: p.endedOn.Format(dateLayout)}); err != nil {
				return err
			}
		}
		ref = &Refund{
			ID:                id.New(),
			TeacherID:         p.invoice.TeacherID,
			CenterID:          p.invoice.CenterID,
			InvoiceID:         p.invoice.ID,
			CycleID:           p.cycle.ID,
			EnrollmentID:      enrollmentID,
			ReasonItemID:      reason.ID,
			ReasonName:        reason.Name,
			EndedOn:           p.endedOn,
			RemainingSessions: p.remaining,
			SuggestedAmount:   p.suggested,
			Amount:            in.amount,
			Note:              in.note,
			CreatedBy:         &sc.TeacherID,
		}
		if in.amount > 0 {
			adj := &InvoiceAdjustment{
				ID:            id.New(),
				TeacherID:     p.invoice.TeacherID,
				CenterID:      p.invoice.CenterID,
				InvoiceID:     p.invoice.ID,
				Kind:          AdjustmentRefund,
				Amount:        -in.amount,
				Reason:        reason.Name,
				CatalogItemID: &reason.ID,
			}
			if err := s.invoices.CreateAdjustment(txCtx, adj); err != nil {
				return err
			}
			if err := s.invoices.RecalcInvoiceTotals(txCtx, anchor, p.invoice.ID); err != nil {
				return err
			}
			ref.AdjustmentID = &adj.ID
		}
		inv, err = s.invoices.LockInvoice(txCtx, anchor, p.invoice.ID)
		if err != nil {
			return err
		}
		payout = refundPayout(in.amount, inv.PaidAmount, inv.TotalDue)
		if payout > 0 {
			pid, err := s.payouts.RecordRefundPayout(txCtx, sc, inv.ContactID, inv.ID, payout, p.today)
			if err != nil {
				return err
			}
			payment = &pid
			ref.PayoutPaymentID = payment
			if inv, err = s.invoices.LockInvoice(txCtx, anchor, p.invoice.ID); err != nil {
				return err
			}
		}
		return s.repo.insertRefund(txCtx, ref)
	})
	if err != nil {
		return nil, mapRefundErr(err)
	}
	s.publish(RefundRecorded{
		OccurredAt:        time.Now().UTC(),
		CenterID:          sc.CenterID,
		ActorID:           sc.TeacherID,
		RefundID:          ref.ID,
		EnrollmentID:      ref.EnrollmentID,
		InvoiceID:         ref.InvoiceID,
		CycleID:           ref.CycleID,
		EndedOn:           ref.EndedOn,
		RemainingSessions: ref.RemainingSessions,
		SuggestedAmount:   ref.SuggestedAmount,
		Amount:            ref.Amount,
		PayoutAmount:      payout,
		PayoutPaymentID:   payment,
	})
	row := RefundRow{Refund: *ref}
	if payment != nil {
		row.PayoutAmount = &payout
	}
	return resultResponse(row, inv, true), nil
}

// RecordPayout pays back again what an over-collected invoice holds after
// the refund's previous payout was reversed.
func (s *RefundService) RecordPayout(ctx context.Context, sc authctx.Scope, refundID uuid.UUID) (*RefundResultResponse, error) {
	if !sc.IsOwner {
		return nil, errRefundOwnerOnly()
	}
	var (
		row    *RefundRow
		inv    *Invoice
		payout int64
		pid    uuid.UUID
	)
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var anchor authctx.Anchor
		var err error
		row, inv, anchor, err = s.lockRefund(txCtx, sc, refundID)
		if err != nil {
			return err
		}
		payout = refundPayout(row.Amount, inv.PaidAmount, inv.TotalDue)
		if payout <= 0 {
			return apperror.New(CodeRefundNotOverCollected, http.StatusConflict,
				"the invoice holds no more than it is due; there is nothing to pay out")
		}
		today, err := s.cycles.calendar.Today(txCtx, row.TeacherID)
		if err != nil {
			return err
		}
		pid, err = s.payouts.RecordRefundPayout(txCtx, sc, inv.ContactID, inv.ID, payout, today)
		if err != nil {
			return err
		}
		if err := s.repo.setPayout(txCtx, sc.CenterID, row.ID, pid); err != nil {
			return err
		}
		row.PayoutPaymentID, row.PayoutAmount, row.PayoutReversedAt = &pid, &payout, nil
		inv, err = s.invoices.LockInvoice(txCtx, anchor, inv.ID)
		return err
	})
	if err != nil {
		return nil, mapRefundErr(err)
	}
	s.publish(RefundPayoutRecorded{
		OccurredAt:      time.Now().UTC(),
		CenterID:        sc.CenterID,
		ActorID:         sc.TeacherID,
		RefundID:        row.ID,
		EnrollmentID:    row.EnrollmentID,
		InvoiceID:       row.InvoiceID,
		PayoutPaymentID: pid,
		PayoutAmount:    payout,
	})
	return resultResponse(*row, inv, true), nil
}

// Cancel undoes a refund that has no live payout: its adjustment is
// reversed and its unique slot freed. The enrollment stays ended.
func (s *RefundService) Cancel(ctx context.Context, sc authctx.Scope, refundID uuid.UUID) (*RefundResultResponse, error) {
	if !sc.IsOwner {
		return nil, errRefundOwnerOnly()
	}
	var (
		row *RefundRow
		inv *Invoice
	)
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var anchor authctx.Anchor
		var err error
		row, inv, anchor, err = s.lockRefund(txCtx, sc, refundID)
		if err != nil {
			return err
		}
		if row.AdjustmentID != nil {
			adj, err := s.invoices.LockAdjustment(txCtx, anchor, row.InvoiceID, *row.AdjustmentID)
			if err != nil {
				return err
			}
			if err := s.invoices.CreateAdjustment(txCtx, reversalOf(adj)); err != nil {
				return err
			}
			if err := s.invoices.RecalcInvoiceTotals(txCtx, anchor, row.InvoiceID); err != nil {
				return err
			}
		}
		if err := s.repo.cancel(txCtx, sc.CenterID, row.ID, sc.TeacherID); err != nil {
			return err
		}
		if row, err = s.repo.refund(txCtx, sc.CenterID, row.ID); err != nil {
			return err
		}
		inv, err = s.invoices.LockInvoice(txCtx, anchor, row.InvoiceID)
		return err
	})
	if err != nil {
		return nil, mapRefundErr(err)
	}
	s.publish(RefundCancelled{
		OccurredAt:   time.Now().UTC(),
		CenterID:     sc.CenterID,
		ActorID:      sc.TeacherID,
		RefundID:     row.ID,
		EnrollmentID: row.EnrollmentID,
		InvoiceID:    row.InvoiceID,
		Amount:       row.Amount,
	})
	return resultResponse(*row, inv, true), nil
}

// lockRefund locks the refund's invoice and reads the refund under that
// lock, refusing a voided invoice, a cancelled refund or one whose payout stands. Every
// refund write locks the invoice first, and a payout reversal commits only
// once it holds the same lock, so the state read here cannot move.
func (s *RefundService) lockRefund(ctx context.Context, sc authctx.Scope, refundID uuid.UUID) (*RefundRow, *Invoice, authctx.Anchor, error) {
	row, err := s.repo.refund(ctx, sc.CenterID, refundID)
	if err != nil {
		return nil, nil, authctx.Anchor{}, err
	}
	anchor := sc.AnchorTo(row.TeacherID)
	inv, err := s.invoices.LockInvoice(ctx, anchor, row.InvoiceID)
	if err != nil {
		return nil, nil, authctx.Anchor{}, err
	}
	if row, err = s.repo.refund(ctx, sc.CenterID, refundID); err != nil {
		return nil, nil, authctx.Anchor{}, err
	}
	if inv.Status == InvoiceVoid {
		return nil, nil, authctx.Anchor{}, apperror.New(CodeRefundInvoiceVoid, http.StatusConflict, "the refund's invoice was voided")
	}
	if row.CancelledAt != nil {
		return nil, nil, authctx.Anchor{}, apperror.New(CodeRefundCancelled, http.StatusConflict, "the refund was cancelled")
	}
	if row.PayoutState() == PayoutLive {
		return nil, nil, authctx.Anchor{}, apperror.New(CodeRefundPayoutLive, http.StatusConflict,
			"the refund's payout stands; reverse the payout first")
	}
	return row, inv, anchor, nil
}

// refundInput is a validated refund request.
type refundInput struct {
	reasonID uuid.UUID
	amount   int64
	note     *string
}

func parseRefundRequest(req CreateRefundRequest) (refundInput, error) {
	if req.EndedOn == "" {
		return refundInput{}, errInvalidField("ended_on", "is required")
	}
	reasonID, err := uuid.Parse(req.ReasonItemID)
	if err != nil {
		return refundInput{}, errInvalidField("reason_item_id", "must be a refund reason of the center")
	}
	if req.Amount == nil {
		return refundInput{}, errInvalidField("amount", "is required")
	}
	if *req.Amount < 0 {
		return refundInput{}, errInvalidField("amount", "must not be negative")
	}
	in := refundInput{reasonID: reasonID, amount: *req.Amount}
	if req.Note != nil {
		if note := strings.TrimSpace(*req.Note); note != "" {
			in.note = &note
		}
	}
	return in, nil
}

// mapRefundErr maps the refund flow's errors onto the API contract.
func mapRefundErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errRefundEnrollmentNotFound):
		return apperror.NotFound("enrollment")
	case errors.Is(err, ErrRefundNotFound):
		return apperror.NotFound("refund")
	case errors.Is(err, errRefundReasonNotFound):
		return errInvalidField("reason_item_id", "must be a refund reason of the center")
	case errors.Is(err, errLiveRefundExists):
		return apperror.New(CodeRefundExists, http.StatusConflict,
			"the invoice already carries a refund of this enrollment")
	}
	return mapCycleErr(err)
}
