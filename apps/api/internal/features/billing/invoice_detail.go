package billing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
)

// InvoicePeriodInfo names what an invoice bills. Year and Month are set on
// a teacher month; CycleNo, ClassID and ClassName on a class cycle. Label is
// the Vietnamese display name: "Tháng M/YYYY" or "Đợt N".
type InvoicePeriodInfo struct {
	ID          uuid.UUID  `json:"id"`
	Kind        string     `json:"kind" enums:"teacher_month,class_cycle"`
	Label       string     `json:"label"`
	Year        *int       `json:"year"`
	Month       *int       `json:"month"`
	CycleNo     *int       `json:"cycle_no"`
	ClassID     *uuid.UUID `json:"class_id"`
	ClassName   *string    `json:"class_name"`
	PeriodStart string     `json:"period_start" format:"date"`
	PeriodEnd   string     `json:"period_end" format:"date"`
}

// InvoiceDetailLine is one tuition line: Amount = BillableCount × UnitPrice.
type InvoiceDetailLine struct {
	ID            uuid.UUID `json:"id"`
	EnrollmentID  uuid.UUID `json:"enrollment_id"`
	ClassName     string    `json:"class_name"`
	BillableCount int       `json:"billable_count"`
	AbsentCount   int       `json:"absent_count"`
	UnitPrice     int64     `json:"unit_price"`
	Amount        int64     `json:"amount"`
}

// InvoiceDetailAdjustment is one adjustment row with its state on the
// invoice: Reversed when a later row cancels it, Removable when the caller
// may take it off now through DELETE /invoices/:id/adjustments/:adjustmentId.
type InvoiceDetailAdjustment struct {
	AdjustmentResponse
	Reversed  bool `json:"reversed"`
	Removable bool `json:"removable"`
}

// InvoiceAdjustmentGroups lists an invoice's live adjustment rows by kind,
// oldest first. A reversal sits in its original's group.
type InvoiceAdjustmentGroups struct {
	OtherCharges []InvoiceDetailAdjustment `json:"other_charge"`
	Discounts    []InvoiceDetailAdjustment `json:"discount"`
	Adjustments  []InvoiceDetailAdjustment `json:"adjustment"`
	Refunds      []InvoiceDetailAdjustment `json:"refund"`
}

// InvoiceDetailTotals breaks the bill down. Tuition is current_charge; each
// kind total is the signed sum of its group (a discount total is negative);
// AdjustmentTotal is their sum and TotalDue = Tuition + AdjustmentTotal.
// Outstanding is TotalDue − Paid, never below zero, and zero on a void
// invoice.
type InvoiceDetailTotals struct {
	Tuition         int64 `json:"tuition"`
	OtherCharges    int64 `json:"other_charges"`
	Discounts       int64 `json:"discounts"`
	Adjustments     int64 `json:"adjustments"`
	Refunds         int64 `json:"refunds"`
	AdjustmentTotal int64 `json:"adjustment_total"`
	TotalDue        int64 `json:"total_due"`
	Paid            int64 `json:"paid"`
	Outstanding     int64 `json:"outstanding"`
}

// InvoiceDetailResponse is GET /invoices/:id. CanEdit: the caller may add or
// remove adjustments now. CanIssue and CanDiscard concern a class cycle's
// draft only, and are the owner's: issuing also needs DueOn.
type InvoiceDetailResponse struct {
	ID          uuid.UUID               `json:"id"`
	TeacherID   uuid.UUID               `json:"teacher_id"`
	StudentID   uuid.UUID               `json:"student_id"`
	StudentName string                  `json:"student_name"`
	ContactID   uuid.UUID               `json:"contact_id"`
	ContactName string                  `json:"contact_name"`
	Period      InvoicePeriodInfo       `json:"period"`
	Status      string                  `json:"status" enums:"draft,issued,partially_paid,paid,void"`
	DueOn       *string                 `json:"due_on" format:"date"`
	VoidReason  *string                 `json:"void_reason"`
	VoidedAt    *time.Time              `json:"voided_at"`
	Lines       []InvoiceDetailLine     `json:"lines"`
	Adjustments InvoiceAdjustmentGroups `json:"adjustments"`
	Totals      InvoiceDetailTotals     `json:"totals"`
	CanEdit     bool                    `json:"can_edit"`
	CanIssue    bool                    `json:"can_issue"`
	CanDiscard  bool                    `json:"can_discard"`
	CreatedAt   time.Time               `json:"created_at"`
	UpdatedAt   time.Time               `json:"updated_at"`
}

// InvoiceDetail returns one invoice with everything its page shows. A class
// cycle's invoice is readable by the owner and billing.view_all holders; a
// teacher month's through the usual invoice read scope. Anything else is
// 404, indistinguishable from a missing invoice.
func (s *Service) InvoiceDetail(ctx context.Context, sc authctx.Scope, invoiceID uuid.UUID) (*InvoiceDetailResponse, error) {
	target, err := s.readableInvoice(ctx, sc, invoiceID)
	if err != nil {
		return nil, err
	}
	_, lines, err := s.repo.GetInvoiceWithLines(ctx, sc.AnchorTo(target.TeacherID), invoiceID)
	if err != nil {
		return nil, mapAdjustmentErr(err)
	}
	adjs, err := s.repo.ListAdjustments(ctx, sc, invoiceID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return buildInvoiceDetail(target, lines, adjs, invoiceEditable(sc, target)), nil
}

// InvoicePaymentsReadable reports whether sc may read the payments of
// invoiceID — the same gate as InvoiceDetail. nil when readable, a 404
// AppError otherwise. Satisfies payments.InvoiceAccess.
func (s *Service) InvoicePaymentsReadable(ctx context.Context, sc authctx.Scope, invoiceID uuid.UUID) error {
	_, err := s.readableInvoice(ctx, sc, invoiceID)
	return err
}

// readableInvoice loads the invoice with its period if sc may read its
// money, else 404.
func (s *Service) readableInvoice(ctx context.Context, sc authctx.Scope, invoiceID uuid.UUID) (*InvoiceTarget, error) {
	target, err := s.repo.InvoiceTarget(ctx, sc, invoiceID)
	if errors.Is(err, ErrInvoiceNotFound) {
		return nil, apperror.NotFound("invoice")
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	if target.IsCycle() {
		if !CycleMoneyReadable(sc) {
			return nil, apperror.NotFound("invoice")
		}
		return target, nil
	}
	if _, err := s.repo.GetInvoice(ctx, sc, invoiceID); err != nil {
		if errors.Is(err, ErrInvoiceNotFound) {
			return nil, apperror.NotFound("invoice")
		}
		return nil, apperror.Internal(err)
	}
	return target, nil
}

// invoiceEditable mirrors the adjustment gates: a cycle invoice is the
// owner's, a teacher-month invoice its teacher's or a center-wide writer's,
// given billing.adjust_invoice — and neither takes changes once void or
// fully paid.
func invoiceEditable(sc authctx.Scope, t *InvoiceTarget) bool {
	if t.Status == InvoiceVoid || t.Status == InvoicePaid {
		return false
	}
	if t.IsCycle() {
		return sc.IsOwner
	}
	return sc.Has(authctx.PermBillingAdjustInvoice) && (sc.WriteWide() || t.TeacherID == sc.TeacherID)
}

func buildInvoiceDetail(t *InvoiceTarget, lines []InvoiceLine, adjs []InvoiceAdjustment, canEdit bool) *InvoiceDetailResponse {
	cycleDraftOwner := t.IsCycle() && canEdit && t.Status == InvoiceDraft
	out := &InvoiceDetailResponse{
		ID:          t.ID,
		TeacherID:   t.TeacherID,
		StudentID:   t.StudentID,
		StudentName: t.StudentName,
		ContactID:   t.ContactID,
		ContactName: t.ContactName,
		Period:      periodInfo(t),
		Status:      t.Status,
		DueOn:       formatDatePtr(t.DueOn),
		VoidReason:  t.VoidReason,
		VoidedAt:    t.VoidedAt,
		Lines:       make([]InvoiceDetailLine, 0, len(lines)),
		Adjustments: InvoiceAdjustmentGroups{
			OtherCharges: []InvoiceDetailAdjustment{},
			Discounts:    []InvoiceDetailAdjustment{},
			Adjustments:  []InvoiceDetailAdjustment{},
			Refunds:      []InvoiceDetailAdjustment{},
		},
		CanEdit:    canEdit,
		CanIssue:   cycleDraftOwner && t.DueOn != nil,
		CanDiscard: cycleDraftOwner,
		CreatedAt:  t.CreatedAt,
		UpdatedAt:  t.UpdatedAt,
	}
	for _, l := range lines {
		out.Lines = append(out.Lines, InvoiceDetailLine{
			ID:            l.ID,
			EnrollmentID:  l.EnrollmentID,
			ClassName:     l.ClassName,
			BillableCount: l.BillableCount,
			AbsentCount:   l.AbsentCount,
			UnitPrice:     l.UnitPrice,
			Amount:        l.Amount,
		})
	}

	reversed := make(map[uuid.UUID]bool)
	for _, a := range adjs {
		if a.ReversesAdjustmentID != nil {
			reversed[*a.ReversesAdjustmentID] = true
		}
	}
	totals := InvoiceDetailTotals{Tuition: t.CurrentCharge}
	for i := range adjs {
		a := &adjs[i]
		row := InvoiceDetailAdjustment{
			AdjustmentResponse: FromAdjustmentModel(a),
			Reversed:           reversed[a.ID],
			Removable:          canEdit && !reversed[a.ID] && notRemovableReason(a) == "",
		}
		switch row.Kind {
		case AdjustmentOtherCharge:
			out.Adjustments.OtherCharges = append(out.Adjustments.OtherCharges, row)
			totals.OtherCharges += a.Amount
		case AdjustmentDiscount:
			out.Adjustments.Discounts = append(out.Adjustments.Discounts, row)
			totals.Discounts += a.Amount
		case AdjustmentRefund:
			out.Adjustments.Refunds = append(out.Adjustments.Refunds, row)
			totals.Refunds += a.Amount
		default:
			out.Adjustments.Adjustments = append(out.Adjustments.Adjustments, row)
			totals.Adjustments += a.Amount
		}
	}
	// The stored figures are what payments and statements read; the kind
	// totals above break them down.
	totals.AdjustmentTotal = t.AdjustmentTotal
	totals.TotalDue = t.TotalDue
	totals.Paid = t.PaidAmount
	if t.Status != InvoiceVoid {
		totals.Outstanding = max(t.TotalDue-t.PaidAmount, 0)
	}
	out.Totals = totals
	return out
}

func periodInfo(t *InvoiceTarget) InvoicePeriodInfo {
	info := InvoicePeriodInfo{
		ID:          t.PeriodID,
		Kind:        t.PeriodKind,
		Year:        t.PeriodYear,
		Month:       t.PeriodMonth,
		CycleNo:     t.CycleNo,
		ClassID:     t.ClassID,
		ClassName:   t.ClassName,
		PeriodStart: t.PeriodStart.Format(time.DateOnly),
		PeriodEnd:   t.PeriodEnd.Format(time.DateOnly),
	}
	switch {
	case t.IsCycle() && t.CycleNo != nil:
		info.Label = fmt.Sprintf("Đợt %d", *t.CycleNo)
	case t.PeriodYear != nil && t.PeriodMonth != nil:
		info.Label = fmt.Sprintf("Tháng %d/%d", *t.PeriodMonth, *t.PeriodYear)
	}
	return info
}
