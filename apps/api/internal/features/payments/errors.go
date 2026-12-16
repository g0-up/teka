package payments

import (
	"errors"

	"github.com/google/uuid"

	"teka/apps/api/internal/shared/apperror"
)

// ErrPaymentNotFound covers both a missing row and another teacher's — the
// caller cannot tell them apart, by design.
var ErrPaymentNotFound = errors.New("payment not found")

// CodeTargetOutstandingChanged is the 409 for a payment whose chosen
// invoice no longer owes what the caller expected.
const CodeTargetOutstandingChanged = "TARGET_OUTSTANDING_CHANGED"

// TargetOutstandingDetails is the error.details payload of
// CodeTargetOutstandingChanged: what the invoice owes now.
type TargetOutstandingDetails struct {
	CurrentOutstanding int64 `json:"current_outstanding"`
}

// DetailedError is an API error carrying a structured error.details payload.
type DetailedError struct {
	App     *apperror.AppError
	Details any
}

// Error reports the wrapped AppError's message.
func (e *DetailedError) Error() string { return e.App.Error() }

// Unwrap exposes the AppError to errors.As and apperror.From.
func (e *DetailedError) Unwrap() error { return e.App }

// ErrorDetails is the payload response.Err renders under "details".
func (e *DetailedError) ErrorDetails() any { return e.Details }

// CodeRefundPayoutFirst is the 409 for reversing a receipt a live refund
// payout rests on: the invoice would hold less than nothing. The payout
// must be reversed first.
const CodeRefundPayoutFirst = "REVERSE_REFUND_PAYOUT_FIRST"

// RefundPayoutFirstDetails is the error.details payload of
// CodeRefundPayoutFirst: the invoices whose live payout blocks the reversal.
type RefundPayoutFirstDetails struct {
	InvoiceIDs []uuid.UUID `json:"invoice_ids"`
}
