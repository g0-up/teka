package billing

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/shared/authctx"
)

// carryLockFake serves one student's post-close carry: a closed January
// invoice billed for two sessions of which one is still billable, and a
// February invoice the carry lands on. The February period becomes visible
// only after openHiddenFor NextOpenPeriod reads, standing in for a period
// committed by someone else between the carry's lookup and its target
// resolution. Each savepoint records the invoice locks taken under it, and a
// failed savepoint drops the adjustments written under it.
type carryLockFake struct {
	*fakeRepository
	closed, open       Period
	closedInv, openInv Invoice
	enrollmentID       uuid.UUID
	lateOpen           bool
	nextOpenReads      int
	attempts           [][]uuid.UUID
	adjustments        []InvoiceAdjustment
}

func newCarryLockFake(closedInvoiceID, openInvoiceID uuid.UUID, lateOpen bool) *carryLockFake {
	teacher, center, student := uuid.New(), uuid.New(), uuid.New()
	closed := Period{ID: uuid.New(), TeacherID: teacher, CenterID: center, Year: 2026, Month: 1,
		PeriodStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), PeriodEnd: time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
		Status: PeriodClosed}
	open := Period{ID: uuid.New(), TeacherID: teacher, CenterID: center, Year: 2026, Month: 2,
		PeriodStart: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), PeriodEnd: time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC),
		Status: PeriodOpen}
	return &carryLockFake{
		fakeRepository: newFakeRepository(),
		closed:         closed,
		open:           open,
		closedInv: Invoice{ID: closedInvoiceID, TeacherID: teacher, CenterID: center, PeriodID: closed.ID,
			StudentID: student, CurrentCharge: 200_000, Status: InvoiceIssued},
		openInv: Invoice{ID: openInvoiceID, TeacherID: teacher, CenterID: center, PeriodID: open.ID,
			StudentID: student, Status: InvoiceDraft},
		enrollmentID: uuid.New(),
		lateOpen:     lateOpen,
	}
}

func (f *carryLockFake) WithinSavepoint(ctx context.Context, fn func(context.Context) error) error {
	f.attempts = append(f.attempts, nil)
	written := len(f.adjustments)
	err := fn(ctx)
	if err != nil {
		f.adjustments = f.adjustments[:written]
	}
	return err
}

func (f *carryLockFake) LockInvoice(_ context.Context, _ authctx.Anchor, invoiceID uuid.UUID) (*Invoice, error) {
	f.attempts[len(f.attempts)-1] = append(f.attempts[len(f.attempts)-1], invoiceID)
	switch invoiceID {
	case f.closedInv.ID:
		inv := f.closedInv
		return &inv, nil
	case f.openInv.ID:
		inv := f.openInv
		return &inv, nil
	}
	return nil, ErrInvoiceNotFound
}

func (f *carryLockFake) ListInvoices(_ context.Context, _ authctx.Anchor, periodID uuid.UUID) ([]Invoice, error) {
	switch periodID {
	case f.closed.ID:
		return []Invoice{f.closedInv}, nil
	case f.open.ID:
		return []Invoice{f.openInv}, nil
	}
	return nil, nil
}

func (f *carryLockFake) NextOpenPeriod(_ context.Context, _ authctx.Anchor, _ time.Time) (*Period, error) {
	f.nextOpenReads++
	if f.lateOpen && f.nextOpenReads%2 == 1 {
		return nil, nil
	}
	p := f.open
	return &p, nil
}

func (f *carryLockFake) GetInvoiceWithLines(_ context.Context, _ authctx.Anchor, invoiceID uuid.UUID) (*Invoice, []InvoiceLine, error) {
	if invoiceID != f.closedInv.ID {
		return nil, nil, ErrInvoiceNotFound
	}
	inv := f.closedInv
	return &inv, []InvoiceLine{{InvoiceID: invoiceID, EnrollmentID: f.enrollmentID, UnitPrice: 100_000}}, nil
}

func (f *carryLockFake) LiveBillableCounts(_ context.Context, _ []uuid.UUID, _ *Period) (map[uuid.UUID]int, error) {
	return map[uuid.UUID]int{f.enrollmentID: 1}, nil
}

func (f *carryLockFake) CreateAdjustment(_ context.Context, adj *InvoiceAdjustment) error {
	f.adjustments = append(f.adjustments, *adj)
	return nil
}

func (f *carryLockFake) RecalcInvoiceTotals(_ context.Context, _ authctx.Anchor, _ uuid.UUID) error {
	return nil
}

func (f *carryLockFake) carry(t *testing.T) {
	t.Helper()
	svc := NewService(f, noopTx{}, &fakePendingSource{}, nil)
	a := authctx.Anchor{TeacherID: f.closed.TeacherID, CenterID: f.closed.CenterID}
	sc := authctx.Scope{TeacherID: f.closed.TeacherID, CenterID: f.closed.CenterID, IsOwner: true}
	entry, err := svc.reconcileStudent(context.Background(), sc, a, &f.closed, uuid.New(), uuid.New(), "Lớp A",
		time.Date(2026, 1, 13, 0, 0, 0, 0, time.UTC), f.closedInv.StudentID, f.enrollmentID)
	require.NoError(t, err)
	require.NotNil(t, entry)
	require.Equal(t, f.openInv.ID, entry.InvoiceID)
	require.EqualValues(t, -100_000, entry.Amount)
	require.Len(t, f.adjustments, 1, "the carry is posted once, whatever attempts it took")
	require.Equal(t, f.openInv.ID, f.adjustments[0].InvoiceID)
}

func requireAscending(t *testing.T, locks []uuid.UUID) {
	t.Helper()
	for i := 1; i < len(locks); i++ {
		require.Negative(t, bytes.Compare(locks[i-1][:], locks[i][:]), "locks taken out of id order: %v", locks)
	}
}

var (
	lowInvoiceID  = uuid.MustParse("10000000-0000-7000-8000-000000000000")
	highInvoiceID = uuid.MustParse("f0000000-0000-7000-8000-000000000000")
)

func TestCarryTargetFoundLateIsLockedInIDOrder(t *testing.T) {
	t.Parallel()
	f := newCarryLockFake(highInvoiceID, lowInvoiceID, true)
	f.carry(t)

	require.Len(t, f.attempts, 2, "the first attempt gives way once the target sorts before a held lock; "+
		"the second holds it from the start even though its own lookup misses it again")
	require.Equal(t, []uuid.UUID{highInvoiceID}, f.attempts[0])
	require.Equal(t, []uuid.UUID{lowInvoiceID, highInvoiceID}, f.attempts[1])
	for _, locks := range f.attempts {
		requireAscending(t, locks)
	}
}

func TestCarryTargetFoundLateThatSortsLastIsLockedInPlace(t *testing.T) {
	t.Parallel()
	f := newCarryLockFake(lowInvoiceID, highInvoiceID, true)
	f.carry(t)

	require.Len(t, f.attempts, 1)
	require.Equal(t, []uuid.UUID{lowInvoiceID, highInvoiceID}, f.attempts[0])
}

func TestCarryTargetFoundUpFrontIsLockedWithTheClosedInvoice(t *testing.T) {
	t.Parallel()
	f := newCarryLockFake(highInvoiceID, lowInvoiceID, false)
	f.carry(t)

	require.Len(t, f.attempts, 1)
	require.Equal(t, []uuid.UUID{lowInvoiceID, highInvoiceID}, f.attempts[0])
}
