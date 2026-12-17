package billing

import (
	"context"
	"errors"
	"math"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/id"
)

// invoiceFakeRepository keeps invoices, their lines and adjustments in
// memory with the same scoping and totals rules the SQL repository applies,
// so the adjustment and invoice-read services can be driven without a
// database.
type invoiceFakeRepository struct {
	*fakeRepository
	targets map[uuid.UUID]*InvoiceTarget
	lines   map[uuid.UUID][]InvoiceLine
	adjs    []InvoiceAdjustment
	catalog map[uuid.UUID]CatalogItem
	clock   time.Time
}

func newInvoiceFakeRepository() *invoiceFakeRepository {
	return &invoiceFakeRepository{
		fakeRepository: newFakeRepository(),
		targets:        map[uuid.UUID]*InvoiceTarget{},
		lines:          map[uuid.UUID][]InvoiceLine{},
		catalog:        map[uuid.UUID]CatalogItem{},
		clock:          time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC),
	}
}

// addInvoice stores an invoice of the given period kind with the stored
// totals derived from current, adjustment rows posted later.
func (f *invoiceFakeRepository) addInvoice(kind string, teacherID, centerID uuid.UUID, current, paid int64, status string) *InvoiceTarget {
	t := &InvoiceTarget{
		Invoice: Invoice{
			ID: id.New(), TeacherID: teacherID, CenterID: centerID, PeriodID: id.New(),
			StudentID: id.New(), ContactID: id.New(), StudentName: "Lan", ContactName: "Mẹ Lan",
			CurrentCharge: current, TotalDue: current, PaidAmount: paid, Status: status,
		},
		PeriodKind:  kind,
		PeriodStart: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		PeriodEnd:   time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
	}
	if kind == PeriodKindClassCycle {
		no, classID, className := 2, id.New(), "Toán 6A"
		t.CycleNo, t.ClassID, t.ClassName = &no, &classID, &className
	} else {
		year, month := 2026, 12
		t.PeriodYear, t.PeriodMonth = &year, &month
	}
	f.targets[t.ID] = t
	return t
}

func (f *invoiceFakeRepository) inv(invoiceID uuid.UUID) *InvoiceTarget { return f.targets[invoiceID] }

func (f *invoiceFakeRepository) InvoiceTarget(_ context.Context, sc authctx.Scope, invoiceID uuid.UUID) (*InvoiceTarget, error) {
	t, ok := f.targets[invoiceID]
	if !ok || t.CenterID != sc.CenterID {
		return nil, ErrInvoiceNotFound
	}
	cp := *t
	return &cp, nil
}

func (f *invoiceFakeRepository) GetInvoice(_ context.Context, sc authctx.Scope, invoiceID uuid.UUID) (*Invoice, error) {
	t, ok := f.targets[invoiceID]
	if !ok || t.CenterID != sc.CenterID || (!sc.CenterWideFor(authctx.PermBillingViewAll) && t.TeacherID != sc.TeacherID) {
		return nil, ErrInvoiceNotFound
	}
	inv := t.Invoice
	return &inv, nil
}

func (f *invoiceFakeRepository) GetInvoiceForWrite(_ context.Context, sc authctx.Scope, invoiceID uuid.UUID) (*Invoice, error) {
	t, ok := f.targets[invoiceID]
	if !ok || t.CenterID != sc.CenterID || (!sc.WriteWide() && t.TeacherID != sc.TeacherID) {
		return nil, ErrInvoiceNotFound
	}
	inv := t.Invoice
	return &inv, nil
}

func (f *invoiceFakeRepository) LockInvoice(_ context.Context, a authctx.Anchor, invoiceID uuid.UUID) (*Invoice, error) {
	t, ok := f.targets[invoiceID]
	if !ok || t.CenterID != a.CenterID || t.TeacherID != a.TeacherID {
		return nil, ErrInvoiceNotFound
	}
	inv := t.Invoice
	return &inv, nil
}

func (f *invoiceFakeRepository) GetInvoiceWithLines(_ context.Context, a authctx.Anchor, invoiceID uuid.UUID) (*Invoice, []InvoiceLine, error) {
	t, ok := f.targets[invoiceID]
	if !ok || t.CenterID != a.CenterID || t.TeacherID != a.TeacherID {
		return nil, nil, ErrInvoiceNotFound
	}
	inv := t.Invoice
	return &inv, f.lines[invoiceID], nil
}

func (f *invoiceFakeRepository) CreateAdjustment(_ context.Context, adj *InvoiceAdjustment) error {
	if adj.ReversesAdjustmentID != nil {
		for _, a := range f.adjs {
			if a.ReversesAdjustmentID != nil && *a.ReversesAdjustmentID == *adj.ReversesAdjustmentID {
				return errors.New("duplicate key value violates unique constraint uq_invoice_adjustments_reverses")
			}
		}
	}
	f.clock = f.clock.Add(time.Minute)
	adj.CreatedAt = f.clock
	f.adjs = append(f.adjs, *adj)
	return nil
}

func (f *invoiceFakeRepository) live(invoiceID uuid.UUID) []InvoiceAdjustment {
	var out []InvoiceAdjustment
	for _, a := range f.adjs {
		if a.InvoiceID == invoiceID && !a.DeletedAt.Valid {
			out = append(out, a)
		}
	}
	return out
}

func (f *invoiceFakeRepository) ListAdjustments(_ context.Context, sc authctx.Scope, invoiceID uuid.UUID) ([]InvoiceAdjustment, error) {
	var out []InvoiceAdjustment
	for _, a := range f.live(invoiceID) {
		if a.CenterID == sc.CenterID && (sc.CenterWideFor(authctx.PermBillingViewAll) || a.TeacherID == sc.TeacherID) {
			out = append(out, a)
		}
	}
	return out, nil
}

func (f *invoiceFakeRepository) RecalcInvoiceTotals(_ context.Context, a authctx.Anchor, invoiceID uuid.UUID) error {
	t, ok := f.targets[invoiceID]
	if !ok || t.CenterID != a.CenterID || t.TeacherID != a.TeacherID {
		return ErrInvoiceNotFound
	}
	var sum int64
	for _, adj := range f.live(invoiceID) {
		sum += adj.Amount
	}
	t.AdjustmentTotal = sum
	t.TotalDue = t.CurrentCharge + sum
	if t.Status != InvoiceDraft && t.Status != InvoiceVoid {
		switch {
		case t.TotalDue > 0 && t.PaidAmount >= t.TotalDue:
			t.Status = InvoicePaid
		case t.PaidAmount > 0:
			t.Status = InvoicePartiallyPaid
		default:
			t.Status = InvoiceIssued
		}
	}
	return nil
}

func (f *invoiceFakeRepository) LockAdjustment(_ context.Context, a authctx.Anchor, invoiceID, adjustmentID uuid.UUID) (*InvoiceAdjustment, error) {
	for _, adj := range f.live(invoiceID) {
		if adj.ID == adjustmentID && adj.CenterID == a.CenterID && adj.TeacherID == a.TeacherID {
			cp := adj
			return &cp, nil
		}
	}
	return nil, ErrAdjustmentNotFound
}

func (f *invoiceFakeRepository) AdjustmentReversed(_ context.Context, a authctx.Anchor, adjustmentID uuid.UUID) (bool, error) {
	for _, adj := range f.adjs {
		if adj.CenterID == a.CenterID && adj.ReversesAdjustmentID != nil && *adj.ReversesAdjustmentID == adjustmentID {
			return true, nil
		}
	}
	return false, nil
}

func (f *invoiceFakeRepository) SoftDeleteAdjustment(_ context.Context, a authctx.Anchor, adjustmentID uuid.UUID) error {
	for i := range f.adjs {
		adj := &f.adjs[i]
		if adj.ID == adjustmentID && adj.CenterID == a.CenterID && adj.TeacherID == a.TeacherID && !adj.DeletedAt.Valid {
			adj.DeletedAt = gorm.DeletedAt{Time: f.clock, Valid: true}
			return nil
		}
	}
	return ErrAdjustmentNotFound
}

func (f *invoiceFakeRepository) CatalogChargeItem(_ context.Context, sc authctx.Scope, itemID uuid.UUID) (*CatalogItem, error) {
	item, ok := f.catalog[itemID]
	if !ok || item.CenterID != sc.CenterID || item.Kind != CatalogOtherCharge || item.DeletedAt != nil {
		return nil, ErrCatalogItemNotFound
	}
	return &item, nil
}

// invoiceFixture is one center with an owner, a member teacher holding
// billing.adjust_invoice, and the in-memory repository behind a Service.
type invoiceFixture struct {
	svc     *Service
	repo    *invoiceFakeRepository
	center  uuid.UUID
	owner   authctx.Scope
	teacher authctx.Scope
}

func newInvoiceFixture() invoiceFixture {
	repo := newInvoiceFakeRepository()
	center := id.New()
	return invoiceFixture{
		svc:    NewService(repo, noopTx{}, &fakePendingSource{}, nil),
		repo:   repo,
		center: center,
		owner:  authctx.Scope{TeacherID: id.New(), CenterID: center, IsOwner: true},
		teacher: authctx.Scope{TeacherID: id.New(), CenterID: center, Perms: authctx.BuildPermSet([]string{
			authctx.PermBillingRead, authctx.PermBillingAdjustInvoice}, nil, nil)},
	}
}

func i64(v int64) *int64 { return &v }
func intp(v int) *int    { return &v }

func requireAppCode(t *testing.T, err error, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected %s, got success", code)
	}
	if got := apperror.From(err).Code; got != code {
		t.Fatalf("expected %s, got %s (%v)", code, got, err)
	}
}

func requireField(t *testing.T, err error, field string) {
	t.Helper()
	requireAppCode(t, err, apperror.CodeValidation)
	appErr := apperror.From(err)
	if _, ok := appErr.Fields[field]; !ok {
		t.Fatalf("expected a %q field error, got %v", field, appErr.Fields)
	}
}

func requireInvariant(t *testing.T, inv *InvoiceTarget) {
	t.Helper()
	if inv.TotalDue != inv.CurrentCharge+inv.AdjustmentTotal {
		t.Fatalf("total_due %d != current_charge %d + adjustment_total %d", inv.TotalDue, inv.CurrentCharge, inv.AdjustmentTotal)
	}
}

// On a class cycle's invoice the owner gate comes first: a holder of
// billing.adjust_invoice gets 403 whatever the kind — even with a body that
// would fail validation — and on removal too.
func TestCycleInvoiceAdjustmentsAreTheOwners(t *testing.T) {
	f := newInvoiceFixture()
	inv := f.repo.addInvoice(PeriodKindClassCycle, f.teacher.TeacherID, f.center, 700_000, 0, InvoiceDraft)
	ctx := context.Background()

	for name, req := range map[string]AdjustmentRequest{
		"no kind":      {Amount: -10_000, Reason: "giảm học phí"},
		"adjustment":   {Kind: AdjustmentPlain, Amount: -10_000, Reason: "giảm học phí"},
		"other_charge": {Kind: AdjustmentOtherCharge, Reason: "Giáo trình", UnitAmount: i64(50_000)},
		"discount":     {Kind: AdjustmentDiscount, Amount: 10_000, Reason: "anh chị em"},
		"invalid body": {Kind: "nonsense"},
	} {
		if _, _, err := f.svc.AddTypedAdjustment(ctx, f.teacher, inv.ID, req); apperror.From(err).Code != apperror.CodeForbidden {
			t.Fatalf("%s: want 403, got %v", name, err)
		}
	}
	if _, err := f.svc.RemoveAdjustment(ctx, f.teacher, inv.ID, id.New()); apperror.From(err).Code != apperror.CodeForbidden {
		t.Fatalf("remove: want 403, got %v", err)
	}
	if len(f.repo.adjs) != 0 {
		t.Fatalf("nothing may be written, got %d rows", len(f.repo.adjs))
	}

	if _, _, err := f.svc.AddTypedAdjustment(ctx, f.owner, inv.ID, AdjustmentRequest{Amount: -10_000, Reason: "giảm học phí"}); err != nil {
		t.Fatalf("owner: %v", err)
	}
}

// A teacher-month invoice keeps today's contract for the untyped kind: the
// same field messages, 404 for an invoice the caller cannot write, no bound.
func TestMonthlyPlainAdjustmentKeepsItsContract(t *testing.T) {
	f := newInvoiceFixture()
	inv := f.repo.addInvoice(PeriodKindTeacherMonth, f.teacher.TeacherID, f.center, 300_000, 0, InvoiceIssued)
	ctx := context.Background()

	_, _, err := f.svc.AddTypedAdjustment(ctx, f.teacher, inv.ID, AdjustmentRequest{Reason: "ab"})
	requireAppCode(t, err, apperror.CodeValidation)
	appErr := apperror.From(err)
	if appErr.Fields["amount"] != "is required" || appErr.Fields["reason"] != "must be at least 3 characters" {
		t.Fatalf("field messages changed: %v", appErr.Fields)
	}

	other := authctx.Scope{TeacherID: id.New(), CenterID: f.center, Perms: f.teacher.Perms}
	if _, _, err := f.svc.AddTypedAdjustment(ctx, other, inv.ID, AdjustmentRequest{Amount: -1, Reason: "sửa nhầm"}); apperror.From(err).Code != apperror.CodeNotFound {
		t.Fatalf("another teacher's invoice must be 404, got %v", err)
	}
	if _, _, err := f.svc.AddTypedAdjustment(ctx, f.teacher, id.New(), AdjustmentRequest{Amount: -1, Reason: "sửa nhầm"}); apperror.From(err).Code != apperror.CodeNotFound {
		t.Fatalf("a missing invoice must be 404, got %v", err)
	}

	// No bound on the untyped kind of a monthly invoice: it may go below zero.
	adj, invResp, err := f.svc.AddAdjustment(ctx, f.teacher, inv.ID, -400_000, "hoàn học phí tháng trước")
	if err != nil {
		t.Fatalf("plain adjustment: %v", err)
	}
	if adj.Kind != AdjustmentPlain || adj.Amount != -400_000 || invResp.TotalDue != -100_000 {
		t.Fatalf("adj %+v, total %d", adj, invResp.TotalDue)
	}
	requireInvariant(t, f.repo.inv(inv.ID))

	_, _, err = f.svc.AddTypedAdjustment(ctx, f.teacher, inv.ID, AdjustmentRequest{Amount: 5, Reason: "sửa nhầm", Quantity: intp(2)})
	requireField(t, err, "kind")
}

func TestOtherChargeValidation(t *testing.T) {
	f := newInvoiceFixture()
	inv := f.repo.addInvoice(PeriodKindClassCycle, f.teacher.TeacherID, f.center, 700_000, 0, InvoiceDraft)
	ctx := context.Background()
	priced := CatalogItem{ID: id.New(), CenterID: f.center, Kind: CatalogOtherCharge, Name: "Giáo trình", DefaultAmount: i64(150_000)}
	unpriced := CatalogItem{ID: id.New(), CenterID: f.center, Kind: CatalogOtherCharge, Name: "Đồng phục"}
	removedAt := time.Now()
	removed := CatalogItem{ID: id.New(), CenterID: f.center, Kind: CatalogOtherCharge, Name: "Cũ", DefaultAmount: i64(1), DeletedAt: &removedAt}
	refundReason := CatalogItem{ID: id.New(), CenterID: f.center, Kind: CatalogRefundReason, Name: "Nghỉ học"}
	foreign := CatalogItem{ID: id.New(), CenterID: id.New(), Kind: CatalogOtherCharge, Name: "Khác", DefaultAmount: i64(1)}
	for _, item := range []CatalogItem{priced, unpriced, removed, refundReason, foreign} {
		f.repo.catalog[item.ID] = item
	}

	cases := map[string]struct {
		req   AdjustmentRequest
		field string
	}{
		"quantity zero":           {AdjustmentRequest{Kind: AdjustmentOtherCharge, Reason: "Sách", UnitAmount: i64(1), Quantity: intp(0)}, "quantity"},
		"quantity 100":            {AdjustmentRequest{Kind: AdjustmentOtherCharge, Reason: "Sách", UnitAmount: i64(1), Quantity: intp(100)}, "quantity"},
		"free-form without name":  {AdjustmentRequest{Kind: AdjustmentOtherCharge, Reason: "   ", UnitAmount: i64(1)}, "reason"},
		"free-form name too long": {AdjustmentRequest{Kind: AdjustmentOtherCharge, Reason: string(make([]rune, 101)), UnitAmount: i64(1)}, "reason"},
		"free-form without unit":  {AdjustmentRequest{Kind: AdjustmentOtherCharge, Reason: "Sách"}, "unit_amount"},
		"unit zero":               {AdjustmentRequest{Kind: AdjustmentOtherCharge, Reason: "Sách", UnitAmount: i64(0)}, "unit_amount"},
		"unit overflowing":        {AdjustmentRequest{Kind: AdjustmentOtherCharge, Reason: "Sách", UnitAmount: i64(math.MaxInt64 / 50)}, "unit_amount"},
		"amount not the product":  {AdjustmentRequest{Kind: AdjustmentOtherCharge, Reason: "Sách", UnitAmount: i64(10), Quantity: intp(3), Amount: 31}, "amount"},
		"catalog with a name":     {AdjustmentRequest{Kind: AdjustmentOtherCharge, CatalogItemID: &priced.ID, Reason: "Khác"}, "reason"},
		"catalog unpriced":        {AdjustmentRequest{Kind: AdjustmentOtherCharge, CatalogItemID: &unpriced.ID}, "unit_amount"},
		"catalog removed":         {AdjustmentRequest{Kind: AdjustmentOtherCharge, CatalogItemID: &removed.ID}, "catalog_item_id"},
		"catalog refund reason":   {AdjustmentRequest{Kind: AdjustmentOtherCharge, CatalogItemID: &refundReason.ID}, "catalog_item_id"},
		"catalog other center":    {AdjustmentRequest{Kind: AdjustmentOtherCharge, CatalogItemID: &foreign.ID}, "catalog_item_id"},
		"refund kind":             {AdjustmentRequest{Kind: AdjustmentRefund, Amount: 10, Reason: "hoàn tiền"}, "kind"},
		"unknown kind":            {AdjustmentRequest{Kind: "bonus", Amount: 10, Reason: "thưởng"}, "kind"},
		"discount not positive":   {AdjustmentRequest{Kind: AdjustmentDiscount, Amount: -10, Reason: "anh chị em"}, "amount"},
		"discount short reason":   {AdjustmentRequest{Kind: AdjustmentDiscount, Amount: 10, Reason: "  a "}, "reason"},
		"discount typed fields":   {AdjustmentRequest{Kind: AdjustmentDiscount, Amount: 10, Reason: "anh chị em", Quantity: intp(1)}, "kind"},
	}
	for name, tc := range cases {
		_, _, err := f.svc.AddTypedAdjustment(ctx, f.owner, inv.ID, tc.req)
		if err == nil {
			t.Fatalf("%s: expected a %q error", name, tc.field)
		}
		requireField(t, err, tc.field)
	}
	if len(f.repo.adjs) != 0 {
		t.Fatalf("invalid requests wrote %d rows", len(f.repo.adjs))
	}

	// From the catalog: name copied, price defaulted, quantity applied.
	adj, invResp, err := f.svc.AddTypedAdjustment(ctx, f.owner, inv.ID, AdjustmentRequest{
		Kind: AdjustmentOtherCharge, CatalogItemID: &priced.ID, Quantity: intp(2),
	})
	if err != nil {
		t.Fatalf("catalog charge: %v", err)
	}
	if adj.Reason != "Giáo trình" || adj.Amount != 300_000 || *adj.UnitAmount != 150_000 || *adj.Quantity != 2 || *adj.CatalogItemID != priced.ID {
		t.Fatalf("catalog charge row = %+v", adj)
	}
	if invResp.TotalDue != 1_000_000 {
		t.Fatalf("total = %d", invResp.TotalDue)
	}
	// From the catalog with the price edited, and free-form with a trimmed name.
	adj, _, err = f.svc.AddTypedAdjustment(ctx, f.owner, inv.ID, AdjustmentRequest{
		Kind: AdjustmentOtherCharge, CatalogItemID: &unpriced.ID, UnitAmount: i64(120_000), Amount: 120_000,
	})
	if err != nil || adj.Reason != "Đồng phục" || adj.Amount != 120_000 {
		t.Fatalf("edited price: %+v %v", adj, err)
	}
	adj, _, err = f.svc.AddTypedAdjustment(ctx, f.owner, inv.ID, AdjustmentRequest{
		Kind: AdjustmentOtherCharge, Reason: "  Phí thi  ", UnitAmount: i64(80_000),
	})
	if err != nil || adj.Reason != "Phí thi" || adj.CatalogItemID != nil || *adj.Quantity != 1 {
		t.Fatalf("free-form: %+v %v", adj, err)
	}
	requireInvariant(t, f.repo.inv(inv.ID))
}

// Every typed kind, and every kind on a cycle invoice, keeps the total at
// or above zero on a draft and at or above the paid amount once issued.
func TestAdjustmentBounds(t *testing.T) {
	ctx := context.Background()

	t.Run("draft floor is zero", func(t *testing.T) {
		f := newInvoiceFixture()
		inv := f.repo.addInvoice(PeriodKindClassCycle, f.teacher.TeacherID, f.center, 500_000, 0, InvoiceDraft)
		_, _, err := f.svc.AddTypedAdjustment(ctx, f.owner, inv.ID, AdjustmentRequest{Kind: AdjustmentDiscount, Amount: 500_001, Reason: "miễn toàn bộ"})
		requireAppCode(t, err, CodeAdjustmentExceedsTotal)
		appErr := apperror.From(err)
		if appErr.Status != http.StatusConflict {
			t.Fatalf("status = %d", appErr.Status)
		}
		var detailed *DetailedError
		if !errors.As(err, &detailed) || detailed.Details.(AdjustmentLimitDetails).MaxDecrease != 500_000 {
			t.Fatalf("details = %+v", err)
		}
		if _, _, err := f.svc.AddTypedAdjustment(ctx, f.owner, inv.ID, AdjustmentRequest{Kind: AdjustmentDiscount, Amount: 500_000, Reason: "miễn toàn bộ"}); err != nil {
			t.Fatalf("down to exactly zero: %v", err)
		}
		// A plain adjustment on a cycle invoice is bounded too.
		_, _, err = f.svc.AddTypedAdjustment(ctx, f.owner, inv.ID, AdjustmentRequest{Amount: -1, Reason: "sửa nhầm"})
		requireAppCode(t, err, CodeAdjustmentExceedsTotal)
		if got := f.repo.inv(inv.ID).TotalDue; got != 0 {
			t.Fatalf("total = %d", got)
		}
	})

	t.Run("issued floor is the paid amount", func(t *testing.T) {
		f := newInvoiceFixture()
		inv := f.repo.addInvoice(PeriodKindClassCycle, f.teacher.TeacherID, f.center, 500_000, 200_000, InvoicePartiallyPaid)
		_, _, err := f.svc.AddTypedAdjustment(ctx, f.owner, inv.ID, AdjustmentRequest{Kind: AdjustmentDiscount, Amount: 300_001, Reason: "giảm học phí"})
		var detailed *DetailedError
		if !errors.As(err, &detailed) || detailed.Details.(AdjustmentLimitDetails).MaxDecrease != 300_000 {
			t.Fatalf("want max_decrease 300000, got %v", err)
		}
		if _, _, err := f.svc.AddTypedAdjustment(ctx, f.owner, inv.ID, AdjustmentRequest{Kind: AdjustmentDiscount, Amount: 300_000, Reason: "giảm học phí"}); err != nil {
			t.Fatalf("down to the paid amount: %v", err)
		}
		if got := f.repo.inv(inv.ID); got.TotalDue != 200_000 || got.Status != InvoicePaid {
			t.Fatalf("invoice after = %+v", got.Invoice)
		}
	})

	t.Run("typed kinds on a monthly invoice", func(t *testing.T) {
		f := newInvoiceFixture()
		inv := f.repo.addInvoice(PeriodKindTeacherMonth, f.teacher.TeacherID, f.center, 100_000, 0, InvoiceIssued)
		_, _, err := f.svc.AddTypedAdjustment(ctx, f.teacher, inv.ID, AdjustmentRequest{Kind: AdjustmentDiscount, Amount: 100_001, Reason: "giảm học phí"})
		requireAppCode(t, err, CodeAdjustmentExceedsTotal)
		if _, _, err := f.svc.AddTypedAdjustment(ctx, f.teacher, inv.ID, AdjustmentRequest{Kind: AdjustmentOtherCharge, Reason: "Sách", UnitAmount: i64(20_000)}); err != nil {
			t.Fatalf("monthly other charge: %v", err)
		}
	})

	t.Run("void and paid stay blocked for every kind", func(t *testing.T) {
		f := newInvoiceFixture()
		void := f.repo.addInvoice(PeriodKindClassCycle, f.teacher.TeacherID, f.center, 100_000, 0, InvoiceVoid)
		paid := f.repo.addInvoice(PeriodKindClassCycle, f.teacher.TeacherID, f.center, 100_000, 100_000, InvoicePaid)
		for _, invID := range []uuid.UUID{void.ID, paid.ID} {
			for _, req := range []AdjustmentRequest{
				{Amount: 10, Reason: "sửa nhầm"},
				{Kind: AdjustmentOtherCharge, Reason: "Sách", UnitAmount: i64(1)},
				{Kind: AdjustmentDiscount, Amount: 1, Reason: "giảm học phí"},
			} {
				_, _, err := f.svc.AddTypedAdjustment(ctx, f.owner, invID, req)
				requireAppCode(t, err, apperror.CodeConflict)
			}
		}
	})
}

// Removing from a draft deletes the row; from an issued invoice it writes
// one opposite-sign reversal, never a second; refunds, reversals and
// attendance rows are not removable; bounds apply to the result.
func TestRemoveAdjustment(t *testing.T) {
	ctx := context.Background()

	t.Run("draft deletes", func(t *testing.T) {
		f := newInvoiceFixture()
		inv := f.repo.addInvoice(PeriodKindClassCycle, f.teacher.TeacherID, f.center, 500_000, 0, InvoiceDraft)
		adj, _, err := f.svc.AddTypedAdjustment(ctx, f.owner, inv.ID, AdjustmentRequest{Kind: AdjustmentOtherCharge, Reason: "Sách", UnitAmount: i64(50_000)})
		if err != nil {
			t.Fatal(err)
		}
		out, err := f.svc.RemoveAdjustment(ctx, f.owner, inv.ID, adj.ID)
		if err != nil {
			t.Fatal(err)
		}
		if out.Mode != RemoveModeDeleted || out.Reversal != nil || out.Invoice.TotalDue != 500_000 {
			t.Fatalf("remove = %+v", out)
		}
		if _, err := f.svc.RemoveAdjustment(ctx, f.owner, inv.ID, adj.ID); apperror.From(err).Code != apperror.CodeNotFound {
			t.Fatalf("a removed row must be 404, got %v", err)
		}
		requireInvariant(t, f.repo.inv(inv.ID))
	})

	t.Run("issued reverses once", func(t *testing.T) {
		f := newInvoiceFixture()
		inv := f.repo.addInvoice(PeriodKindClassCycle, f.teacher.TeacherID, f.center, 500_000, 0, InvoiceIssued)
		adj, _, err := f.svc.AddTypedAdjustment(ctx, f.owner, inv.ID, AdjustmentRequest{Kind: AdjustmentOtherCharge, Reason: "Sách", UnitAmount: i64(50_000), Quantity: intp(2)})
		if err != nil {
			t.Fatal(err)
		}
		out, err := f.svc.RemoveAdjustment(ctx, f.owner, inv.ID, adj.ID)
		if err != nil {
			t.Fatal(err)
		}
		r := out.Reversal
		if out.Mode != RemoveModeReversed || r == nil || r.Amount != -100_000 || r.Kind != AdjustmentOtherCharge ||
			*r.ReversesAdjustmentID != adj.ID || *r.Quantity != 2 || *r.UnitAmount != 50_000 || r.Reason != "Sách" {
			t.Fatalf("reversal = %+v", out)
		}
		if out.Invoice.TotalDue != 500_000 {
			t.Fatalf("total = %d", out.Invoice.TotalDue)
		}
		err = func() error { _, err := f.svc.RemoveAdjustment(ctx, f.owner, inv.ID, adj.ID); return err }()
		requireNotRemovable(t, err, "already_reversed")
		err = func() error { _, err := f.svc.RemoveAdjustment(ctx, f.owner, inv.ID, r.ID); return err }()
		requireNotRemovable(t, err, "reversal")
		requireInvariant(t, f.repo.inv(inv.ID))
	})

	t.Run("refund and attendance rows stay", func(t *testing.T) {
		f := newInvoiceFixture()
		inv := f.repo.addInvoice(PeriodKindTeacherMonth, f.teacher.TeacherID, f.center, 500_000, 0, InvoiceIssued)
		session := id.New()
		refund := InvoiceAdjustment{ID: id.New(), TeacherID: inv.TeacherID, CenterID: f.center, InvoiceID: inv.ID, Kind: AdjustmentRefund, Amount: -10, Reason: "hoàn"}
		attendanceRow := InvoiceAdjustment{ID: id.New(), TeacherID: inv.TeacherID, CenterID: f.center, InvoiceID: inv.ID, Kind: AdjustmentPlain, Amount: 100_000, Reason: "điểm danh", SourceSessionID: &session}
		f.repo.adjs = append(f.repo.adjs, refund, attendanceRow)
		err := func() error { _, err := f.svc.RemoveAdjustment(ctx, f.teacher, inv.ID, refund.ID); return err }()
		requireNotRemovable(t, err, "refund")
		err = func() error { _, err := f.svc.RemoveAdjustment(ctx, f.teacher, inv.ID, attendanceRow.ID); return err }()
		requireNotRemovable(t, err, "attendance")
	})

	t.Run("removing a charge respects the paid floor", func(t *testing.T) {
		f := newInvoiceFixture()
		inv := f.repo.addInvoice(PeriodKindClassCycle, f.teacher.TeacherID, f.center, 100_000, 0, InvoiceIssued)
		adj, _, err := f.svc.AddTypedAdjustment(ctx, f.owner, inv.ID, AdjustmentRequest{Kind: AdjustmentOtherCharge, Reason: "Sách", UnitAmount: i64(50_000)})
		if err != nil {
			t.Fatal(err)
		}
		f.repo.inv(inv.ID).PaidAmount = 120_000
		f.repo.inv(inv.ID).Status = InvoicePartiallyPaid
		_, err = f.svc.RemoveAdjustment(ctx, f.owner, inv.ID, adj.ID)
		requireAppCode(t, err, CodeAdjustmentExceedsTotal)
	})

	t.Run("monthly removal follows the write scope", func(t *testing.T) {
		f := newInvoiceFixture()
		inv := f.repo.addInvoice(PeriodKindTeacherMonth, f.teacher.TeacherID, f.center, 100_000, 0, InvoiceIssued)
		adj, _, err := f.svc.AddAdjustment(ctx, f.teacher, inv.ID, -20_000, "giảm giá")
		if err != nil {
			t.Fatal(err)
		}
		other := authctx.Scope{TeacherID: id.New(), CenterID: f.center, Perms: f.teacher.Perms}
		if _, err := f.svc.RemoveAdjustment(ctx, other, inv.ID, adj.ID); apperror.From(err).Code != apperror.CodeNotFound {
			t.Fatalf("another teacher must get 404, got %v", err)
		}
		out, err := f.svc.RemoveAdjustment(ctx, f.owner, inv.ID, adj.ID)
		if err != nil || out.Mode != RemoveModeReversed || out.Invoice.TotalDue != 100_000 {
			t.Fatalf("owner reversal: %+v %v", out, err)
		}
	})
}

func requireNotRemovable(t *testing.T, err error, reason string) {
	t.Helper()
	requireAppCode(t, err, CodeAdjustmentNotRemovable)
	var detailed *DetailedError
	if !errors.As(err, &detailed) || detailed.Details.(AdjustmentNotRemovableDetails).Reason != reason {
		t.Fatalf("want reason %q, got %v", reason, err)
	}
}
