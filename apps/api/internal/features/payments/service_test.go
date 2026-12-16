package payments

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/features/billing/cyclecover"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/id"
	"teka/apps/api/internal/shared/pagination"
)

// --- fake Repository ---

// fakeInvoice is the subset of an invoice row RecalcInvoicePaid and
// ListAllocations need — enough to exercise the service's orchestration
// without a database. The real recompute SQL (recalcInvoicePaidQuery) is
// exercised only against Postgres, in integration_test.go.
type fakeInvoice struct {
	StudentID   uuid.UUID
	StudentName string
	PeriodID    uuid.UUID
	TotalDue    int64
	PaidAmount  int64
	// ContactID, Status and PeriodKind feed ContactInvoice and the cycle
	// money mask; tests that need neither leave them empty.
	ContactID  uuid.UUID
	Status     string
	PeriodKind string
}

type fakeRepository struct {
	// contacts maps contactID -> owning teacherID.
	contacts map[uuid.UUID]uuid.UUID
	// candidates maps contactID -> the invoices CandidateInvoices returns for it.
	candidates  map[uuid.UUID][]Candidate
	invoices    map[uuid.UUID]*fakeInvoice
	payments    map[uuid.UUID]Payment
	allocations []PaymentAllocation
	recalcCalls []uuid.UUID
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{
		contacts:   map[uuid.UUID]uuid.UUID{},
		candidates: map[uuid.UUID][]Candidate{},
		invoices:   map[uuid.UUID]*fakeInvoice{},
		payments:   map[uuid.UUID]Payment{},
	}
}

// scopeFor is this file's stand-in for authctx.ScopeFrom(c): every fake
// tenancy check below filters on sc.TeacherID alone, the same identity these
// tests always passed before the center sweep — CenterID/IsOwner semantics
// are exercised against a real database in integration_test.go instead.
func scopeFor(teacherID uuid.UUID) authctx.Scope {
	return authctx.Scope{TeacherID: teacherID, CenterID: id.New()}
}

func (f *fakeRepository) CreatePayment(_ context.Context, p *Payment) error {
	f.payments[p.ID] = *p
	return nil
}

func (f *fakeRepository) GetPayment(_ context.Context, sc authctx.Scope, paymentID uuid.UUID) (*Payment, error) {
	p, ok := f.payments[paymentID]
	if !ok || p.TeacherID != sc.TeacherID {
		return nil, ErrPaymentNotFound
	}
	cp := p
	return &cp, nil
}

func (f *fakeRepository) ListPayments(_ context.Context, sc authctx.Scope, filter ListFilter, p pagination.Params) ([]Payment, int64, error) {
	var out []Payment
	for _, row := range f.payments {
		if row.TeacherID != sc.TeacherID {
			continue
		}
		if filter.ContactID != uuid.Nil && row.ContactID != filter.ContactID {
			continue
		}
		out = append(out, row)
	}
	total := int64(len(out))
	if p.PerPage > 0 && p.Offset() < len(out) {
		end := min(len(out), p.Offset()+p.PerPage)
		out = out[p.Offset():end]
	}
	return out, total, nil
}

func (f *fakeRepository) CandidateInvoices(_ context.Context, _ authctx.Scope, contactID uuid.UUID) ([]Candidate, error) {
	return f.candidates[contactID], nil
}

func (f *fakeRepository) InsertAllocations(_ context.Context, rows []PaymentAllocation) error {
	f.allocations = append(f.allocations, rows...)
	return nil
}

func (f *fakeRepository) RecalcInvoicePaid(_ context.Context, _ authctx.Scope, invoiceID uuid.UUID) error {
	f.recalcCalls = append(f.recalcCalls, invoiceID)
	inv, ok := f.invoices[invoiceID]
	if !ok {
		return nil
	}
	var paid int64
	for _, a := range f.allocations {
		if a.InvoiceID != invoiceID {
			continue
		}
		src := f.payments[a.PaymentID]
		signed := a.Amount
		if src.ReversesPaymentID != nil {
			signed = -signed
		}
		if src.Kind == KindRefund {
			signed = -signed
		}
		paid += signed
	}
	inv.PaidAmount = paid
	return nil
}

// ResolveContactAnchor mirrors the real repository's contract: a non-owner sc
// only resolves its own contact, an owner sc resolves any contact in the
// fake's namespace — and it always returns the contact's own owning
// teacherID, never sc's, so Record's anchor-stamping twist can be exercised
// without a database.
func (f *fakeRepository) ResolveContactAnchor(_ context.Context, sc authctx.Scope, contactID uuid.UUID) (authctx.Anchor, bool, error) {
	owner, ok := f.contacts[contactID]
	if !ok {
		return authctx.Anchor{}, false, nil
	}
	if !sc.IsOwner && owner != sc.TeacherID {
		return authctx.Anchor{}, false, nil
	}
	return authctx.Anchor{TeacherID: owner, CenterID: sc.CenterID}, true, nil
}

func (f *fakeRepository) ListAllocations(_ context.Context, sc authctx.Scope, paymentID uuid.UUID) ([]AllocationRow, error) {
	var out []AllocationRow
	for _, a := range f.allocations {
		if a.TeacherID != sc.TeacherID || a.PaymentID != paymentID {
			continue
		}
		out = append(out, f.rowFor(a))
	}
	return out, nil
}

func (f *fakeRepository) AllocationsOf(_ context.Context, a authctx.Anchor, paymentID uuid.UUID) ([]AllocationRow, error) {
	var out []AllocationRow
	for _, al := range f.allocations {
		if al.TeacherID != a.TeacherID || al.PaymentID != paymentID {
			continue
		}
		out = append(out, f.rowFor(al))
	}
	return out, nil
}

func (f *fakeRepository) ListAllocationsForPayments(_ context.Context, sc authctx.Scope, paymentIDs []uuid.UUID) ([]AllocationRow, error) {
	want := make(map[uuid.UUID]bool, len(paymentIDs))
	for _, id := range paymentIDs {
		want[id] = true
	}
	var out []AllocationRow
	for _, a := range f.allocations {
		if a.TeacherID != sc.TeacherID || !want[a.PaymentID] {
			continue
		}
		out = append(out, f.rowFor(a))
	}
	return out, nil
}

func (f *fakeRepository) InvoicePayments(_ context.Context, sc authctx.Scope, invoiceID uuid.UUID) ([]InvoicePaymentRow, error) {
	out := []InvoicePaymentRow{}
	for _, a := range f.allocations {
		if a.CenterID != sc.CenterID || a.InvoiceID != invoiceID {
			continue
		}
		p := f.payments[a.PaymentID]
		out = append(out, InvoicePaymentRow{
			AllocationID:      a.ID,
			PaymentID:         a.PaymentID,
			Kind:              p.Kind,
			Amount:            a.Amount,
			AllocatedBy:       a.AllocatedBy,
			AllocatedAt:       a.CreatedAt,
			ReceivedOn:        p.ReceivedOn,
			Method:            p.Method,
			ReferenceCode:     p.ReferenceCode,
			RecordedBy:        p.RecordedBy,
			ReversesPaymentID: p.ReversesPaymentID,
			ReversedAt:        p.ReversedAt,
		})
	}
	return out, nil
}

func (f *fakeRepository) rowFor(a PaymentAllocation) AllocationRow {
	inv := f.invoices[a.InvoiceID]
	row := AllocationRow{
		PaymentID:   a.PaymentID,
		InvoiceID:   a.InvoiceID,
		Amount:      a.Amount,
		AllocatedBy: a.AllocatedBy,
	}
	if inv != nil {
		row.StudentID = inv.StudentID
		row.StudentName = inv.StudentName
		row.PeriodID = inv.PeriodID
		row.TotalDue = inv.TotalDue
		row.PaidAmount = inv.PaidAmount
		row.PeriodKind = inv.PeriodKind
	}
	return row
}

func (f *fakeRepository) ContactInvoice(_ context.Context, _ authctx.Scope, contactID, invoiceID uuid.UUID) (*TargetInvoice, bool, error) {
	inv, ok := f.invoices[invoiceID]
	if !ok || inv.ContactID != contactID {
		return nil, false, nil
	}
	return &TargetInvoice{Status: inv.Status, TotalDue: inv.TotalDue, PaidAmount: inv.PaidAmount, PeriodKind: inv.PeriodKind}, true, nil
}

// --- noopTx ---

type noopTx struct{}

func (noopTx) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}

func newTestService() (*Service, *fakeRepository) {
	repo := newFakeRepository()
	return NewService(repo, noopTx{}, nil), repo
}

func addContact(repo *fakeRepository, teacherID uuid.UUID) uuid.UUID {
	contactID := id.New()
	repo.contacts[contactID] = teacherID
	return contactID
}

func addCandidate(repo *fakeRepository, contactID uuid.UUID, inv fakeInvoice) uuid.UUID {
	invoiceID := id.New()
	repo.invoices[invoiceID] = &inv
	repo.candidates[contactID] = append(repo.candidates[contactID], Candidate{
		InvoiceID:   invoiceID,
		PeriodStart: testPeriodStart,
		TotalDue:    inv.TotalDue,
		PaidAmount:  inv.PaidAmount,
	})
	return invoiceID
}

var testPeriodStart = mustParseDate("2026-01-01")

func mustParseDate(s string) time.Time {
	parsed, err := time.Parse(dateLayout, s)
	if err != nil {
		panic(err)
	}
	return parsed
}

func TestRecordUnknownContactIsNotFound(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()
	sc := scopeFor(id.New())

	_, err := svc.Record(ctx, sc, RecordPaymentRequest{
		ContactID:  id.New(),
		Amount:     100_000,
		Method:     MethodCash,
		ReceivedOn: "2026-01-15",
	})
	if apperror.From(err).Code != apperror.CodeNotFound {
		t.Fatalf("unknown contact must be 404, got %v", err)
	}
}

func TestRecordAnotherTeachersContactIsNotFound(t *testing.T) {
	svc, repo := newTestService()
	ctx := context.Background()
	owner, stranger := id.New(), id.New()
	contactID := addContact(repo, owner)

	_, err := svc.Record(ctx, scopeFor(stranger), RecordPaymentRequest{
		ContactID:  contactID,
		Amount:     100_000,
		Method:     MethodCash,
		ReceivedOn: "2026-01-15",
	})
	if apperror.From(err).Code != apperror.CodeNotFound {
		t.Fatalf("cross-tenant contact must be 404, got %v", err)
	}
	if len(repo.payments) != 0 {
		t.Fatalf("rejected record must write nothing, got %d payments", len(repo.payments))
	}
}

func TestRecordAllocatesAndRecalcsEveryTouchedInvoice(t *testing.T) {
	svc, repo := newTestService()
	ctx := context.Background()
	teacherID := id.New()
	contactID := addContact(repo, teacherID)
	studentA, studentB := id.New(), id.New()
	invA := addCandidate(repo, contactID, fakeInvoice{StudentID: studentA, StudentName: "An", TotalDue: 100_000})
	invB := addCandidate(repo, contactID, fakeInvoice{StudentID: studentB, StudentName: "Bình", TotalDue: 150_000})

	detail, err := svc.Record(ctx, scopeFor(teacherID), RecordPaymentRequest{
		ContactID:  contactID,
		Amount:     250_000,
		Method:     MethodTransfer,
		ReceivedOn: "2026-01-15",
	})
	if err != nil {
		t.Fatalf("record: %v", err)
	}
	if detail.UnallocatedAmount != 0 {
		t.Fatalf("unallocated = %d, want 0", detail.UnallocatedAmount)
	}
	if len(detail.Allocations) != 2 {
		t.Fatalf("allocations = %+v, want 2 rows", detail.Allocations)
	}
	for _, a := range detail.Allocations {
		if a.AllocatedBy != AllocatedAuto {
			t.Fatalf("allocated_by = %s, want auto", a.AllocatedBy)
		}
		if a.TotalDue-a.PaidAmount != 0 {
			t.Fatalf("invoice %s left with outstanding %d after an exact payment", a.InvoiceID, a.TotalDue-a.PaidAmount)
		}
	}
	if len(repo.recalcCalls) != 2 {
		t.Fatalf("RecalcInvoicePaid must run once per touched invoice, got %d calls", len(repo.recalcCalls))
	}
	touched := map[uuid.UUID]bool{}
	for _, id := range repo.recalcCalls {
		touched[id] = true
	}
	if !touched[invA] || !touched[invB] {
		t.Fatalf("recalc must touch both invoices, got %+v", repo.recalcCalls)
	}
}

func TestRecordWithNoCandidatesLeavesEverythingUnallocated(t *testing.T) {
	svc, repo := newTestService()
	ctx := context.Background()
	teacherID := id.New()
	contactID := addContact(repo, teacherID)

	detail, err := svc.Record(ctx, scopeFor(teacherID), RecordPaymentRequest{
		ContactID:  contactID,
		Amount:     50_000,
		Method:     MethodCash,
		ReceivedOn: "2026-01-15",
	})
	if err != nil {
		t.Fatalf("record: %v", err)
	}
	if detail.UnallocatedAmount != 50_000 {
		t.Fatalf("unallocated = %d, want 50000 (no invoices to settle)", detail.UnallocatedAmount)
	}
	if len(detail.Allocations) != 0 {
		t.Fatalf("allocations = %+v, want none", detail.Allocations)
	}
	if len(repo.recalcCalls) != 0 {
		t.Fatalf("recalc must not run when nothing was allocated, got %d calls", len(repo.recalcCalls))
	}
}

func TestRecordRejectsMalformedReceivedOn(t *testing.T) {
	svc, repo := newTestService()
	ctx := context.Background()
	teacherID := id.New()
	contactID := addContact(repo, teacherID)

	_, err := svc.Record(ctx, scopeFor(teacherID), RecordPaymentRequest{
		ContactID:  contactID,
		Amount:     10_000,
		Method:     MethodCash,
		ReceivedOn: "15-01-2026",
	})
	if apperror.From(err).Code != apperror.CodeValidation {
		t.Fatalf("malformed received_on must be a validation error, got %v", err)
	}
}

func TestGetPaymentNotFound(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()

	_, err := svc.Get(ctx, scopeFor(id.New()), id.New())
	if apperror.From(err).Code != apperror.CodeNotFound {
		t.Fatalf("missing payment must be 404, got %v", err)
	}
}

func TestGetPaymentCrossTenantIsNotFound(t *testing.T) {
	svc, repo := newTestService()
	ctx := context.Background()
	owner, stranger := id.New(), id.New()
	contactID := addContact(repo, owner)

	detail, err := svc.Record(ctx, scopeFor(owner), RecordPaymentRequest{
		ContactID:  contactID,
		Amount:     10_000,
		Method:     MethodCash,
		ReceivedOn: "2026-01-15",
	})
	if err != nil {
		t.Fatalf("record: %v", err)
	}

	_, err = svc.Get(ctx, scopeFor(stranger), detail.Payment.ID)
	if apperror.From(err).Code != apperror.CodeNotFound {
		t.Fatalf("cross-tenant get must be 404, got %v", err)
	}
}

func TestListPaymentsScopedToTeacherAndBatchesAllocations(t *testing.T) {
	svc, repo := newTestService()
	ctx := context.Background()
	teacherA, teacherB := id.New(), id.New()
	contactA := addContact(repo, teacherA)
	contactB := addContact(repo, teacherB)
	addCandidate(repo, contactA, fakeInvoice{StudentID: id.New(), StudentName: "An", TotalDue: 50_000})
	addCandidate(repo, contactB, fakeInvoice{StudentID: id.New(), StudentName: "Bình", TotalDue: 50_000})

	if _, err := svc.Record(ctx, scopeFor(teacherA), RecordPaymentRequest{ContactID: contactA, Amount: 50_000, Method: MethodCash, ReceivedOn: "2026-01-10"}); err != nil {
		t.Fatalf("record A: %v", err)
	}
	if _, err := svc.Record(ctx, scopeFor(teacherB), RecordPaymentRequest{ContactID: contactB, Amount: 50_000, Method: MethodCash, ReceivedOn: "2026-01-10"}); err != nil {
		t.Fatalf("record B: %v", err)
	}

	details, total, err := svc.List(ctx, scopeFor(teacherA), ListFilter{}, pagination.Params{Page: 1, PerPage: 20})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if total != 1 || len(details) != 1 {
		t.Fatalf("want exactly teacher A's own payment, got total=%d rows=%d", total, len(details))
	}
	if details[0].Payment.ContactID != contactA {
		t.Fatalf("list must not leak another teacher's payment, got %+v", details[0])
	}
	if len(details[0].Allocations) != 1 {
		t.Fatalf("allocations = %+v, want 1", details[0].Allocations)
	}
}

// addCandidateAt is addCandidate with the invoice's period start and contact
// recorded, so the default order and ContactInvoice both see it.
func addCandidateAt(repo *fakeRepository, contactID uuid.UUID, periodStart string, inv fakeInvoice) uuid.UUID {
	invoiceID := id.New()
	inv.ContactID = contactID
	if inv.Status == "" {
		inv.Status = "issued"
	}
	repo.invoices[invoiceID] = &inv
	repo.candidates[contactID] = append(repo.candidates[contactID], Candidate{
		InvoiceID:   invoiceID,
		PeriodStart: mustParseDate(periodStart),
		TotalDue:    inv.TotalDue,
		PaidAmount:  inv.PaidAmount,
		PeriodKind:  inv.PeriodKind,
	})
	return invoiceID
}

func targetedRequest(contactID uuid.UUID, amount int64, target *uuid.UUID, expect *int64) RecordPaymentRequest {
	return RecordPaymentRequest{
		ContactID:               contactID,
		Amount:                  amount,
		Method:                  MethodTransfer,
		ReceivedOn:              "2026-12-16",
		TargetInvoiceID:         target,
		ExpectTargetOutstanding: expect,
	}
}

func allocatedTo(repo *fakeRepository) map[uuid.UUID]int64 {
	out := map[uuid.UUID]int64{}
	for _, a := range repo.allocations {
		out[a.InvoiceID] += a.Amount
	}
	return out
}

func TestRecordWithTargetPaysTargetFirstThenOldestDebt(t *testing.T) {
	svc, repo := newTestService()
	teacherID := id.New()
	contactID := addContact(repo, teacherID)
	older := addCandidateAt(repo, contactID, "2026-10-01", fakeInvoice{StudentName: "An", TotalDue: 300_000})
	middle := addCandidateAt(repo, contactID, "2026-11-01", fakeInvoice{StudentName: "An", TotalDue: 200_000})
	newer := addCandidateAt(repo, contactID, "2026-12-01", fakeInvoice{StudentName: "An", TotalDue: 400_000})
	expect := int64(400_000)

	detail, err := svc.Record(context.Background(), scopeFor(teacherID), targetedRequest(contactID, 500_000, &newer, &expect))
	require.NoError(t, err)
	require.Equal(t, map[uuid.UUID]int64{newer: 400_000, older: 100_000}, allocatedTo(repo))
	require.NotContains(t, allocatedTo(repo), middle)
	require.Zero(t, detail.UnallocatedAmount)
	for _, a := range repo.allocations {
		require.Equal(t, AllocatedAuto, a.AllocatedBy, "a targeted payment's rows are still automatic")
	}
	require.Equal(t, &newer, repo.payments[detail.Payment.ID].TargetInvoiceID, "the target is stored for a rebuild")
}

func TestRecordWithoutTargetKeepsTheDefaultOrder(t *testing.T) {
	svc, repo := newTestService()
	teacherID := id.New()
	contactID := addContact(repo, teacherID)
	older := addCandidateAt(repo, contactID, "2026-10-01", fakeInvoice{TotalDue: 300_000})
	addCandidateAt(repo, contactID, "2026-12-01", fakeInvoice{TotalDue: 400_000})

	detail, err := svc.Record(context.Background(), scopeFor(teacherID), targetedRequest(contactID, 250_000, nil, nil))
	require.NoError(t, err)
	require.Equal(t, map[uuid.UUID]int64{older: 250_000}, allocatedTo(repo))
	require.Nil(t, repo.payments[detail.Payment.ID].TargetInvoiceID)
}

func TestRecordRejectsATargetThatCannotTakeThePayment(t *testing.T) {
	teacherID := id.New()
	cases := map[string]func(repo *fakeRepository, contactID uuid.UUID) uuid.UUID{
		"unknown invoice": func(*fakeRepository, uuid.UUID) uuid.UUID { return id.New() },
		"another contact's invoice": func(repo *fakeRepository, _ uuid.UUID) uuid.UUID {
			return addCandidateAt(repo, addContact(repo, teacherID), "2026-12-01", fakeInvoice{TotalDue: 100_000})
		},
		"a settled invoice without a guard": func(repo *fakeRepository, contactID uuid.UUID) uuid.UUID {
			invoiceID := id.New()
			repo.invoices[invoiceID] = &fakeInvoice{ContactID: contactID, Status: "paid", TotalDue: 100_000, PaidAmount: 100_000}
			return invoiceID
		},
	}
	for name, target := range cases {
		t.Run(name, func(t *testing.T) {
			svc, repo := newTestService()
			contactID := addContact(repo, teacherID)
			addCandidateAt(repo, contactID, "2026-10-01", fakeInvoice{TotalDue: 300_000})
			targetID := target(repo, contactID)

			_, err := svc.Record(context.Background(), scopeFor(teacherID), targetedRequest(contactID, 100_000, &targetID, nil))
			appErr := apperror.From(err)
			require.Equal(t, http.StatusUnprocessableEntity, appErr.Status)
			require.NotEmpty(t, appErr.Fields["target_invoice_id"])
			require.Empty(t, repo.payments, "nothing is written")
			require.Empty(t, repo.allocations)
		})
	}
}

func TestRecordRefusesAStaleExpectedOutstanding(t *testing.T) {
	teacherID := id.New()
	cases := map[string]struct {
		setup   func(repo *fakeRepository, contactID uuid.UUID) uuid.UUID
		current int64
	}{
		"the target owes a different amount": {
			setup: func(repo *fakeRepository, contactID uuid.UUID) uuid.UUID {
				return addCandidateAt(repo, contactID, "2026-12-01", fakeInvoice{TotalDue: 400_000, PaidAmount: 150_000})
			},
			current: 250_000,
		},
		"the target was settled meanwhile": {
			setup: func(repo *fakeRepository, contactID uuid.UUID) uuid.UUID {
				invoiceID := id.New()
				repo.invoices[invoiceID] = &fakeInvoice{ContactID: contactID, Status: "paid", TotalDue: 400_000, PaidAmount: 400_000}
				return invoiceID
			},
			current: 0,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			svc, repo := newTestService()
			contactID := addContact(repo, teacherID)
			targetID := tc.setup(repo, contactID)
			expect := int64(400_000)

			_, err := svc.Record(context.Background(), scopeFor(teacherID), targetedRequest(contactID, 400_000, &targetID, &expect))
			var detailed *DetailedError
			require.True(t, errors.As(err, &detailed), "got %v", err)
			require.Equal(t, http.StatusConflict, detailed.App.Status)
			require.Equal(t, CodeTargetOutstandingChanged, detailed.App.Code)
			require.Equal(t, TargetOutstandingDetails{CurrentOutstanding: tc.current}, detailed.ErrorDetails())
			require.Empty(t, repo.payments, "nothing is written")
			require.Empty(t, repo.allocations)
		})
	}
}

func TestRecordAcceptsAMatchingExpectedOutstanding(t *testing.T) {
	svc, repo := newTestService()
	teacherID := id.New()
	contactID := addContact(repo, teacherID)
	target := addCandidateAt(repo, contactID, "2026-12-01", fakeInvoice{TotalDue: 400_000, PaidAmount: 150_000})
	expect := int64(250_000)

	_, err := svc.Record(context.Background(), scopeFor(teacherID), targetedRequest(contactID, 250_000, &target, &expect))
	require.NoError(t, err)
	require.Equal(t, map[uuid.UUID]int64{target: 250_000}, allocatedTo(repo))
}

// A caller outside the cycle money gate who chooses a class cycle invoice
// gets the same 422 as for an invoice that does not exist, with or without
// an expected amount, whether the cycle still owes or was settled: no 409
// and no current outstanding. The owner and a billing.view_all holder keep
// the guard.
func TestRecordHidesAChosenCycleOutsideTheCycleGate(t *testing.T) {
	teacherID := id.New()
	wrong := int64(1)
	roles := map[string]struct {
		sc     func(authctx.Scope) authctx.Scope
		hidden bool
	}{
		"owner": {sc: func(sc authctx.Scope) authctx.Scope { sc.IsOwner = true; return sc }},
		"billing.view_all holder": {sc: func(sc authctx.Scope) authctx.Scope {
			sc.Perms = authctx.PermSet{authctx.PermPaymentsCreate: {}, authctx.PermBillingViewAll: {}}
			return sc
		}},
		"payments.create without billing.view_all": {sc: func(sc authctx.Scope) authctx.Scope {
			sc.Perms = authctx.PermSet{authctx.PermPaymentsCreate: {}, authctx.PermBillingRead: {}}
			return sc
		}, hidden: true},
	}
	targets := map[string]func(repo *fakeRepository, contactID uuid.UUID) uuid.UUID{
		"an owing cycle": func(repo *fakeRepository, contactID uuid.UUID) uuid.UUID {
			return addCandidateAt(repo, contactID, "2026-12-01",
				fakeInvoice{TotalDue: 400_000, PaidAmount: 100_000, PeriodKind: cyclecover.KindClassCycle})
		},
		"a settled cycle": func(repo *fakeRepository, contactID uuid.UUID) uuid.UUID {
			invoiceID := id.New()
			repo.invoices[invoiceID] = &fakeInvoice{ContactID: contactID, Status: "paid",
				TotalDue: 400_000, PaidAmount: 400_000, PeriodKind: cyclecover.KindClassCycle}
			return invoiceID
		},
	}
	for roleName, role := range roles {
		for targetName, target := range targets {
			for _, expect := range []*int64{nil, &wrong} {
				name := fmt.Sprintf("%s/%s/guard=%t", roleName, targetName, expect != nil)
				t.Run(name, func(t *testing.T) {
					svc, repo := newTestService()
					contactID := addContact(repo, teacherID)
					sc := role.sc(scopeFor(teacherID))
					targetID := target(repo, contactID)
					_, err := svc.Record(context.Background(), sc, targetedRequest(contactID, 100_000, &targetID, expect))

					unknown := id.New()
					_, unknownErr := svc.Record(context.Background(), sc, targetedRequest(contactID, 100_000, &unknown, expect))
					require.Equal(t, http.StatusUnprocessableEntity, apperror.From(unknownErr).Status)

					switch {
					case role.hidden:
						require.Equal(t, apperror.From(unknownErr), apperror.From(err), "indistinguishable from a missing invoice")
						var detailed *DetailedError
						require.False(t, errors.As(err, &detailed))
						require.Empty(t, repo.payments, "nothing is written")
					case targetName == "a settled cycle" && expect == nil:
						require.Equal(t, http.StatusUnprocessableEntity, apperror.From(err).Status)
					case expect != nil:
						var detailed *DetailedError
						require.True(t, errors.As(err, &detailed), "got %v", err)
						require.Equal(t, CodeTargetOutstandingChanged, detailed.App.Code)
					default:
						require.NoError(t, err)
					}
				})
			}
		}
	}
}

func TestRecordRejectsAnExpectedOutstandingWithoutTarget(t *testing.T) {
	svc, repo := newTestService()
	teacherID := id.New()
	contactID := addContact(repo, teacherID)
	expect := int64(0)

	_, err := svc.Record(context.Background(), scopeFor(teacherID), targetedRequest(contactID, 100_000, nil, &expect))
	appErr := apperror.From(err)
	require.Equal(t, http.StatusUnprocessableEntity, appErr.Status)
	require.NotEmpty(t, appErr.Fields["expect_target_outstanding"])
	require.Empty(t, repo.payments)
}

// A class cycle invoice's money is the owner's and billing.view_all's to
// read: anyone else still sees the allocation's amount but not the
// invoice's total, paid and outstanding. Teacher-month rows are unchanged,
// and the unallocated remainder counts every row.
func TestPaymentReadsHideCycleMoneyOutsideTheCycleGate(t *testing.T) {
	teacherID := id.New()
	roles := map[string]struct {
		sc     func(authctx.Scope) authctx.Scope
		hidden bool
	}{
		"owner": {sc: func(sc authctx.Scope) authctx.Scope { sc.IsOwner = true; return sc }},
		"billing.view_all holder": {sc: func(sc authctx.Scope) authctx.Scope {
			sc.Perms = authctx.PermSet{authctx.PermBillingViewAll: {}}
			return sc
		}},
		"teacher without billing.view_all": {sc: func(sc authctx.Scope) authctx.Scope {
			sc.Perms = authctx.PermSet{authctx.PermPaymentsViewAll: {}, authctx.PermBillingRead: {}}
			return sc
		}, hidden: true},
	}
	for name, role := range roles {
		t.Run(name, func(t *testing.T) {
			svc, repo := newTestService()
			contactID := addContact(repo, teacherID)
			month := addCandidateAt(repo, contactID, "2026-11-01",
				fakeInvoice{StudentName: "An", TotalDue: 100_000, PeriodKind: cyclecover.KindTeacherMonth})
			cycle := addCandidateAt(repo, contactID, "2026-12-01",
				fakeInvoice{StudentName: "An", TotalDue: 300_000, PeriodKind: cyclecover.KindClassCycle})
			sc := role.sc(scopeFor(teacherID))

			recorded, err := svc.Record(context.Background(), sc, targetedRequest(contactID, 450_000, nil, nil))
			require.NoError(t, err)
			got, err := svc.Get(context.Background(), sc, recorded.Payment.ID)
			require.NoError(t, err)
			listed, _, err := svc.List(context.Background(), sc, ListFilter{}, pagination.Params{Page: 1, PerPage: 20})
			require.NoError(t, err)
			require.Len(t, listed, 1)

			for _, d := range []PaymentDetail{*recorded, *got, listed[0]} {
				resp := FromDetail(d)
				require.EqualValues(t, 50_000, resp.UnallocatedAmount, "unallocated counts every row")
				require.Len(t, resp.Allocations, 2)
				for _, a := range resp.Allocations {
					switch a.InvoiceID {
					case month:
						require.EqualValues(t, 100_000, a.Amount)
						require.NotNil(t, a.TotalDue)
						require.EqualValues(t, 100_000, *a.TotalDue)
						require.EqualValues(t, 0, *a.Outstanding)
					case cycle:
						require.EqualValues(t, 300_000, a.Amount, "the slice's own amount always shows")
						if role.hidden {
							require.Nil(t, a.TotalDue)
							require.Nil(t, a.PaidAmount)
							require.Nil(t, a.Outstanding)
						} else {
							require.NotNil(t, a.TotalDue)
							require.EqualValues(t, 300_000, *a.TotalDue)
							require.EqualValues(t, 300_000, *a.PaidAmount)
							require.EqualValues(t, 0, *a.Outstanding)
						}
					default:
						t.Fatalf("unexpected invoice %s", a.InvoiceID)
					}
				}
			}
		})
	}
}
