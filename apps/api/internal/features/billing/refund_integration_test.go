//go:build integration

package billing_test

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/billing"
	"teka/apps/api/internal/features/collections"
	"teka/apps/api/internal/features/enrollments"
	"teka/apps/api/internal/features/payments"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/events"
	"teka/apps/api/internal/shared/pagination"
	"teka/apps/api/internal/testutil"
)

// refundFixture is the cycle invoice fixture — Lan in Đợt 1 of a daily
// 4-session class that began yesterday, 400000 a cycle — with the refund
// service wired over it and one refund reason in the center catalog.
// Withdrawing today leaves two sessions, a 200000 suggestion.
type refundFixture struct {
	cycleInvoiceFixture
	refunds     *billing.RefundService
	enrollments *enrollments.Service
	catalog     *billing.CatalogService
	reasonID    uuid.UUID
	events      *eventRecorder
	today       string
}

func newRefundFixture(t *testing.T) refundFixture {
	t.Helper()
	fx := newCycleInvoiceFixture(t)
	rec := &eventRecorder{}
	bus := events.NewSync()
	bus.Subscribe("refund-recorder", 0, rec.record)
	enr := enrollments.NewService(enrollments.NewRepository(fx.d.db), nil)
	catalog := billing.NewCatalogService(billing.NewCatalogRepository(fx.d.db))
	reason, err := catalog.Create(context.Background(), fx.owner, billing.CreateCatalogItemRequest{
		Kind: billing.CatalogRefundReason, Name: "Chuyển trường",
	})
	require.NoError(t, err)
	return refundFixture{
		cycleInvoiceFixture: fx,
		refunds:             billing.NewRefundService(fx.d.db, database.NewTxManager(fx.d.db), fx.d.cycles, enr, fx.payments, bus),
		enrollments:         enr,
		catalog:             catalog,
		reasonID:            reason.ID,
		events:              rec,
		today:               day(hcmToday(t)),
	}
}

func (fx refundFixture) issue(t *testing.T) {
	t.Helper()
	_, err := fx.d.cycles.Issue(context.Background(), fx.owner, fx.invoiceID)
	require.NoError(t, err)
}

func (fx refundFixture) pay(t *testing.T, amount int64) uuid.UUID {
	t.Helper()
	paid, err := fx.payments.Record(context.Background(), fx.owner, payments.RecordPaymentRequest{
		ContactID: fx.contactID, Amount: amount, Method: payments.MethodTransfer, ReceivedOn: fx.today,
	})
	require.NoError(t, err)
	return paid.Payment.ID
}

func (fx refundFixture) request(amount int64, note string) billing.CreateRefundRequest {
	req := billing.CreateRefundRequest{EndedOn: fx.today, ReasonItemID: fx.reasonID.String(), Amount: &amount}
	if note != "" {
		req.Note = &note
	}
	return req
}

func (fx refundFixture) refund(t *testing.T, amount int64, note string) *billing.RefundResultResponse {
	t.Helper()
	res, err := fx.refunds.Refund(context.Background(), fx.owner, fx.enrolment, fx.request(amount, note))
	require.NoError(t, err)
	return res
}

func (fx refundFixture) reverse(t *testing.T, paymentID uuid.UUID) {
	t.Helper()
	_, err := fx.payments.Reverse(context.Background(), fx.owner, paymentID, payments.ReverseRequest{Reason: "ghi nhầm khoản chi"})
	require.NoError(t, err)
}

// requireLedger asserts the invoice's paid_amount is exactly the signed
// sum of the allocations onto it — receipts add, refund payouts subtract,
// a reversal cancels the row it reverses — and never below zero, and that
// its total is still its charge plus its live adjustments.
func requireLedger(t *testing.T, db *gorm.DB, invoiceID uuid.UUID, step string) invoiceMoney {
	t.Helper()
	m := storedMoney(t, db, invoiceID)
	var signed int64
	require.NoError(t, db.Raw(`
		SELECT COALESCE(SUM(
		         (CASE WHEN p.kind = 'refund' THEN -1 ELSE 1 END)
		       * (CASE WHEN p.reverses_payment_id IS NULL THEN pa.amount ELSE -pa.amount END)), 0)
		FROM payment_allocations pa
		JOIN payments p ON p.id = pa.payment_id
		WHERE pa.invoice_id = ?`, invoiceID).Scan(&signed).Error)
	require.Equal(t, signed, m.PaidAmount, "%s: paid_amount must be the signed allocation sum (%+v)", step, m)
	require.GreaterOrEqual(t, m.PaidAmount, int64(0), "%s: paid_amount went negative (%+v)", step, m)
	require.Equal(t, m.CurrentCharge+m.AdjustmentTotal, m.TotalDue, "%s: total_due must be current_charge + adjustment_total (%+v)", step, m)
	require.Equal(t, m.LiveSum, m.AdjustmentTotal, "%s: adjustment_total must be the sum of the live rows (%+v)", step, m)
	return m
}

func refundAdjustments(t *testing.T, db *gorm.DB, invoiceID uuid.UUID) (live, reversals int64) {
	t.Helper()
	require.NoError(t, db.Raw(`SELECT COUNT(*) FROM invoice_adjustments
		WHERE invoice_id = ? AND kind = 'refund' AND reverses_adjustment_id IS NULL AND deleted_at IS NULL`, invoiceID).Scan(&live).Error)
	require.NoError(t, db.Raw(`SELECT COUNT(*) FROM invoice_adjustments
		WHERE invoice_id = ? AND kind = 'refund' AND reverses_adjustment_id IS NOT NULL AND deleted_at IS NULL`, invoiceID).Scan(&reversals).Error)
	return live, reversals
}

func enrollmentEndedOn(t *testing.T, db *gorm.DB, enrollmentID uuid.UUID) *string {
	t.Helper()
	var ended *string
	require.NoError(t, db.Raw(`SELECT to_char(ended_on, 'YYYY-MM-DD') FROM enrollments WHERE id = ?`, enrollmentID).Scan(&ended).Error)
	return ended
}

func refundsOf(t *testing.T, recorder *eventRecorder) (recorded []billing.RefundRecorded, payouts []billing.RefundPayoutRecorded, cancelled []billing.RefundCancelled) {
	t.Helper()
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	for _, e := range recorder.got {
		switch ev := e.(type) {
		case billing.RefundRecorded:
			recorded = append(recorded, ev)
		case billing.RefundPayoutRecorded:
			payouts = append(payouts, ev)
		case billing.RefundCancelled:
			cancelled = append(cancelled, ev)
		}
	}
	return recorded, payouts, cancelled
}

// The preview counts the sessions after the withdrawal date and prices them
// at the line's unit price; it writes nothing.
func TestRefundPreviewSuggestsTheSessionsLeft(t *testing.T) {
	t.Parallel()
	fx := newRefundFixture(t)
	ctx := context.Background()
	fx.issue(t)
	fx.pay(t, 400_000)

	p, err := fx.refunds.Preview(ctx, fx.owner, fx.enrolment, billing.RefundPreviewQuery{})
	require.NoError(t, err)
	require.Equal(t, fx.invoiceID, p.InvoiceID)
	require.Equal(t, fx.cycleID, p.CycleID)
	require.Equal(t, 1, p.CycleNo)
	require.Equal(t, fx.today, p.EndedOn, "an open enrollment previews today")
	require.Nil(t, p.EnrollmentEndedOn)
	require.False(t, p.Backdated)
	require.Equal(t, 2, p.RemainingSessions, "yesterday and today are taught")
	require.EqualValues(t, 100_000, p.UnitPrice)
	require.EqualValues(t, 200_000, p.SuggestedAmount)
	require.EqualValues(t, 400_000, p.MaxAmount)
	require.EqualValues(t, 400_000, p.TotalDue)
	require.EqualValues(t, 400_000, p.Paid)
	require.EqualValues(t, 200_000, p.NewTotal)
	require.EqualValues(t, 200_000, p.Payout)

	yesterday := day(hcmToday(t).AddDate(0, 0, -1))
	back, err := fx.refunds.Preview(ctx, fx.owner, fx.enrolment, billing.RefundPreviewQuery{EndedOn: yesterday})
	require.NoError(t, err)
	require.True(t, back.Backdated)
	require.Equal(t, 3, back.RemainingSessions)
	require.EqualValues(t, 300_000, back.SuggestedAmount)

	_, err = fx.refunds.Preview(ctx, fx.owner, fx.enrolment, billing.RefundPreviewQuery{EndedOn: day(hcmToday(t).AddDate(0, 0, -2))})
	requireInvalid(t, err, "ended_on")

	var rows int64
	require.NoError(t, fx.d.db.Raw(`SELECT COUNT(*) FROM refunds`).Scan(&rows).Error)
	require.Zero(t, rows)
	require.Nil(t, enrollmentEndedOn(t, fx.d.db, fx.enrolment))
}

// Paid in full, part paid, unpaid: the refund cuts the invoice by its
// amount and pays back only what the invoice then holds beyond its total.
func TestRefundPaysBackOnlyWhatTheInvoiceHoldsBeyondItsTotal(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		paid       int64
		wantPayout int64
		wantPaid   int64
		wantStatus string
	}{
		{"paid in full", 400_000, 200_000, 200_000, billing.InvoicePaid},
		{"part paid beyond the new total", 300_000, 100_000, 200_000, billing.InvoicePaid},
		{"part paid below the new total", 150_000, 0, 150_000, billing.InvoicePartiallyPaid},
		{"unpaid", 0, 0, 0, billing.InvoiceIssued},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fx := newRefundFixture(t)
			fx.issue(t)
			if c.paid > 0 {
				fx.pay(t, c.paid)
			}

			res := fx.refund(t, 200_000, "")
			require.EqualValues(t, 200_000, res.Invoice.TotalDue)
			require.Equal(t, c.wantPaid, res.Invoice.PaidAmount)
			require.Equal(t, c.wantStatus, res.Invoice.Status)
			require.EqualValues(t, 200_000, res.Refund.Amount)
			require.EqualValues(t, 200_000, res.Refund.SuggestedAmount)
			require.Equal(t, 2, res.Refund.RemainingSessions)
			require.Equal(t, "Chuyển trường", res.Refund.ReasonName)
			require.NotNil(t, res.Refund.AdjustmentID)
			if c.wantPayout > 0 {
				require.Equal(t, billing.PayoutLive, res.Refund.PayoutState)
				require.NotNil(t, res.Refund.PayoutPaymentID)
				require.Equal(t, c.wantPayout, *res.Refund.PayoutAmount)
				require.False(t, res.Refund.CanCancel, "a standing payout blocks the cancel")
			} else {
				require.Equal(t, billing.PayoutNone, res.Refund.PayoutState)
				require.Nil(t, res.Refund.PayoutPaymentID)
				require.True(t, res.Refund.CanCancel)
				require.False(t, res.Refund.CanRecordPayout)
			}

			m := requireLedger(t, fx.d.db, fx.invoiceID, "after the refund")
			require.LessOrEqual(t, m.PaidAmount, m.TotalDue, "a refund never leaves the invoice over-collected")
			live, _ := refundAdjustments(t, fx.d.db, fx.invoiceID)
			require.EqualValues(t, 1, live)
			require.Equal(t, fx.today, *enrollmentEndedOn(t, fx.d.db, fx.enrolment), "the refund ends the enrollment")

			recorded, _, _ := refundsOf(t, fx.events)
			require.Len(t, recorded, 1)
			require.Equal(t, res.Refund.ID, recorded[0].RefundID)
			require.Equal(t, fx.enrolment, recorded[0].EnrollmentID)
			require.Equal(t, c.wantPayout, recorded[0].PayoutAmount)
		})
	}
}

// A refund amount other than the suggestion and a withdrawal recorded after
// the fact each need a note; the amount can never exceed the line; a
// reason removed between the preview and the submit is refused. Every
// refusal leaves the invoice and the enrollment untouched.
func TestRefundValidation(t *testing.T) {
	t.Parallel()
	fx := newRefundFixture(t)
	ctx := context.Background()
	fx.issue(t)
	fx.pay(t, 400_000)
	before := storedMoney(t, fx.d.db, fx.invoiceID)
	yesterday := day(hcmToday(t).AddDate(0, 0, -1))

	_, err := fx.refunds.Refund(ctx, fx.owner, fx.enrolment, fx.request(150_000, ""))
	requireInvalid(t, err, "note")

	backdated := fx.request(300_000, "")
	backdated.EndedOn = yesterday
	_, err = fx.refunds.Refund(ctx, fx.owner, fx.enrolment, backdated)
	requireInvalid(t, err, "note")

	_, err = fx.refunds.Refund(ctx, fx.owner, fx.enrolment, fx.request(400_001, "trả thêm"))
	requireInvalid(t, err, "amount")

	_, err = fx.refunds.Refund(ctx, fx.owner, fx.enrolment, fx.request(-1, "âm"))
	requireInvalid(t, err, "amount")

	other := fx.request(200_000, "")
	other.ReasonItemID = uuid.NewString()
	_, err = fx.refunds.Refund(ctx, fx.owner, fx.enrolment, other)
	requireInvalid(t, err, "reason_item_id")

	_, err = fx.refunds.Preview(ctx, fx.owner, fx.enrolment, billing.RefundPreviewQuery{})
	require.NoError(t, err)
	require.NoError(t, fx.catalog.Delete(ctx, fx.owner, fx.reasonID))
	_, err = fx.refunds.Refund(ctx, fx.owner, fx.enrolment, fx.request(200_000, ""))
	requireInvalid(t, err, "reason_item_id")

	require.Equal(t, before, storedMoney(t, fx.d.db, fx.invoiceID))
	require.Nil(t, enrollmentEndedOn(t, fx.d.db, fx.enrolment))

	// A note admits both: an edited amount, back-dated.
	reason, err := fx.catalog.Create(ctx, fx.owner, billing.CreateCatalogItemRequest{Kind: billing.CatalogRefundReason, Name: "Ốm dài ngày"})
	require.NoError(t, err)
	edited := fx.request(250_000, "nghỉ từ hôm qua")
	edited.EndedOn = yesterday
	edited.ReasonItemID = reason.ID.String()
	res, err := fx.refunds.Refund(ctx, fx.owner, fx.enrolment, edited)
	require.NoError(t, err)
	require.EqualValues(t, 300_000, res.Refund.SuggestedAmount)
	require.EqualValues(t, 250_000, res.Refund.Amount)
	require.Equal(t, "nghỉ từ hôm qua", *res.Refund.Note)
	require.EqualValues(t, 150_000, res.Invoice.TotalDue)
	require.Equal(t, yesterday, *enrollmentEndedOn(t, fx.d.db, fx.enrolment))
	requireLedger(t, fx.d.db, fx.invoiceID, "after an edited refund")
}

// A zero refund ends the enrollment and records why without touching money.
func TestZeroRefundEndsTheEnrollmentWithoutMoney(t *testing.T) {
	t.Parallel()
	fx := newRefundFixture(t)
	fx.issue(t)
	fx.pay(t, 400_000)
	before := storedMoney(t, fx.d.db, fx.invoiceID)

	res := fx.refund(t, 0, "gia đình không nhận lại")
	require.Nil(t, res.Refund.AdjustmentID)
	require.Equal(t, billing.PayoutNone, res.Refund.PayoutState)
	require.Equal(t, before, storedMoney(t, fx.d.db, fx.invoiceID))
	require.Equal(t, fx.today, *enrollmentEndedOn(t, fx.d.db, fx.enrolment))
}

// A refund is the center owner's alone: a member holding every billing and
// payment key is refused on every refund route.
func TestRefundIsOwnerOnly(t *testing.T) {
	t.Parallel()
	fx := newRefundFixture(t)
	ctx := context.Background()
	db := fx.d.db
	for _, key := range []string{
		authctx.PermBillingRead, authctx.PermBillingViewAll, authctx.PermBillingAdjustInvoice,
		authctx.PermBillingVoidInvoice, authctx.PermPaymentsCreate, authctx.PermPaymentsList,
	} {
		grant(t, db, fx.member, fx.owner.CenterID, key)
	}
	member := testutil.ScopeFor(t, db, fx.member)
	require.False(t, member.IsOwner)
	fx.issue(t)
	fx.pay(t, 400_000)

	_, err := fx.refunds.Preview(ctx, member, fx.enrolment, billing.RefundPreviewQuery{})
	requireCode(t, err, apperror.CodeForbidden)
	_, err = fx.refunds.Refund(ctx, member, fx.enrolment, fx.request(200_000, ""))
	requireCode(t, err, apperror.CodeForbidden)

	res := fx.refund(t, 200_000, "")
	fx.reverse(t, *res.Refund.PayoutPaymentID)
	_, err = fx.refunds.RecordPayout(ctx, member, res.Refund.ID)
	requireCode(t, err, apperror.CodeForbidden)
	_, err = fx.refunds.Cancel(ctx, member, res.Refund.ID)
	requireCode(t, err, apperror.CodeForbidden)

	// billing.view_all reads the refund on the invoice, without its actions.
	detail, err := fx.d.billing.InvoiceDetail(ctx, member, fx.invoiceID)
	require.NoError(t, err)
	require.Len(t, detail.Refunds, 1)
	require.False(t, detail.Refunds[0].CanCancel)
	require.False(t, detail.Refunds[0].CanRecordPayout)
}

// A draft is discarded, not refunded; an enrollment without a cycle invoice
// has nothing to refund.
func TestRefundRefusesADraftOrNoInvoice(t *testing.T) {
	t.Parallel()
	fx := newRefundFixture(t)
	ctx := context.Background()

	_, err := fx.refunds.Preview(ctx, fx.owner, fx.enrolment, billing.RefundPreviewQuery{})
	requireCode(t, err, billing.CodeRefundDraftInvoice)
	var detailed *billing.DetailedError
	require.ErrorAs(t, err, &detailed)
	require.Equal(t, billing.RefundDraftDetails{InvoiceID: fx.invoiceID}, detailed.Details)
	require.Equal(t, http.StatusConflict, apperror.From(err).Status)
	_, err = fx.refunds.Refund(ctx, fx.owner, fx.enrolment, fx.request(200_000, ""))
	requireCode(t, err, billing.CodeRefundDraftInvoice)

	require.NoError(t, fx.d.cycles.DiscardInvoice(ctx, fx.owner, fx.invoiceID))
	_, err = fx.refunds.Preview(ctx, fx.owner, fx.enrolment, billing.RefundPreviewQuery{})
	requireCode(t, err, billing.CodeRefundNoInvoice)

	_, err = fx.refunds.Preview(ctx, fx.owner, uuid.New(), billing.RefundPreviewQuery{})
	requireCode(t, err, apperror.CodeNotFound)
}

// The same enrollment cannot be refunded twice on one invoice, sequentially
// or concurrently: exactly one of two racing refunds wins, the other is 409.
func TestRefundTwiceConflicts(t *testing.T) {
	t.Parallel()
	t.Run("sequentially", func(t *testing.T) {
		t.Parallel()
		fx := newRefundFixture(t)
		fx.issue(t)
		fx.pay(t, 400_000)
		fx.refund(t, 200_000, "")
		_, err := fx.refunds.Refund(context.Background(), fx.owner, fx.enrolment, fx.request(200_000, ""))
		requireCode(t, err, billing.CodeRefundExists)
		_, err = fx.refunds.Preview(context.Background(), fx.owner, fx.enrolment, billing.RefundPreviewQuery{})
		requireCode(t, err, billing.CodeRefundExists)
	})
	t.Run("concurrently", func(t *testing.T) {
		t.Parallel()
		fx := newRefundFixture(t)
		fx.issue(t)
		fx.pay(t, 400_000)
		const racers = 2
		errs := make([]error, racers)
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i := range racers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_, errs[i] = fx.refunds.Refund(context.Background(), fx.owner, fx.enrolment, fx.request(200_000, ""))
			}()
		}
		close(start)
		wg.Wait()
		var won, conflicted int
		for _, err := range errs {
			switch {
			case err == nil:
				won++
			case apperror.From(err).Status == http.StatusConflict:
				conflicted++
			default:
				t.Fatalf("unexpected error: %v", err)
			}
		}
		require.Equal(t, 1, won)
		require.Equal(t, 1, conflicted)
		var rows int64
		require.NoError(t, fx.d.db.Raw(`SELECT COUNT(*) FROM refunds WHERE invoice_id = ?`, fx.invoiceID).Scan(&rows).Error)
		require.EqualValues(t, 1, rows)
		m := requireLedger(t, fx.d.db, fx.invoiceID, "after the race")
		require.EqualValues(t, 200_000, m.TotalDue)
		require.EqualValues(t, 200_000, m.PaidAmount)
	})
}

// After the payout is reversed the invoice holds the payout again — once —
// and the refund line stays; the payout can be recorded again, and the
// refund cancelled only while no payout stands. A receipt the payout rests
// on cannot be reversed until the payout is.
func TestRefundAfterAPayoutReversal(t *testing.T) {
	t.Parallel()
	fx := newRefundFixture(t)
	ctx := context.Background()
	fx.issue(t)
	receipt := fx.pay(t, 400_000)
	res := fx.refund(t, 200_000, "")
	payout := *res.Refund.PayoutPaymentID

	_, err := fx.payments.Reverse(ctx, fx.owner, receipt, payments.ReverseRequest{Reason: "ghi nhầm khoản thu"})
	requireCode(t, err, payments.CodeRefundPayoutFirst)

	_, err = fx.refunds.Cancel(ctx, fx.owner, res.Refund.ID)
	requireCode(t, err, billing.CodeRefundPayoutLive)
	_, err = fx.refunds.RecordPayout(ctx, fx.owner, res.Refund.ID)
	requireCode(t, err, billing.CodeRefundPayoutLive)

	history, err := fx.payments.InvoicePayments(ctx, fx.owner, fx.invoiceID)
	require.NoError(t, err)
	var payoutRows int
	for _, row := range history {
		if row.Kind == payments.KindRefund {
			payoutRows++
			require.EqualValues(t, -200_000, row.Amount, "the history shows the payout as money out")
			require.Equal(t, payout, row.PaymentID)
		}
	}
	require.Equal(t, 1, payoutRows)

	fx.reverse(t, payout)
	m := requireLedger(t, fx.d.db, fx.invoiceID, "after the payout reversal")
	require.EqualValues(t, 400_000, m.PaidAmount, "the reversal restores the payout once")
	require.EqualValues(t, 200_000, m.TotalDue, "the refund line stays")
	live, reversals := refundAdjustments(t, fx.d.db, fx.invoiceID)
	require.EqualValues(t, 1, live)
	require.Zero(t, reversals)

	detail, err := fx.d.billing.InvoiceDetail(ctx, fx.owner, fx.invoiceID)
	require.NoError(t, err)
	require.Len(t, detail.Refunds, 1)
	require.Equal(t, billing.PayoutReversed, detail.Refunds[0].PayoutState)
	require.True(t, detail.Refunds[0].CanRecordPayout)
	require.True(t, detail.Refunds[0].CanCancel)

	history, err = fx.payments.InvoicePayments(ctx, fx.owner, fx.invoiceID)
	require.NoError(t, err)
	kinds := map[string]int64{}
	for _, row := range history {
		kinds[row.Kind] += row.Amount
	}
	require.EqualValues(t, 400_000, kinds[payments.KindReceipt])
	require.Zero(t, kinds[payments.KindRefund], "the payout and its reversal cancel out")

	again, err := fx.refunds.RecordPayout(ctx, fx.owner, res.Refund.ID)
	require.NoError(t, err)
	require.Equal(t, billing.PayoutLive, again.Refund.PayoutState)
	require.EqualValues(t, 200_000, *again.Refund.PayoutAmount)
	require.NotEqual(t, payout, *again.Refund.PayoutPaymentID)
	require.EqualValues(t, 200_000, again.Invoice.PaidAmount)
	requireLedger(t, fx.d.db, fx.invoiceID, "after the second payout")
	_, payouts, _ := refundsOf(t, fx.events)
	require.Len(t, payouts, 1)

	_, err = fx.refunds.Cancel(ctx, fx.owner, res.Refund.ID)
	requireCode(t, err, billing.CodeRefundPayoutLive)

	fx.reverse(t, *again.Refund.PayoutPaymentID)
	cancelled, err := fx.refunds.Cancel(ctx, fx.owner, res.Refund.ID)
	require.NoError(t, err)
	require.NotNil(t, cancelled.Refund.CancelledAt)
	require.False(t, cancelled.Refund.CanCancel)
	require.EqualValues(t, 400_000, cancelled.Invoice.TotalDue)
	require.EqualValues(t, 400_000, cancelled.Invoice.PaidAmount)
	require.Equal(t, billing.InvoicePaid, cancelled.Invoice.Status)
	m = requireLedger(t, fx.d.db, fx.invoiceID, "after the cancel")
	requireWhole(t, m, "after the cancel")
	live, reversals = refundAdjustments(t, fx.d.db, fx.invoiceID)
	require.EqualValues(t, 1, live)
	require.EqualValues(t, 1, reversals, "the cancel reverses the refund line")
	require.Equal(t, fx.today, *enrollmentEndedOn(t, fx.d.db, fx.enrolment), "the enrollment stays ended")

	_, err = fx.refunds.Cancel(ctx, fx.owner, res.Refund.ID)
	requireCode(t, err, billing.CodeRefundCancelled)
	_, err = fx.refunds.RecordPayout(ctx, fx.owner, res.Refund.ID)
	requireCode(t, err, billing.CodeRefundCancelled)

	// The cancel frees the slot: the ended enrollment can be refunded anew
	// on its own end date.
	p, err := fx.refunds.Preview(ctx, fx.owner, fx.enrolment, billing.RefundPreviewQuery{})
	require.NoError(t, err)
	require.Equal(t, fx.today, p.EndedOn)
	require.Equal(t, fx.today, *p.EnrollmentEndedOn)
	_, _, cancels := refundsOf(t, fx.events)
	require.Len(t, cancels, 1)
}

// With no live payout and nothing over-collected there is nothing to pay out.
func TestRefundPayoutNeedsAnOverCollectedInvoice(t *testing.T) {
	t.Parallel()
	fx := newRefundFixture(t)
	fx.issue(t)
	res := fx.refund(t, 200_000, "")
	_, err := fx.refunds.RecordPayout(context.Background(), fx.owner, res.Refund.ID)
	requireCode(t, err, billing.CodeRefundNotOverCollected)
	_, err = fx.refunds.RecordPayout(context.Background(), fx.owner, uuid.New())
	requireCode(t, err, apperror.CodeNotFound)
}

// Ending an enrollment the plain way writes no money: no refund, no
// adjustment, no payout.
func TestPlainEndWritesNoMoney(t *testing.T) {
	t.Parallel()
	fx := newRefundFixture(t)
	fx.issue(t)
	fx.pay(t, 400_000)
	before := storedMoney(t, fx.d.db, fx.invoiceID)

	_, err := fx.enrollments.End(context.Background(), fx.owner, fx.enrolment, enrollments.EndRequest{EndedOn: fx.today})
	require.NoError(t, err)

	require.Equal(t, before, storedMoney(t, fx.d.db, fx.invoiceID))
	var refunds, payouts int64
	require.NoError(t, fx.d.db.Raw(`SELECT COUNT(*) FROM refunds`).Scan(&refunds).Error)
	require.NoError(t, fx.d.db.Raw(`SELECT COUNT(*) FROM payments WHERE kind = 'refund'`).Scan(&payouts).Error)
	require.Zero(t, refunds)
	require.Zero(t, payouts)
}

// The invoice detail lists the refund and collections owe the reduced
// total.
func TestRefundShowsOnTheInvoiceAndInCollections(t *testing.T) {
	t.Parallel()
	fx := newRefundFixture(t)
	ctx := context.Background()
	fx.issue(t)
	fx.pay(t, 100_000)

	detail, err := fx.d.billing.InvoiceDetail(ctx, fx.owner, fx.invoiceID)
	require.NoError(t, err)
	require.NotNil(t, detail.Refunds)
	require.Empty(t, detail.Refunds)

	res := fx.refund(t, 200_000, "")
	detail, err = fx.d.billing.InvoiceDetail(ctx, fx.owner, fx.invoiceID)
	require.NoError(t, err)
	require.Len(t, detail.Refunds, 1)
	r := detail.Refunds[0]
	require.Equal(t, res.Refund.ID, r.ID)
	require.Equal(t, billing.PayoutNone, r.PayoutState)
	require.True(t, r.CanCancel)
	require.False(t, r.CanRecordPayout)
	require.EqualValues(t, -200_000, detail.Totals.Refunds)
	require.Len(t, detail.Adjustments.Refunds, 1)

	col := collections.NewService(collections.NewRepository(fx.d.db), fx.d.cycles)
	rows, _, err := col.Outstanding(ctx, fx.owner, collections.OutstandingFilter{}, pagination.Params{Page: 1, PerPage: 50})
	require.NoError(t, err)
	var found bool
	for _, row := range rows {
		if row.InvoiceID == fx.invoiceID {
			found = true
			require.EqualValues(t, 200_000, row.TotalDue)
			require.EqualValues(t, 100_000, row.PaidAmount)
			require.EqualValues(t, 100_000, row.Outstanding)
		}
	}
	require.True(t, found, "the refunded invoice still owes")

}

// A voided invoice's money no longer moves: its refund can be neither
// cancelled nor paid out.
func TestRefundOfAVoidedInvoiceIsFrozen(t *testing.T) {
	t.Parallel()
	fx := newRefundFixture(t)
	ctx := context.Background()
	fx.issue(t)
	res := fx.refund(t, 200_000, "")
	_, err := fx.d.billing.VoidInvoice(ctx, fx.owner, fx.invoiceID, "lập nhầm")
	require.NoError(t, err)
	before := storedMoney(t, fx.d.db, fx.invoiceID)

	_, err = fx.refunds.Cancel(ctx, fx.owner, res.Refund.ID)
	requireCode(t, err, billing.CodeRefundInvoiceVoid)
	_, err = fx.refunds.RecordPayout(ctx, fx.owner, res.Refund.ID)
	requireCode(t, err, billing.CodeRefundInvoiceVoid)

	require.Equal(t, before, storedMoney(t, fx.d.db, fx.invoiceID))
}

// The refund's note stays on the refund: payment lists are read by people
// who may not read cycle money.
func TestRefundNoteStaysOffThePayout(t *testing.T) {
	t.Parallel()
	fx := newRefundFixture(t)
	fx.issue(t)
	fx.pay(t, 400_000)
	res := fx.refund(t, 200_000, "nghỉ vì chuyển nhà")
	require.NotNil(t, res.Refund.Note)

	var payouts, noted int64
	require.NoError(t, fx.d.db.Raw(`SELECT COUNT(*) FROM payments WHERE kind = 'refund'`).Scan(&payouts).Error)
	require.NoError(t, fx.d.db.Raw(`SELECT COUNT(*) FROM payments WHERE kind = 'refund' AND note IS NOT NULL`).Scan(&noted).Error)
	require.EqualValues(t, 1, payouts)
	require.Zero(t, noted)
}
