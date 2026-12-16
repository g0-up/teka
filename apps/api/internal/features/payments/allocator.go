package payments

import (
	"sort"
	"time"

	"github.com/google/uuid"
)

// Candidate is one invoice eligible to receive a slice of a payment — the
// Repository.CandidateInvoices projection Allocate consumes. It carries no
// behaviour of its own so the allocator stays a pure function over plain
// data.
type Candidate struct {
	InvoiceID uuid.UUID
	// PeriodStart is the invoice's billing period start date — the primary
	// D8 ordering key (older periods are older debt).
	PeriodStart time.Time
	// EarliestClassStart is the earliest class start date among the
	// invoice's lines, or nil when the invoice has no lines (an
	// adjustment-only invoice). nil sorts last within a period.
	EarliestClassStart *time.Time
	TotalDue           int64
	PaidAmount         int64
	// PeriodKind is the invoice's billing period kind: teacher_month or
	// class_cycle. The allocator ignores it; a chosen invoice's check reads
	// it to keep cycle money from callers outside the cycle gate.
	PeriodKind string
}

// Allocation is one invoice's slice of a payment.
type Allocation struct {
	InvoiceID uuid.UUID
	Amount    int64
}

// Allocate distributes amount across candidates per D8 in one FIFO pass:
// the oldest debt first, ties broken by earlier class start date then
// invoice id. Each invoice carries only its own period's debt, so there is
// no separate carried-balance portion to settle ahead of the rest. It
// returns the allocations plus whatever could not be placed. Pure: no id
// generation, no clock reads, no errors — callers own persistence and
// validation.
//
// Ordering:
//  1. PeriodStart ascending — older periods are older debt.
//  2. EarliestClassStart ascending, nil last.
//  3. InvoiceID ascending — reproducible output.
//
// Each candidate takes min(remaining, outstanding), where
// outstanding = TotalDue - PaidAmount clamped to 0: an invoice already paid
// past its total (a negative adjustment after payment) takes nothing and
// never hands money back into the pass. Each invoice yields at most one
// Allocation — required by uq_payment_allocations
// (docs/schema_design.sql:397).
func Allocate(amount int64, candidates []Candidate) (allocs []Allocation, unallocated int64) {
	ordered := make([]Candidate, len(candidates))
	copy(ordered, candidates)
	sort.SliceStable(ordered, func(i, j int) bool {
		return less(ordered[i], ordered[j])
	})

	allocs = make([]Allocation, 0, len(ordered))
	remaining := amount
	for _, c := range ordered {
		if remaining <= 0 {
			break
		}
		outstanding := max(c.TotalDue-c.PaidAmount, 0)
		take := min(remaining, outstanding)
		if take > 0 {
			allocs = append(allocs, Allocation{InvoiceID: c.InvoiceID, Amount: take})
			remaining -= take
		}
	}
	return allocs, remaining
}

// AllocateWithTarget is Allocate with one chosen invoice settled first: the
// target takes min(amount, its outstanding), and whatever is left follows
// Allocate's order over the other candidates. With a nil target, or one
// that is not among candidates, it is exactly Allocate.
func AllocateWithTarget(amount int64, candidates []Candidate, target *uuid.UUID) (allocs []Allocation, unallocated int64) {
	idx := targetIndex(candidates, target)
	if idx < 0 {
		return Allocate(amount, candidates)
	}
	t := candidates[idx]
	take := min(amount, max(t.TotalDue-t.PaidAmount, 0))
	if take < 0 {
		take = 0
	}
	rest := make([]Candidate, 0, len(candidates)-1)
	rest = append(rest, candidates[:idx]...)
	rest = append(rest, candidates[idx+1:]...)
	tail, unallocated := Allocate(amount-take, rest)

	allocs = make([]Allocation, 0, len(tail)+1)
	if take > 0 {
		allocs = append(allocs, Allocation{InvoiceID: t.InvoiceID, Amount: take})
	}
	return append(allocs, tail...), unallocated
}

// targetIndex is the position of target among candidates, or -1 when
// target is nil or absent.
func targetIndex(candidates []Candidate, target *uuid.UUID) int {
	if target == nil {
		return -1
	}
	for i, c := range candidates {
		if c.InvoiceID == *target {
			return i
		}
	}
	return -1
}

// less implements the D8 comparator: PeriodStart asc, EarliestClassStart asc
// (nil last), InvoiceID asc.
func less(a, b Candidate) bool {
	if !a.PeriodStart.Equal(b.PeriodStart) {
		return a.PeriodStart.Before(b.PeriodStart)
	}
	switch {
	case a.EarliestClassStart == nil && b.EarliestClassStart == nil:
		// fall through to the id tie-break below.
	case a.EarliestClassStart == nil:
		return false
	case b.EarliestClassStart == nil:
		return true
	case !a.EarliestClassStart.Equal(*b.EarliestClassStart):
		return a.EarliestClassStart.Before(*b.EarliestClassStart)
	}
	return a.InvoiceID.String() < b.InvoiceID.String()
}
