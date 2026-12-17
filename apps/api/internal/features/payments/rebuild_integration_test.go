//go:build integration

package payments_test

import (
	"context"
	"fmt"
	"io/fs"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/billing"
	"teka/apps/api/internal/features/payments"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/id"
	"teka/apps/api/internal/testutil"
	"teka/apps/api/migrations"
)

// carriedLedger lays out a center's books the way the carried-balance model
// left them — an invoice's total_due included the previous period's unpaid
// balance — then runs the real per-period migration over them, so every
// test starts from exactly what production holds after `migrate up`.
type carriedLedger struct {
	t       *testing.T
	db      *gorm.DB
	sc      authctx.Scope
	owner   uuid.UUID
	periods map[int]uuid.UUID
}

// newCarriedLedger starts a database at the latest schema and reverts the
// per-period migration, so the old total_due = opening + current + adjustment
// constraint is back in force while the test seeds.
func newCarriedLedger(t *testing.T) *carriedLedger {
	t.Helper()
	db := testutil.StartPostgres(t)
	execMigrationFile(t, db, "000039_*.down.sql")
	_, owner := testutil.Teacher(t, db)
	return &carriedLedger{
		t:       t,
		db:      db,
		sc:      testutil.ScopeFor(t, db, owner.ID),
		owner:   owner.ID,
		periods: make(map[int]uuid.UUID),
	}
}

func execMigrationFile(t *testing.T, db *gorm.DB, pattern string) {
	t.Helper()
	matches, err := fs.Glob(migrations.FS, pattern)
	require.NoError(t, err)
	require.Len(t, matches, 1, "migration file %s", pattern)
	sql, err := migrations.FS.ReadFile(matches[0])
	require.NoError(t, err)
	require.NoError(t, db.Exec(string(sql)).Error)
}

// migrate applies the per-period migration over the seeded books.
func (l *carriedLedger) migrate() {
	l.t.Helper()
	execMigrationFile(l.t, l.db, "000039_*.up.sql")
}

func (l *carriedLedger) contact() uuid.UUID {
	l.t.Helper()
	return testutil.Contact(l.t, l.db, l.owner).ID
}

func (l *carriedLedger) student(contactID uuid.UUID) uuid.UUID {
	l.t.Helper()
	return testutil.Student(l.t, l.db, l.owner, contactID).ID
}

// period returns the closed 2026 billing period of month, creating it once.
func (l *carriedLedger) period(month int) uuid.UUID {
	l.t.Helper()
	if periodID, ok := l.periods[month]; ok {
		return periodID
	}
	periodID := id.New()
	start := time.Date(2026, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	require.NoError(l.t, l.db.Exec(
		`INSERT INTO billing_periods (id, teacher_id, center_id, year, month, period_start, period_end, status, closed_at)
		 VALUES (?, ?, ?, 2026, ?, ?, ?, 'closed', now())`,
		periodID, l.owner, l.sc.CenterID, month, start, start.AddDate(0, 1, -1)).Error)
	l.periods[month] = periodID
	return periodID
}

// invoice seeds an issued invoice under the old model; settle derives its
// paid amount and status from the allocations later.
func (l *carriedLedger) invoice(studentID, contactID uuid.UUID, month int, opening, current, adjustment int64) uuid.UUID {
	l.t.Helper()
	invoiceID := id.New()
	require.NoError(l.t, l.db.Exec(
		`INSERT INTO invoices (id, teacher_id, center_id, period_id, student_id, contact_id, student_name, contact_name,
		                       opening_balance, current_charge, adjustment_total, total_due, status)
		 VALUES (?, ?, ?, ?, ?, ?, 'Fixture Student', 'Fixture Contact', ?, ?, ?, ?, 'issued')`,
		invoiceID, l.owner, l.sc.CenterID, l.period(month), studentID, contactID,
		opening, current, adjustment, opening+current+adjustment).Error)
	return invoiceID
}

func (l *carriedLedger) voidInvoice(invoiceID uuid.UUID) {
	l.t.Helper()
	require.NoError(l.t, l.db.Exec(
		`UPDATE invoices SET status = 'void', voided_at = now(), void_reason = 'voided by hand' WHERE id = ?`,
		invoiceID).Error)
}

// adjustment records an invoice adjustment row; sourceSession marks one
// made by an attendance correction rather than by hand.
func (l *carriedLedger) adjustment(invoiceID uuid.UUID, amount int64, sourceSession *uuid.UUID) {
	l.t.Helper()
	require.NoError(l.t, l.db.Exec(
		`INSERT INTO invoice_adjustments (id, teacher_id, center_id, invoice_id, amount, reason, source_session_id)
		 VALUES (?, ?, ?, ?, ?, 'fixture adjustment', ?)`,
		id.New(), l.owner, l.sc.CenterID, invoiceID, amount, sourceSession).Error)
}

func (l *carriedLedger) payment(contactID uuid.UUID, amount int64, receivedOn string) uuid.UUID {
	l.t.Helper()
	paymentID := id.New()
	require.NoError(l.t, l.db.Exec(
		`INSERT INTO payments (id, teacher_id, center_id, contact_id, amount, method, received_on)
		 VALUES (?, ?, ?, ?, ?, 'cash', ?)`,
		paymentID, l.owner, l.sc.CenterID, contactID, amount, receivedOn).Error)
	return paymentID
}

// reversal records the counter-entry of paymentID and marks it reversed;
// the caller lays out the reversal's own allocations.
func (l *carriedLedger) reversal(paymentID uuid.UUID) uuid.UUID {
	l.t.Helper()
	reversalID := id.New()
	require.NoError(l.t, l.db.Exec(
		`INSERT INTO payments (id, teacher_id, center_id, contact_id, kind, amount, method, received_on, reverses_payment_id)
		 SELECT ?, teacher_id, center_id, contact_id, kind, amount, method, received_on + 1, id FROM payments WHERE id = ?`,
		reversalID, paymentID).Error)
	require.NoError(l.t, l.db.Exec(`UPDATE payments SET reversed_at = now() WHERE id = ?`, paymentID).Error)
	return reversalID
}

// refundPayout records a refund paid back to the contact; the caller lays
// out its allocation onto the refunded invoice.
func (l *carriedLedger) refundPayout(contactID uuid.UUID, amount int64, receivedOn string) uuid.UUID {
	l.t.Helper()
	paymentID := id.New()
	require.NoError(l.t, l.db.Exec(
		`INSERT INTO payments (id, teacher_id, center_id, contact_id, kind, amount, method, received_on)
		 VALUES (?, ?, ?, ?, 'refund', ?, 'cash', ?)`,
		paymentID, l.owner, l.sc.CenterID, contactID, amount, receivedOn).Error)
	return paymentID
}

// refundLine records the refund adjustment row of invoiceID; the caller
// seeds the invoice's adjustment total to match.
func (l *carriedLedger) refundLine(invoiceID uuid.UUID, amount int64) {
	l.t.Helper()
	require.NoError(l.t, l.db.Exec(
		`INSERT INTO invoice_adjustments (id, teacher_id, center_id, invoice_id, kind, amount, reason)
		 VALUES (?, ?, ?, ?, 'refund', ?, 'Chuyển trường')`,
		id.New(), l.owner, l.sc.CenterID, invoiceID, amount).Error)
}

func (l *carriedLedger) allocate(paymentID, invoiceID uuid.UUID, amount int64, allocatedBy string) {
	l.t.Helper()
	require.NoError(l.t, l.db.Exec(
		`INSERT INTO payment_allocations (id, teacher_id, center_id, payment_id, invoice_id, amount, allocated_by)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id.New(), l.owner, l.sc.CenterID, paymentID, invoiceID, amount, allocatedBy).Error)
}

// settle derives every invoice's paid amount from its allocations, signed
// as the ledger signs them, and its status from the old model's rule, as
// the old write paths left them.
func (l *carriedLedger) settle() {
	l.t.Helper()
	require.NoError(l.t, l.db.Exec(`
		UPDATE invoices i SET
		  paid_amount = COALESCE(x.paid, 0),
		  status = CASE
		      WHEN i.status IN ('void', 'draft') THEN i.status
		      WHEN COALESCE(x.paid, 0) >= i.total_due AND i.total_due > 0 THEN 'paid'
		      WHEN COALESCE(x.paid, 0) > 0 THEN 'partially_paid'
		      ELSE 'issued'
		  END
		FROM invoices base
		LEFT JOIN (
		  SELECT pa.invoice_id,
		         SUM(CASE WHEN p.kind = 'refund' THEN -1 ELSE 1 END
		             * CASE WHEN p.reverses_payment_id IS NULL THEN pa.amount ELSE -pa.amount END) AS paid
		  FROM payment_allocations pa JOIN payments p ON p.id = pa.payment_id
		  GROUP BY pa.invoice_id
		) x ON x.invoice_id = base.id
		WHERE i.id = base.id AND i.center_id = ?`, l.sc.CenterID).Error)
}

// rebuild runs the whole center and returns the summary plus each contact's
// result as the record hook saw it.
func (l *carriedLedger) rebuild(apply bool) (payments.RebuildSummary, map[uuid.UUID]payments.ContactRebuild) {
	l.t.Helper()
	rb := payments.NewRebuilder(payments.NewRebuildRepository(l.db), database.NewTxManager(l.db))
	seen := make(map[uuid.UUID]payments.ContactRebuild)
	summary, err := rb.RebuildCenter(context.Background(), l.sc, apply, func(c payments.ContactRebuild) error {
		seen[c.ContactID] = c
		return nil
	})
	require.NoError(l.t, err)
	return summary, seen
}

type rebuiltInvoice struct {
	TotalDue   int64
	PaidAmount int64
	Status     string
	VoidReason *string
}

func (l *carriedLedger) invoiceState(invoiceID uuid.UUID) rebuiltInvoice {
	l.t.Helper()
	var row rebuiltInvoice
	require.NoError(l.t, l.db.Table("invoices").
		Select("total_due, paid_amount, status, void_reason").
		Where("id = ?", invoiceID).Take(&row).Error)
	return row
}

// split returns paymentID's allocations by invoice.
func (l *carriedLedger) split(paymentID uuid.UUID) map[uuid.UUID]int64 {
	l.t.Helper()
	var rows []struct {
		InvoiceID uuid.UUID
		Amount    int64
	}
	require.NoError(l.t, l.db.Table("payment_allocations").
		Select("invoice_id, amount").Where("payment_id = ?", paymentID).Find(&rows).Error)
	out := make(map[uuid.UUID]int64, len(rows))
	for _, r := range rows {
		out[r.InvoiceID] = r.Amount
	}
	return out
}

// snapshot renders every invoice and allocation row of the center, so a
// test can prove a run wrote nothing at all.
func (l *carriedLedger) snapshot() []string {
	l.t.Helper()
	var invoices []struct {
		ID         uuid.UUID
		TotalDue   int64
		PaidAmount int64
		Status     string
		VoidReason *string
		UpdatedAt  time.Time
	}
	require.NoError(l.t, l.db.Table("invoices").
		Select("id, total_due, paid_amount, status, void_reason, updated_at").
		Where("center_id = ?", l.sc.CenterID).Find(&invoices).Error)
	var allocations []struct {
		ID        uuid.UUID
		PaymentID uuid.UUID
		InvoiceID uuid.UUID
		Amount    int64
	}
	require.NoError(l.t, l.db.Table("payment_allocations").
		Select("id, payment_id, invoice_id, amount").
		Where("center_id = ?", l.sc.CenterID).Find(&allocations).Error)

	var out []string
	for _, inv := range invoices {
		reason := ""
		if inv.VoidReason != nil {
			reason = *inv.VoidReason
		}
		out = append(out, fmt.Sprintf("invoice %s %d %d %s %q %s", inv.ID, inv.TotalDue, inv.PaidAmount, inv.Status, reason, inv.UpdatedAt))
	}
	for _, a := range allocations {
		out = append(out, fmt.Sprintf("allocation %s %s %s %d", a.ID, a.PaymentID, a.InvoiceID, a.Amount))
	}
	sort.Strings(out)
	return out
}

// requireTrueDebt asserts the contact's outstanding, summed without a floor
// as the rest of the app reads a balance, equals its own charges less the
// money it handed over net of reversals and refunds paid back. It suits a contact holding no
// credit.
func (l *carriedLedger) requireTrueDebt(contactID uuid.UUID, want int64) {
	l.t.Helper()
	var row struct {
		Outstanding int64
		Charged     int64
	}
	require.NoError(l.t, l.db.Raw(`
		SELECT COALESCE(SUM(total_due - paid_amount), 0) AS outstanding,
		       COALESCE(SUM(current_charge + adjustment_total), 0) AS charged
		FROM invoices
		WHERE center_id = ? AND contact_id = ? AND status IN ('issued', 'partially_paid', 'paid')`,
		l.sc.CenterID, contactID).Scan(&row).Error)
	var received int64
	require.NoError(l.t, l.db.Raw(`
		SELECT COALESCE(SUM(CASE WHEN kind = 'refund' THEN -1 ELSE 1 END
		                    * CASE WHEN reverses_payment_id IS NULL THEN amount ELSE -amount END), 0)
		FROM payments WHERE center_id = ? AND contact_id = ?`, l.sc.CenterID, contactID).Scan(&received).Error)
	require.EqualValues(l.t, want, row.Outstanding, "outstanding")
	require.EqualValues(l.t, want, row.Charged-received, "true debt")
}

// oldModelPayment is the shape the carried-balance model produced: October
// owes 500k; November carries that 500k plus 1,000k of its own; a 1,000k
// payment went to November.
type oldModelPayment struct {
	contact, oct, nov, payment uuid.UUID
}

func seedOldModelPayment(l *carriedLedger) oldModelPayment {
	l.t.Helper()
	contact := l.contact()
	student := l.student(contact)
	f := oldModelPayment{
		contact: contact,
		oct:     l.invoice(student, contact, 10, 0, 500_000, 0),
		nov:     l.invoice(student, contact, 11, 500_000, 1_000_000, 0),
		payment: l.payment(contact, 1_000_000, "2026-11-10"),
	}
	l.allocate(f.payment, f.nov, 1_000_000, payments.AllocatedAuto)
	return f
}

// carriedOnly is a student whose November invoice only carried October's
// unpaid 500k, and whose 500k payment the old model put on November.
type carriedOnly struct {
	contact, oct, nov, payment uuid.UUID
}

func seedCarriedOnly(l *carriedLedger) carriedOnly {
	l.t.Helper()
	contact := l.contact()
	student := l.student(contact)
	f := carriedOnly{
		contact: contact,
		oct:     l.invoice(student, contact, 10, 0, 500_000, 0),
		nov:     l.invoice(student, contact, 11, 500_000, 0, 0),
		payment: l.payment(contact, 500_000, "2026-11-10"),
	}
	l.allocate(f.payment, f.nov, 500_000, payments.AllocatedAuto)
	return f
}

func TestRebuildMovesAnOldModelPaymentOntoTheOlderInvoiceFirst(t *testing.T) {
	t.Parallel()
	l := newCarriedLedger(t)
	f := seedOldModelPayment(l)
	l.settle()
	l.migrate()

	require.Equal(t, billing.InvoicePaid, l.invoiceState(f.nov).Status, "after the migration November alone looks settled")
	require.Equal(t, billing.InvoiceIssued, l.invoiceState(f.oct).Status)

	summary, seen := l.rebuild(true)

	require.Equal(t, rebuiltInvoice{TotalDue: 500_000, PaidAmount: 500_000, Status: billing.InvoicePaid}, l.invoiceState(f.oct))
	require.Equal(t, rebuiltInvoice{TotalDue: 1_000_000, PaidAmount: 500_000, Status: billing.InvoicePartiallyPaid}, l.invoiceState(f.nov))
	require.Equal(t, map[uuid.UUID]int64{f.oct: 500_000, f.nov: 500_000}, l.split(f.payment))
	l.requireTrueDebt(f.contact, 500_000)
	assertLedgerInvariant(t, l.db, l.sc.CenterID)

	res := seen[f.contact]
	require.Equal(t, payments.RebuildChanged, res.Outcome)
	require.ElementsMatch(t, []payments.AllocationMove{
		{PaymentID: f.payment, InvoiceID: f.oct, From: 0, To: 500_000},
		{PaymentID: f.payment, InvoiceID: f.nov, From: 1_000_000, To: 500_000},
	}, res.Moves)
	require.EqualValues(t, 500_000, res.Outstanding)
	require.EqualValues(t, 500_000, res.TrueDebt)

	require.Equal(t, 1, summary.Contacts)
	require.Equal(t, 1, summary.Changed)
	require.Equal(t, 2, summary.InvoicesChanged)
	require.EqualValues(t, 500_000, summary.MoneyMoved)
	require.Zero(t, summary.CreditForward)
}

func TestRebuildLeavesReversedPaymentsUntouched(t *testing.T) {
	t.Parallel()
	l := newCarriedLedger(t)
	contact := l.contact()
	student := l.student(contact)
	oct := l.invoice(student, contact, 10, 0, 500_000, 0)
	nov := l.invoice(student, contact, 11, 500_000, 1_000_000, 0)
	mistaken := l.payment(contact, 300_000, "2026-11-05")
	l.allocate(mistaken, nov, 300_000, payments.AllocatedAuto)
	counter := l.reversal(mistaken)
	l.allocate(counter, nov, 300_000, payments.AllocatedAuto)
	live := l.payment(contact, 1_000_000, "2026-11-10")
	l.allocate(live, nov, 1_000_000, payments.AllocatedAuto)
	l.settle()
	l.migrate()

	summary, _ := l.rebuild(true)
	require.Equal(t, 1, summary.Changed)

	require.Equal(t, map[uuid.UUID]int64{nov: 300_000}, l.split(mistaken), "a reversed payment keeps its split")
	require.Equal(t, map[uuid.UUID]int64{nov: 300_000}, l.split(counter), "its counter-entry keeps the mirror")
	require.Equal(t, map[uuid.UUID]int64{oct: 500_000, nov: 500_000}, l.split(live))
	require.EqualValues(t, 500_000, l.invoiceState(nov).PaidAmount, "the pair cancels; only the live payment counts")
	l.requireTrueDebt(contact, 500_000)
	assertLedgerInvariant(t, l.db, l.sc.CenterID)
}

func TestRebuildVoidsAnInvoiceThatOnlyCarriedOldDebt(t *testing.T) {
	t.Parallel()
	l := newCarriedLedger(t)
	f := seedCarriedOnly(l)

	// A second family's carried-only invoice still holds a reversed payment
	// and its counter-entry: it is reported, never voided.
	kept := l.contact()
	keptStudent := l.student(kept)
	keptOct := l.invoice(keptStudent, kept, 10, 0, 200_000, 0)
	keptNov := l.invoice(keptStudent, kept, 11, 200_000, 0, 0)
	reversed := l.payment(kept, 200_000, "2026-11-10")
	l.allocate(reversed, keptNov, 200_000, payments.AllocatedAuto)
	l.allocate(l.reversal(reversed), keptNov, 200_000, payments.AllocatedAuto)

	l.settle()
	l.migrate()
	summary, seen := l.rebuild(true)

	voided := l.invoiceState(f.nov)
	require.Equal(t, billing.InvoiceVoid, voided.Status)
	require.NotNil(t, voided.VoidReason)
	require.Equal(t, payments.CarriedOnlyVoidReason, *voided.VoidReason)
	require.Zero(t, voided.PaidAmount)
	require.Equal(t, map[uuid.UUID]int64{f.oct: 500_000}, l.split(f.payment))
	require.Equal(t, billing.InvoicePaid, l.invoiceState(f.oct).Status)
	l.requireTrueDebt(f.contact, 0)
	require.Equal(t, []uuid.UUID{f.nov}, seen[f.contact].Voided)

	require.Equal(t, billing.InvoiceIssued, l.invoiceState(keptNov).Status, "an invoice still holding allocations is left for a person")
	require.Equal(t, []uuid.UUID{keptNov}, seen[kept].CarriedKept)
	require.Equal(t, payments.RebuildUnchanged, seen[kept].Outcome)
	require.Equal(t, billing.InvoiceIssued, l.invoiceState(keptOct).Status)
	l.requireTrueDebt(kept, 200_000)

	require.Equal(t, 1, summary.InvoicesVoided)
	assertLedgerInvariant(t, l.db, l.sc.CenterID)
}

func TestRebuildSkipsAContactWithAHandPickedSplit(t *testing.T) {
	t.Parallel()
	l := newCarriedLedger(t)
	contact := l.contact()
	student := l.student(contact)
	l.invoice(student, contact, 10, 0, 500_000, 0)
	nov := l.invoice(student, contact, 11, 500_000, 1_000_000, 0)
	l.allocate(l.payment(contact, 1_000_000, "2026-11-10"), nov, 1_000_000, payments.AllocatedManual)
	l.settle()
	l.migrate()

	before := l.snapshot()
	summary, seen := l.rebuild(true)

	require.Equal(t, before, l.snapshot(), "a skipped contact is never written")
	require.Equal(t, payments.RebuildSkipped, seen[contact].Outcome)
	require.Equal(t, []string{payments.SkipManualAllocation}, seen[contact].SkipReasons)
	require.Equal(t, 1, summary.Skipped)
	require.Equal(t, 1, summary.SkippedBy[payments.SkipManualAllocation])
}

func TestRebuildSkipsAContactWhoseStudentChangedContact(t *testing.T) {
	t.Parallel()
	l := newCarriedLedger(t)
	before := l.contact()
	after := l.contact()
	student := l.student(before)
	l.invoice(student, before, 10, 0, 500_000, 0)
	nov := l.invoice(student, after, 11, 500_000, 1_000_000, 0)
	l.allocate(l.payment(after, 1_000_000, "2026-11-10"), nov, 1_000_000, payments.AllocatedAuto)
	l.settle()
	l.migrate()

	snap := l.snapshot()
	summary, seen := l.rebuild(true)

	require.Equal(t, snap, l.snapshot())
	require.Equal(t, 1, summary.Contacts, "only the contact whose invoice carried a balance is in scope")
	require.Equal(t, []string{payments.SkipContactChanged}, seen[after].SkipReasons)
	require.Equal(t, 1, summary.SkippedBy[payments.SkipContactChanged])
}

// A balance carried only on a draft or a voided invoice moved no money, so
// its contact is never examined, let alone reported as skipped.
func TestRebuildLeavesContactsWhoseOnlyCarriedBalanceIsDraftOrVoid(t *testing.T) {
	t.Parallel()
	l := newCarriedLedger(t)

	drafted := l.contact()
	student := l.student(drafted)
	l.invoice(student, drafted, 10, 0, 500_000, 0)
	draft := l.invoice(student, drafted, 11, 500_000, 1_000_000, 0)
	require.NoError(t, l.db.Exec(`UPDATE invoices SET status = 'draft' WHERE id = ?`, draft).Error)

	voided := l.contact()
	student = l.student(voided)
	l.invoice(student, voided, 10, 0, 500_000, 0)
	l.voidInvoice(l.invoice(student, voided, 11, 500_000, 1_000_000, 0))

	l.settle()
	l.migrate()
	summary, seen := l.rebuild(true)

	require.Empty(t, seen)
	require.Zero(t, summary.Contacts)
}

func TestRebuildSkipsContactsWhoseDoubleCountWasFixedByHand(t *testing.T) {
	t.Parallel()
	l := newCarriedLedger(t)

	// Fixed by voiding October, whose debt November still carries.
	voidedFix := l.contact()
	student := l.student(voidedFix)
	l.voidInvoice(l.invoice(student, voidedFix, 10, 0, 500_000, 0))
	nov := l.invoice(student, voidedFix, 11, 500_000, 1_000_000, 0)
	l.allocate(l.payment(voidedFix, 1_000_000, "2026-11-10"), nov, 1_000_000, payments.AllocatedAuto)

	// Fixed by a hand-entered -500k on November.
	adjustedFix := l.contact()
	student = l.student(adjustedFix)
	l.invoice(student, adjustedFix, 10, 0, 500_000, 0)
	nov = l.invoice(student, adjustedFix, 11, 500_000, 1_000_000, -500_000)
	l.adjustment(nov, -500_000, nil)
	l.allocate(l.payment(adjustedFix, 1_000_000, "2026-11-10"), nov, 1_000_000, payments.AllocatedAuto)

	// A -500k from an attendance correction is not a hand fix.
	corrected := l.contact()
	student = l.student(corrected)
	oct := l.invoice(student, corrected, 10, 0, 500_000, 0)
	nov = l.invoice(student, corrected, 11, 500_000, 1_000_000, -500_000)
	session := uuid.New()
	l.adjustment(nov, -500_000, &session)
	correctedPayment := l.payment(corrected, 1_000_000, "2026-11-10")
	l.allocate(correctedPayment, nov, 1_000_000, payments.AllocatedAuto)

	l.settle()
	l.migrate()
	summary, seen := l.rebuild(true)

	require.Equal(t, []string{payments.SkipHandFixed}, seen[voidedFix].SkipReasons)
	require.Equal(t, []string{payments.SkipHandFixed}, seen[adjustedFix].SkipReasons)
	require.Equal(t, 2, summary.SkippedBy[payments.SkipHandFixed])

	require.Equal(t, payments.RebuildChanged, seen[corrected].Outcome)
	require.Equal(t, map[uuid.UUID]int64{oct: 500_000, nov: 500_000}, l.split(correctedPayment))
	l.requireTrueDebt(corrected, 0)
}

func TestRebuildSkipsAContactWhoseReversalDoesNotCancel(t *testing.T) {
	t.Parallel()
	l := newCarriedLedger(t)
	contact := l.contact()
	student := l.student(contact)
	oct := l.invoice(student, contact, 10, 0, 500_000, 0)
	nov := l.invoice(student, contact, 11, 500_000, 1_000_000, 0)
	// The counter-entry took its 300k back from November alone, although
	// half of the original had gone to October.
	mistaken := l.payment(contact, 300_000, "2026-11-05")
	l.allocate(mistaken, oct, 150_000, payments.AllocatedAuto)
	l.allocate(mistaken, nov, 150_000, payments.AllocatedAuto)
	l.allocate(l.reversal(mistaken), nov, 300_000, payments.AllocatedAuto)
	l.allocate(l.payment(contact, 1_000_000, "2026-11-10"), nov, 1_000_000, payments.AllocatedAuto)
	l.settle()
	l.migrate()

	snap := l.snapshot()
	summary, seen := l.rebuild(true)

	require.Equal(t, snap, l.snapshot())
	require.Equal(t, []string{payments.SkipReversalMismatch}, seen[contact].SkipReasons)
	require.Equal(t, 1, summary.SkippedBy[payments.SkipReversalMismatch])
}

func TestRebuildNetsAnInvoiceBelowZeroAgainstTheContactsOtherPeriods(t *testing.T) {
	t.Parallel()
	l := newCarriedLedger(t)
	contact := l.contact()
	student := l.student(contact)
	oct := l.invoice(student, contact, 10, 0, 500_000, 0)
	nov := l.invoice(student, contact, 11, 500_000, 1_000_000, 0)
	payment := l.payment(contact, 1_000_000, "2026-11-10")
	l.allocate(payment, nov, 1_000_000, payments.AllocatedAuto)
	// December refunds 400k of missed sessions against 100k of its own
	// charges. The carried 500k kept its total above zero; without it the
	// total is -300k, holding nothing.
	dec := l.invoice(student, contact, 12, 500_000, 100_000, -400_000)
	session := uuid.New()
	l.adjustment(dec, -400_000, &session)
	l.settle()
	l.migrate()

	require.Equal(t, rebuiltInvoice{TotalDue: -300_000, PaidAmount: 0, Status: billing.InvoiceIssued}, l.invoiceState(dec))

	summary, seen := l.rebuild(true)

	res := seen[contact]
	require.Equal(t, payments.RebuildChanged, res.Outcome, "an invoice below zero is not a mismatch")
	require.True(t, res.HasNegativeTotal)
	require.EqualValues(t, 200_000, res.Outstanding)
	require.EqualValues(t, 200_000, res.TrueDebt)
	require.Zero(t, res.Credit)
	require.Equal(t, map[uuid.UUID]int64{oct: 500_000, nov: 500_000}, l.split(payment))
	require.Equal(t, rebuiltInvoice{TotalDue: 500_000, PaidAmount: 500_000, Status: billing.InvoicePaid}, l.invoiceState(oct))
	require.Equal(t, rebuiltInvoice{TotalDue: 1_000_000, PaidAmount: 500_000, Status: billing.InvoicePartiallyPaid}, l.invoiceState(nov))
	require.Equal(t, rebuiltInvoice{TotalDue: -300_000, PaidAmount: 0, Status: billing.InvoiceIssued}, l.invoiceState(dec))
	l.requireTrueDebt(contact, 200_000)
	assertLedgerInvariant(t, l.db, l.sc.CenterID)

	require.Equal(t, 1, summary.Changed)
	require.Zero(t, summary.Mismatched)
	require.Equal(t, 1, summary.NegativeTotal)
}

func TestRebuildRollsBackAContactThatDoesNotComeOutAtItsTrueDebt(t *testing.T) {
	t.Parallel()
	l := newCarriedLedger(t)
	f := seedOldModelPayment(l)
	// Another family's payment sits on October: no replay of this contact's
	// own payments can make its invoices add up to its own money.
	stranger := l.contact()
	l.allocate(l.payment(stranger, 200_000, "2026-10-20"), f.oct, 200_000, payments.AllocatedAuto)
	l.settle()
	l.migrate()

	snap := l.snapshot()
	summary, seen := l.rebuild(true)

	require.Equal(t, snap, l.snapshot(), "a mismatched contact is rolled back")
	require.Equal(t, payments.RebuildMismatch, seen[f.contact].Outcome)
	require.False(t, seen[f.contact].HasNegativeTotal)
	require.Equal(t, 1, summary.Mismatched)
	require.Zero(t, summary.Changed)
	require.Zero(t, summary.NegativeTotal)
}

// misplacingRepo stores every allocation of one payment on a single
// invoice, whatever split it is asked to write.
type misplacingRepo struct {
	payments.RebuildRepository
	onto uuid.UUID
}

func (r misplacingRepo) InsertAllocations(ctx context.Context, rows []payments.PaymentAllocation) error {
	if len(rows) == 0 {
		return r.RebuildRepository.InsertAllocations(ctx, rows)
	}
	merged := rows[0]
	merged.InvoiceID = r.onto
	merged.Amount = 0
	for _, row := range rows {
		merged.Amount += row.Amount
	}
	return r.RebuildRepository.InsertAllocations(ctx, []payments.PaymentAllocation{merged})
}

func TestRebuildRollsBackAContactWhoseStoredSplitIsNotThePlan(t *testing.T) {
	t.Parallel()
	l := newCarriedLedger(t)
	f := seedOldModelPayment(l)
	l.settle()
	l.migrate()

	// All 1.000k landing on November leaves both invoices within their
	// totals and the contact at its true debt, so only reading the split
	// back shows that October was not settled first.
	repo := misplacingRepo{RebuildRepository: payments.NewRebuildRepository(l.db), onto: f.nov}
	rb := payments.NewRebuilder(repo, database.NewTxManager(l.db))
	snap := l.snapshot()
	var seen payments.ContactRebuild
	summary, err := rb.RebuildCenter(context.Background(), l.sc, true, func(c payments.ContactRebuild) error {
		seen = c
		return nil
	})
	require.NoError(t, err)

	require.Equal(t, snap, l.snapshot(), "a contact whose split drifted is rolled back")
	require.Equal(t, payments.RebuildMismatch, seen.Outcome)
	require.Equal(t, seen.TrueDebt+seen.Credit, seen.Outstanding, "the ledger figures alone would have passed")
	require.Equal(t, 1, summary.Mismatched)
	require.Zero(t, summary.Changed)
}

func TestRebuildSecondRunChangesNothing(t *testing.T) {
	t.Parallel()
	l := newCarriedLedger(t)
	seedOldModelPayment(l)
	seedCarriedOnly(l)
	l.settle()
	l.migrate()

	first, _ := l.rebuild(true)
	require.Equal(t, 2, first.Changed)
	require.Equal(t, 1, first.InvoicesVoided)

	snap := l.snapshot()
	second, seen := l.rebuild(true)
	require.Equal(t, snap, l.snapshot())
	// The family whose carried-only invoice was voided has no billed
	// invoice carrying a balance any more, so only the other one is
	// examined again.
	require.Equal(t, 1, second.Contacts)
	require.Equal(t, 1, second.Unchanged)
	require.Zero(t, second.Changed)
	require.Zero(t, second.InvoicesChanged)
	require.Zero(t, second.MoneyMoved)
	require.Zero(t, second.InvoicesVoided)
	for _, res := range seen {
		require.Empty(t, res.Moves)
		require.Empty(t, res.SkipReasons, "the rebuild's own voids never read as a hand fix")
	}
}

func TestRebuildDryRunWritesNothing(t *testing.T) {
	t.Parallel()
	l := newCarriedLedger(t)
	seedOldModelPayment(l)
	seedCarriedOnly(l)
	l.settle()
	l.migrate()

	snap := l.snapshot()
	dry, _ := l.rebuild(false)
	require.Equal(t, snap, l.snapshot(), "a dry run rolls every contact back")

	require.Equal(t, 2, dry.Changed)
	require.Equal(t, 4, dry.InvoicesChanged)
	require.EqualValues(t, 1_000_000, dry.MoneyMoved)
	require.Equal(t, 1, dry.InvoicesVoided)

	applied, _ := l.rebuild(true)
	require.Equal(t, dry, applied, "the dry run reports exactly what --apply then does")
}

// A contact whose old-model split needs fixing also pays class cycles. A
// payment recorded for cycle 2 while cycle 1 is unpaid keeps its money on
// cycle 2 through the rebuild. A payment whose chosen cycle was voided since
// is replayed oldest invoice first and reported. The ledger and the true
// debt hold across monthly and cycle invoices alike.
func TestRebuildKeepsAPaymentOnItsChosenCycle(t *testing.T) {
	t.Parallel()
	l := newCarriedLedger(t)
	f := seedOldModelPayment(l)
	l.settle()
	l.migrate()

	class := testutil.Class(l.t, l.db, l.owner, testutil.WithClassStartDate(date("2026-12-07")),
		testutil.WithClassCycleTuition(4, 7, 1))
	student := testutil.Student(l.t, l.db, l.owner, f.contact)
	enrollment := testutil.Enrollment(l.t, l.db, l.owner, student.ID, class.ID, date("2026-12-07"))
	cycleInvoice := func(no int, start time.Time) uuid.UUID {
		c := testutil.Cycle(l.t, l.db, class.ID, no, date("2026-12-07"),
			testutil.WithCycleSpan(start, start.AddDate(0, 0, 21)),
			testutil.WithCycleTerms(4, 100_000, start.AddDate(0, 0, 7)))
		return testutil.CycleInvoice(l.t, l.db, c, enrollment, billing.InvoiceIssued).ID
	}
	cycle1 := cycleInvoice(1, date("2026-12-07"))
	cycle2 := cycleInvoice(2, date("2027-01-04"))
	cycle3 := cycleInvoice(3, date("2027-02-01"))

	svc := payments.NewService(payments.NewRepository(l.db), database.NewTxManager(l.db), nil)
	ctx := context.Background()
	targeted, err := svc.Record(ctx, l.sc, payments.RecordPaymentRequest{
		ContactID: f.contact, Amount: 400_000, Method: payments.MethodCash, ReceivedOn: "2026-12-20",
		TargetInvoiceID: &cycle2,
	})
	require.NoError(t, err)
	require.Equal(t, map[uuid.UUID]int64{cycle2: 400_000}, l.split(targeted.Payment.ID))

	orphaned, err := svc.Record(ctx, l.sc, payments.RecordPaymentRequest{
		ContactID: f.contact, Amount: 100_000, Method: payments.MethodCash, ReceivedOn: "2026-12-21",
	})
	require.NoError(t, err)
	require.Equal(t, map[uuid.UUID]int64{f.oct: 100_000}, l.split(orphaned.Payment.ID))
	// The payment named cycle 3, which was voided before it took any money.
	require.NoError(t, l.db.Exec(`UPDATE payments SET target_invoice_id = ? WHERE id = ?`,
		cycle3, orphaned.Payment.ID).Error)
	l.voidInvoice(cycle3)

	summary, seen := l.rebuild(true)

	require.Equal(t, map[uuid.UUID]int64{f.oct: 500_000, f.nov: 500_000}, l.split(f.payment))
	require.Equal(t, map[uuid.UUID]int64{cycle2: 400_000}, l.split(targeted.Payment.ID),
		"the payment stays on the cycle it was recorded for while cycle 1 is unpaid")
	require.Equal(t, map[uuid.UUID]int64{f.nov: 100_000}, l.split(orphaned.Payment.ID),
		"a payment whose chosen cycle is void follows the default order")
	require.Equal(t, billing.InvoicePaid, l.invoiceState(cycle2).Status)
	require.Equal(t, billing.InvoiceIssued, l.invoiceState(cycle1).Status)
	l.requireTrueDebt(f.contact, 800_000)
	assertLedgerInvariant(t, l.db, l.sc.CenterID)

	res := seen[f.contact]
	require.Equal(t, payments.RebuildChanged, res.Outcome)
	require.Equal(t, []uuid.UUID{orphaned.Payment.ID}, res.UntargetedPayments)
	require.Equal(t, 1, summary.UntargetedPayments)
	require.Zero(t, summary.Mismatched)

	again, _ := l.rebuild(true)
	require.Zero(t, again.Changed, "a second run finds nothing to move")
	require.Equal(t, 1, again.UntargetedPayments)
}

// A refund payout stays on the invoice it refunded; the receipts are
// replayed around it, and that invoice keeps the money the payout rests on.
func TestRebuildReplaysReceiptsAroundALiveRefundPayout(t *testing.T) {
	t.Parallel()
	l := newCarriedLedger(t)
	contact := l.contact()
	student := l.student(contact)
	oct := l.invoice(student, contact, 10, 0, 300_000, -100_000)
	l.refundLine(oct, -100_000)
	nov := l.invoice(student, contact, 11, 100_000, 200_000, 0)
	receipt := l.payment(contact, 300_000, "2026-10-05")
	l.allocate(receipt, nov, 200_000, payments.AllocatedAuto)
	l.allocate(receipt, oct, 100_000, payments.AllocatedAuto)
	payout := l.refundPayout(contact, 100_000, "2026-10-20")
	l.allocate(payout, oct, 100_000, payments.AllocatedAuto)
	l.settle()
	l.migrate()

	summary, seen := l.rebuild(true)
	require.Equal(t, payments.RebuildChanged, seen[contact].Outcome)
	require.Equal(t, 1, summary.Changed)

	require.Equal(t, map[uuid.UUID]int64{oct: 300_000}, l.split(receipt), "October has room for what its payout handed back")
	require.Equal(t, map[uuid.UUID]int64{oct: 100_000}, l.split(payout), "a refund payout is never moved")
	require.Equal(t, rebuiltInvoice{TotalDue: 200_000, PaidAmount: 200_000, Status: "paid"}, l.invoiceState(oct))
	require.EqualValues(t, 0, l.invoiceState(nov).PaidAmount)
	l.requireTrueDebt(contact, 200_000)
	assertLedgerInvariant(t, l.db, l.sc.CenterID)

	again, _ := l.rebuild(true)
	require.Equal(t, 1, again.Unchanged, "a second run finds the payout's invoice settled")
}

// Once a payout is reversed the money is back with the center: the replay
// fills the refunded invoice to its reduced total and the rest settles the
// next debt.
func TestRebuildAfterARefundPayoutIsReversed(t *testing.T) {
	t.Parallel()
	l := newCarriedLedger(t)
	contact := l.contact()
	student := l.student(contact)
	oct := l.invoice(student, contact, 10, 0, 300_000, -100_000)
	l.refundLine(oct, -100_000)
	nov := l.invoice(student, contact, 11, 100_000, 200_000, 0)
	receipt := l.payment(contact, 300_000, "2026-10-05")
	l.allocate(receipt, oct, 300_000, payments.AllocatedAuto)
	payout := l.refundPayout(contact, 100_000, "2026-10-20")
	l.allocate(payout, oct, 100_000, payments.AllocatedAuto)
	counter := l.reversal(payout)
	l.allocate(counter, oct, 100_000, payments.AllocatedAuto)
	l.settle()
	l.migrate()
	require.EqualValues(t, 300_000, l.invoiceState(oct).PaidAmount, "collected above due is the true state after the reversal")

	_, seen := l.rebuild(true)
	got := seen[contact]
	require.Equal(t, payments.RebuildChanged, got.Outcome)
	require.EqualValues(t, 100_000, got.Outstanding)
	require.EqualValues(t, 100_000, got.TrueDebt)
	require.Zero(t, got.Credit)

	require.Equal(t, map[uuid.UUID]int64{oct: 200_000, nov: 100_000}, l.split(receipt),
		"the money the reversal brought back settles November")
	require.Equal(t, map[uuid.UUID]int64{oct: 100_000}, l.split(payout), "the reversed payout keeps its split")
	require.Equal(t, map[uuid.UUID]int64{oct: 100_000}, l.split(counter), "its counter-entry keeps the mirror")
	require.Equal(t, rebuiltInvoice{TotalDue: 200_000, PaidAmount: 200_000, Status: "paid"}, l.invoiceState(oct))
	l.requireTrueDebt(contact, 100_000)
	assertLedgerInvariant(t, l.db, l.sc.CenterID)
}

// Receipts that the replay sends to an older debt can no longer cover a
// payout where it sits: the contact is left exactly as it was.
func TestRebuildLeavesAPayoutItsReceiptsNoLongerReach(t *testing.T) {
	t.Parallel()
	l := newCarriedLedger(t)
	contact := l.contact()
	student := l.student(contact)
	l.invoice(student, contact, 10, 0, 300_000, 0)
	nov := l.invoice(student, contact, 11, 300_000, 300_000, -100_000)
	l.refundLine(nov, -100_000)
	l.allocate(l.payment(contact, 300_000, "2026-11-05"), nov, 300_000, payments.AllocatedAuto)
	l.allocate(l.refundPayout(contact, 100_000, "2026-11-20"), nov, 100_000, payments.AllocatedAuto)
	l.settle()
	l.migrate()

	snap := l.snapshot()
	summary, seen := l.rebuild(true)
	require.Equal(t, payments.RebuildMismatch, seen[contact].Outcome)
	require.Equal(t, 1, summary.Mismatched)
	require.Equal(t, snap, l.snapshot(), "no paid amount may go below zero")
}

// A refund line is a typed adjustment, not a hand fix of a double count,
// even on an invoice that carried an earlier balance.
func TestRebuildDoesNotReadARefundLineAsAHandFix(t *testing.T) {
	t.Parallel()
	l := newCarriedLedger(t)
	contact := l.contact()
	student := l.student(contact)
	oct := l.invoice(student, contact, 10, 0, 500_000, 0)
	nov := l.invoice(student, contact, 11, 500_000, 1_000_000, -100_000)
	l.refundLine(nov, -100_000)
	payment := l.payment(contact, 1_000_000, "2026-11-10")
	l.allocate(payment, nov, 1_000_000, payments.AllocatedAuto)
	l.settle()
	l.migrate()

	_, seen := l.rebuild(true)
	require.Empty(t, seen[contact].SkipReasons)
	require.Equal(t, payments.RebuildChanged, seen[contact].Outcome)
	require.Equal(t, map[uuid.UUID]int64{oct: 500_000, nov: 500_000}, l.split(payment))
	l.requireTrueDebt(contact, 400_000)
}
