package payments

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/billing/cyclecover"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/id"
	"teka/apps/api/internal/shared/pagination"
)

// PaymentDetail bundles a payment with its allocation breakdown — the shape
// every read response returns so a client never has to reimplement D8 to
// know which child a đồng landed on.
type PaymentDetail struct {
	Payment           Payment
	Allocations       []AllocationRow
	UnallocatedAmount int64
}

// InvoiceAccess is the slice of billing the per-invoice payment read needs:
// whether the caller may see this invoice's money at all. *billing.Service
// satisfies it — a class cycle's invoice is the owner's and billing.view_all's
// to read, a teacher month's follows the billing read scope. It returns nil
// when readable and a 404 AppError otherwise. Declared here, by the consumer,
// because billing already imports nothing from payments and must not start.
type InvoiceAccess interface {
	InvoicePaymentsReadable(ctx context.Context, sc authctx.Scope, invoiceID uuid.UUID) error
}

// Service owns payment recording and the D8 auto-allocation flow.
type Service struct {
	repo     Repository
	tx       database.TxManager
	invoices InvoiceAccess
	// now is overridden in tests so Reverse's "today" (the reversal row's
	// received_on) is deterministic; production always gets time.Now. Same
	// seam billing.Service uses for its Close cutoff.
	now func() time.Time
}

// NewService builds the payments service. invoices gates the per-invoice
// payment read; a nil value makes that read fail closed.
func NewService(repo Repository, tx database.TxManager, invoices InvoiceAccess) *Service {
	return &Service{repo: repo, tx: tx, invoices: invoices, now: time.Now}
}

// errInvoiceAccessUnwired is the per-invoice read with no InvoiceAccess
// wired — a construction bug, surfaced as a 500 rather than an open read.
var errInvoiceAccessUnwired = errors.New("payments: invoice access is not wired")

// InvoicePayments lists the payments allocated to one invoice, oldest first,
// after billing's invoice read gate: 404 when the caller may not see the
// invoice's money.
func (s *Service) InvoicePayments(ctx context.Context, sc authctx.Scope, invoiceID uuid.UUID) ([]InvoicePaymentResponse, error) {
	if s.invoices == nil {
		return nil, apperror.Internal(errInvoiceAccessUnwired)
	}
	if err := s.invoices.InvoicePaymentsReadable(ctx, sc, invoiceID); err != nil {
		return nil, err
	}
	rows, err := s.repo.InvoicePayments(ctx, sc, invoiceID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return FromInvoicePaymentRows(rows), nil
}

// Record validates the contact, inserts the payment, allocates it across
// that contact's outstanding invoices per D8, and recomputes every touched
// invoice's paid_amount/status — all inside one transaction. A failure at
// any step leaves zero rows written.
//
// The payment is anchored on the CONTACT's own owning teacher and center,
// never sc: whoever holds payments.create may collect for any contact in the
// center, and the row must not be reassigned to the collector (the same
// parent-anchor precedent billing's periodScope and attendance's roster
// checks apply). Every allocation write below therefore runs under that
// anchor scope, whose WriteWide is always false, so nothing here depends on
// the caller's keys once the route has admitted them.
func (s *Service) Record(ctx context.Context, sc authctx.Scope, req RecordPaymentRequest) (*PaymentDetail, error) {
	anchor, ok, err := s.repo.ResolveContactAnchor(ctx, sc, req.ContactID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	if !ok {
		return nil, apperror.NotFound("contact")
	}

	receivedOn, err := time.Parse(dateLayout, req.ReceivedOn)
	if err != nil {
		return nil, apperror.Invalid("received_on must be a date in YYYY-MM-DD form", map[string]string{"received_on": "is invalid"})
	}

	if req.ExpectTargetOutstanding != nil && req.TargetInvoiceID == nil {
		return nil, apperror.Invalid("expect_target_outstanding needs target_invoice_id",
			map[string]string{"expect_target_outstanding": "requires target_invoice_id"})
	}

	payment := &Payment{
		ID:              id.New(),
		TeacherID:       anchor.TeacherID,
		CenterID:        anchor.CenterID,
		ContactID:       req.ContactID,
		Amount:          req.Amount,
		Method:          req.Method,
		ReceivedOn:      receivedOn,
		ReferenceCode:   req.ReferenceCode,
		Note:            req.Note,
		RecordedBy:      &sc.TeacherID,
		TargetInvoiceID: req.TargetInvoiceID,
	}

	var unallocated int64
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		// The candidates are locked before the payment row is written: the
		// payment's foreign key onto its target takes a share lock on that
		// invoice, which would deadlock two concurrent payments for it
		// against each other's candidate lock.
		candidates, err := s.repo.CandidateInvoices(txCtx, sc, req.ContactID)
		if err != nil {
			return err
		}
		if req.TargetInvoiceID != nil {
			if err := s.checkTarget(txCtx, sc, req, candidates); err != nil {
				return err
			}
		}
		if err := s.repo.CreatePayment(txCtx, payment); err != nil {
			return err
		}

		var allocs []Allocation
		allocs, unallocated = AllocateWithTarget(req.Amount, candidates, req.TargetInvoiceID)

		rows := make([]PaymentAllocation, 0, len(allocs))
		for _, a := range allocs {
			rows = append(rows, PaymentAllocation{
				ID:          id.New(),
				TeacherID:   anchor.TeacherID,
				CenterID:    anchor.CenterID,
				PaymentID:   payment.ID,
				InvoiceID:   a.InvoiceID,
				Amount:      a.Amount,
				AllocatedBy: AllocatedAuto,
			})
		}
		if err := s.repo.InsertAllocations(txCtx, rows); err != nil {
			return err
		}

		for _, a := range allocs {
			if err := s.repo.RecalcInvoicePaid(txCtx, sc, a.InvoiceID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, translate(err)
	}

	allocRows, err := s.repo.AllocationsOf(ctx, anchor, payment.ID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	maskCycleMoney(sc, allocRows)
	return &PaymentDetail{Payment: *payment, Allocations: allocRows, UnallocatedAmount: unallocated}, nil
}

// RecordRefundPayout records money paid back to a contact for one invoice:
// a refund payment allocated in full to that invoice, whose paid amount is
// then recomputed. It joins the caller's transaction; billing's refund flow
// calls it after locking the invoice and decides the amount, which may not
// exceed what the invoice holds. The payout is anchored on the contact's
// own teacher like any payment, and recorded by sc. The payout carries no
// note: the refund's note stays on the refund, behind the cycle money gate,
// while payment lists are read more widely. It returns the payout's id.
func (s *Service) RecordRefundPayout(ctx context.Context, sc authctx.Scope, contactID, invoiceID uuid.UUID, amount int64, paidOn time.Time) (uuid.UUID, error) {
	if amount <= 0 {
		return uuid.Nil, apperror.Invalid("validation failed", map[string]string{"amount": "must be greater than 0"})
	}
	var payoutID uuid.UUID
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		anchor, ok, err := s.repo.ResolveContactAnchor(txCtx, sc, contactID)
		if err != nil {
			return err
		}
		if !ok {
			return apperror.NotFound("contact")
		}
		invoices, err := s.repo.InvoicesByIDs(txCtx, sc, []uuid.UUID{invoiceID})
		if err != nil {
			return err
		}
		if len(invoices) != 1 || invoices[0].ContactID != contactID {
			return apperror.NotFound("invoice")
		}
		if invoices[0].PaidAmount < amount {
			return apperror.Conflict("the payout exceeds what the invoice has collected")
		}
		payout := &Payment{
			ID:              id.New(),
			TeacherID:       anchor.TeacherID,
			CenterID:        anchor.CenterID,
			ContactID:       contactID,
			Kind:            KindRefund,
			Amount:          amount,
			Method:          MethodOther,
			ReceivedOn:      paidOn,
			RecordedBy:      &sc.TeacherID,
			TargetInvoiceID: &invoiceID,
		}
		if err := s.repo.CreatePayment(txCtx, payout); err != nil {
			return err
		}
		if err := s.repo.InsertAllocations(txCtx, []PaymentAllocation{{
			ID:          id.New(),
			TeacherID:   anchor.TeacherID,
			CenterID:    anchor.CenterID,
			PaymentID:   payout.ID,
			InvoiceID:   invoiceID,
			Amount:      amount,
			AllocatedBy: AllocatedAuto,
		}}); err != nil {
			return err
		}
		if err := s.repo.RecalcInvoicePaid(txCtx, sc, invoiceID); err != nil {
			return err
		}
		payoutID = payout.ID
		return nil
	})
	if err != nil {
		return uuid.Nil, translate(err)
	}
	return payoutID, nil
}

// checkTarget validates a payment's chosen invoice against the contact's
// locked candidates. A candidate passes unless the caller's expected
// outstanding is stale (409). An invoice that is not a candidate is a 422,
// except that an expected amount against a billed invoice of the contact
// that has since been settled is the same stale guard: the second of two
// concurrent settles waits on the first's lock and then finds the invoice
// paid.
//
// A class cycle invoice chosen by a caller outside the cycle money gate is
// the 422 of an invoice that cannot take the payment, decided before any
// guard: answering a 409 with the current outstanding, or telling a settled
// invoice from a missing one, would read the cycle's money for them.
func (s *Service) checkTarget(ctx context.Context, sc authctx.Scope, req RecordPaymentRequest, candidates []Candidate) error {
	target := *req.TargetInvoiceID
	cycleHidden := !cycleReadWide(sc)
	for _, c := range candidates {
		if c.InvoiceID != target {
			continue
		}
		if cycleHidden && c.PeriodKind == cyclecover.KindClassCycle {
			return errTargetUnfit()
		}
		return guardOutstanding(req.ExpectTargetOutstanding, max(c.TotalDue-c.PaidAmount, 0))
	}
	inv, ok, err := s.repo.ContactInvoice(ctx, sc, req.ContactID, target)
	if err != nil {
		return err
	}
	if ok && cycleHidden && inv.PeriodKind == cyclecover.KindClassCycle {
		return errTargetUnfit()
	}
	if ok && reallocatableStatuses[inv.Status] && req.ExpectTargetOutstanding != nil {
		if err := guardOutstanding(req.ExpectTargetOutstanding, max(inv.TotalDue-inv.PaidAmount, 0)); err != nil {
			return err
		}
	}
	return errTargetUnfit()
}

// errTargetUnfit is the one answer for a chosen invoice that cannot take
// the payment, whatever the reason, so the reason itself reveals nothing.
func errTargetUnfit() error {
	return apperror.Invalid("the chosen invoice cannot take this payment",
		map[string]string{"target_invoice_id": "must be an issued or partially paid invoice of the contact with money owed"})
}

// guardOutstanding refuses the payment when the caller expected a different
// outstanding amount on the target than the locked invoice holds.
func guardOutstanding(expect *int64, current int64) error {
	if expect == nil || *expect == current {
		return nil
	}
	return &DetailedError{
		App: apperror.New(CodeTargetOutstandingChanged, http.StatusConflict,
			"the chosen invoice's outstanding amount changed; review it and try again"),
		Details: TargetOutstandingDetails{CurrentOutstanding: current},
	}
}

// cycleReadWide reports whether sc may read a class cycle's money: the
// owner or a billing.view_all holder. It restates billing's cycle money
// gate because payments does not import billing.
func cycleReadWide(sc authctx.Scope) bool {
	return sc.CenterWideFor(authctx.PermBillingViewAll)
}

// maskCycleMoney marks the class cycle invoices whose money sc may not
// read. The allocation's own amount stays, so a payment still adds up.
func maskCycleMoney(sc authctx.Scope, rows []AllocationRow) {
	if cycleReadWide(sc) {
		return
	}
	for i := range rows {
		if rows[i].PeriodKind == cyclecover.KindClassCycle {
			rows[i].MoneyHidden = true
		}
	}
}

// Get returns one payment with its allocation breakdown.
func (s *Service) Get(ctx context.Context, sc authctx.Scope, paymentID uuid.UUID) (*PaymentDetail, error) {
	p, err := s.repo.GetPayment(ctx, sc, paymentID)
	if err != nil {
		return nil, translate(err)
	}
	allocRows, err := s.repo.ListAllocations(ctx, sc, paymentID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	unallocated := sumUnallocated(p.Amount, allocRows)
	maskCycleMoney(sc, allocRows)
	return &PaymentDetail{Payment: *p, Allocations: allocRows, UnallocatedAmount: unallocated}, nil
}

// List returns a page of payments, each with its allocation breakdown
// fetched in one batched query rather than one round trip per payment.
func (s *Service) List(ctx context.Context, sc authctx.Scope, filter ListFilter, p pagination.Params) ([]PaymentDetail, int64, error) {
	rows, total, err := s.repo.ListPayments(ctx, sc, filter, p)
	if err != nil {
		return nil, 0, apperror.Internal(err)
	}
	if len(rows) == 0 {
		return []PaymentDetail{}, total, nil
	}

	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	allocRows, err := s.repo.ListAllocationsForPayments(ctx, sc, ids)
	if err != nil {
		return nil, 0, apperror.Internal(err)
	}
	maskCycleMoney(sc, allocRows)
	byPayment := make(map[uuid.UUID][]AllocationRow, len(rows))
	for _, a := range allocRows {
		byPayment[a.PaymentID] = append(byPayment[a.PaymentID], a)
	}

	details := make([]PaymentDetail, len(rows))
	for i, r := range rows {
		allocs := byPayment[r.ID]
		details[i] = PaymentDetail{Payment: r, Allocations: allocs, UnallocatedAmount: sumUnallocated(r.Amount, allocs)}
	}
	return details, total, nil
}

// sumUnallocated re-derives unallocated_amount for a read (as opposed to
// Record, which already knows it) as payment.amount minus the sum of its
// allocations.
func sumUnallocated(amount int64, allocs []AllocationRow) int64 {
	sum := amount
	for _, a := range allocs {
		sum -= a.Amount
	}
	if sum < 0 {
		sum = 0
	}
	return sum
}

// translate maps domain errors onto the API error contract.
func translate(err error) error {
	var detailed *DetailedError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &detailed):
		return detailed
	case errors.Is(err, ErrPaymentNotFound):
		return apperror.NotFound("payment")
	default:
		return apperror.From(err)
	}
}
