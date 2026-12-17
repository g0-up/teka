//go:build integration

package payments_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"teka/apps/api/internal/features/payments"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/testutil"
)

// refundLedger is one fully paid 300 000 invoice whose charge was then cut by
// a 100 000 refund, with the 100 000 payout written the way a refund writes
// it: a kind = 'refund' payment allocated to the refunded invoice.
type refundLedger struct {
	db        *gorm.DB
	svc       *payments.Service
	centerID  uuid.UUID
	teacherID uuid.UUID
	contactID uuid.UUID
	invoiceID uuid.UUID
	receiptID uuid.UUID
	payoutID  uuid.UUID
}

func newRefundLedger(t *testing.T) refundLedger {
	t.Helper()
	paymentsSvc, billingSvc, db := newIntegrationDeps(t)
	ctx := context.Background()
	_, teacher := testutil.Teacher(t, db)
	contact := testutil.Contact(t, db, teacher.ID)
	studentID := seedStudentWithSessions(t, db, teacher.ID, contact.ID, "R", date("2026-01-01"), 3)
	sc := testutil.ScopeFor(t, db, teacher.ID)
	period, err := billingSvc.EnsurePeriod(ctx, sc, 2026, 1)
	require.NoError(t, err)
	_, err = billingSvc.Close(ctx, sc, period.ID)
	require.NoError(t, err)
	inv := getInvoice(t, db, teacher.ID, studentID)
	require.EqualValues(t, 300_000, inv.TotalDue)

	receipt, err := paymentsSvc.Record(ctx, sc, payments.RecordPaymentRequest{
		ContactID: contact.ID, Amount: 300_000, Method: payments.MethodCash, ReceivedOn: "2026-01-20",
	})
	require.NoError(t, err)

	require.NoError(t, db.Exec(`
		INSERT INTO invoice_adjustments (id, teacher_id, center_id, invoice_id, kind, amount, reason)
		VALUES (?, ?, ?, ?, 'refund', -100000, 'Chuyển nhà')`,
		uuid.New(), inv.TeacherID, inv.CenterID, inv.ID).Error)
	require.NoError(t, db.Exec(`
		UPDATE invoices SET adjustment_total = adjustment_total - 100000, total_due = total_due - 100000
		WHERE id = ?`, inv.ID).Error)

	payoutID := uuid.New()
	require.NoError(t, db.Exec(`
		INSERT INTO payments (id, teacher_id, center_id, contact_id, amount, method, received_on, kind)
		VALUES (?, ?, ?, ?, 100000, 'cash', '2026-01-25', 'refund')`,
		payoutID, inv.TeacherID, inv.CenterID, contact.ID).Error)
	require.NoError(t, db.Exec(`
		INSERT INTO payment_allocations (id, teacher_id, center_id, payment_id, invoice_id, amount, allocated_by)
		VALUES (?, ?, ?, ?, ?, 100000, 'auto')`,
		uuid.New(), inv.TeacherID, inv.CenterID, payoutID, inv.ID).Error)
	require.NoError(t, payments.NewRepository(db).RecalcInvoicePaid(ctx, sc, inv.ID))

	return refundLedger{
		db: db, svc: paymentsSvc, centerID: inv.CenterID, teacherID: teacher.ID,
		contactID: contact.ID, invoiceID: inv.ID, receiptID: receipt.Payment.ID, payoutID: payoutID,
	}
}

func (l refundLedger) invoice(t *testing.T) (totalDue, paid int64, status string) {
	t.Helper()
	var row struct {
		TotalDue   int64
		PaidAmount int64
		Status     string
	}
	require.NoError(t, l.db.Raw(`SELECT total_due, paid_amount, status FROM invoices WHERE id = ?`, l.invoiceID).
		Scan(&row).Error)
	return row.TotalDue, row.PaidAmount, row.Status
}

func (l refundLedger) netReceived(t *testing.T) int64 {
	t.Helper()
	sc := testutil.ScopeFor(t, l.db, l.teacherID)
	got, err := payments.NewRebuildRepository(l.db).NetReceived(context.Background(), sc, l.contactID)
	require.NoError(t, err)
	return got
}

// A live payout takes its amount off what the invoice holds and off what
// the contact has paid: the receipt and the payout together leave exactly
// the reduced charge paid.
func TestRefundPayoutCountsAgainstPaid(t *testing.T) {
	t.Parallel()
	l := newRefundLedger(t)

	total, paid, status := l.invoice(t)
	require.EqualValues(t, 200_000, total)
	require.EqualValues(t, 200_000, paid, "paid = receipt − payout")
	require.Equal(t, "paid", status)
	require.EqualValues(t, 200_000, l.netReceived(t))
	assertLedgerInvariant(t, l.db, l.centerID)
}

// Reversing the payout returns its amount to the invoice once, not twice:
// the reversal row carries the refund kind, so it cancels the payout's
// minus instead of adding a second plus. The refund line stays.
func TestReversingRefundPayoutRestoresPaidOnce(t *testing.T) {
	t.Parallel()
	l := newRefundLedger(t)
	ctx := context.Background()
	sc := testutil.ScopeFor(t, l.db, l.teacherID)

	reversal, err := l.svc.Reverse(ctx, sc, l.payoutID, payments.ReverseRequest{Reason: "chưa chuyển tiền"})
	require.NoError(t, err)

	var kind string
	require.NoError(t, l.db.Raw(`SELECT kind FROM payments WHERE id = ?`, reversal.Payment.ID).Scan(&kind).Error)
	require.Equal(t, payments.KindRefund, kind, "a reversal copies the kind of the row it reverses")

	total, paid, status := l.invoice(t)
	require.EqualValues(t, 200_000, total, "the refund line is untouched")
	require.EqualValues(t, 300_000, paid, "the money is back with the center")
	require.Equal(t, "paid", status)
	require.EqualValues(t, 300_000, l.netReceived(t))
	assertLedgerInvariant(t, l.db, l.centerID)

	var refundLines int64
	require.NoError(t, l.db.Raw(`
		SELECT count(*) FROM invoice_adjustments WHERE invoice_id = ? AND kind = 'refund' AND deleted_at IS NULL`,
		l.invoiceID).Scan(&refundLines).Error)
	require.EqualValues(t, 1, refundLines)
}

// A receipt a live payout rests on cannot be reversed: the invoice would
// hold less than nothing. Reversing the payout first makes it possible.
func TestReceiptReversalUnderLivePayoutConflicts(t *testing.T) {
	t.Parallel()
	l := newRefundLedger(t)
	ctx := context.Background()
	sc := testutil.ScopeFor(t, l.db, l.teacherID)

	_, err := l.svc.Reverse(ctx, sc, l.receiptID, payments.ReverseRequest{Reason: "ghi nhầm"})
	var appErr *payments.DetailedError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 409, appErr.App.Status)
	require.Equal(t, payments.CodeRefundPayoutFirst, appErr.App.Code)
	_, paid, _ := l.invoice(t)
	require.EqualValues(t, 200_000, paid, "nothing was written")

	_, err = l.svc.Reverse(ctx, sc, l.payoutID, payments.ReverseRequest{Reason: "chưa chuyển tiền"})
	require.NoError(t, err)
	_, err = l.svc.Reverse(ctx, sc, l.receiptID, payments.ReverseRequest{Reason: "ghi nhầm"})
	require.NoError(t, err)
	_, paid, status := l.invoice(t)
	require.Zero(t, paid)
	require.Equal(t, "issued", status)
	assertLedgerInvariant(t, l.db, l.centerID)
}

// A refund payout is pinned to its invoice: it cannot be reallocated or
// auto-allocated.
func TestRefundPayoutCannotBeReallocated(t *testing.T) {
	t.Parallel()
	l := newRefundLedger(t)
	ctx := context.Background()
	sc := testutil.ScopeFor(t, l.db, l.teacherID)

	_, err := l.svc.Reallocate(ctx, sc, l.payoutID, payments.ReallocateRequest{
		Allocations: []payments.ReallocationLine{{InvoiceID: l.invoiceID, Amount: 100_000}},
	})
	var appErr *apperror.AppError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 422, appErr.Status)

	_, err = l.svc.AutoAllocateRemainder(ctx, sc, l.payoutID)
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 409, appErr.Status)
}
