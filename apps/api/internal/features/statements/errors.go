package statements

import (
	"errors"
	"fmt"
)

var (
	// ErrNotFound covers both a missing statement and another teacher's — the
	// caller cannot tell them apart, by design.
	ErrNotFound = errors.New("statement not found")
	// ErrPeriodNotFound covers both a missing billing period and another
	// teacher's, for the period Generate/List validate against.
	ErrPeriodNotFound = errors.New("billing period not found")
	// ErrClassNotFound covers a class that does not exist in the caller's
	// center, is soft-deleted, or that the caller holds no stint on — the
	// class-scoped statement paths hide all three identically.
	ErrClassNotFound = errors.New("class not found")
	// ErrInvoiceNotFound covers an invoice missing from the caller's center.
	ErrInvoiceNotFound = errors.New("invoice not found")
)

// errCycleHidden is a class cycle the caller may not read the money of. It
// is a period-not-found to every caller (errors.Is ErrPeriodNotFound); the
// class-scoped paths tell it apart only to answer it before their class gate.
var errCycleHidden = fmt.Errorf("%w: class cycle outside the caller's reach", ErrPeriodNotFound)
