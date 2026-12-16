package payments

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestReplayPaymentsSettlesOlderPeriodsFirstAndLeavesTheRestUnallocated(t *testing.T) {
	oct := RebuildInvoice{ID: uuid.New(), PeriodStart: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), TotalDue: 500_000, PaidAmount: 0}
	nov := RebuildInvoice{ID: uuid.New(), PeriodStart: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), TotalDue: 1_000_000, PaidAmount: 1_000_000}
	carried := RebuildInvoice{ID: uuid.New(), PeriodStart: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), OpeningBalance: 200_000}
	first := Payment{ID: uuid.New(), Amount: 700_000}
	second := Payment{ID: uuid.New(), Amount: 1_000_000}

	planned, untargeted := replayPayments([]RebuildInvoice{nov, carried, oct}, []Payment{first, second}, nil)
	require.Empty(t, untargeted)

	require.Equal(t, map[uuid.UUID]int64{oct.ID: 500_000, nov.ID: 200_000}, planned[first.ID],
		"the replay starts from nothing paid, whatever the invoices currently hold")
	require.Equal(t, map[uuid.UUID]int64{nov.ID: 800_000}, planned[second.ID],
		"the 200k nothing can take stays unallocated; a zero-due invoice takes nothing")
}

// A payment recorded for a chosen invoice settles it first on replay too.
// One whose chosen invoice is no longer billed follows the default order
// and is reported.
func TestReplayPaymentsKeepsAChosenInvoiceFirst(t *testing.T) {
	cycle1 := RebuildInvoice{ID: uuid.New(), PeriodStart: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), TotalDue: 600_000}
	cycle2 := RebuildInvoice{ID: uuid.New(), PeriodStart: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), TotalDue: 600_000}
	voided := uuid.New()
	targeted := Payment{ID: uuid.New(), Amount: 600_000, TargetInvoiceID: &cycle2.ID}
	orphaned := Payment{ID: uuid.New(), Amount: 200_000, TargetInvoiceID: &voided}
	plain := Payment{ID: uuid.New(), Amount: 100_000}

	planned, untargeted := replayPayments([]RebuildInvoice{cycle1, cycle2}, []Payment{targeted, orphaned, plain}, nil)

	require.Equal(t, map[uuid.UUID]int64{cycle2.ID: 600_000}, planned[targeted.ID],
		"the chosen invoice takes the money even though an older one is unpaid")
	require.Equal(t, map[uuid.UUID]int64{cycle1.ID: 200_000}, planned[orphaned.ID],
		"a payment whose chosen invoice is gone falls back to the oldest debt")
	require.Equal(t, map[uuid.UUID]int64{cycle1.ID: 100_000}, planned[plain.ID])
	require.Equal(t, []uuid.UUID{orphaned.ID}, untargeted)
}

// A refund payout is kept where it was recorded; the receipts are replayed
// around it, and the refunded invoice has room for the money it handed back.
func TestReplayKeepsRefundPayoutsAndGivesTheirInvoiceRoom(t *testing.T) {
	refunded := RebuildInvoice{ID: uuid.New(), PeriodStart: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), TotalDue: 200_000}
	later := RebuildInvoice{ID: uuid.New(), PeriodStart: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), TotalDue: 300_000}
	receipt := Payment{ID: uuid.New(), Kind: KindReceipt, Amount: 400_000}
	payout := Payment{ID: uuid.New(), Kind: KindRefund, Amount: 100_000}
	stored := []PaymentAllocation{
		{PaymentID: receipt.ID, InvoiceID: refunded.ID, Amount: 300_000},
		{PaymentID: receipt.ID, InvoiceID: later.ID, Amount: 100_000},
		{PaymentID: payout.ID, InvoiceID: refunded.ID, Amount: 100_000},
	}

	receipts, refundedOn := splitRefundPayouts([]Payment{receipt, payout}, stored)
	require.Equal(t, []Payment{receipt}, receipts, "a refund payout is never replayed")
	require.Equal(t, map[uuid.UUID]int64{refunded.ID: 100_000}, refundedOn)

	planned, _ := replayPayments([]RebuildInvoice{refunded, later}, receipts, refundedOn)
	require.Equal(t, map[uuid.UUID]int64{refunded.ID: 300_000, later.ID: 100_000}, planned[receipt.ID],
		"the refunded invoice keeps the money the payout rests on")
	require.False(t, payoutUncovered(planned, refundedOn))
	require.Empty(t, diffSplits(receipts, splitByPayment(stored), planned))
}

// Receipts that no longer reach a payout's invoice would take its paid
// amount below zero; the rebuild must notice before it writes.
func TestPayoutUncoveredWhenReceiptsFallShort(t *testing.T) {
	refunded, other := uuid.New(), uuid.New()
	refundedOn := map[uuid.UUID]int64{refunded: 100_000}

	require.True(t, payoutUncovered(map[uuid.UUID]map[uuid.UUID]int64{uuid.New(): {other: 300_000, refunded: 50_000}}, refundedOn))
	require.True(t, payoutUncovered(map[uuid.UUID]map[uuid.UUID]int64{}, refundedOn))
	require.False(t, payoutUncovered(map[uuid.UUID]map[uuid.UUID]int64{uuid.New(): {refunded: 60_000}, uuid.New(): {refunded: 40_000}}, refundedOn))
}

func TestDiffSplitsListsOnlyChangedSlicesInReplayOrder(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	p1, p2 := Payment{ID: uuid.New()}, Payment{ID: uuid.New()}
	current := map[uuid.UUID]map[uuid.UUID]int64{
		p1.ID: {a: 100},
		p2.ID: {b: 1_000},
	}
	planned := map[uuid.UUID]map[uuid.UUID]int64{
		p1.ID: {a: 100},
		p2.ID: {a: 400, b: 600},
	}

	moves := diffSplits([]Payment{p1, p2}, current, planned)
	require.ElementsMatch(t, []AllocationMove{
		{PaymentID: p2.ID, InvoiceID: a, From: 0, To: 400},
		{PaymentID: p2.ID, InvoiceID: b, From: 1_000, To: 600},
	}, moves)
	require.Empty(t, diffSplits([]Payment{p1, p2}, planned, planned))

	moved, credit := moveTotals(moves)
	require.EqualValues(t, 400, moved)
	require.Zero(t, credit, "moving money between invoices applies no credit")

	moved, credit = moveTotals([]AllocationMove{{From: 0, To: 300}, {From: 500, To: 400}})
	require.EqualValues(t, 300, moved)
	require.EqualValues(t, 200, credit, "money that was unallocated and now settles an invoice is applied credit")
}

func TestLedgerCheckComparesOutstandingWithTrueDebt(t *testing.T) {
	invoices := []RebuildInvoice{
		{CurrentCharge: 500_000, TotalDue: 500_000, PaidAmount: 500_000},
		{CurrentCharge: 1_000_000, AdjustmentTotal: -100_000, TotalDue: 900_000, PaidAmount: 400_000},
	}
	outstanding, trueDebt, credit, overpaid := ledgerCheck(invoices, 900_000)
	require.EqualValues(t, 500_000, outstanding)
	require.EqualValues(t, 500_000, trueDebt)
	require.Zero(t, credit)
	require.False(t, overpaid)

	settled := []RebuildInvoice{
		{CurrentCharge: 500_000, TotalDue: 500_000, PaidAmount: 500_000},
		{CurrentCharge: 1_000_000, AdjustmentTotal: -100_000, TotalDue: 900_000, PaidAmount: 900_000},
	}
	outstanding, trueDebt, credit, overpaid = ledgerCheck(settled, 2_000_000)
	require.Zero(t, outstanding)
	require.EqualValues(t, -600_000, trueDebt, "a contact who paid ahead has a negative true debt")
	require.EqualValues(t, 600_000, credit, "the money no invoice has room for is held as credit")
	require.False(t, overpaid)
	require.Equal(t, outstanding, trueDebt+credit)

	misplaced := []RebuildInvoice{
		{CurrentCharge: 500_000, TotalDue: 500_000, PaidAmount: 0},
		{CurrentCharge: 1_000_000, TotalDue: 1_000_000, PaidAmount: 1_500_000},
	}
	_, _, _, overpaid = ledgerCheck(misplaced, 1_500_000)
	require.True(t, overpaid)

	stranded := []RebuildInvoice{
		{CurrentCharge: 500_000, TotalDue: 500_000, PaidAmount: 0},
	}
	outstanding, trueDebt, credit, overpaid = ledgerCheck(stranded, 300_000)
	require.False(t, overpaid)
	require.NotEqual(t, outstanding, trueDebt+credit, "money left unallocated while an invoice is open must not pass")
}

func TestLedgerCheckNetsAnInvoiceBelowZeroAgainstTheOthers(t *testing.T) {
	// October owes 500k; November's refund outweighs its own charges.
	invoices := []RebuildInvoice{
		{CurrentCharge: 500_000, TotalDue: 500_000, PaidAmount: 300_000},
		{CurrentCharge: 100_000, AdjustmentTotal: -300_000, TotalDue: -200_000, PaidAmount: 0},
	}
	outstanding, trueDebt, credit, overpaid := ledgerCheck(invoices, 300_000)
	require.Zero(t, outstanding)
	require.Zero(t, trueDebt)
	require.Zero(t, credit)
	require.False(t, overpaid, "an invoice below zero holding nothing is not overpaid")

	invoices[1].PaidAmount = 100_000
	invoices[0].PaidAmount = 200_000
	_, _, _, overpaid = ledgerCheck(invoices, 300_000)
	require.True(t, overpaid, "an invoice below zero has no room for money")
}

func TestRebuildSummaryCountsEachOutcome(t *testing.T) {
	var s RebuildSummary
	s.Add(ContactRebuild{Outcome: RebuildChanged, InvoicesChanged: []uuid.UUID{uuid.New(), uuid.New()}, MoneyMoved: 500, CreditApplied: 100, Voided: []uuid.UUID{uuid.New()}})
	s.Add(ContactRebuild{Outcome: RebuildUnchanged})
	s.Add(ContactRebuild{Outcome: RebuildSkipped, SkipReasons: []string{SkipManualAllocation, SkipHandFixed}})
	s.Add(ContactRebuild{Outcome: RebuildMismatch, MoneyMoved: 999, InvoicesChanged: []uuid.UUID{uuid.New()}, HasNegativeTotal: true})

	require.Equal(t, 4, s.Contacts)
	require.Equal(t, 1, s.Changed)
	require.Equal(t, 1, s.Unchanged)
	require.Equal(t, 1, s.Skipped)
	require.Equal(t, 1, s.Mismatched)
	require.Equal(t, map[string]int{SkipManualAllocation: 1, SkipHandFixed: 1}, s.SkippedBy)
	require.Equal(t, 2, s.InvoicesChanged, "a rolled-back mismatch moves nothing")
	require.EqualValues(t, 500, s.MoneyMoved)
	require.Equal(t, 1, s.InvoicesVoided)
	require.Equal(t, 1, s.CreditForward)
	require.Equal(t, 1, s.NegativeTotal, "a contact with an invoice below zero is counted whatever its outcome")

	var total RebuildSummary
	total.Merge(s)
	total.Merge(s)
	require.Equal(t, 8, total.Contacts)
	require.Equal(t, 2, total.SkippedBy[SkipHandFixed])
	require.EqualValues(t, 1_000, total.MoneyMoved)
	require.Equal(t, 2, total.NegativeTotal)
}
