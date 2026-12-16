package payments

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/id"
)

type fakeInvoiceAccess struct {
	readable map[uuid.UUID]bool
	calls    int
}

func (f *fakeInvoiceAccess) InvoicePaymentsReadable(_ context.Context, _ authctx.Scope, invoiceID uuid.UUID) error {
	f.calls++
	if !f.readable[invoiceID] {
		return apperror.NotFound("invoice")
	}
	return nil
}

func TestInvoicePaymentsWithoutAccessWiredIsAnInternalError(t *testing.T) {
	svc, _ := newTestService()
	_, err := svc.InvoicePayments(context.Background(), scopeFor(id.New()), id.New())
	if apperror.From(err).Code != apperror.CodeInternal || !errors.Is(err, errInvoiceAccessUnwired) {
		t.Fatalf("want an internal error, got %v", err)
	}
}

// The invoice gate decides first: an unreadable invoice is 404 and its
// allocations are never read.
func TestInvoicePaymentsFollowsTheInvoiceGate(t *testing.T) {
	repo := newFakeRepository()
	access := &fakeInvoiceAccess{readable: map[uuid.UUID]bool{}}
	svc := NewService(repo, noopTx{}, access)
	ctx := context.Background()
	teacherID := id.New()
	sc := scopeFor(teacherID)
	contactID := addContact(repo, teacherID)
	invoiceID := addCandidate(repo, contactID, fakeInvoice{StudentName: "An", TotalDue: 300_000})

	if _, err := svc.Record(ctx, sc, RecordPaymentRequest{ContactID: contactID, Amount: 200_000, Method: MethodCash, ReceivedOn: "2026-01-15"}); err != nil {
		t.Fatalf("record: %v", err)
	}

	if _, err := svc.InvoicePayments(ctx, sc, invoiceID); apperror.From(err).Code != apperror.CodeNotFound {
		t.Fatalf("an unreadable invoice must be 404, got %v", err)
	}

	access.readable[invoiceID] = true
	items, err := svc.InvoicePayments(ctx, sc, invoiceID)
	if err != nil {
		t.Fatalf("readable: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("items = %+v", items)
	}
	got := items[0]
	if got.Amount != 200_000 || got.Method != MethodCash || got.ReceivedOn != "2026-01-15" || got.AllocatedBy != AllocatedAuto ||
		got.IsReversal || got.Reversed || got.RecordedBy == nil || *got.RecordedBy != teacherID {
		t.Fatalf("item = %+v", got)
	}
}

// A reversal allocation mirrors its original with a positive stored amount;
// the per-invoice list shows it negative, and the original as reversed.
func TestInvoicePaymentRowsSignReversals(t *testing.T) {
	original, reversal := id.New(), id.New()
	reversedAt := time.Date(2026, 1, 20, 3, 0, 0, 0, time.UTC)
	day := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	items := FromInvoicePaymentRows([]InvoicePaymentRow{
		{AllocationID: id.New(), PaymentID: original, Amount: 200_000, AllocatedBy: AllocatedAuto, ReceivedOn: day, Method: MethodCash, ReversedAt: &reversedAt},
		{AllocationID: id.New(), PaymentID: reversal, Amount: 200_000, AllocatedBy: AllocatedAuto, ReceivedOn: day.AddDate(0, 0, 5), Method: MethodCash, ReversesPaymentID: &original},
	})
	if items[0].Amount != 200_000 || !items[0].Reversed || items[0].IsReversal {
		t.Fatalf("original = %+v", items[0])
	}
	if items[1].Amount != -200_000 || !items[1].IsReversal || items[1].Reversed || *items[1].ReversesPaymentID != original {
		t.Fatalf("reversal = %+v", items[1])
	}
	if empty := FromInvoicePaymentRows(nil); empty == nil || len(empty) != 0 {
		t.Fatalf("no rows must be an empty array, got %#v", empty)
	}
}
