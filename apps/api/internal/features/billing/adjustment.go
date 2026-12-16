package billing

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"teka/apps/api/internal/features/attendance"
	"teka/apps/api/internal/features/enrollments"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/id"
	"teka/apps/api/internal/shared/validation"
)

// EnrollmentSource is the slice of the enrollments feature billing's
// post-close reconciliation needs: the roster active on a class's session
// date, the exact sanctioned membership check attendance.Confirm itself
// uses. *enrollments.Service satisfies this. Declared here — a
// consumer-defined interface, the same pattern AttendanceSource and
// PendingSource use — so a reconciliation never hand-rolls its own
// started_on/ended_on comparison. ActiveOnClass (not ActiveOn) is what
// reconcileStudent calls: a roster is a center-keyed fact, and the
// confirming caller who triggered this reconciliation may hold no stint at
// all on the session's class (a teaching assistant, most commonly) — ActiveOn
// would silently return an empty roster for them.
type EnrollmentSource interface {
	ActiveOnClass(ctx context.Context, sc authctx.Scope, classID uuid.UUID, on time.Time) ([]enrollments.Enrollment, error)
}

// minAdjustmentReasonLen/maxAdjustmentReasonLen bound the reason of a plain
// adjustment and of a discount, before any row reaches the
// invoice_adjustments CHECK constraint.
const (
	minAdjustmentReasonLen = 3
	maxAdjustmentReasonLen = 500
)

// An other charge's quantity bounds, mirroring chk_invoice_adjustments_kind_shape.
const (
	minChargeQuantity = 1
	maxChargeQuantity = 99
)

// Wire error codes of the invoice adjustment endpoints.
const (
	// CodeAdjustmentExceedsTotal: the change would take the invoice's total
	// below zero, or below what has been paid once it is issued. Details
	// carry AdjustmentLimitDetails.
	CodeAdjustmentExceedsTotal = "ADJUSTMENT_EXCEEDS_TOTAL"
	// CodeAdjustmentNotRemovable: the row cannot be removed. Details carry
	// AdjustmentNotRemovableDetails.
	CodeAdjustmentNotRemovable = "ADJUSTMENT_NOT_REMOVABLE"
)

// AddAdjustment posts one manual, signed correction to an invoice (R4):
// negative reduces the bill, positive increases it. It is AddTypedAdjustment
// with the plain kind.
func (s *Service) AddAdjustment(ctx context.Context, sc authctx.Scope, invoiceID uuid.UUID, amount int64, reason string) (*AdjustmentResponse, *InvoiceResponse, error) {
	return s.AddTypedAdjustment(ctx, sc, invoiceID, AdjustmentRequest{Amount: amount, Reason: reason})
}

// AddTypedAdjustment posts one adjustment of req.Kind (plain when empty) to
// an invoice and recomputes its totals in the same transaction.
//
// Who may post is settled before the body is read: an invoice of a class
// cycle is the center owner's alone, whatever the kind. A teacher-month
// invoice stays under the billing.adjust_invoice write scope. Allowed while
// the invoice is draft, issued or partially paid; refused with 409 on void
// or paid. Every typed kind, and every kind on a cycle invoice, keeps the
// total at or above zero — and at or above what has been paid once issued;
// a plain adjustment on a teacher-month invoice keeps the bounds it always
// had, none.
func (s *Service) AddTypedAdjustment(ctx context.Context, sc authctx.Scope, invoiceID uuid.UUID, req AdjustmentRequest) (*AdjustmentResponse, *InvoiceResponse, error) {
	target, err := s.adjustmentTarget(ctx, sc, invoiceID)
	if err != nil {
		return nil, nil, err
	}
	adj, err := s.buildAdjustment(ctx, sc, req)
	if err != nil {
		return nil, nil, err
	}
	inv, err := s.adjustableInvoice(ctx, sc, target, invoiceID)
	if err != nil {
		return nil, nil, err
	}
	cycle := target.IsCycle()
	if err := addBlocked(inv, cycle); err != nil {
		return nil, nil, err
	}

	// The adjustment inherits the invoice's own anchors, never the acting
	// caller's — an owner adjusting a member's invoice writes a row owned by
	// the member, not by the owner.
	adj.ID = id.New()
	adj.TeacherID = inv.TeacherID
	adj.CenterID = inv.CenterID
	adj.InvoiceID = invoiceID
	invAnchor := sc.AnchorTo(inv.TeacherID)
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		locked, err := s.repo.LockInvoice(txCtx, invAnchor, invoiceID)
		if err != nil {
			return err
		}
		if err := addBlocked(locked, cycle); err != nil {
			return err
		}
		if adjustmentBounded(cycle, adj.Kind) {
			if err := checkAdjustmentBound(locked, adj.Amount); err != nil {
				return err
			}
		}
		if err := s.repo.CreateAdjustment(txCtx, adj); err != nil {
			return err
		}
		return s.repo.RecalcInvoiceTotals(txCtx, invAnchor, invoiceID)
	})
	if err != nil {
		return nil, nil, mapAdjustmentErr(err)
	}

	updated, err := s.repo.GetInvoice(ctx, sc, invoiceID)
	if err != nil {
		return nil, nil, apperror.Internal(err)
	}
	adjResp := FromAdjustmentModel(adj)
	invResp := FromInvoiceModel(updated)
	return &adjResp, &invResp, nil
}

// RemoveAdjustment takes one adjustment off an invoice, under the same
// gate as AddTypedAdjustment. On a draft the row is soft-deleted; once the
// invoice is issued the row stays and an opposite-sign row linked by
// reverses_adjustment_id cancels it — at most once. A refund, a reversal
// and a row attendance reconciliation posted are never removed here.
func (s *Service) RemoveAdjustment(ctx context.Context, sc authctx.Scope, invoiceID, adjustmentID uuid.UUID) (*RemoveAdjustmentResponse, error) {
	target, err := s.adjustmentTarget(ctx, sc, invoiceID)
	if err != nil {
		return nil, err
	}
	inv, err := s.adjustableInvoice(ctx, sc, target, invoiceID)
	if err != nil {
		return nil, err
	}
	cycle := target.IsCycle()
	if err := removeBlocked(inv); err != nil {
		return nil, err
	}

	invAnchor := sc.AnchorTo(inv.TeacherID)
	var reversal *InvoiceAdjustment
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		locked, err := s.repo.LockInvoice(txCtx, invAnchor, invoiceID)
		if err != nil {
			return err
		}
		if err := removeBlocked(locked); err != nil {
			return err
		}
		adj, err := s.repo.LockAdjustment(txCtx, invAnchor, invoiceID, adjustmentID)
		if err != nil {
			return err
		}
		if reason := notRemovableReason(adj); reason != "" {
			return errNotRemovable(reason)
		}
		reversed, err := s.repo.AdjustmentReversed(txCtx, invAnchor, adj.ID)
		if err != nil {
			return err
		}
		if reversed {
			return errNotRemovable("already_reversed")
		}
		if adjustmentBounded(cycle, adj.Kind) {
			if err := checkAdjustmentBound(locked, -adj.Amount); err != nil {
				return err
			}
		}
		if locked.Status == InvoiceDraft {
			if err := s.repo.SoftDeleteAdjustment(txCtx, invAnchor, adj.ID); err != nil {
				return err
			}
		} else {
			reversal = reversalOf(adj)
			if err := s.repo.CreateAdjustment(txCtx, reversal); err != nil {
				return err
			}
		}
		return s.repo.RecalcInvoiceTotals(txCtx, invAnchor, invoiceID)
	})
	if err != nil {
		return nil, mapAdjustmentErr(err)
	}

	updated, err := s.repo.GetInvoice(ctx, sc, invoiceID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	out := &RemoveAdjustmentResponse{Mode: RemoveModeDeleted, Invoice: FromInvoiceModel(updated)}
	if reversal != nil {
		r := FromAdjustmentModel(reversal)
		out.Mode = RemoveModeReversed
		out.Reversal = &r
	}
	return out, nil
}

// adjustmentTarget loads the invoice with its period and applies the gate
// that comes before anything else on an invoice write (adjust, remove,
// void): a class cycle's invoice is the owner's to change. A missing
// invoice is (nil, nil) so the caller can still answer a malformed body
// with 422 first, as the endpoint always has.
func (s *Service) adjustmentTarget(ctx context.Context, sc authctx.Scope, invoiceID uuid.UUID) (*InvoiceTarget, error) {
	target, err := s.repo.InvoiceTarget(ctx, sc, invoiceID)
	if errors.Is(err, ErrInvoiceNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	if target.IsCycle() && !sc.IsOwner {
		return nil, errCycleOwnerOnly()
	}
	return target, nil
}

// adjustableInvoice resolves the invoice the caller may change: a cycle
// invoice already passed the owner gate, a teacher-month invoice goes
// through the write scope — another teacher's is 404 unless the caller
// writes center-wide.
func (s *Service) adjustableInvoice(ctx context.Context, sc authctx.Scope, target *InvoiceTarget, invoiceID uuid.UUID) (*Invoice, error) {
	if target == nil {
		return nil, apperror.NotFound("invoice")
	}
	if target.IsCycle() {
		return &target.Invoice, nil
	}
	inv, err := s.repo.GetInvoiceForWrite(ctx, sc, invoiceID)
	if errors.Is(err, ErrInvoiceNotFound) {
		return nil, apperror.NotFound("invoice")
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return inv, nil
}

// buildAdjustment validates req for its kind and returns the row to post,
// without ids or anchors.
func (s *Service) buildAdjustment(ctx context.Context, sc authctx.Scope, req AdjustmentRequest) (*InvoiceAdjustment, error) {
	typed := req.CatalogItemID != nil || req.Quantity != nil || req.UnitAmount != nil
	switch req.Kind {
	case "", AdjustmentPlain:
		if appErr := validation.Struct(plainAdjustmentInput{Amount: req.Amount, Reason: req.Reason}); appErr != nil {
			return nil, appErr
		}
		if err := validateAdjustmentReason(req.Reason); err != nil {
			return nil, err
		}
		if typed {
			return nil, errInvalidField("kind", "must be other_charge to carry catalog_item_id, quantity or unit_amount")
		}
		return &InvoiceAdjustment{Kind: AdjustmentPlain, Amount: req.Amount, Reason: req.Reason}, nil
	case AdjustmentOtherCharge:
		return s.buildOtherCharge(ctx, sc, req)
	case AdjustmentDiscount:
		if typed {
			return nil, errInvalidField("kind", "must be other_charge to carry catalog_item_id, quantity or unit_amount")
		}
		reason := strings.TrimSpace(req.Reason)
		if err := validateAdjustmentReason(reason); err != nil {
			return nil, err
		}
		if req.Amount <= 0 {
			return nil, errInvalidField("amount", "must be greater than 0")
		}
		return &InvoiceAdjustment{Kind: AdjustmentDiscount, Amount: -req.Amount, Reason: reason}, nil
	case AdjustmentRefund:
		return nil, errInvalidField("kind", "refunds are recorded through the refund flow")
	default:
		return nil, errInvalidField("kind", "must be one of: adjustment, other_charge, discount")
	}
}

// buildOtherCharge prices an other charge: quantity × unit, named by its
// catalog item (snapshotted, so a later rename or removal of the item
// leaves the row as billed) or by a free-form name.
func (s *Service) buildOtherCharge(ctx context.Context, sc authctx.Scope, req AdjustmentRequest) (*InvoiceAdjustment, error) {
	qty := minChargeQuantity
	if req.Quantity != nil {
		qty = *req.Quantity
	}
	if qty < minChargeQuantity || qty > maxChargeQuantity {
		return nil, errInvalidField("quantity", fmt.Sprintf("must be between %d and %d", minChargeQuantity, maxChargeQuantity))
	}

	var (
		name   string
		unit   int64
		itemID *uuid.UUID
	)
	if req.CatalogItemID != nil {
		if strings.TrimSpace(req.Reason) != "" {
			return nil, errInvalidField("reason", "must be empty when catalog_item_id is set; the item's name is used")
		}
		item, err := s.repo.CatalogChargeItem(ctx, sc, *req.CatalogItemID)
		if errors.Is(err, ErrCatalogItemNotFound) {
			return nil, errInvalidField("catalog_item_id", "must be an other-charge item of this center's catalog")
		}
		if err != nil {
			return nil, apperror.Internal(err)
		}
		name = item.Name
		itemID = &item.ID
		switch {
		case req.UnitAmount != nil:
			unit = *req.UnitAmount
		case item.DefaultAmount != nil:
			unit = *item.DefaultAmount
		default:
			return nil, errInvalidField("unit_amount", "is required: the item has no default price")
		}
	} else {
		name = strings.TrimSpace(req.Reason)
		switch n := utf8.RuneCountInString(name); {
		case n == 0:
			return nil, errInvalidField("reason", "is required")
		case n > CatalogNameMaxLen:
			return nil, errInvalidField("reason", fmt.Sprintf("must be at most %d characters", CatalogNameMaxLen))
		}
		if req.UnitAmount == nil {
			return nil, errInvalidField("unit_amount", "is required")
		}
		unit = *req.UnitAmount
	}
	if unit <= 0 {
		return nil, errInvalidField("unit_amount", "must be greater than 0")
	}
	if unit > math.MaxInt64/maxChargeQuantity {
		return nil, errInvalidField("unit_amount", "is too large")
	}
	amount := int64(qty) * unit
	if req.Amount != 0 && req.Amount != amount {
		return nil, errInvalidField("amount", "must equal quantity × unit_amount")
	}
	return &InvoiceAdjustment{
		Kind:          AdjustmentOtherCharge,
		Amount:        amount,
		Reason:        name,
		CatalogItemID: itemID,
		Quantity:      &qty,
		UnitAmount:    &unit,
	}, nil
}

// adjustmentBounded reports whether a change of this kind must keep the
// invoice's total within AdjustmentLimitDetails' bound. A plain adjustment
// on a teacher-month invoice keeps the free hand it always had.
func adjustmentBounded(cycle bool, kind string) bool {
	return cycle || (kind != AdjustmentPlain && kind != "")
}

// checkAdjustmentBound refuses a delta that would take the invoice's total
// below zero — or, once issued, below what has been paid. An increase is
// always allowed.
func checkAdjustmentBound(inv *Invoice, delta int64) error {
	if delta >= 0 {
		return nil
	}
	floor := int64(0)
	if inv.Status != InvoiceDraft && inv.PaidAmount > 0 {
		floor = inv.PaidAmount
	}
	total := inv.CurrentCharge + inv.AdjustmentTotal
	if total+delta >= floor {
		return nil
	}
	maxDecrease := max(total-floor, 0)
	msg := "the change would take the invoice total below zero"
	if floor > 0 {
		msg = "the change would take the invoice total below the amount already paid"
	}
	return &DetailedError{
		App:     apperror.New(CodeAdjustmentExceedsTotal, http.StatusConflict, msg),
		Details: AdjustmentLimitDetails{MaxDecrease: maxDecrease},
	}
}

func addBlocked(inv *Invoice, cycle bool) error {
	switch inv.Status {
	case InvoiceVoid:
		return apperror.Conflict("invoice is void; adjustments cannot be posted")
	case InvoicePaid:
		if cycle {
			return apperror.Conflict("invoice is fully paid; post the charge on the next cycle's invoice instead")
		}
		return apperror.Conflict("invoice is fully paid; post the adjustment on the next period instead")
	}
	return nil
}

func removeBlocked(inv *Invoice) error {
	switch inv.Status {
	case InvoiceVoid:
		return apperror.Conflict("invoice is void; adjustments cannot be removed")
	case InvoicePaid:
		return apperror.Conflict("invoice is fully paid; adjustments cannot be removed")
	}
	return nil
}

// notRemovableReason names why adj can never be removed here, or "".
func notRemovableReason(adj *InvoiceAdjustment) string {
	switch {
	case adj.Kind == AdjustmentRefund:
		return "refund"
	case adj.ReversesAdjustmentID != nil:
		return "reversal"
	case adj.SourceSessionID != nil:
		return "attendance"
	}
	return ""
}

func errNotRemovable(reason string) error {
	msg := map[string]string{
		"refund":           "a refund is changed through the refund flow",
		"reversal":         "a reversal cannot itself be removed",
		"attendance":       "attendance reconciliation owns this adjustment",
		"already_reversed": "the adjustment has already been reversed",
	}[reason]
	return &DetailedError{
		App:     apperror.New(CodeAdjustmentNotRemovable, http.StatusConflict, msg),
		Details: AdjustmentNotRemovableDetails{Reason: reason},
	}
}

// reversalOf is the row cancelling adj on an issued invoice: the same kind,
// name and pricing, the opposite sign.
func reversalOf(adj *InvoiceAdjustment) *InvoiceAdjustment {
	return &InvoiceAdjustment{
		ID:                   id.New(),
		TeacherID:            adj.TeacherID,
		CenterID:             adj.CenterID,
		InvoiceID:            adj.InvoiceID,
		Kind:                 adj.Kind,
		Amount:               -adj.Amount,
		Reason:               adj.Reason,
		CatalogItemID:        adj.CatalogItemID,
		Quantity:             adj.Quantity,
		UnitAmount:           adj.UnitAmount,
		ReversesAdjustmentID: &adj.ID,
	}
}

// mapAdjustmentErr turns repository sentinels raised inside the adjustment
// transactions into the API contract; API errors pass through with their
// details.
func mapAdjustmentErr(err error) error {
	var appErr *apperror.AppError
	switch {
	case errors.As(err, &appErr):
		return err
	case errors.Is(err, ErrInvoiceNotFound):
		return apperror.NotFound("invoice")
	case errors.Is(err, ErrAdjustmentNotFound):
		return apperror.NotFound("adjustment")
	}
	return apperror.Internal(err)
}

// ListAdjustments returns invoiceID's adjustment audit trail (R4) behind the
// invoice money read gate: 404 for a missing or cross-tenant invoice, and
// for a class cycle's invoice the caller may not read the money of.
func (s *Service) ListAdjustments(ctx context.Context, sc authctx.Scope, invoiceID uuid.UUID) ([]AdjustmentResponse, error) {
	if _, err := s.readableInvoice(ctx, sc, invoiceID); err != nil {
		return nil, err
	}
	rows, err := s.repo.ListAdjustments(ctx, sc, invoiceID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return FromAdjustmentModels(rows), nil
}

func validateAdjustmentReason(reason string) error {
	n := len([]rune(reason))
	if n < minAdjustmentReasonLen || n > maxAdjustmentReasonLen {
		return apperror.Invalid("validation failed", map[string]string{
			"reason": fmt.Sprintf("must be between %d and %d characters", minAdjustmentReasonLen, maxAdjustmentReasonLen),
		})
	}
	return nil
}

// resolveDelta is the pure arithmetic core of a post-close reconciliation:
// how much a closed invoice's charge would differ today from what it
// actually billed, net of any carry already posted for the same closed
// period (already_adj). hasInvoice=false (the student has no non-void
// invoice in the closed period — Architecture: skip) always yields
// (0, false) without looking at the other arguments. Zero delta — including
// the everyday case of an edit that never changed a billable count, and the
// case of a second edit exactly cancelling a first one — also yields
// shouldPost=false.
func resolveDelta(hasInvoice bool, liveCharge, currentCharge, alreadyAdjusted int64) (delta int64, shouldPost bool) {
	if !hasInvoice {
		return 0, false
	}
	d := liveCharge - currentCharge - alreadyAdjusted
	return d, d != 0
}

// nextCalendarMonth returns the (year, month) immediately after the given
// one, rolling December into January of the next year.
func nextCalendarMonth(year, month int) (int, int) {
	month++
	if month > 12 {
		return year + 1, 1
	}
	return year, month
}

// adjustmentReason renders the reconciliation reason text the teacher sees
// on the carried adjustment, per Architecture's template.
func adjustmentReason(sessionDate time.Time, className string, period *Period) string {
	return fmt.Sprintf("Điều chỉnh do sửa điểm danh buổi %s lớp %s của kỳ %02d/%d",
		sessionDate.Format("02/01/2006"), className, period.Month, period.Year)
}

// ReconcileSession implements attendance.BillingReconciler: after a
// committed attendance change to sessionID, it checks whether that session's
// date falls inside an already-closed billing period and, if so, carries
// each affected student's resulting money delta onto the next open period's
// invoice (PRD R4, D7). Returns an empty Reconciliation (not an error) when
// a class cycle covers the session (the cycle, not a month, bills it), the
// session's date is still inside an open period, has no closed period at
// all, or has no attendance recorded yet.
func (s *Service) ReconcileSession(ctx context.Context, sc authctx.Scope, sessionID uuid.UUID) (attendance.Reconciliation, error) {
	classID, className, sessionDate, sessionAnchor, err := s.repo.SessionMeta(ctx, sc, sessionID)
	if errors.Is(err, ErrSessionNotFound) {
		return attendance.Reconciliation{}, nil
	}
	if err != nil {
		return attendance.Reconciliation{}, apperror.From(err)
	}
	covered, err := s.repo.SessionCycleCovered(ctx, sc, sessionID)
	if err != nil {
		return attendance.Reconciliation{}, apperror.From(err)
	}
	if covered {
		return attendance.Reconciliation{}, nil
	}

	// Every anchored query downstream uses the session's own derived anchor,
	// never the caller's — attendance confirmation triggers this from a
	// variety of callers, and a date-range/no-id-anchor query under an
	// owner's raw sc would otherwise widen it to the whole center. The two
	// session-keyed lookups (SessionMeta above, SessionAttendance below) are
	// center-keyed on sc instead: the session id pins their rows.
	period, err := s.repo.PeriodContainingDate(ctx, sessionAnchor, sessionDate)
	if err != nil {
		return attendance.Reconciliation{}, apperror.From(err)
	}
	if period == nil {
		return attendance.Reconciliation{}, nil
	}

	records, err := s.repo.SessionAttendance(ctx, sc, sessionID)
	if err != nil {
		return attendance.Reconciliation{}, apperror.From(err)
	}
	if len(records) == 0 {
		return attendance.Reconciliation{}, nil
	}

	// One session belongs to one class; each attendance row already carries
	// its own enrollment_id, so a plain de-dup by student is enough to
	// enumerate every affected student without a second roster lookup.
	type affected struct {
		enrollmentID uuid.UUID
	}
	byStudent := make(map[uuid.UUID]affected, len(records))
	for _, rec := range records {
		byStudent[rec.StudentID] = affected{enrollmentID: rec.EnrollmentID}
	}
	// Lock the closed invoices in a stable (sorted) student order so two
	// concurrent reconciliations that touch an overlapping student set can
	// never acquire the same two row locks in opposite order and deadlock.
	studentIDs := make([]uuid.UUID, 0, len(byStudent))
	for studentID := range byStudent {
		studentIDs = append(studentIDs, studentID)
	}
	sort.Slice(studentIDs, func(i, j int) bool {
		return studentIDs[i].String() < studentIDs[j].String()
	})

	// period may belong to a different teacher than the session did if the
	// class moved teachers between the session's date and now — reconciling
	// through the PERIOD's own anchor keeps every downstream write correct
	// either way. sc (the real caller) is threaded through separately: the
	// roster lookup inside reconcileStudent needs it for ActiveOnClass, which
	// only reads sc.CenterID, never sc.TeacherID.
	periodAnchor := sc.AnchorTo(period.TeacherID)

	var result attendance.Reconciliation
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		for _, studentID := range studentIDs {
			aff := byStudent[studentID]
			entry, rcErr := s.reconcileStudent(txCtx, sc, periodAnchor, period, sessionID, classID, className, sessionDate, studentID, aff.enrollmentID)
			if rcErr != nil {
				return rcErr
			}
			if entry != nil {
				result.Adjustments = append(result.Adjustments, *entry)
			}
		}
		return nil
	})
	if err != nil {
		return attendance.Reconciliation{}, apperror.From(err)
	}
	return result, nil
}

// carryAttempts bounds how often one student's carry starts over to take a
// late-found target's lock in id order. The last attempt locks such a target
// where it stands rather than fail the attendance edit.
const carryAttempts = 3

// lateCarryTargetError makes reconcileStudent start one student's carry over
// with invoiceID locked in id order among the others.
type lateCarryTargetError struct{ invoiceID uuid.UUID }

func (e *lateCarryTargetError) Error() string {
	return "carry target found after the ordered invoice locks: " + e.invoiceID.String()
}

// reconcileStudent computes and, if non-zero, posts one student's carried
// delta for a session edited after its period closed. Returns a nil entry
// and writes nothing when the student has no non-void invoice in the closed
// period, or the delta comes out exactly zero.
//
// Each attempt runs under a savepoint. When the carry's target invoice turns
// out to be a row committed by someone else after the locks were taken, and
// it sorts before one of them, the attempt is rolled back (its locks
// released, its writes undone) and the next one locks that row in order with
// the rest.
func (s *Service) reconcileStudent(
	ctx context.Context, sc authctx.Scope, a authctx.Anchor, period *Period,
	sessionID, sessionClassID uuid.UUID, sessionClassName string, sessionDate time.Time,
	studentID, sessionEnrollmentID uuid.UUID,
) (*attendance.ReconciliationEntry, error) {
	var prelock []uuid.UUID
	for attempt := 1; ; attempt++ {
		var entry *attendance.ReconciliationEntry
		err := s.repo.WithinSavepoint(ctx, func(spCtx context.Context) error {
			var err error
			entry, err = s.carryStudent(spCtx, sc, a, period, sessionID, sessionClassID, sessionClassName,
				sessionDate, studentID, sessionEnrollmentID, prelock, attempt == carryAttempts)
			return err
		})
		var late *lateCarryTargetError
		if errors.As(err, &late) && attempt < carryAttempts {
			prelock = append(prelock, late.invoiceID)
			continue
		}
		return entry, err
	}
}

// carryStudent is one attempt of reconcileStudent. prelock holds invoices an
// earlier attempt found late, locked here in id order with the others;
// lockLate takes a late-found target's lock where it stands instead of
// asking for another attempt.
func (s *Service) carryStudent(
	ctx context.Context, sc authctx.Scope, a authctx.Anchor, period *Period,
	sessionID, sessionClassID uuid.UUID, sessionClassName string, sessionDate time.Time,
	studentID, sessionEnrollmentID uuid.UUID, prelock []uuid.UUID, lockLate bool,
) (*attendance.ReconciliationEntry, error) {
	inv, err := s.studentInvoice(ctx, a, period.ID, studentID)
	if err != nil {
		return nil, err
	}
	if inv == nil || inv.Status == InvoiceVoid {
		return nil, nil
	}

	// Serialise concurrent reconciliations of this same student's closed
	// period: lock the closed invoice row before reading already_adj below, so
	// a second edit's transaction blocks here until the first commits and then
	// reads an already_adj that already includes the first carry — otherwise
	// both would read already_adj=0 and post the same delta twice, over-billing
	// the parent. The open invoice a carry would land on, when it already
	// exists, is locked in the same step: every other write to it (an
	// adjustment added or removed, a payment) holds its row lock, so its
	// totals recalculated below cannot miss a row committed meanwhile. Both
	// locks are taken in invoice id order, the order payments locks in, and
	// held for the rest of the enclosing tx.
	carryTarget, err := s.existingCarryTarget(ctx, a, period, studentID)
	if err != nil {
		return nil, err
	}
	lockedRows, err := s.lockInvoicesInIDOrder(ctx, a, append([]uuid.UUID{inv.ID, carryTarget}, prelock...)...)
	if err != nil {
		return nil, err
	}
	locked := lockedRows[inv.ID]
	if locked.Status == InvoiceVoid {
		// Voided concurrently between the unlocked ListInvoices read above and
		// acquiring the lock — nothing to carry.
		return nil, nil
	}
	inv = locked

	_, lines, err := s.repo.GetInvoiceWithLines(ctx, a, inv.ID)
	if err != nil {
		return nil, err
	}

	enrollmentIDs := make([]uuid.UUID, 0, len(lines)+1)
	hasSessionLine := false
	for _, l := range lines {
		enrollmentIDs = append(enrollmentIDs, l.EnrollmentID)
		if l.EnrollmentID == sessionEnrollmentID {
			hasSessionLine = true
		}
	}
	if !hasSessionLine {
		enrollmentIDs = append(enrollmentIDs, sessionEnrollmentID)
	}

	liveCounts, err := s.repo.LiveBillableCounts(ctx, enrollmentIDs, period)
	if err != nil {
		return nil, err
	}

	var liveCharge int64
	for _, l := range lines {
		liveCharge += int64(liveCounts[l.EnrollmentID]) * l.UnitPrice
	}
	if !hasSessionLine {
		// Rare: the edited session's own enrollment has no line on the
		// closed invoice at all — its first-ever confirmed attendance in
		// this period happened after close. Roster membership is confirmed
		// through the sanctioned enrollments.ActiveOnClass call (real caller
		// sc, center-scoped — the confirming caller may hold no stint at all
		// on this class), never a hand-written date comparison.
		roster, rosterErr := s.enrollments.ActiveOnClass(ctx, sc, sessionClassID, sessionDate)
		if rosterErr != nil {
			return nil, rosterErr
		}
		for _, e := range roster {
			if e.ID == sessionEnrollmentID && e.StudentID == studentID {
				liveCharge += int64(liveCounts[sessionEnrollmentID]) * e.UnitPrice
				break
			}
		}
	}

	alreadyAdj, err := s.repo.AdjustmentsBySourcePeriod(ctx, a, studentID, period.ID)
	if err != nil {
		return nil, err
	}

	delta, shouldPost := resolveDelta(true, liveCharge, inv.CurrentCharge, alreadyAdj)
	if !shouldPost {
		return nil, nil
	}

	targetPeriod, targetInvoiceID, created, err := s.ensureAdjustmentTarget(ctx, a, period, sessionEnrollmentID, studentID)
	if err != nil {
		return nil, err
	}
	if _, held := lockedRows[targetInvoiceID]; !held {
		// A draft inserted just now is invisible to every other transaction,
		// so its lock never waits. A row someone else committed after the
		// lookup above may sort before a lock already held, and taking it
		// now would break the id order: start over with it in the ordered
		// set, unless it sorts after them all.
		if !created && !lockLate && !sortsAfterAll(targetInvoiceID, lockedRows) {
			return nil, &lateCarryTargetError{invoiceID: targetInvoiceID}
		}
		if _, err := s.repo.LockInvoice(ctx, a, targetInvoiceID); err != nil {
			return nil, err
		}
	}

	adj := &InvoiceAdjustment{
		ID:              id.New(),
		TeacherID:       a.TeacherID,
		CenterID:        a.CenterID,
		InvoiceID:       targetInvoiceID,
		Amount:          delta,
		Reason:          adjustmentReason(sessionDate, sessionClassName, period),
		SourceSessionID: &sessionID,
	}
	if err := s.repo.CreateAdjustment(ctx, adj); err != nil {
		return nil, err
	}
	if err := s.repo.RecalcInvoiceTotals(ctx, a, targetInvoiceID); err != nil {
		return nil, err
	}

	return &attendance.ReconciliationEntry{
		StudentID: studentID,
		PeriodID:  targetPeriod.ID,
		InvoiceID: targetInvoiceID,
		Amount:    delta,
	}, nil
}

// studentInvoice returns studentID's invoice in periodID, nil when the
// student has none there.
func (s *Service) studentInvoice(ctx context.Context, a authctx.Anchor, periodID, studentID uuid.UUID) (*Invoice, error) {
	invoices, err := s.repo.ListInvoices(ctx, a, periodID)
	if err != nil {
		return nil, err
	}
	for i := range invoices {
		if invoices[i].StudentID == studentID {
			return &invoices[i], nil
		}
	}
	return nil, nil
}

// existingCarryTarget returns the id of the invoice a carry out of the
// closed period p would land on when that invoice already exists — the
// student's invoice in the earliest open period after p — and the zero id
// otherwise. It reads only: creating a missing target is left to
// ensureAdjustmentTarget, once a carry is known to be due.
func (s *Service) existingCarryTarget(ctx context.Context, a authctx.Anchor, p *Period, studentID uuid.UUID) (uuid.UUID, error) {
	next, err := s.repo.NextOpenPeriod(ctx, a, p.PeriodEnd)
	if err != nil || next == nil {
		return uuid.UUID{}, err
	}
	inv, err := s.studentInvoice(ctx, a, next.ID, studentID)
	if err != nil || inv == nil {
		return uuid.UUID{}, err
	}
	return inv.ID, nil
}

// lockInvoicesInIDOrder locks each non-zero id in ascending id order — the
// order payments takes its invoice locks in, so two transactions touching
// the same pair never wait on each other in a cycle. A missing invoice
// fails the whole call with ErrInvoiceNotFound.
func (s *Service) lockInvoicesInIDOrder(ctx context.Context, a authctx.Anchor, ids ...uuid.UUID) (map[uuid.UUID]*Invoice, error) {
	ordered := make([]uuid.UUID, 0, len(ids))
	for _, invoiceID := range ids {
		if invoiceID != uuid.Nil && !slices.Contains(ordered, invoiceID) {
			ordered = append(ordered, invoiceID)
		}
	}
	slices.SortFunc(ordered, func(x, y uuid.UUID) int { return bytes.Compare(x[:], y[:]) })
	locked := make(map[uuid.UUID]*Invoice, len(ordered))
	for _, invoiceID := range ordered {
		inv, err := s.repo.LockInvoice(ctx, a, invoiceID)
		if err != nil {
			return nil, err
		}
		locked[invoiceID] = inv
	}
	return locked, nil
}

// sortsAfterAll reports whether invoiceID sorts after every held lock, so
// taking its lock now keeps the ascending id order.
func sortsAfterAll(invoiceID uuid.UUID, held map[uuid.UUID]*Invoice) bool {
	for h := range held {
		if bytes.Compare(invoiceID[:], h[:]) < 0 {
			return false
		}
	}
	return true
}

// ensureAdjustmentTarget resolves (creating if necessary) the period and
// invoice a reconciliation delta lands on: the earliest already-open period
// after the closed period p, or — if none exists yet — the current calendar
// month (rolling forward past any month that turns out already closed),
// with a draft invoice for the student ensured on it. enrollmentID is the
// edited session's enrollment, through which the student's names are read.
// created is true when the invoice is a row this call inserted.
func (s *Service) ensureAdjustmentTarget(ctx context.Context, a authctx.Anchor, p *Period, enrollmentID, studentID uuid.UUID) (target *Period, invoiceID uuid.UUID, created bool, err error) {
	target, err = s.resolveTargetPeriod(ctx, a, p)
	if err != nil {
		return nil, uuid.UUID{}, false, err
	}

	existing, err := s.repo.ListInvoices(ctx, a, target.ID)
	if err != nil {
		return nil, uuid.UUID{}, false, err
	}
	for _, inv := range existing {
		if inv.StudentID == studentID {
			return target, inv.ID, false, nil
		}
	}

	contactID, studentName, contactName, err := s.repo.StudentSnapshot(ctx, a, enrollmentID, studentID)
	if err != nil {
		return nil, uuid.UUID{}, false, err
	}
	// The new draft invoice inherits the target period's own anchor, never
	// the acting caller's — mirrors DraftPeriod's rule.
	candidateID := id.New()
	inv := &Invoice{
		ID:          candidateID,
		TeacherID:   a.TeacherID,
		CenterID:    a.CenterID,
		PeriodID:    target.ID,
		StudentID:   studentID,
		ContactID:   contactID,
		StudentName: studentName,
		ContactName: contactName,
		Status:      InvoiceDraft,
	}
	if err := s.repo.UpsertInvoice(ctx, inv); err != nil {
		if errors.Is(err, ErrInvoiceNotDraft) {
			// Lost a race with a concurrent draft/close on the same
			// brand-new target period between the existence check above and
			// this insert; re-resolve the now-existing row instead of
			// failing the whole reconciliation.
			refreshed, listErr := s.repo.ListInvoices(ctx, a, target.ID)
			if listErr != nil {
				return nil, uuid.UUID{}, false, listErr
			}
			for _, r := range refreshed {
				if r.StudentID == studentID {
					return target, r.ID, false, nil
				}
			}
		}
		return nil, uuid.UUID{}, false, err
	}
	// A conflict with a draft committed meanwhile returns that row's id.
	return target, inv.ID, inv.ID == candidateID, nil
}

// resolveTargetPeriod implements ensureAdjustmentTarget's period resolution:
// reuse the earliest already-open period after p if one exists; otherwise
// ensure the current calendar month (in the teacher's timezone) — or, when
// "now" is not itself after p, the month immediately following p — rolling
// forward one further month if that candidate turns out already closed.
func (s *Service) resolveTargetPeriod(ctx context.Context, a authctx.Anchor, p *Period) (*Period, error) {
	target, err := s.repo.NextOpenPeriod(ctx, a, p.PeriodEnd)
	if err != nil {
		return nil, err
	}
	if target != nil {
		return target, nil
	}

	loc, err := s.teacherLocation(ctx, a.TeacherID)
	if err != nil {
		return nil, err
	}
	today := dateOnly(s.now().In(loc))
	year, month := today.Year(), int(today.Month())
	candidateStart := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	if !candidateStart.After(p.PeriodEnd) {
		year, month = nextCalendarMonth(int(p.Year), int(p.Month))
	}

	// A rollover period ensured here belongs to the same teacher/center the
	// closed period p belonged to — a carries exactly that, so ensurePeriod's
	// create-assigns-self stamp lands on the right tenant even when this call
	// originated from an owner's or a different teacher's attendance edit.
	// ensurePeriod (not the exported EnsurePeriod) is called directly since a
	// is already resolved — EnsurePeriod would otherwise re-derive it from
	// sc.Self(), the wrong identity for a reconciliation triggered by any
	// caller other than the period's own teacher.
	ensured, err := s.ensurePeriod(ctx, a, year, month)
	if err != nil {
		return nil, err
	}
	if ensured.Status == PeriodClosed {
		year, month = nextCalendarMonth(year, month)
		ensured, err = s.ensurePeriod(ctx, a, year, month)
		if err != nil {
			return nil, err
		}
	}
	return ensured, nil
}
