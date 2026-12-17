//go:build integration

package billing_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/attendance"
	"teka/apps/api/internal/features/billing"
	"teka/apps/api/internal/features/payments"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/testutil"
)

// invoiceMoney is an invoice's stored figures next to the sum of its live
// adjustment rows.
type invoiceMoney struct {
	CurrentCharge   int64
	AdjustmentTotal int64
	TotalDue        int64
	PaidAmount      int64
	Status          string
	LiveSum         int64
	LiveRows        int64
}

func storedMoney(t *testing.T, db *gorm.DB, invoiceID uuid.UUID) invoiceMoney {
	t.Helper()
	var m invoiceMoney
	require.NoError(t, db.Raw(`
		SELECT i.current_charge, i.adjustment_total, i.total_due, i.paid_amount, i.status,
		       COALESCE(SUM(a.amount), 0) AS live_sum, COUNT(a.id) AS live_rows
		FROM invoices i
		LEFT JOIN invoice_adjustments a ON a.invoice_id = i.id AND a.deleted_at IS NULL
		WHERE i.id = ?
		GROUP BY i.id`, invoiceID).Scan(&m).Error)
	return m
}

// requireWhole asserts total_due = current_charge + adjustment_total, that
// adjustment_total is the sum of the live rows, and that a cycle invoice
// never owes less than zero nor, once issued, less than it has been paid.
func requireWhole(t *testing.T, m invoiceMoney, step string) {
	t.Helper()
	require.Equal(t, m.CurrentCharge+m.AdjustmentTotal, m.TotalDue, "%s: total_due must be current_charge + adjustment_total (%+v)", step, m)
	require.Equal(t, m.LiveSum, m.AdjustmentTotal, "%s: adjustment_total must be the sum of the live rows (%+v)", step, m)
	require.GreaterOrEqual(t, m.TotalDue, int64(0), "%s: total_due went negative (%+v)", step, m)
	if m.Status != billing.InvoiceDraft {
		require.GreaterOrEqual(t, m.TotalDue, m.PaidAmount, "%s: total_due fell below paid (%+v)", step, m)
	}
}

// cycleInvoiceFixture opens Đợt 1 of a 4-session cycle class taught by a
// member, for one student, as the center owner: a 400000 draft invoice.
type cycleInvoiceFixture struct {
	d         cycleDeps
	owner     authctx.Scope
	member    uuid.UUID
	invoiceID uuid.UUID
	contactID uuid.UUID
	cycleID   uuid.UUID
	enrolment uuid.UUID
	payments  *payments.Service
}

func newCycleInvoiceFixture(t *testing.T) cycleInvoiceFixture {
	t.Helper()
	d := newCycleDeps(t)
	_, owner := testutil.Teacher(t, d.db)
	sc := testutil.ScopeFor(t, d.db, owner.ID)
	_, member := testutil.Teacher(t, d.db)
	testutil.JoinCenter(t, d.db, member.ID, sc.CenterID)
	start := hcmToday(t).AddDate(0, 0, -1)
	class, _ := dailyCycleClass(t, d.db, member.ID, start, 4)
	lan := enrol(t, d.db, member.ID, class.ID, "Lan", start)
	opened, err := d.cycles.Open(context.Background(), sc, class.ID, billing.OpenCycleRequest{CycleNo: ptr(1), FirstSession: day(start), EnrollmentIDs: ids(lan)})
	require.NoError(t, err)
	inv := invoiceOf(t, opened.Invoices, lan)
	require.EqualValues(t, 400_000, inv.TotalDue)
	return cycleInvoiceFixture{
		d: d, owner: sc, member: member.ID, invoiceID: inv.ID, contactID: inv.ContactID,
		cycleID: opened.Cycle.ID, enrolment: lan.ID,
		payments: payments.NewService(payments.NewRepository(d.db), database.NewTxManager(d.db), d.billing),
	}
}

// Random add and remove sequences on a class cycle's invoice — through
// draft, issue and part payment — keep the invoice whole after every step,
// and every refusal leaves it untouched.
func TestTypedAdjustmentSequencesKeepTheInvoiceWhole(t *testing.T) {
	t.Parallel()
	for _, seed := range []uint64{1, 7, 42} {
		t.Run(fmt.Sprintf("seed %d", seed), func(t *testing.T) {
			t.Parallel()
			fx := newCycleInvoiceFixture(t)
			ctx := context.Background()
			svc := fx.d.billing
			rng := rand.New(rand.NewPCG(seed, seed*31+1))
			var live []uuid.UUID
			refused := 0

			step := func(i int) {
				before := storedMoney(t, fx.d.db, fx.invoiceID)
				var err error
				var op string
				switch r := rng.IntN(10); {
				case r < 3:
					op = "other_charge"
					var adj *billing.AdjustmentResponse
					adj, _, err = svc.AddTypedAdjustment(ctx, fx.owner, fx.invoiceID, billing.AdjustmentRequest{
						Kind: billing.AdjustmentOtherCharge, Reason: "Phụ phí",
						Quantity: ptr(1 + rng.IntN(3)), UnitAmount: ptr(int64(10_000 * (1 + rng.IntN(10)))),
					})
					if err == nil {
						live = append(live, adj.ID)
					}
				case r < 5:
					op = "discount"
					var adj *billing.AdjustmentResponse
					adj, _, err = svc.AddTypedAdjustment(ctx, fx.owner, fx.invoiceID, billing.AdjustmentRequest{
						Kind: billing.AdjustmentDiscount, Reason: "giảm học phí", Amount: int64(25_000 * (1 + rng.IntN(12))),
					})
					if err == nil {
						live = append(live, adj.ID)
					}
				case r < 7:
					op = "adjustment"
					amount := int64(20_000 * (1 + rng.IntN(10)))
					if rng.IntN(2) == 0 {
						amount = -amount
					}
					var adj *billing.AdjustmentResponse
					adj, _, err = svc.AddTypedAdjustment(ctx, fx.owner, fx.invoiceID, billing.AdjustmentRequest{Amount: amount, Reason: "điều chỉnh"})
					if err == nil {
						live = append(live, adj.ID)
					}
				default:
					if len(live) == 0 {
						return
					}
					op = "remove"
					k := rng.IntN(len(live))
					_, err = svc.RemoveAdjustment(ctx, fx.owner, fx.invoiceID, live[k])
					if err == nil {
						live = append(live[:k], live[k+1:]...)
					}
				}
				after := storedMoney(t, fx.d.db, fx.invoiceID)
				label := fmt.Sprintf("step %d %s", i, op)
				if err != nil {
					code := apperror.From(err).Code
					require.Contains(t, []string{billing.CodeAdjustmentExceedsTotal, apperror.CodeConflict}, code, "%s: %v", label, err)
					require.Equal(t, before, after, "%s: a refused change must leave the invoice untouched", label)
					refused++
				}
				requireWhole(t, after, label)
			}

			for i := range 25 {
				step(i)
			}
			_, err := fx.d.cycles.Issue(ctx, fx.owner, fx.invoiceID)
			require.NoError(t, err)
			requireWhole(t, storedMoney(t, fx.d.db, fx.invoiceID), "issued")

			due := storedMoney(t, fx.d.db, fx.invoiceID).TotalDue
			if due > 1 {
				_, err = fx.payments.Record(ctx, fx.owner, payments.RecordPaymentRequest{
					ContactID: fx.contactID, Amount: due / 2, Method: payments.MethodCash, ReceivedOn: day(hcmToday(t)),
				})
				require.NoError(t, err)
				require.EqualValues(t, due/2, storedMoney(t, fx.d.db, fx.invoiceID).PaidAmount)
			}
			for i := 25; i < 60; i++ {
				step(i)
			}
			t.Logf("seed %d: %d refused of 60, %d live rows at the end", seed, refused, storedMoney(t, fx.d.db, fx.invoiceID).LiveRows)
		})
	}
}

func ptr[T any](v T) *T { return &v }

// On a class cycle's invoice the owner alone adds, removes, voids, issues,
// re-dates or discards: a member holding the matching write key — the
// class's own teacher here — gets 403 on every one of them. Reading the
// invoice, its adjustment trail or its payments is the owner's and
// billing.view_all's; the class teacher gets 404. A cycle id is never a
// teacher month, so the period-by-id reads answer 404 even to the owner.
func TestCycleInvoiceGates(t *testing.T) {
	t.Parallel()
	fx := newCycleInvoiceFixture(t)
	ctx := context.Background()
	db := fx.d.db
	svc := fx.d.billing
	grant(t, db, fx.member, fx.owner.CenterID, authctx.PermBillingRead)
	grant(t, db, fx.member, fx.owner.CenterID, authctx.PermBillingAdjustInvoice)
	grant(t, db, fx.member, fx.owner.CenterID, authctx.PermBillingVoidInvoice)
	grant(t, db, fx.member, fx.owner.CenterID, authctx.PermPaymentsList)
	adjuster := testutil.ScopeFor(t, db, fx.member)
	require.True(t, adjuster.Has(authctx.PermBillingAdjustInvoice))
	require.True(t, adjuster.Has(authctx.PermBillingVoidInvoice))
	require.True(t, adjuster.Has(authctx.PermBillingRead))

	for name, req := range map[string]billing.AdjustmentRequest{
		"no kind":      {Amount: -10_000, Reason: "giảm học phí"},
		"adjustment":   {Kind: billing.AdjustmentPlain, Amount: -10_000, Reason: "giảm học phí"},
		"other_charge": {Kind: billing.AdjustmentOtherCharge, Reason: "Giáo trình", UnitAmount: ptr(int64(50_000))},
		"discount":     {Kind: billing.AdjustmentDiscount, Amount: 10_000, Reason: "anh chị em"},
	} {
		_, _, err := svc.AddTypedAdjustment(ctx, adjuster, fx.invoiceID, req)
		require.Equal(t, apperror.CodeForbidden, apperror.From(err).Code, "%s: %v", name, err)
	}
	charge, _, err := svc.AddTypedAdjustment(ctx, fx.owner, fx.invoiceID, billing.AdjustmentRequest{
		Kind: billing.AdjustmentOtherCharge, Reason: "Giáo trình", UnitAmount: ptr(int64(50_000)),
	})
	require.NoError(t, err)
	_, err = svc.RemoveAdjustment(ctx, adjuster, fx.invoiceID, charge.ID)
	requireCode(t, err, apperror.CodeForbidden)
	require.EqualValues(t, 1, storedMoney(t, db, fx.invoiceID).LiveRows)

	_, err = fx.d.cycles.Issue(ctx, fx.owner, fx.invoiceID)
	require.NoError(t, err)
	_, err = fx.payments.Record(ctx, fx.owner, payments.RecordPaymentRequest{
		ContactID: fx.contactID, Amount: 100_000, Method: payments.MethodTransfer, ReceivedOn: day(hcmToday(t)),
	})
	require.NoError(t, err)

	_, err = svc.InvoiceDetail(ctx, adjuster, fx.invoiceID)
	requireCode(t, err, apperror.CodeNotFound)
	_, err = svc.ListAdjustments(ctx, adjuster, fx.invoiceID)
	requireCode(t, err, apperror.CodeNotFound)
	_, err = fx.payments.InvoicePayments(ctx, adjuster, fx.invoiceID)
	requireCode(t, err, apperror.CodeNotFound)

	_, err = svc.VoidInvoice(ctx, adjuster, fx.invoiceID, "lập nhầm hoá đơn")
	requireCode(t, err, apperror.CodeForbidden)
	_, err = fx.d.cycles.Issue(ctx, adjuster, fx.invoiceID)
	requireCode(t, err, apperror.CodeForbidden)
	_, err = fx.d.cycles.SetDueDate(ctx, adjuster, fx.invoiceID, billing.UpdateDueDateRequest{DueOn: day(hcmToday(t))})
	requireCode(t, err, apperror.CodeForbidden)
	requireCode(t, fx.d.cycles.DiscardInvoice(ctx, adjuster, fx.invoiceID), apperror.CodeForbidden)
	require.Equal(t, billing.InvoicePartiallyPaid, storedMoney(t, db, fx.invoiceID).Status)

	_, err = svc.GetPeriod(ctx, fx.owner, fx.cycleID)
	requireCode(t, err, apperror.CodeNotFound)
	_, err = svc.BlockingSessions(ctx, fx.owner, fx.cycleID)
	requireCode(t, err, apperror.CodeNotFound)

	_, secretary := testutil.Secretary(t, db, fx.owner.CenterID)
	viewer := testutil.ScopeFor(t, db, secretary.ID)
	for _, sc := range []authctx.Scope{viewer, fx.owner} {
		detail, err := svc.InvoiceDetail(ctx, sc, fx.invoiceID)
		require.NoError(t, err)
		require.Equal(t, "Đợt 1", detail.Period.Label)
		require.Equal(t, billing.PeriodKindClassCycle, detail.Period.Kind)
		require.Len(t, detail.Adjustments.OtherCharges, 1)
		require.EqualValues(t, 450_000, detail.Totals.TotalDue)
		require.EqualValues(t, 100_000, detail.Totals.Paid)
		require.EqualValues(t, 350_000, detail.Totals.Outstanding)
		require.Equal(t, sc.IsOwner, detail.CanEdit)
		require.Equal(t, sc.IsOwner, detail.Adjustments.OtherCharges[0].Removable)

		trail, err := svc.ListAdjustments(ctx, sc, fx.invoiceID)
		require.NoError(t, err)
		require.Len(t, trail, 1)
		require.Equal(t, charge.ID, trail[0].ID)

		paid, err := fx.payments.InvoicePayments(ctx, sc, fx.invoiceID)
		require.NoError(t, err)
		require.Len(t, paid, 1)
		require.EqualValues(t, 100_000, paid[0].Amount)
		require.Equal(t, payments.MethodTransfer, paid[0].Method)
		require.NotNil(t, paid[0].RecordedBy)
		require.Equal(t, fx.owner.TeacherID, *paid[0].RecordedBy)
		require.NotNil(t, paid[0].RecordedByName)
		require.False(t, paid[0].IsReversal)
	}
	// The view_all holder reads but never writes.
	_, _, err = svc.AddTypedAdjustment(ctx, viewer, fx.invoiceID, billing.AdjustmentRequest{Amount: -1, Reason: "sửa nhầm"})
	requireCode(t, err, apperror.CodeForbidden)
	_, err = svc.VoidInvoice(ctx, viewer, fx.invoiceID, "lập nhầm hoá đơn")
	requireCode(t, err, apperror.CodeForbidden)

	// The owner passes the gate and meets the invoice's own rule: a paid
	// invoice is not voided until its payment is reversed.
	_, err = svc.VoidInvoice(ctx, fx.owner, fx.invoiceID, "lập nhầm hoá đơn")
	requireCode(t, err, apperror.CodeConflict)
	require.Equal(t, billing.InvoicePartiallyPaid, storedMoney(t, db, fx.invoiceID).Status)

	// Another center sees nothing.
	_, stranger := testutil.Teacher(t, db)
	strangerScope := testutil.ScopeFor(t, db, stranger.ID)
	_, err = svc.InvoiceDetail(ctx, strangerScope, fx.invoiceID)
	requireCode(t, err, apperror.CodeNotFound)
	_, err = svc.ListAdjustments(ctx, strangerScope, fx.invoiceID)
	requireCode(t, err, apperror.CodeNotFound)
	_, err = svc.VoidInvoice(ctx, strangerScope, fx.invoiceID, "lập nhầm hoá đơn")
	requireCode(t, err, apperror.CodeNotFound)
}

// The owner voids an issued, unpaid cycle invoice; the class teacher holding
// billing.void_invoice could not, and the invoice was untouched by the try.
func TestOwnerVoidsAnUnpaidCycleInvoice(t *testing.T) {
	t.Parallel()
	fx := newCycleInvoiceFixture(t)
	ctx := context.Background()
	db := fx.d.db
	grant(t, db, fx.member, fx.owner.CenterID, authctx.PermBillingVoidInvoice)
	_, err := fx.d.cycles.Issue(ctx, fx.owner, fx.invoiceID)
	require.NoError(t, err)

	_, err = fx.d.billing.VoidInvoice(ctx, testutil.ScopeFor(t, db, fx.member), fx.invoiceID, "lập nhầm hoá đơn")
	requireCode(t, err, apperror.CodeForbidden)
	require.Equal(t, billing.InvoiceIssued, storedMoney(t, db, fx.invoiceID).Status)

	voided, err := fx.d.billing.VoidInvoice(ctx, fx.owner, fx.invoiceID, "lập nhầm hoá đơn")
	require.NoError(t, err)
	require.Equal(t, billing.InvoiceVoid, voided.Status)
	require.Equal(t, billing.InvoiceVoid, storedMoney(t, db, fx.invoiceID).Status)
}

// Discarding a draft cycle invoice discards its adjustments with it: a draft
// was never owed, and removing an adjustment from a draft leaves no reversal
// either. The student can be invoiced again from scratch.
func TestDiscardedDraftTakesItsAdjustmentsAndCanBeReAdded(t *testing.T) {
	t.Parallel()
	fx := newCycleInvoiceFixture(t)
	ctx := context.Background()
	db := fx.d.db
	_, _, err := fx.d.billing.AddTypedAdjustment(ctx, fx.owner, fx.invoiceID, billing.AdjustmentRequest{
		Kind: billing.AdjustmentOtherCharge, Reason: "Giáo trình", UnitAmount: ptr(int64(50_000)),
	})
	require.NoError(t, err)
	_, _, err = fx.d.billing.AddTypedAdjustment(ctx, fx.owner, fx.invoiceID, billing.AdjustmentRequest{
		Kind: billing.AdjustmentDiscount, Amount: 20_000, Reason: "anh chị em",
	})
	require.NoError(t, err)
	require.EqualValues(t, 430_000, storedMoney(t, db, fx.invoiceID).TotalDue)

	require.NoError(t, fx.d.cycles.DiscardInvoice(ctx, fx.owner, fx.invoiceID))
	var left int64
	require.NoError(t, db.Unscoped().Model(&billing.InvoiceAdjustment{}).
		Where("invoice_id = ?", fx.invoiceID).Count(&left).Error)
	require.Zero(t, left, "the draft's adjustments go with it")
	requireCode(t, fx.d.cycles.DiscardInvoice(ctx, fx.owner, fx.invoiceID), apperror.CodeNotFound)

	again, created, err := fx.d.cycles.AddInvoice(ctx, fx.owner, fx.cycleID,
		billing.CreateCycleInvoiceRequest{EnrollmentID: fx.enrolment.String()})
	require.NoError(t, err)
	require.True(t, created)
	require.NotEqual(t, fx.invoiceID, again.ID)
	m := storedMoney(t, db, again.ID)
	require.EqualValues(t, 400_000, m.TotalDue)
	require.Zero(t, m.AdjustmentTotal)
	require.Zero(t, m.LiveRows)
	requireWhole(t, m, "re-added")
}

// One reversal per row holds even when the reversal row was soft-deleted
// behind the service's back: a second removal is a 409, never a unique
// index violation surfacing as a 500.
func TestRemovalWhoseReversalWasSoftDeletedIsAConflict(t *testing.T) {
	t.Parallel()
	fx := newCycleInvoiceFixture(t)
	ctx := context.Background()
	db := fx.d.db
	svc := fx.d.billing

	charge, _, err := svc.AddTypedAdjustment(ctx, fx.owner, fx.invoiceID, billing.AdjustmentRequest{
		Kind: billing.AdjustmentOtherCharge, Reason: "Giáo trình", UnitAmount: ptr(int64(50_000)),
	})
	require.NoError(t, err)
	_, err = fx.d.cycles.Issue(ctx, fx.owner, fx.invoiceID)
	require.NoError(t, err)
	out, err := svc.RemoveAdjustment(ctx, fx.owner, fx.invoiceID, charge.ID)
	require.NoError(t, err)
	require.NotNil(t, out.Reversal)
	require.NoError(t, db.Exec(`UPDATE invoice_adjustments SET deleted_at = now() WHERE id = ?`, out.Reversal.ID).Error)
	before := storedMoney(t, db, fx.invoiceID)

	_, err = svc.RemoveAdjustment(ctx, fx.owner, fx.invoiceID, charge.ID)
	requireCode(t, err, billing.CodeAdjustmentNotRemovable)
	require.Equal(t, before, storedMoney(t, db, fx.invoiceID))
}

// Removing from an issued invoice writes one opposite-sign row of the same
// kind, never a second; the payments list shows a reversed payment and its
// negative mirror.
func TestIssuedRemovalReversesOnce(t *testing.T) {
	t.Parallel()
	fx := newCycleInvoiceFixture(t)
	ctx := context.Background()
	db := fx.d.db
	svc := fx.d.billing

	discount, _, err := svc.AddTypedAdjustment(ctx, fx.owner, fx.invoiceID, billing.AdjustmentRequest{
		Kind: billing.AdjustmentDiscount, Amount: 40_000, Reason: "anh chị em",
	})
	require.NoError(t, err)
	_, err = fx.d.cycles.Issue(ctx, fx.owner, fx.invoiceID)
	require.NoError(t, err)

	out, err := svc.RemoveAdjustment(ctx, fx.owner, fx.invoiceID, discount.ID)
	require.NoError(t, err)
	require.Equal(t, billing.RemoveModeReversed, out.Mode)
	require.Equal(t, billing.AdjustmentDiscount, out.Reversal.Kind)
	require.EqualValues(t, 40_000, out.Reversal.Amount)
	require.Equal(t, discount.ID, *out.Reversal.ReversesAdjustmentID)
	require.EqualValues(t, 400_000, out.Invoice.TotalDue)
	m := storedMoney(t, db, fx.invoiceID)
	requireWhole(t, m, "reversed")
	require.EqualValues(t, 2, m.LiveRows)

	_, err = svc.RemoveAdjustment(ctx, fx.owner, fx.invoiceID, discount.ID)
	requireCode(t, err, billing.CodeAdjustmentNotRemovable)
	_, err = svc.RemoveAdjustment(ctx, fx.owner, fx.invoiceID, out.Reversal.ID)
	requireCode(t, err, billing.CodeAdjustmentNotRemovable)

	// The database refuses a second reversal of the same row outright.
	err = db.Exec(`INSERT INTO invoice_adjustments (id, teacher_id, center_id, invoice_id, kind, amount, reason, reverses_adjustment_id)
		SELECT gen_random_uuid(), teacher_id, center_id, invoice_id, kind, -amount, reason, id
		FROM invoice_adjustments WHERE id = ?`, discount.ID).Error
	require.Error(t, err)

	detail, err := svc.InvoiceDetail(ctx, fx.owner, fx.invoiceID)
	require.NoError(t, err)
	require.Len(t, detail.Adjustments.Discounts, 2)
	require.True(t, detail.Adjustments.Discounts[0].Reversed)
	require.False(t, detail.Adjustments.Discounts[0].Removable)
	require.False(t, detail.Adjustments.Discounts[1].Removable)
	require.Zero(t, detail.Totals.Discounts)

	// A payment, reversed, appears as the original marked reversed plus a
	// negative mirror row.
	paid, err := fx.payments.Record(ctx, fx.owner, payments.RecordPaymentRequest{
		ContactID: fx.contactID, Amount: 150_000, Method: payments.MethodCash, ReceivedOn: day(hcmToday(t)),
	})
	require.NoError(t, err)
	_, err = fx.payments.Reverse(ctx, fx.owner, paid.Payment.ID, payments.ReverseRequest{Reason: "ghi nhầm khoản thu"})
	require.NoError(t, err)
	rows, err := fx.payments.InvoicePayments(ctx, fx.owner, fx.invoiceID)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	byReversal := map[bool]payments.InvoicePaymentResponse{rows[0].IsReversal: rows[0], rows[1].IsReversal: rows[1]}
	require.EqualValues(t, 150_000, byReversal[false].Amount)
	require.True(t, byReversal[false].Reversed)
	require.EqualValues(t, -150_000, byReversal[true].Amount)
	require.Equal(t, paid.Payment.ID, *byReversal[true].ReversesPaymentID)
	require.Equal(t, fx.owner.TeacherID, *byReversal[true].RecordedBy)
	require.Zero(t, storedMoney(t, db, fx.invoiceID).PaidAmount)
}

// A charge picked from the catalog keeps its own copy of the item's name and
// price: renaming, repricing or removing the item later changes no invoice.
func TestCatalogChargeKeepsItsNameSnapshot(t *testing.T) {
	t.Parallel()
	fx := newCycleInvoiceFixture(t)
	ctx := context.Background()
	catalog := billing.NewCatalogService(billing.NewCatalogRepository(fx.d.db))

	item, err := catalog.Create(ctx, fx.owner, billing.CreateCatalogItemRequest{Kind: billing.CatalogOtherCharge, Name: "Giáo trình", DefaultAmount: ptr(int64(150_000))})
	require.NoError(t, err)
	charge, _, err := fx.d.billing.AddTypedAdjustment(ctx, fx.owner, fx.invoiceID, billing.AdjustmentRequest{
		Kind: billing.AdjustmentOtherCharge, CatalogItemID: &item.ID, Quantity: ptr(2),
	})
	require.NoError(t, err)
	require.Equal(t, "Giáo trình", charge.Reason)
	require.EqualValues(t, 300_000, charge.Amount)

	_, err = catalog.Update(ctx, fx.owner, item.ID, billing.UpdateCatalogItemRequest{Name: "Sách bài tập", DefaultAmount: ptr(int64(90_000))})
	require.NoError(t, err)
	require.NoError(t, catalog.Delete(ctx, fx.owner, item.ID))

	detail, err := fx.d.billing.InvoiceDetail(ctx, fx.owner, fx.invoiceID)
	require.NoError(t, err)
	require.Len(t, detail.Adjustments.OtherCharges, 1)
	row := detail.Adjustments.OtherCharges[0]
	require.Equal(t, "Giáo trình", row.Reason)
	require.EqualValues(t, 150_000, *row.UnitAmount)
	require.Equal(t, item.ID, *row.CatalogItemID)
	require.EqualValues(t, 700_000, detail.Totals.TotalDue)

	// A removed item can no longer be picked.
	_, _, err = fx.d.billing.AddTypedAdjustment(ctx, fx.owner, fx.invoiceID, billing.AdjustmentRequest{
		Kind: billing.AdjustmentOtherCharge, CatalogItemID: &item.ID,
	})
	requireInvalid(t, err, "catalog_item_id")
}

// A teacher month's untyped adjustment is stored exactly as before typed
// kinds existed: kind 'adjustment', no typed columns, no bound, and the same
// totals and status.
func TestMonthlyUntypedAdjustmentIsStoredAsBefore(t *testing.T) {
	t.Parallel()
	svc, _, _, _, db := newIntegrationDeps(t)
	fx := seedClosedJanuaryFixture(t, db, svc)
	ctx := context.Background()

	adj, inv, err := svc.AddAdjustment(ctx, fx.scope, fx.invoiceID, -50_000, "giảm giá tháng 1")
	require.NoError(t, err)
	require.EqualValues(t, 150_000, inv.TotalDue)
	require.Equal(t, billing.InvoiceIssued, inv.Status)

	type storedRow struct {
		TeacherID            uuid.UUID
		CenterID             uuid.UUID
		Kind                 string
		Amount               int64
		Reason               string
		CatalogItemID        *uuid.UUID
		Quantity             *int
		UnitAmount           *int64
		ReversesAdjustmentID *uuid.UUID
		SourceSessionID      *uuid.UUID
	}
	var row storedRow
	require.NoError(t, db.Raw(`SELECT teacher_id, center_id, kind, amount, reason, catalog_item_id, quantity,
		unit_amount, reverses_adjustment_id, source_session_id FROM invoice_adjustments WHERE id = ?`, adj.ID).Scan(&row).Error)
	require.Equal(t, storedRow{
		TeacherID: fx.teacher.ID, CenterID: fx.scope.CenterID, Kind: billing.AdjustmentPlain,
		Amount: -50_000, Reason: "giảm giá tháng 1",
	}, row)
	m := storedMoney(t, db, fx.invoiceID)
	require.Equal(t, invoiceMoney{CurrentCharge: 200_000, AdjustmentTotal: -50_000, TotalDue: 150_000, Status: billing.InvoiceIssued, LiveSum: -50_000, LiveRows: 1}, m)

	// Unbounded as before: a credit larger than the bill is still accepted.
	_, inv, err = svc.AddAdjustment(ctx, fx.scope, fx.invoiceID, -250_000, "hoàn học phí tháng 12")
	require.NoError(t, err)
	require.EqualValues(t, -100_000, inv.TotalDue)

	// The same validation messages as before.
	_, _, err = svc.AddTypedAdjustment(ctx, fx.scope, fx.invoiceID, billing.AdjustmentRequest{Reason: "ab"})
	requireCode(t, err, apperror.CodeValidation)
	require.Equal(t, map[string]string{"amount": "is required", "reason": "must be at least 3 characters"}, apperror.From(err).Fields)
}

// A student whose record is anchored to the owner but who learns in a
// member's class gets that member's invoice, can be adjusted on it, and a
// post-close attendance edit reaches it through the enrollment.
func TestStudentAnchoredToAnotherTeacherCanBeAdjusted(t *testing.T) {
	t.Parallel()
	svc, attendanceSvc, db := newReconciliationDeps(t)
	ctx := context.Background()
	owner, _ := testutil.Teacher(t, db)
	ownerScope := testutil.ScopeFor(t, db, owner.ID)
	_, member := testutil.Teacher(t, db)
	testutil.JoinCenter(t, db, member.ID, ownerScope.CenterID)
	memberScope := testutil.ScopeFor(t, db, member.ID)

	class := testutil.Class(t, db, member.ID, testutil.WithClassStartDate(date("2026-01-01")))
	contact := testutil.Contact(t, db, owner.ID, testutil.WithContactFullName("PH Minh"))
	student := testutil.Student(t, db, owner.ID, contact.ID, testutil.WithStudentFullName("Minh"))
	enrollment := testutil.Enrollment(t, db, member.ID, student.ID, class.ID, date("2026-01-01"))
	billed := testutil.Session(t, db, member.ID, class.ID, date("2026-01-06"), testutil.WithSessionAttendanceConfirmed(time.Now()))
	testutil.AttendanceRecord(t, db, member.ID, billed.ID, student.ID, enrollment.ID)

	period, err := svc.EnsurePeriod(ctx, memberScope, 2026, 1)
	require.NoError(t, err)
	_, err = svc.Close(ctx, memberScope, period.ID)
	require.NoError(t, err)
	var invoiceID uuid.UUID
	require.NoError(t, db.Table("invoices").Where("period_id = ? AND student_id = ?", period.ID, student.ID).
		Select("id").Row().Scan(&invoiceID))
	require.NotEqual(t, uuid.Nil, invoiceID)

	_, inv, err := svc.AddTypedAdjustment(ctx, memberScope, invoiceID, billing.AdjustmentRequest{
		Kind: billing.AdjustmentOtherCharge, Reason: "Giáo trình", UnitAmount: ptr(int64(30_000)),
	})
	require.NoError(t, err)
	require.EqualValues(t, 130_000, inv.TotalDue)
	require.Equal(t, "Minh", inv.StudentName)

	// A session found after the close is confirmed: the carry lands on a
	// draft invoice of the member's next open month, named through the
	// enrollment.
	late := testutil.Session(t, db, member.ID, class.ID, date("2026-01-13"))
	resp, err := attendanceSvc.Confirm(ctx, memberScope, late.ID, attendance.ConfirmRequest{})
	require.NoError(t, err)
	require.Nil(t, resp.Warning)
	var carried billing.InvoiceAdjustment
	require.NoError(t, db.Where("source_session_id = ?", late.ID).Take(&carried).Error)
	require.EqualValues(t, 100_000, carried.Amount)
	var target struct {
		StudentName string
		ContactName string
		TeacherID   uuid.UUID
	}
	require.NoError(t, db.Raw(`SELECT student_name, contact_name, teacher_id FROM invoices WHERE id = ?`, carried.InvoiceID).Scan(&target).Error)
	require.Equal(t, "Minh", target.StudentName)
	require.Equal(t, "PH Minh", target.ContactName)
	require.Equal(t, member.ID, target.TeacherID)
}
