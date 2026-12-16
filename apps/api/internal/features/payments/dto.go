package payments

import (
	"time"

	"github.com/google/uuid"
)

// dateLayout is the wire form for date-only fields — YYYY-MM-DD, matching
// billing's convention (billing/dto.go) so the two features never disagree
// about how a DATE column travels over JSON.
const dateLayout = "2006-01-02"

// RecordPaymentRequest is the POST /payments body.
type RecordPaymentRequest struct {
	ContactID     uuid.UUID `json:"contact_id" binding:"required"`
	Amount        int64     `json:"amount" binding:"required,gt=0"`
	Method        string    `json:"method" binding:"required,oneof=cash transfer other"`
	ReceivedOn    string    `json:"received_on" binding:"required,datetime=2006-01-02"`
	ReferenceCode *string   `json:"reference_code" binding:"omitempty,max=50"`
	Note          *string   `json:"note" binding:"omitempty,max=1000"`
	// TargetInvoiceID names an invoice of the contact to settle first; the
	// rest of the amount follows the default order. It must be an issued or
	// partially paid invoice of the contact with money still owed.
	TargetInvoiceID *uuid.UUID `json:"target_invoice_id"`
	// ExpectTargetOutstanding is what the caller saw still owed on the
	// target. When the locked invoice owes a different amount the payment
	// is refused with 409 and nothing is written. Requires TargetInvoiceID.
	ExpectTargetOutstanding *int64 `json:"expect_target_outstanding" binding:"omitempty,gte=0"`
}

// ReallocationLine is one invoice's new amount in a ReallocateRequest.
type ReallocationLine struct {
	InvoiceID uuid.UUID `json:"invoice_id" binding:"required"`
	Amount    int64     `json:"amount" binding:"required,gt=0"`
}

// ReallocateRequest is the PUT /payments/:id/allocations body — a teacher's
// override of the split D8 chose automatically. Business validation (same
// contact, invoice status, per-invoice room, the payment total) happens in
// Service.Reallocate; binding only enforces the request's own shape.
type ReallocateRequest struct {
	Allocations []ReallocationLine `json:"allocations" binding:"required,min=1,dive"`
}

// ReverseRequest is the POST /payments/:id/reverse body. Reason is stored on
// the reversal row's note column — payments has no dedicated reason field.
type ReverseRequest struct {
	Reason string `json:"reason" binding:"required,min=3,max=1000"`
}

// AllocationResponse is one invoice's slice of a payment, plus that invoice's
// money fields after the allocation was applied. TotalDue, PaidAmount and
// Outstanding are null on a class cycle's invoice when the caller may not
// read cycle money (neither the owner nor a billing.view_all holder); the
// slice's own Amount is always shown. Every payment read response
// carries this breakdown — the frontend must never reimplement the D8
// oldest-debt-first rule itself; the server states plainly which child each
// đồng landed on (web plan 08's hard contract requirement).
type AllocationResponse struct {
	InvoiceID   uuid.UUID `json:"invoice_id"`
	StudentID   uuid.UUID `json:"student_id"`
	StudentName string    `json:"student_name"`
	PeriodID    uuid.UUID `json:"period_id"`
	Amount      int64     `json:"amount"`
	AllocatedBy string    `json:"allocated_by"`
	TotalDue    *int64    `json:"total_due"`
	PaidAmount  *int64    `json:"paid_amount"`
	Outstanding *int64    `json:"outstanding"`
}

// PaymentResponse is the wire shape of a recorded payment, always including
// its allocation breakdown. Kind is "receipt" for money received and
// "refund" for a refund paid back to the contact; Amount is positive either
// way.
type PaymentResponse struct {
	ID                uuid.UUID            `json:"id"`
	ContactID         uuid.UUID            `json:"contact_id"`
	Kind              string               `json:"kind" enums:"receipt,refund"`
	Amount            int64                `json:"amount"`
	Method            string               `json:"method"`
	ReceivedOn        string               `json:"received_on"`
	ReferenceCode     *string              `json:"reference_code,omitempty"`
	Note              *string              `json:"note,omitempty"`
	ReversesPaymentID *uuid.UUID           `json:"reverses_payment_id,omitempty"`
	ReversedAt        *time.Time           `json:"reversed_at,omitempty"`
	Allocations       []AllocationResponse `json:"allocations"`
	UnallocatedAmount int64                `json:"unallocated_amount"`
	CreatedAt         time.Time            `json:"created_at"`
}

// FromDetail maps a PaymentDetail (payment + its allocation rows) onto the
// wire response.
func FromDetail(d PaymentDetail) PaymentResponse {
	allocs := make([]AllocationResponse, 0, len(d.Allocations))
	for _, a := range d.Allocations {
		resp := AllocationResponse{
			InvoiceID:   a.InvoiceID,
			StudentID:   a.StudentID,
			StudentName: a.StudentName,
			PeriodID:    a.PeriodID,
			Amount:      a.Amount,
			AllocatedBy: a.AllocatedBy,
		}
		if !a.MoneyHidden {
			totalDue, paid, outstanding := a.TotalDue, a.PaidAmount, a.TotalDue-a.PaidAmount
			resp.TotalDue, resp.PaidAmount, resp.Outstanding = &totalDue, &paid, &outstanding
		}
		allocs = append(allocs, resp)
	}

	return PaymentResponse{
		ID:                d.Payment.ID,
		ContactID:         d.Payment.ContactID,
		Kind:              kindOrReceipt(d.Payment.Kind),
		Amount:            d.Payment.Amount,
		Method:            d.Payment.Method,
		ReceivedOn:        d.Payment.ReceivedOn.Format(dateLayout),
		ReferenceCode:     d.Payment.ReferenceCode,
		Note:              d.Payment.Note,
		ReversesPaymentID: d.Payment.ReversesPaymentID,
		ReversedAt:        d.Payment.ReversedAt,
		Allocations:       allocs,
		UnallocatedAmount: d.UnallocatedAmount,
		CreatedAt:         d.Payment.CreatedAt,
	}
}

// InvoicePaymentResponse is one allocation of a payment onto the invoice.
// Amount is signed as it counts toward the invoice's paid amount: positive
// for a receipt, negative for a refund payout (Kind "refund"), and the
// opposite of its original on the row of a reversal (IsReversal) that takes
// it back — so a reversed refund payout's reversal row is positive.
// Reversed marks a payment a later reversal cancelled. RecordedBy and
// RecordedByName are null on payments recorded before the recorder was
// kept.
type InvoicePaymentResponse struct {
	AllocationID      uuid.UUID  `json:"allocation_id"`
	PaymentID         uuid.UUID  `json:"payment_id"`
	Kind              string     `json:"kind" enums:"receipt,refund"`
	Amount            int64      `json:"amount"`
	ReceivedOn        string     `json:"received_on" format:"date"`
	Method            string     `json:"method" enums:"cash,transfer,other"`
	ReferenceCode     *string    `json:"reference_code"`
	AllocatedBy       string     `json:"allocated_by" enums:"auto,manual"`
	AllocatedAt       time.Time  `json:"allocated_at"`
	RecordedBy        *uuid.UUID `json:"recorded_by"`
	RecordedByName    *string    `json:"recorded_by_name"`
	IsReversal        bool       `json:"is_reversal"`
	ReversesPaymentID *uuid.UUID `json:"reverses_payment_id"`
	Reversed          bool       `json:"reversed"`
	ReversedAt        *time.Time `json:"reversed_at"`
}

// InvoicePaymentsResponse is GET /invoices/:id/payments.
type InvoicePaymentsResponse struct {
	Items []InvoicePaymentResponse `json:"items"`
}

// FromInvoicePaymentRows maps the repository rows onto the wire shape.
func FromInvoicePaymentRows(rows []InvoicePaymentRow) []InvoicePaymentResponse {
	out := make([]InvoicePaymentResponse, 0, len(rows))
	for _, r := range rows {
		amount := r.Amount
		if r.ReversesPaymentID != nil {
			amount = -amount
		}
		kind := kindOrReceipt(r.Kind)
		if kind == KindRefund {
			amount = -amount
		}
		out = append(out, InvoicePaymentResponse{
			AllocationID:      r.AllocationID,
			PaymentID:         r.PaymentID,
			Kind:              kind,
			Amount:            amount,
			ReceivedOn:        r.ReceivedOn.Format(dateLayout),
			Method:            r.Method,
			ReferenceCode:     r.ReferenceCode,
			AllocatedBy:       r.AllocatedBy,
			AllocatedAt:       r.AllocatedAt,
			RecordedBy:        r.RecordedBy,
			RecordedByName:    r.RecordedByName,
			IsReversal:        r.ReversesPaymentID != nil,
			ReversesPaymentID: r.ReversesPaymentID,
			Reversed:          r.ReversedAt != nil,
			ReversedAt:        r.ReversedAt,
		})
	}
	return out
}

// kindOrReceipt reads an empty kind — a row built in memory before the
// column default applied — as the default, a receipt.
func kindOrReceipt(kind string) string {
	if kind == "" {
		return KindReceipt
	}
	return kind
}
