package payments

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/id"
)

// The allocation rebuild realigns money with the per-period debt model.
// Under the old model an invoice also carried the previous period's unpaid
// balance (opening_balance), so a payment could land on the newer invoice
// while the older one still showed as owed. Once every invoice carries only
// its own period's debt, each contact's live payments are replayed through
// Allocate, oldest first, and the stored split is replaced wherever it
// differs from that replay.

// Outcomes of rebuilding one contact.
const (
	// RebuildChanged: allocations were rewritten or a carried-only invoice
	// was voided (or would be, in a dry run).
	RebuildChanged = "changed"
	// RebuildUnchanged: the stored split already matches the replay.
	RebuildUnchanged = "unchanged"
	// RebuildSkipped: a skip condition holds; nothing was written.
	RebuildSkipped = "skipped"
	// RebuildMismatch: the rebuilt ledger did not come out at the contact's
	// true debt, or the stored split read back differs from the planned
	// one, so the contact's transaction was rolled back.
	RebuildMismatch = "mismatch"
)

// Reasons a contact is skipped rather than rebuilt; see rebuildSkipQuery.
const (
	SkipManualAllocation = "manual_allocation"
	SkipContactChanged   = "contact_changed"
	SkipHandFixed        = "hand_fixed"
	SkipReversalMismatch = "reversal_mismatch"
)

// SkipReasons lists every skip reason in report order.
var SkipReasons = []string{SkipManualAllocation, SkipContactChanged, SkipHandFixed, SkipReversalMismatch}

// CarriedOnlyVoidReason is the void_reason stamped on an invoice that only
// ever carried an earlier period's balance.
const CarriedOnlyVoidReason = "carried an earlier period's balance only; that debt stays on its own invoice"

// RebuildInvoice is one billed invoice of a contact as the rebuild sees it.
type RebuildInvoice struct {
	ID                 uuid.UUID
	StudentID          uuid.UUID
	Status             string
	PeriodStart        time.Time
	EarliestClassStart *time.Time
	OpeningBalance     int64
	CurrentCharge      int64
	AdjustmentTotal    int64
	TotalDue           int64
	PaidAmount         int64
	AllocationCount    int64
}

// carriedOnly reports whether the invoice existed only to carry an earlier
// period's balance: it has no charge and no adjustment of its own.
func (inv RebuildInvoice) carriedOnly() bool {
	return inv.OpeningBalance != 0 && inv.CurrentCharge == 0 && inv.AdjustmentTotal == 0
}

// RebuildRepository is the persistence contract of the allocation rebuild.
// Every read and write is keyed on sc's center; payment-owned rows are
// rewritten under the payment's own anchor, as Reallocate does.
type RebuildRepository interface {
	RebuildContacts(ctx context.Context, sc authctx.Scope) ([]uuid.UUID, error)
	LockRebuildInvoices(ctx context.Context, sc authctx.Scope, contactID uuid.UUID) ([]RebuildInvoice, error)
	RebuildSkipReasons(ctx context.Context, sc authctx.Scope, contactID uuid.UUID) ([]string, error)
	LockLivePayments(ctx context.Context, sc authctx.Scope, contactID uuid.UUID) ([]Payment, error)
	LiveAllocations(ctx context.Context, sc authctx.Scope, contactID uuid.UUID) ([]PaymentAllocation, error)
	NetReceived(ctx context.Context, sc authctx.Scope, contactID uuid.UUID) (int64, error)
	VoidCarriedOnlyInvoice(ctx context.Context, sc authctx.Scope, invoiceID uuid.UUID, reason string, at time.Time) (bool, error)
	DeleteAllocations(ctx context.Context, a authctx.Anchor, paymentID uuid.UUID) error
	InsertAllocations(ctx context.Context, rows []PaymentAllocation) error
	RecalcInvoicePaid(ctx context.Context, sc authctx.Scope, invoiceID uuid.UUID) error
}

// AllocationMove is one (payment, invoice) slice whose amount the rebuild
// changes; From or To is 0 when the slice is created or removed.
type AllocationMove struct {
	PaymentID uuid.UUID
	InvoiceID uuid.UUID
	From      int64
	To        int64
}

// ContactRebuild is what rebuilding one contact did, or would do in a dry
// run. It carries ids and amounts only, never a name.
type ContactRebuild struct {
	ContactID   uuid.UUID
	Outcome     string
	SkipReasons []string
	Moves       []AllocationMove
	// InvoicesChanged lists invoices whose paid amount or status changed,
	// voided ones included.
	InvoicesChanged []uuid.UUID
	// MoneyMoved is the money placed somewhere new: the sum of every move's
	// increase.
	MoneyMoved int64
	// CreditApplied is money that sat unallocated before and now settles an
	// invoice — an existing credit carried forward to a later period.
	CreditApplied int64
	Voided        []uuid.UUID
	// CarriedKept lists carried-only invoices that still hold allocations
	// (a reversal pair) and so were left for a person to resolve.
	CarriedKept []uuid.UUID
	// UntargetedPayments lists payments recorded for a chosen invoice that
	// is no longer billed (voided since): the replay placed them in the
	// default order instead.
	UntargetedPayments []uuid.UUID
	// Outstanding (every billed invoice's total less what it holds, summed
	// without a floor, as the rest of the app reads a balance), TrueDebt
	// (charges and adjustments less the money received net of reversals)
	// and Credit (money no invoice has room for) are the contact's figures
	// after the rebuild. Outstanding equals TrueDebt plus Credit unless
	// Outcome is RebuildMismatch.
	Outstanding int64
	TrueDebt    int64
	Credit      int64
	// HasNegativeTotal reports a billed invoice whose total is below zero —
	// a refund larger than the period's own charges, once the carried
	// balance no longer props it up. Such an invoice takes no money and its
	// negative remainder nets against the contact's other periods.
	HasNegativeTotal bool
}

// RebuildSummary totals one center's run.
type RebuildSummary struct {
	Contacts        int
	Changed         int
	Unchanged       int
	Mismatched      int
	Skipped         int
	SkippedBy       map[string]int
	InvoicesChanged int
	MoneyMoved      int64
	InvoicesVoided  int
	CarriedKept     int
	CreditForward   int
	// UntargetedPayments counts payments whose chosen invoice is no longer
	// billed and which the replay placed in the default order.
	UntargetedPayments int
	// NegativeTotal counts contacts holding an invoice whose total is below
	// zero, whatever their outcome.
	NegativeTotal int
}

// Add folds one contact's result into the summary.
func (s *RebuildSummary) Add(c ContactRebuild) {
	if s.SkippedBy == nil {
		s.SkippedBy = make(map[string]int, len(SkipReasons))
	}
	s.Contacts++
	if c.HasNegativeTotal {
		s.NegativeTotal++
	}
	switch c.Outcome {
	case RebuildChanged:
		s.Changed++
	case RebuildUnchanged:
		s.Unchanged++
	case RebuildMismatch:
		s.Mismatched++
	case RebuildSkipped:
		s.Skipped++
		for _, r := range c.SkipReasons {
			s.SkippedBy[r]++
		}
	}
	// A skipped contact was never examined and a mismatched one was rolled
	// back: neither contributes changes.
	if c.Outcome != RebuildChanged && c.Outcome != RebuildUnchanged {
		return
	}
	s.CarriedKept += len(c.CarriedKept)
	s.UntargetedPayments += len(c.UntargetedPayments)
	s.InvoicesChanged += len(c.InvoicesChanged)
	s.MoneyMoved += c.MoneyMoved
	s.InvoicesVoided += len(c.Voided)
	if c.CreditApplied > 0 {
		s.CreditForward++
	}
}

// Merge adds another summary's totals into s.
func (s *RebuildSummary) Merge(o RebuildSummary) {
	if s.SkippedBy == nil {
		s.SkippedBy = make(map[string]int, len(SkipReasons))
	}
	s.Contacts += o.Contacts
	s.Changed += o.Changed
	s.Unchanged += o.Unchanged
	s.Mismatched += o.Mismatched
	s.Skipped += o.Skipped
	for r, n := range o.SkippedBy {
		s.SkippedBy[r] += n
	}
	s.InvoicesChanged += o.InvoicesChanged
	s.MoneyMoved += o.MoneyMoved
	s.InvoicesVoided += o.InvoicesVoided
	s.CarriedKept += o.CarriedKept
	s.UntargetedPayments += o.UntargetedPayments
	s.CreditForward += o.CreditForward
	s.NegativeTotal += o.NegativeTotal
}

// errRebuildRollback ends a contact's transaction without committing: a dry
// run, a skipped or unchanged contact, or a mismatch. RebuildContact
// swallows it.
var errRebuildRollback = errors.New("rebuild: roll back")

// Rebuilder replays contacts' payments against the per-period debt model.
type Rebuilder struct {
	repo RebuildRepository
	tx   database.TxManager
	now  func() time.Time
}

// NewRebuilder builds a Rebuilder.
func NewRebuilder(repo RebuildRepository, tx database.TxManager) *Rebuilder {
	return &Rebuilder{repo: repo, tx: tx, now: time.Now}
}

// RebuildCenter rebuilds every in-scope contact of sc's center, one
// transaction per contact, committing only when apply is set. record, when
// non-nil, sees each contact's result inside its transaction before the
// commit or rollback; an error from it rolls that contact back and stops
// the run. A mismatched contact is rolled back and the run goes on.
func (r *Rebuilder) RebuildCenter(ctx context.Context, sc authctx.Scope, apply bool, record func(ContactRebuild) error) (RebuildSummary, error) {
	summary := RebuildSummary{SkippedBy: make(map[string]int, len(SkipReasons))}
	contactIDs, err := r.repo.RebuildContacts(ctx, sc)
	if err != nil {
		return summary, fmt.Errorf("list contacts: %w", err)
	}
	for _, contactID := range contactIDs {
		res, err := r.RebuildContact(ctx, sc, contactID, apply, record)
		if err != nil {
			return summary, fmt.Errorf("contact %s: %w", contactID, err)
		}
		summary.Add(res)
	}
	return summary, nil
}

// RebuildContact rebuilds one contact in its own transaction; see
// RebuildCenter for apply and record.
func (r *Rebuilder) RebuildContact(ctx context.Context, sc authctx.Scope, contactID uuid.UUID, apply bool, record func(ContactRebuild) error) (ContactRebuild, error) {
	var out ContactRebuild
	err := r.tx.WithinTx(ctx, func(ctx context.Context) error {
		res, err := r.rebuildLocked(ctx, sc, contactID)
		if err != nil {
			return err
		}
		out = res
		if record != nil {
			if err := record(res); err != nil {
				return err
			}
		}
		if !apply || res.Outcome != RebuildChanged {
			return errRebuildRollback
		}
		return nil
	})
	if errors.Is(err, errRebuildRollback) {
		err = nil
	}
	if err != nil {
		return ContactRebuild{}, err
	}
	return out, nil
}

// rebuildLocked does the work of RebuildContact inside its transaction.
func (r *Rebuilder) rebuildLocked(ctx context.Context, sc authctx.Scope, contactID uuid.UUID) (ContactRebuild, error) {
	out := ContactRebuild{ContactID: contactID}

	before, err := r.repo.LockRebuildInvoices(ctx, sc, contactID)
	if err != nil {
		return out, fmt.Errorf("lock invoices: %w", err)
	}
	for _, inv := range before {
		if inv.TotalDue < 0 {
			out.HasNegativeTotal = true
		}
	}
	skips, err := r.repo.RebuildSkipReasons(ctx, sc, contactID)
	if err != nil {
		return out, fmt.Errorf("skip checks: %w", err)
	}
	if len(skips) > 0 {
		out.Outcome = RebuildSkipped
		out.SkipReasons = skips
		return out, nil
	}

	livePayments, err := r.repo.LockLivePayments(ctx, sc, contactID)
	if err != nil {
		return out, fmt.Errorf("lock payments: %w", err)
	}
	stored, err := r.repo.LiveAllocations(ctx, sc, contactID)
	if err != nil {
		return out, fmt.Errorf("read allocations: %w", err)
	}

	// A refund payout is never replayed: it stays on the invoice it refunded,
	// as recorded, and the receipts are replayed around it.
	receipts, refundedOn := splitRefundPayouts(livePayments, stored)
	planned, untargeted := replayPayments(before, receipts, refundedOn)
	out.UntargetedPayments = untargeted
	if payoutUncovered(planned, refundedOn) {
		// The receipts can no longer cover a payout where it sits; writing
		// the plan would take that invoice's paid amount below zero.
		out.Outcome = RebuildMismatch
		return out, nil
	}
	current := splitByPayment(stored)
	out.Moves = diffSplits(receipts, current, planned)
	out.MoneyMoved, out.CreditApplied = moveTotals(out.Moves)

	if err := r.writeMoves(ctx, sc, receipts, planned, out.Moves); err != nil {
		return out, err
	}
	// Read the split back: the ledger check below cannot see money that
	// landed on the wrong one of two invoices with room for it, so the
	// stored rows must be exactly the plan before this contact may commit.
	written, err := r.repo.LiveAllocations(ctx, sc, contactID)
	if err != nil {
		return out, fmt.Errorf("re-read allocations: %w", err)
	}
	splitDrifted := len(diffSplits(receipts, splitByPayment(written), planned)) > 0

	after, err := r.repo.LockRebuildInvoices(ctx, sc, contactID)
	if err != nil {
		return out, fmt.Errorf("re-read invoices: %w", err)
	}
	for _, inv := range after {
		if !inv.carriedOnly() {
			continue
		}
		voided := false
		if inv.AllocationCount == 0 {
			voided, err = r.repo.VoidCarriedOnlyInvoice(ctx, sc, inv.ID, CarriedOnlyVoidReason, r.now())
			if err != nil {
				return out, fmt.Errorf("void invoice %s: %w", inv.ID, err)
			}
		}
		if voided {
			out.Voided = append(out.Voided, inv.ID)
		} else {
			out.CarriedKept = append(out.CarriedKept, inv.ID)
		}
	}
	if len(out.Voided) > 0 {
		if after, err = r.repo.LockRebuildInvoices(ctx, sc, contactID); err != nil {
			return out, fmt.Errorf("re-read invoices: %w", err)
		}
	}
	out.InvoicesChanged = changedInvoices(before, after)

	received, err := r.repo.NetReceived(ctx, sc, contactID)
	if err != nil {
		return out, fmt.Errorf("net received: %w", err)
	}
	var overpaid bool
	out.Outstanding, out.TrueDebt, out.Credit, overpaid = ledgerCheck(after, received)

	switch {
	case splitDrifted || overpaid || out.Outstanding != out.TrueDebt+out.Credit:
		out.Outcome = RebuildMismatch
	case len(out.Moves) > 0 || len(out.Voided) > 0:
		out.Outcome = RebuildChanged
	default:
		out.Outcome = RebuildUnchanged
	}
	return out, nil
}

// writeMoves replaces the split of every payment a move touches, under the
// payment's own anchor, then recomputes every touched invoice in id order.
func (r *Rebuilder) writeMoves(ctx context.Context, sc authctx.Scope, livePayments []Payment, planned map[uuid.UUID]map[uuid.UUID]int64, moves []AllocationMove) error {
	if len(moves) == 0 {
		return nil
	}
	changedPayment := make(map[uuid.UUID]bool, len(moves))
	touched := make(map[uuid.UUID]bool, len(moves))
	for _, m := range moves {
		changedPayment[m.PaymentID] = true
		touched[m.InvoiceID] = true
	}

	for _, p := range livePayments {
		if !changedPayment[p.ID] {
			continue
		}
		anchor := sc.AnchorTo(p.TeacherID)
		if err := r.repo.DeleteAllocations(ctx, anchor, p.ID); err != nil {
			return fmt.Errorf("delete allocations of payment %s: %w", p.ID, err)
		}
		split := planned[p.ID]
		rows := make([]PaymentAllocation, 0, len(split))
		for _, invoiceID := range sortedIDs(split) {
			rows = append(rows, PaymentAllocation{
				ID:          id.New(),
				TeacherID:   anchor.TeacherID,
				CenterID:    anchor.CenterID,
				PaymentID:   p.ID,
				InvoiceID:   invoiceID,
				Amount:      split[invoiceID],
				AllocatedBy: AllocatedAuto,
			})
		}
		if err := r.repo.InsertAllocations(ctx, rows); err != nil {
			return fmt.Errorf("insert allocations of payment %s: %w", p.ID, err)
		}
	}

	for _, invoiceID := range sortedIDs(touched) {
		if err := r.repo.RecalcInvoicePaid(ctx, sc, invoiceID); err != nil {
			return fmt.Errorf("recalc invoice %s: %w", invoiceID, err)
		}
	}
	return nil
}

// splitRefundPayouts separates the live receipts, which the rebuild
// replays, from the live refund payouts, which it keeps where they are; it
// returns how much payout money each invoice carries.
func splitRefundPayouts(livePayments []Payment, stored []PaymentAllocation) (receipts []Payment, refundedOn map[uuid.UUID]int64) {
	payouts := make(map[uuid.UUID]bool)
	receipts = make([]Payment, 0, len(livePayments))
	for _, p := range livePayments {
		if p.Kind == KindRefund {
			payouts[p.ID] = true
			continue
		}
		receipts = append(receipts, p)
	}
	refundedOn = make(map[uuid.UUID]int64)
	for _, a := range stored {
		if payouts[a.PaymentID] {
			refundedOn[a.InvoiceID] += a.Amount
		}
	}
	return receipts, refundedOn
}

// payoutUncovered reports whether the planned receipts on some invoice fall
// short of the refund payouts it carries.
func payoutUncovered(planned map[uuid.UUID]map[uuid.UUID]int64, refundedOn map[uuid.UUID]int64) bool {
	receivedOn := make(map[uuid.UUID]int64, len(refundedOn))
	for _, split := range planned {
		for invoiceID, amount := range split {
			receivedOn[invoiceID] += amount
		}
	}
	for invoiceID, payout := range refundedOn {
		if receivedOn[invoiceID] < payout {
			return true
		}
	}
	return false
}

// replayPayments allocates each receipt in turn, oldest first, against the
// invoices as if nothing had been paid yet, exactly as Record would have
// had every invoice already existed. A payment recorded for a chosen
// invoice settles that invoice first, as Record did; when the invoice is no
// longer billed the payment follows the default order and is returned in
// untargeted. Money no invoice can take stays unallocated, as Record
// leaves it. An invoice that carries a refund payout has room for that
// much more, the money the payout handed back.
func replayPayments(invoices []RebuildInvoice, receipts []Payment, refundedOn map[uuid.UUID]int64) (planned map[uuid.UUID]map[uuid.UUID]int64, untargeted []uuid.UUID) {
	candidates := make([]Candidate, len(invoices))
	for i, inv := range invoices {
		candidates[i] = Candidate{
			InvoiceID:          inv.ID,
			PeriodStart:        inv.PeriodStart,
			EarliestClassStart: inv.EarliestClassStart,
			TotalDue:           inv.TotalDue + refundedOn[inv.ID],
		}
	}
	paidSoFar := make(map[uuid.UUID]int64, len(invoices))
	planned = make(map[uuid.UUID]map[uuid.UUID]int64, len(receipts))
	for _, p := range receipts {
		for i := range candidates {
			candidates[i].PaidAmount = paidSoFar[candidates[i].InvoiceID]
		}
		if p.TargetInvoiceID != nil && targetIndex(candidates, p.TargetInvoiceID) < 0 {
			untargeted = append(untargeted, p.ID)
		}
		allocs, _ := AllocateWithTarget(p.Amount, candidates, p.TargetInvoiceID)
		split := make(map[uuid.UUID]int64, len(allocs))
		for _, a := range allocs {
			split[a.InvoiceID] = a.Amount
			paidSoFar[a.InvoiceID] += a.Amount
		}
		planned[p.ID] = split
	}
	return planned, untargeted
}

// splitByPayment groups stored allocation rows by payment, then invoice.
func splitByPayment(rows []PaymentAllocation) map[uuid.UUID]map[uuid.UUID]int64 {
	out := make(map[uuid.UUID]map[uuid.UUID]int64)
	for _, row := range rows {
		split, ok := out[row.PaymentID]
		if !ok {
			split = make(map[uuid.UUID]int64)
			out[row.PaymentID] = split
		}
		split[row.InvoiceID] += row.Amount
	}
	return out
}

// diffSplits lists every (payment, invoice) slice whose amount differs
// between the stored and the planned split, payments in replay order and
// invoices in id order within each.
func diffSplits(livePayments []Payment, current, planned map[uuid.UUID]map[uuid.UUID]int64) []AllocationMove {
	var moves []AllocationMove
	for _, p := range livePayments {
		was, will := current[p.ID], planned[p.ID]
		invoiceIDs := make(map[uuid.UUID]bool, len(was)+len(will))
		for invoiceID := range was {
			invoiceIDs[invoiceID] = true
		}
		for invoiceID := range will {
			invoiceIDs[invoiceID] = true
		}
		for _, invoiceID := range sortedIDs(invoiceIDs) {
			if was[invoiceID] != will[invoiceID] {
				moves = append(moves, AllocationMove{
					PaymentID: p.ID, InvoiceID: invoiceID, From: was[invoiceID], To: will[invoiceID],
				})
			}
		}
	}
	return moves
}

// moveTotals returns the money placed somewhere new (the sum of every
// increase) and the net growth of what is allocated — money that was an
// unallocated credit and now settles an invoice. A net shrink is reported
// as zero credit applied.
func moveTotals(moves []AllocationMove) (moved, creditApplied int64) {
	var net int64
	for _, m := range moves {
		if m.To > m.From {
			moved += m.To - m.From
		}
		net += m.To - m.From
	}
	return moved, max(net, 0)
}

// changedInvoices lists, in id order, the invoices whose paid amount or
// status differs between the two reads; an invoice missing from after was
// voided.
func changedInvoices(before, after []RebuildInvoice) []uuid.UUID {
	afterByID := make(map[uuid.UUID]RebuildInvoice, len(after))
	for _, inv := range after {
		afterByID[inv.ID] = inv
	}
	var changed []uuid.UUID
	for _, b := range before {
		a, ok := afterByID[b.ID]
		if !ok || a.PaidAmount != b.PaidAmount || a.Status != b.Status {
			changed = append(changed, b.ID)
		}
	}
	return changed
}

// ledgerCheck returns the contact's outstanding (every billed invoice's
// total less what it holds, summed without a floor so an invoice below zero
// nets against the others, as the rest of the app reads a balance), its true
// debt (every billed invoice's own charge and adjustments less the money
// received net of reversals), the credit no invoice has room for, and
// whether any invoice holds money it has no room for. An invoice's room is
// its total floored at zero: one below zero takes nothing, as Allocate
// leaves it.
//
// outstanding == trueDebt + credit holds exactly when every received sum
// sits on some invoice up to the contact's total room, so nothing is lost,
// stranded while a debt is open, or counted twice.
func ledgerCheck(invoices []RebuildInvoice, netReceived int64) (outstanding, trueDebt, credit int64, overpaid bool) {
	var charged, room int64
	for _, inv := range invoices {
		charged += inv.CurrentCharge + inv.AdjustmentTotal
		outstanding += inv.TotalDue - inv.PaidAmount
		room += max(inv.TotalDue, 0)
		if inv.PaidAmount < 0 || inv.PaidAmount > max(inv.TotalDue, 0) {
			overpaid = true
		}
	}
	return outstanding, charged - netReceived, max(netReceived-room, 0), overpaid
}

// sortedIDs returns the map's keys in uuid string order.
func sortedIDs[V any](m map[uuid.UUID]V) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(m))
	for k := range m {
		ids = append(ids, k)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	return ids
}
