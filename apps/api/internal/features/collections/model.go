// Package collections is the read-only reporting side of PRD R7's collection
// board: two views over one billing period's money — by contact (who to call)
// and by class (who in this room still owes). It owns no table of its own; it
// only projects invoices, invoice_lines, payments, and the v_contact_balance
// view onto the two shapes a teacher chasing money actually looks at. No
// writes, no transaction manager.
package collections

import (
	"fmt"

	"teka/apps/api/internal/features/billing/invoicestatus"
)

// View query parameter values for GET /billing-periods/:id/collections.
// Contact is the default: one row per parent with every child's debt merged,
// which is what a teacher chasing money wants first. Class exists for the
// opposite moment — standing in front of one room, checking who is still
// short.
const (
	ViewContact = "contact"
	ViewClass   = "class"
)

// Derived payment_status values, computed the same way for both views: an
// outstanding balance at or below zero is paid regardless of how it got
// there; zero paid at all is unpaid; anything else is partial. A contact row
// with one paid child and one unpaid child reads partial — the honest
// family-level answer, matching how a teacher will actually describe it.
const (
	StatusUnpaid  = "unpaid"
	StatusPartial = "partial"
	StatusPaid    = "paid"
)

// validStatuses whitelists the status query parameter.
var validStatuses = map[string]bool{
	StatusUnpaid:  true,
	StatusPartial: true,
	StatusPaid:    true,
}

// statusVoid mirrors invoices.status='void' (docs/schema_design.sql:297).
// Declared locally rather than importing billing's InvoiceVoid constant —
// this package reads the invoices table directly, the same
// share-the-table-not-the-Go-type precedent payments already uses for the
// same table.
const statusVoid = "void"

// derivePaymentStatus computes one row's payment_status from its due/paid
// pair in Go — used after a query has already scanned the numbers, so the
// display value and the SQL filter (paymentStatusExpr) apply the identical
// rule without either duplicating the other's implementation.
//
// It is the invoice status rule: paid needs something to have been due and
// all of it paid. A row with nothing due is never "paid" — reporting it as
// paid would hide a zero-total invoice among the settled ones.
func derivePaymentStatus(due, paid int64) string {
	switch {
	case due > 0 && paid >= due:
		return StatusPaid
	case paid > 0:
		return StatusPartial
	default:
		return StatusUnpaid
	}
}

// paymentStatusExpr renders derivePaymentStatus's rule as a SQL CASE
// expression over the given due/paid column (or alias) expressions, for use
// in a WHERE clause filtering on the status query parameter. The conditions
// are invoicestatus's own; only the labels are this package's. dueExpr and
// paidExpr are SQL fragments written in code, never request input.
func paymentStatusExpr(dueExpr, paidExpr string) string {
	return fmt.Sprintf(
		"CASE WHEN %s THEN '%s' WHEN %s THEN '%s' ELSE '%s' END",
		invoicestatus.PaidCond(dueExpr, paidExpr), StatusPaid,
		invoicestatus.PartialCond(paidExpr), StatusPartial,
		StatusUnpaid,
	)
}

// The status filters the two views apply, rendered once at package init.
var (
	contactPaymentStatusSQL = paymentStatusExpr("vcb.total_due", "vcb.total_paid")
	classPaymentStatusSQL   = paymentStatusExpr("i.total_due", "i.paid_amount")
)
