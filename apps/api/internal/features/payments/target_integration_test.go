//go:build integration

package payments_test

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"teka/apps/api/internal/features/billing"
	"teka/apps/api/internal/features/payments"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/pagination"
	"teka/apps/api/internal/testutil"
)

// cycleDebt is a contact owing one closed month and two class cycles of
// 400 000 đồng each, the month the oldest.
type cycleDebt struct {
	contact               uuid.UUID
	month, cycle1, cycle2 billing.Invoice
}

func seedCycleDebt(t *testing.T, db *gorm.DB, billingSvc *billing.Service, sc authctx.Scope) cycleDebt {
	t.Helper()
	ctx := context.Background()
	contact := testutil.Contact(t, db, sc.TeacherID)
	monthStudent := seedStudentWithSessions(t, db, sc.TeacherID, contact.ID, "Monthly", date("2026-01-01"), 2)
	period, err := billingSvc.EnsurePeriod(ctx, sc, 2026, 1)
	require.NoError(t, err)
	_, err = billingSvc.Close(ctx, sc, period.ID)
	require.NoError(t, err)

	class := testutil.Class(t, db, sc.TeacherID, testutil.WithClassStartDate(date("2026-02-02")),
		testutil.WithClassCycleTuition(4, 7, 1))
	student := testutil.Student(t, db, sc.TeacherID, contact.ID)
	enrollment := testutil.Enrollment(t, db, sc.TeacherID, student.ID, class.ID, date("2026-02-02"))
	cycleInvoice := func(no int, start time.Time) billing.Invoice {
		c := testutil.Cycle(t, db, class.ID, no, date("2026-02-02"),
			testutil.WithCycleSpan(start, start.AddDate(0, 0, 21)),
			testutil.WithCycleTerms(4, 100_000, start.AddDate(0, 0, 7)))
		return *testutil.CycleInvoice(t, db, c, enrollment, billing.InvoiceIssued)
	}
	return cycleDebt{
		contact: contact.ID,
		month:   getInvoice(t, db, sc.TeacherID, monthStudent),
		cycle1:  cycleInvoice(1, date("2026-02-02")),
		cycle2:  cycleInvoice(2, date("2026-03-02")),
	}
}

func allocationsByInvoice(d *payments.PaymentDetail) map[uuid.UUID]int64 {
	out := make(map[uuid.UUID]int64, len(d.Allocations))
	for _, a := range d.Allocations {
		out[a.InvoiceID] = a.Amount
	}
	return out
}

func TestRecordForAChosenCycleSettlesItFirstThenTheOldestDebt(t *testing.T) {
	t.Parallel()
	paymentsSvc, billingSvc, db := newIntegrationDeps(t)
	_, teacher := testutil.Teacher(t, db)
	sc := testutil.ScopeFor(t, db, teacher.ID)
	f := seedCycleDebt(t, db, billingSvc, sc)
	require.EqualValues(t, 200_000, f.month.TotalDue)

	expect := int64(400_000)
	got, err := paymentsSvc.Record(context.Background(), sc, payments.RecordPaymentRequest{
		ContactID: f.contact, Amount: 500_000, Method: payments.MethodTransfer, ReceivedOn: "2026-03-05",
		TargetInvoiceID: &f.cycle2.ID, ExpectTargetOutstanding: &expect,
	})
	require.NoError(t, err)
	require.Equal(t, map[uuid.UUID]int64{f.cycle2.ID: 400_000, f.month.ID: 100_000}, allocationsByInvoice(got))
	require.Equal(t, f.cycle2.ID, got.Allocations[0].InvoiceID, "the chosen invoice is settled first")
	for _, a := range got.Allocations {
		require.False(t, a.MoneyHidden, "the owner reads every invoice's money")
	}
	require.Zero(t, got.UnallocatedAmount)
	require.Equal(t, &f.cycle2.ID, got.Payment.TargetInvoiceID)

	var allocatedBy []string
	require.NoError(t, db.Table("payment_allocations").Where("payment_id = ?", got.Payment.ID).
		Pluck("allocated_by", &allocatedBy).Error)
	require.ElementsMatch(t, []string{payments.AllocatedAuto, payments.AllocatedAuto}, allocatedBy)

	require.Equal(t, billing.InvoicePaid, getInvoiceByID(t, db, f.cycle2.ID).Status)
	require.Equal(t, billing.InvoicePartiallyPaid, getInvoiceByID(t, db, f.month.ID).Status)
	require.Equal(t, billing.InvoiceIssued, getInvoiceByID(t, db, f.cycle1.ID).Status)
	assertLedgerInvariant(t, db, sc.CenterID)
}

// A payment recorded for a chosen invoice is an ordinary payment afterwards:
// a teacher can move its money by hand and reverse it, and the ledger holds.
func TestATargetedPaymentReallocatesAndReversesLikeAnyOther(t *testing.T) {
	t.Parallel()
	paymentsSvc, billingSvc, db := newIntegrationDeps(t)
	ctx := context.Background()
	_, teacher := testutil.Teacher(t, db)
	sc := testutil.ScopeFor(t, db, teacher.ID)
	f := seedCycleDebt(t, db, billingSvc, sc)

	got, err := paymentsSvc.Record(ctx, sc, payments.RecordPaymentRequest{
		ContactID: f.contact, Amount: 500_000, Method: payments.MethodTransfer, ReceivedOn: "2026-03-05",
		TargetInvoiceID: &f.cycle2.ID,
	})
	require.NoError(t, err)

	moved, err := paymentsSvc.Reallocate(ctx, sc, got.Payment.ID, payments.ReallocateRequest{
		Allocations: []payments.ReallocationLine{{InvoiceID: f.cycle1.ID, Amount: 400_000}, {InvoiceID: f.cycle2.ID, Amount: 100_000}},
	})
	require.NoError(t, err)
	require.Equal(t, map[uuid.UUID]int64{f.cycle1.ID: 400_000, f.cycle2.ID: 100_000}, allocationsByInvoice(moved))
	require.Equal(t, billing.InvoicePaid, getInvoiceByID(t, db, f.cycle1.ID).Status)
	require.Equal(t, billing.InvoicePartiallyPaid, getInvoiceByID(t, db, f.cycle2.ID).Status)
	require.Equal(t, billing.InvoiceIssued, getInvoiceByID(t, db, f.month.ID).Status)
	assertLedgerInvariant(t, db, sc.CenterID)

	_, err = paymentsSvc.Reverse(ctx, sc, got.Payment.ID, payments.ReverseRequest{Reason: "nhập nhầm"})
	require.NoError(t, err)
	for _, inv := range []uuid.UUID{f.cycle1.ID, f.cycle2.ID, f.month.ID} {
		stored := getInvoiceByID(t, db, inv)
		require.Equal(t, billing.InvoiceIssued, stored.Status)
		require.Zero(t, stored.PaidAmount)
	}
	assertLedgerInvariant(t, db, sc.CenterID)
}

func TestRecordForAnotherContactsInvoiceIsRejectedAndWritesNothing(t *testing.T) {
	t.Parallel()
	paymentsSvc, billingSvc, db := newIntegrationDeps(t)
	_, teacher := testutil.Teacher(t, db)
	sc := testutil.ScopeFor(t, db, teacher.ID)
	f := seedCycleDebt(t, db, billingSvc, sc)
	other := testutil.Contact(t, db, teacher.ID)

	_, err := paymentsSvc.Record(context.Background(), sc, payments.RecordPaymentRequest{
		ContactID: other.ID, Amount: 100_000, Method: payments.MethodCash, ReceivedOn: "2026-03-05",
		TargetInvoiceID: &f.cycle1.ID,
	})
	appErr := apperror.From(err)
	require.Equal(t, http.StatusUnprocessableEntity, appErr.Status)
	require.Contains(t, appErr.Fields, "target_invoice_id")

	var count int64
	require.NoError(t, db.Table("payments").Where("center_id = ?", sc.CenterID).Count(&count).Error)
	require.Zero(t, count)
}

// A payments.create holder outside the cycle money gate who chooses a class
// cycle invoice gets exactly the 422 a made-up invoice id gets, with or
// without an expected amount and whether the cycle owes or is settled, and
// nothing is written; the same caller still records without a choice. The
// owner and a billing.view_all holder keep the chosen invoice and its guard.
func TestRecordForAChosenCycleIsHiddenOutsideTheCycleGate(t *testing.T) {
	t.Parallel()
	paymentsSvc, billingSvc, db := newIntegrationDeps(t)
	ctx := context.Background()
	owner, _ := testutil.Teacher(t, db)
	scOwner := testutil.ScopeFor(t, db, owner.ID)
	f := seedCycleDebt(t, db, billingSvc, scOwner)
	settle := int64(400_000)
	_, err := paymentsSvc.Record(ctx, scOwner, payments.RecordPaymentRequest{
		ContactID: f.contact, Amount: 400_000, Method: payments.MethodCash, ReceivedOn: "2026-03-05",
		TargetInvoiceID: &f.cycle1.ID, ExpectTargetOutstanding: &settle,
	})
	require.NoError(t, err)
	require.Equal(t, billing.InvoicePaid, getInvoiceByID(t, db, f.cycle1.ID).Status)

	member, _ := testutil.Teacher(t, db)
	testutil.JoinCenter(t, db, member.ID, scOwner.CenterID)
	scMember := testutil.ScopeFor(t, db, member.ID)
	scMember.Perms = authctx.BuildPermSet(nil, []string{authctx.PermPaymentsCreate, authctx.PermBillingRead}, nil)
	scBilling := testutil.ScopeFor(t, db, member.ID)
	scBilling.Perms = authctx.BuildPermSet(nil, []string{authctx.PermPaymentsCreate, authctx.PermBillingViewAll}, nil)

	countPayments := func() int64 {
		var n int64
		require.NoError(t, db.Table("payments").Where("center_id = ?", scOwner.CenterID).Count(&n).Error)
		return n
	}
	record := func(sc authctx.Scope, target uuid.UUID, expect *int64) error {
		_, err := paymentsSvc.Record(ctx, sc, payments.RecordPaymentRequest{
			ContactID: f.contact, Amount: 100_000, Method: payments.MethodCash, ReceivedOn: "2026-03-06",
			TargetInvoiceID: &target, ExpectTargetOutstanding: expect,
		})
		return err
	}
	wrong := int64(1)

	t.Run("outside the gate", func(t *testing.T) {
		for _, expect := range []*int64{nil, &wrong} {
			before := countPayments()
			unknown := apperror.From(record(scMember, uuid.New(), expect))
			require.Equal(t, http.StatusUnprocessableEntity, unknown.Status)
			for _, cycle := range []uuid.UUID{f.cycle2.ID, f.cycle1.ID} {
				err := record(scMember, cycle, expect)
				var detailed *payments.DetailedError
				require.False(t, errors.As(err, &detailed), "no 409 and no current outstanding: %v", err)
				require.Equal(t, unknown, apperror.From(err), "indistinguishable from a made-up invoice")
			}
			require.Equal(t, before, countPayments(), "nothing is written")
		}
		require.Equal(t, billing.InvoiceIssued, getInvoiceByID(t, db, f.cycle2.ID).Status)

		got, err := paymentsSvc.Record(ctx, scMember, payments.RecordPaymentRequest{
			ContactID: f.contact, Amount: 100_000, Method: payments.MethodCash, ReceivedOn: "2026-03-06",
		})
		require.NoError(t, err, "a payment without a chosen invoice is unchanged")
		require.Equal(t, map[uuid.UUID]int64{f.month.ID: 100_000}, allocationsByInvoice(got))
	})

	for _, tc := range []struct {
		name string
		sc   authctx.Scope
	}{
		{"owner", scOwner},
		{"billing view_all holder", scBilling},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, cycle := range []uuid.UUID{f.cycle2.ID, f.cycle1.ID} {
				err := record(tc.sc, cycle, &wrong)
				var detailed *payments.DetailedError
				require.True(t, errors.As(err, &detailed), "the guard answers: %v", err)
				require.Equal(t, http.StatusConflict, detailed.App.Status)
				current := getInvoiceByID(t, db, cycle)
				require.Equal(t, payments.TargetOutstandingDetails{CurrentOutstanding: current.TotalDue - current.PaidAmount},
					detailed.ErrorDetails())
			}
		})
	}
	t.Run("owner without a guard", func(t *testing.T) {
		require.NoError(t, record(scOwner, f.cycle2.ID, nil))
	})
	t.Run("billing view_all holder without a guard", func(t *testing.T) {
		require.NoError(t, record(scBilling, f.cycle2.ID, nil))
		require.Equal(t, billing.InvoicePartiallyPaid, getInvoiceByID(t, db, f.cycle2.ID).Status)
	})
	assertLedgerInvariant(t, db, scOwner.CenterID)
}

// Two people settle the same cycle at once, each having seen its full
// outstanding. The second waits on the first's lock, then finds the cycle
// paid: it is refused with the current amount and writes nothing.
func TestConcurrentSettlesOfOneCycleRefuseTheSecond(t *testing.T) {
	t.Parallel()
	paymentsSvc, billingSvc, db := newIntegrationDeps(t)
	_, teacher := testutil.Teacher(t, db)
	sc := testutil.ScopeFor(t, db, teacher.ID)
	f := seedCycleDebt(t, db, billingSvc, sc)

	expect := int64(400_000)
	details := make([]*payments.PaymentDetail, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			details[i], errs[i] = paymentsSvc.Record(context.Background(), sc, payments.RecordPaymentRequest{
				ContactID: f.contact, Amount: 400_000, Method: payments.MethodCash, ReceivedOn: "2026-03-05",
				TargetInvoiceID: &f.cycle2.ID, ExpectTargetOutstanding: &expect,
			})
		}(i)
	}
	wg.Wait()

	var ok, refused int
	for i, err := range errs {
		if err == nil {
			ok++
			require.Equal(t, map[uuid.UUID]int64{f.cycle2.ID: 400_000}, allocationsByInvoice(details[i]))
			continue
		}
		refused++
		var detailed *payments.DetailedError
		require.True(t, errors.As(err, &detailed), "a stale settle carries the current amount: %v", err)
		require.Equal(t, http.StatusConflict, detailed.App.Status)
		require.Equal(t, payments.CodeTargetOutstandingChanged, detailed.App.Code)
		require.Equal(t, payments.TargetOutstandingDetails{CurrentOutstanding: 0}, detailed.ErrorDetails())
	}
	require.Equal(t, 1, ok)
	require.Equal(t, 1, refused)

	var count int64
	require.NoError(t, db.Table("payments").Where("center_id = ?", sc.CenterID).Count(&count).Error)
	require.EqualValues(t, 1, count, "the refused settle writes no payment")
	require.Equal(t, billing.InvoicePaid, getInvoiceByID(t, db, f.cycle2.ID).Status)
	require.Equal(t, billing.InvoiceIssued, getInvoiceByID(t, db, f.cycle1.ID).Status)
	assertLedgerInvariant(t, db, sc.CenterID)
}

// A payment touching a cycle and a month shows the cycle invoice's money
// only to the owner and a billing.view_all holder. A member who reads the
// payment through payments.view_all sees the allocation and its amount, but
// not the cycle invoice's total, paid or outstanding; the month stays whole.
func TestPaymentReadsHideCycleMoneyFromCallersOutsideTheCycleGate(t *testing.T) {
	t.Parallel()
	paymentsSvc, billingSvc, db := newIntegrationDeps(t)
	ctx := context.Background()
	owner, _ := testutil.Teacher(t, db)
	scOwner := testutil.ScopeFor(t, db, owner.ID)
	f := seedCycleDebt(t, db, billingSvc, scOwner)
	recorded, err := paymentsSvc.Record(ctx, scOwner, payments.RecordPaymentRequest{
		ContactID: f.contact, Amount: 500_000, Method: payments.MethodCash, ReceivedOn: "2026-03-05",
		TargetInvoiceID: &f.cycle1.ID,
	})
	require.NoError(t, err)

	member, _ := testutil.Teacher(t, db)
	testutil.JoinCenter(t, db, member.ID, scOwner.CenterID)
	scMember := testutil.ScopeFor(t, db, member.ID)
	scMember.Perms = authctx.BuildPermSet(nil, []string{authctx.PermPaymentsViewAll, authctx.PermBillingRead}, nil)
	scBilling := testutil.ScopeFor(t, db, member.ID)
	scBilling.Perms = authctx.BuildPermSet(nil,
		[]string{authctx.PermPaymentsViewAll, authctx.PermBillingRead, authctx.PermBillingViewAll}, nil)

	for _, tc := range []struct {
		name   string
		sc     authctx.Scope
		hidden bool
	}{
		{"owner", scOwner, false},
		{"billing view_all holder", scBilling, false},
		{"payments reader without billing view_all", scMember, true},
	} {
		got, err := paymentsSvc.Get(ctx, tc.sc, recorded.Payment.ID)
		require.NoError(t, err, tc.name)
		page, _, err := paymentsSvc.List(ctx, tc.sc, payments.ListFilter{}, pagination.Params{Page: 1, PerPage: 20})
		require.NoError(t, err, tc.name)
		require.Len(t, page, 1, tc.name)
		for _, detail := range []payments.PaymentDetail{*got, page[0]} {
			require.Zero(t, detail.UnallocatedAmount, tc.name)
			resp := payments.FromDetail(detail)
			require.Len(t, resp.Allocations, 2, tc.name)
			for _, a := range resp.Allocations {
				switch a.InvoiceID {
				case f.cycle1.ID:
					require.EqualValues(t, 400_000, a.Amount, tc.name)
					if tc.hidden {
						require.Nil(t, a.TotalDue, tc.name)
						require.Nil(t, a.PaidAmount, tc.name)
						require.Nil(t, a.Outstanding, tc.name)
					} else {
						require.EqualValues(t, 400_000, *a.TotalDue, tc.name)
						require.EqualValues(t, 400_000, *a.PaidAmount, tc.name)
						require.EqualValues(t, 0, *a.Outstanding, tc.name)
					}
				case f.month.ID:
					require.EqualValues(t, 100_000, a.Amount, tc.name)
					require.EqualValues(t, 200_000, *a.TotalDue, tc.name, "a month's money is never hidden")
					require.EqualValues(t, 100_000, *a.PaidAmount, tc.name)
					require.EqualValues(t, 100_000, *a.Outstanding, tc.name)
				default:
					t.Fatalf("%s: unexpected allocation on %s", tc.name, a.InvoiceID)
				}
			}
		}
	}
}

func getInvoiceByID(t *testing.T, db *gorm.DB, invoiceID uuid.UUID) billing.Invoice {
	t.Helper()
	var inv billing.Invoice
	require.NoError(t, db.Where("id = ?", invoiceID).Take(&inv).Error)
	return inv
}
