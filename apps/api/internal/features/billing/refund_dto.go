package billing

import (
	"time"

	"github.com/google/uuid"
)

// RefundPreviewQuery holds GET /enrollments/{id}/refund-preview's inputs.
type RefundPreviewQuery struct {
	EndedOn string `form:"ended_on" binding:"omitempty,datetime=2006-01-02"`
}

// CreateRefundRequest is POST /enrollments/{id}/refund. Amount is whole
// đồng, between 0 and the preview's max_amount; 0 ends the enrollment and
// records the refund without reducing the invoice.
type CreateRefundRequest struct {
	EndedOn      string  `json:"ended_on" binding:"required,datetime=2006-01-02"`
	ReasonItemID string  `json:"reason_item_id" binding:"required,uuid"`
	Amount       *int64  `json:"amount" binding:"required,min=0"`
	Note         *string `json:"note" binding:"omitempty,max=1000"`
}

// RefundPreviewResponse is what a refund on ended_on would write. The
// figures assume amount = suggested_amount: new_total is the invoice total
// after the reduction, payout what would be paid back then.
type RefundPreviewResponse struct {
	EnrollmentID uuid.UUID `json:"enrollment_id"`
	// EnrollmentEndedOn is the enrollment's stored end date; once set,
	// ended_on can only be that date.
	EnrollmentEndedOn *string   `json:"enrollment_ended_on" format:"date"`
	InvoiceID         uuid.UUID `json:"invoice_id"`
	InvoiceStatus     string    `json:"invoice_status" enums:"issued,partially_paid,paid"`
	CycleID           uuid.UUID `json:"cycle_id"`
	CycleNo           int       `json:"cycle_no"`
	EndedOn           string    `json:"ended_on" format:"date"`
	Today             string    `json:"today" format:"date"`
	// Backdated: ended_on is before today, so a note is required.
	Backdated         bool  `json:"backdated"`
	RemainingSessions int   `json:"remaining_sessions"`
	UnitPrice         int64 `json:"unit_price"`
	SuggestedAmount   int64 `json:"suggested_amount"`
	// MaxAmount is the most a refund may take off: the tuition line amount,
	// never more than the invoice total.
	MaxAmount int64 `json:"max_amount"`
	TotalDue  int64 `json:"total_due"`
	Paid      int64 `json:"paid"`
	NewTotal  int64 `json:"new_total"`
	Payout    int64 `json:"payout"`
}

// RefundResponse is one refund. PayoutAmount is the payout payment's
// amount, null when none was recorded; PayoutState is read from that
// payment. CanRecordPayout and CanCancel are the owner's actions now.
type RefundResponse struct {
	ID                uuid.UUID  `json:"id"`
	InvoiceID         uuid.UUID  `json:"invoice_id"`
	CycleID           uuid.UUID  `json:"cycle_id"`
	EnrollmentID      uuid.UUID  `json:"enrollment_id"`
	ReasonItemID      uuid.UUID  `json:"reason_item_id"`
	ReasonName        string     `json:"reason_name"`
	EndedOn           string     `json:"ended_on" format:"date"`
	RemainingSessions int        `json:"remaining_sessions"`
	SuggestedAmount   int64      `json:"suggested_amount"`
	Amount            int64      `json:"amount"`
	Note              *string    `json:"note"`
	AdjustmentID      *uuid.UUID `json:"adjustment_id"`
	PayoutPaymentID   *uuid.UUID `json:"payout_payment_id"`
	PayoutAmount      *int64     `json:"payout_amount"`
	PayoutState       string     `json:"payout_state" enums:"none,live,reversed"`
	CreatedBy         *uuid.UUID `json:"created_by"`
	CreatedAt         time.Time  `json:"created_at"`
	CancelledAt       *time.Time `json:"cancelled_at"`
	CancelledBy       *uuid.UUID `json:"cancelled_by"`
	CanRecordPayout   bool       `json:"can_record_payout"`
	CanCancel         bool       `json:"can_cancel"`
}

// RefundInvoiceFigures is the refunded invoice after a refund write.
type RefundInvoiceFigures struct {
	ID         uuid.UUID `json:"id"`
	Status     string    `json:"status" enums:"issued,partially_paid,paid,void"`
	TotalDue   int64     `json:"total_due"`
	PaidAmount int64     `json:"paid_amount"`
}

// RefundResultResponse answers every refund write.
type RefundResultResponse struct {
	Refund  RefundResponse       `json:"refund"`
	Invoice RefundInvoiceFigures `json:"invoice"`
}

func previewResponse(p *refundPlan) *RefundPreviewResponse {
	newTotal := p.invoice.TotalDue - p.suggested
	out := &RefundPreviewResponse{
		EnrollmentID:      p.enrollment.ID,
		InvoiceID:         p.invoice.ID,
		InvoiceStatus:     p.invoice.Status,
		CycleID:           p.cycle.ID,
		CycleNo:           p.cycle.CycleNo,
		EndedOn:           p.endedOn.Format(dateLayout),
		Today:             p.today.Format(dateLayout),
		Backdated:         p.endedOn.Before(p.today),
		RemainingSessions: p.remaining,
		UnitPrice:         p.invoice.LineUnitPrice,
		SuggestedAmount:   p.suggested,
		MaxAmount:         p.maxAmount,
		TotalDue:          p.invoice.TotalDue,
		Paid:              p.invoice.PaidAmount,
		NewTotal:          newTotal,
		Payout:            refundPayout(p.suggested, p.invoice.PaidAmount, newTotal),
	}
	if p.enrollment.EndedOn != nil {
		d := p.enrollment.EndedOn.Format(dateLayout)
		out.EnrollmentEndedOn = &d
	}
	return out
}

// refundResponse renders a refund of inv. owner is whether the caller is the
// center owner, the only one who may act on it.
func refundResponse(r RefundRow, inv *Invoice, owner bool) RefundResponse {
	state := r.PayoutState()
	canCancel := owner && r.CancelledAt == nil && state != PayoutLive && inv.Status != InvoiceVoid
	return RefundResponse{
		ID:                r.ID,
		InvoiceID:         r.InvoiceID,
		CycleID:           r.CycleID,
		EnrollmentID:      r.EnrollmentID,
		ReasonItemID:      r.ReasonItemID,
		ReasonName:        r.ReasonName,
		EndedOn:           r.EndedOn.Format(dateLayout),
		RemainingSessions: r.RemainingSessions,
		SuggestedAmount:   r.SuggestedAmount,
		Amount:            r.Amount,
		Note:              r.Note,
		AdjustmentID:      r.AdjustmentID,
		PayoutPaymentID:   r.PayoutPaymentID,
		PayoutAmount:      r.PayoutAmount,
		PayoutState:       state,
		CreatedBy:         r.CreatedBy,
		CreatedAt:         r.CreatedAt,
		CancelledAt:       r.CancelledAt,
		CancelledBy:       r.CancelledBy,
		CanRecordPayout:   canCancel && refundPayout(r.Amount, inv.PaidAmount, inv.TotalDue) > 0,
		CanCancel:         canCancel,
	}
}

func resultResponse(r RefundRow, inv *Invoice, owner bool) *RefundResultResponse {
	return &RefundResultResponse{
		Refund: refundResponse(r, inv, owner),
		Invoice: RefundInvoiceFigures{
			ID:         inv.ID,
			Status:     inv.Status,
			TotalDue:   inv.TotalDue,
			PaidAmount: inv.PaidAmount,
		},
	}
}
