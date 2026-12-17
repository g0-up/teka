// Package ledgersign owns the sign rule every sum over payments or their
// allocations applies: a receipt adds its amount to what a contact has paid
// and a refund takes it away, while a reversal row (reverses_payment_id set)
// carries the kind of the row it reverses and the opposite sign, so a
// reversed row and its reversal cancel out. Amounts are stored positive; the
// sign lives in payments.kind and payments.reverses_payment_id.
//
// It imports no feature package, so payments and collections share one rule
// without pulling each other into their import graphs. The rule is rendered
// as SQL because every sum runs inside one statement.
package ledgersign

import (
	"fmt"
	"regexp"
)

// Payment kinds — mirror chk_payments_kind.
const (
	Receipt = "receipt"
	Refund  = "refund"
)

var (
	alias  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	column = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)?$`)
)

// KindSign renders the factor a payment's kind contributes: -1 for a refund,
// 1 for a receipt. p is the payments table alias.
func KindSign(p string) string {
	mustMatch(alias, p)
	return fmt.Sprintf("(CASE WHEN %s.kind = '%s' THEN -1 ELSE 1 END)", p, Refund)
}

// Signed renders amount as it counts toward what a contact has paid: the
// kind's sign times +amount for an original row and -amount for a reversal
// row. p is the payments table alias; amount is a column reference such as
// "pa.amount" or "p.amount".
func Signed(p, amount string) string {
	mustMatch(alias, p)
	mustMatch(column, amount)
	return fmt.Sprintf("(%s * CASE WHEN %s.reverses_payment_id IS NULL THEN %s ELSE -%s END)",
		KindSign(p), p, amount, amount)
}

// mustMatch panics on a fragment outside the grammar: callers pass constants,
// so a mismatch is a programming error caught by the first test that renders
// the query.
func mustMatch(re *regexp.Regexp, s string) {
	if !re.MatchString(s) {
		panic(fmt.Sprintf("ledgersign: %q is not a plain SQL identifier", s))
	}
}
