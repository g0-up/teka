// Package invoicestatus owns the invoice status rule: an invoice is paid when
// something is due on it and all of it is paid, partially paid when anything
// at all is paid, and issued otherwise; draft and void are left where they
// are, owned by the close and void flows. Every recompute applies the rule
// inside one SQL UPDATE, so the package renders it as SQL rather than
// offering a Go copy that production code would never run.
//
// It imports no feature package, so billing, payments and collections can
// share one rule without pulling each other into their import graphs.
package invoicestatus

import (
	"fmt"
	"regexp"
)

// Invoice status values — mirrors the invoices.status CHECK.
const (
	Draft         = "draft"
	Issued        = "issued"
	PartiallyPaid = "partially_paid"
	Paid          = "paid"
	Void          = "void"
)

// safeExpr is the whole grammar a fragment may use: column references,
// integer literals and COALESCE over those, joined by +, such as
// "i.total_due", "COALESCE(x.paid,0)" or "invoices.current_charge + adj.total".
// Keywords cannot be chained (no "x OR true"), and nothing can open a
// subquery, end a statement, open a string or start a comment.
var safeExpr = func() *regexp.Regexp {
	const (
		ident = `[A-Za-z_][A-Za-z0-9_]*`
		atom  = `(?:` + ident + `(?:\.` + ident + `)?|[0-9]+)`
		term  = `(?:` + atom + `|COALESCE\(\s*` + atom + `\s*,\s*` + atom + `\s*\))`
	)
	return regexp.MustCompile(`^` + term + `(?:\s*\+\s*` + term + `)*$`)
}()

// mustBeExpr panics unless every expr matches safeExpr. Callers render their
// queries into package-level variables, so a bad fragment fails a test run
// or the process start, never a request.
func mustBeExpr(exprs ...string) {
	for _, e := range exprs {
		if !safeExpr.MatchString(e) {
			panic(fmt.Sprintf("invoicestatus: %q is not a plain SQL expression", e))
		}
	}
}

// PaidCond renders the paid condition: something is due and all of it is
// paid. A row with nothing due, or a credit, is never paid. dueExpr and
// paidExpr are SQL fragments written in code, never request input.
func PaidCond(dueExpr, paidExpr string) string {
	mustBeExpr(dueExpr, paidExpr)
	return fmt.Sprintf("(%s) > 0 AND (%s) >= (%s)", dueExpr, paidExpr, dueExpr)
}

// PartialCond renders the condition that, once PaidCond has failed, marks a
// row partially paid: anything at all is paid. paidExpr is a SQL fragment
// written in code, never request input.
func PartialCond(paidExpr string) string {
	mustBeExpr(paidExpr)
	return fmt.Sprintf("(%s) > 0", paidExpr)
}

// CaseSQL renders the full status CASE expression for an UPDATE: draft and
// void keep statusExpr, everything else moves among issued, partially_paid
// and paid by PaidCond and PartialCond. All three arguments are SQL
// fragments written in code, never request input.
func CaseSQL(statusExpr, dueExpr, paidExpr string) string {
	mustBeExpr(statusExpr)
	return fmt.Sprintf(
		"CASE WHEN (%s) IN ('%s', '%s') THEN %s WHEN %s THEN '%s' WHEN %s THEN '%s' ELSE '%s' END",
		statusExpr, Draft, Void, statusExpr,
		PaidCond(dueExpr, paidExpr), Paid,
		PartialCond(paidExpr), PartiallyPaid,
		Issued,
	)
}
