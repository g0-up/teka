package payments

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/id"
)

// payoutFixture is one contact with one collected invoice the payout can
// draw from.
func payoutFixture(t *testing.T, paid int64) (*Service, *fakeRepository, uuid.UUID, uuid.UUID, uuid.UUID) {
	t.Helper()
	svc, repo := newTestService()
	teacherID := id.New()
	contactID := addContact(repo, teacherID)
	invoiceID := id.New()
	repo.invoices[invoiceID] = &fakeInvoice{ContactID: contactID, TotalDue: 300_000, PaidAmount: paid}
	setInvoiceMeta(repo, invoiceID, contactID, "partial")
	return svc, repo, teacherID, contactID, invoiceID
}

func TestRecordRefundPayoutWritesARefundPaymentAgainstTheInvoice(t *testing.T) {
	svc, repo, teacherID, contactID, invoiceID := payoutFixture(t, 300_000)
	// The invoice's collected money is one receipt the payout hands back.
	receiptID := id.New()
	repo.payments[receiptID] = Payment{ID: receiptID, TeacherID: teacherID, ContactID: contactID, Kind: KindReceipt, Amount: 300_000}
	repo.allocations = append(repo.allocations, PaymentAllocation{ID: id.New(), PaymentID: receiptID, InvoiceID: invoiceID, Amount: 300_000})
	note := "left after two sessions"
	paidOn := mustParseDate("2026-12-17")

	payoutID, err := svc.RecordRefundPayout(context.Background(), scopeFor(teacherID), contactID, invoiceID, 100_000, paidOn, &note)
	require.NoError(t, err)

	payout, ok := repo.payments[payoutID]
	require.True(t, ok, "the payout is written")
	require.Equal(t, KindRefund, payout.Kind)
	require.Equal(t, int64(100_000), payout.Amount, "the payout row stores a positive amount; its kind carries the sign")
	require.Equal(t, MethodOther, payout.Method)
	require.True(t, payout.ReceivedOn.Equal(paidOn))
	require.Equal(t, &note, payout.Note)
	require.Equal(t, &invoiceID, payout.TargetInvoiceID)
	require.Equal(t, teacherID, payout.TeacherID)
	require.NotNil(t, payout.RecordedBy)
	require.Equal(t, teacherID, *payout.RecordedBy)

	var alloc []PaymentAllocation
	for _, a := range repo.allocations {
		if a.PaymentID == payoutID {
			alloc = append(alloc, a)
		}
	}
	require.Len(t, alloc, 1, "the payout is wholly allocated to its invoice")
	require.Equal(t, invoiceID, alloc[0].InvoiceID)
	require.Equal(t, int64(100_000), alloc[0].Amount)
	require.Equal(t, []uuid.UUID{invoiceID}, repo.recalcCalls)
	require.Equal(t, int64(200_000), repo.invoices[invoiceID].PaidAmount, "the payout lowers what the invoice has collected")
}

func TestRecordRefundPayoutRejectsANonPositiveAmount(t *testing.T) {
	for _, amount := range []int64{0, -1} {
		svc, repo, teacherID, contactID, invoiceID := payoutFixture(t, 300_000)
		_, err := svc.RecordRefundPayout(context.Background(), scopeFor(teacherID), contactID, invoiceID, amount, mustParseDate("2026-12-17"), nil)
		appErr := apperror.From(err)
		require.Equal(t, http.StatusUnprocessableEntity, appErr.Status)
		require.NotEmpty(t, appErr.Fields["amount"])
		require.Empty(t, repo.payments)
	}
}

func TestRecordRefundPayoutRefusesMoreThanTheInvoiceCollected(t *testing.T) {
	svc, repo, teacherID, contactID, invoiceID := payoutFixture(t, 50_000)
	_, err := svc.RecordRefundPayout(context.Background(), scopeFor(teacherID), contactID, invoiceID, 50_001, mustParseDate("2026-12-17"), nil)
	require.Equal(t, http.StatusConflict, apperror.From(err).Status)
	require.Empty(t, repo.payments, "paid_amount can never go negative")
	require.Empty(t, repo.allocations)
}

func TestRecordRefundPayoutRefusesAnotherContactsInvoice(t *testing.T) {
	svc, repo, teacherID, _, invoiceID := payoutFixture(t, 300_000)
	other := addContact(repo, teacherID)
	_, err := svc.RecordRefundPayout(context.Background(), scopeFor(teacherID), other, invoiceID, 10_000, mustParseDate("2026-12-17"), nil)
	require.Equal(t, http.StatusNotFound, apperror.From(err).Status)
	require.Empty(t, repo.payments)
}

func TestRecordRefundPayoutRefusesAnUnknownContact(t *testing.T) {
	svc, repo, teacherID, _, invoiceID := payoutFixture(t, 300_000)
	_, err := svc.RecordRefundPayout(context.Background(), scopeFor(teacherID), id.New(), invoiceID, 10_000, mustParseDate("2026-12-17"), nil)
	require.Equal(t, http.StatusNotFound, apperror.From(err).Status)
	require.Empty(t, repo.payments)
}
