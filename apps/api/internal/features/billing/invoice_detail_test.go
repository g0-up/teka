package billing

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"teka/apps/api/internal/config"
	"teka/apps/api/internal/middleware"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/id"
)

func TestInvoiceDetailGroupsAndTotals(t *testing.T) {
	f := newInvoiceFixture()
	ctx := context.Background()
	inv := f.repo.addInvoice(PeriodKindClassCycle, f.teacher.TeacherID, f.center, 800_000, 100_000, InvoicePartiallyPaid)
	due := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	inv.DueOn = &due
	f.repo.lines[inv.ID] = []InvoiceLine{{ID: id.New(), InvoiceID: inv.ID, ClassName: "Toán 6A", BillableCount: 8, UnitPrice: 100_000, Amount: 800_000}}

	charge, _, err := f.svc.AddTypedAdjustment(ctx, f.owner, inv.ID, AdjustmentRequest{Kind: AdjustmentOtherCharge, Reason: "Giáo trình", UnitAmount: i64(150_000)})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.svc.AddTypedAdjustment(ctx, f.owner, inv.ID, AdjustmentRequest{Kind: AdjustmentDiscount, Amount: 50_000, Reason: "anh chị em"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.svc.AddTypedAdjustment(ctx, f.owner, inv.ID, AdjustmentRequest{Amount: 20_000, Reason: "buổi học bù"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.RemoveAdjustment(ctx, f.owner, inv.ID, charge.ID); err != nil {
		t.Fatal(err)
	}

	d, err := f.svc.InvoiceDetail(ctx, f.owner, inv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if d.Period.Label != "Đợt 2" || d.Period.Kind != PeriodKindClassCycle || *d.Period.ClassName != "Toán 6A" || d.Period.PeriodStart != "2026-12-01" {
		t.Fatalf("period = %+v", d.Period)
	}
	if d.DueOn == nil || *d.DueOn != "2026-12-10" || len(d.Lines) != 1 || d.Lines[0].Amount != 800_000 {
		t.Fatalf("due/lines = %v %+v", d.DueOn, d.Lines)
	}
	g := d.Adjustments
	if len(g.OtherCharges) != 2 || len(g.Discounts) != 1 || len(g.Adjustments) != 1 || g.Refunds == nil || len(g.Refunds) != 0 {
		t.Fatalf("groups = %+v", g)
	}
	original, reversal := g.OtherCharges[0], g.OtherCharges[1]
	if !original.Reversed || original.Removable || reversal.Reversed || reversal.Removable || *reversal.ReversesAdjustmentID != original.ID {
		t.Fatalf("reversal pair = %+v / %+v", original, reversal)
	}
	if !g.Discounts[0].Removable || !g.Adjustments[0].Removable {
		t.Fatalf("live rows must be removable for the owner")
	}
	want := InvoiceDetailTotals{
		Tuition: 800_000, OtherCharges: 0, Discounts: -50_000, Adjustments: 20_000,
		AdjustmentTotal: -30_000, TotalDue: 770_000, Paid: 100_000, Outstanding: 670_000,
	}
	if d.Totals != want {
		t.Fatalf("totals = %+v, want %+v", d.Totals, want)
	}
	if d.Totals.TotalDue != d.Totals.Tuition+d.Totals.OtherCharges+d.Totals.Discounts+d.Totals.Adjustments+d.Totals.Refunds {
		t.Fatalf("kind totals must add up to total_due: %+v", d.Totals)
	}
	if !d.CanEdit || d.CanIssue || d.CanDiscard {
		t.Fatalf("issued cycle invoice flags = %v %v %v", d.CanEdit, d.CanIssue, d.CanDiscard)
	}

	// The JSON contract keeps every group an array.
	raw, err := json.Marshal(d.Adjustments)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) == "" || !json.Valid(raw) || jsonHasNull(t, raw) {
		t.Fatalf("groups json = %s", raw)
	}
}

func jsonHasNull(t *testing.T, raw []byte) bool {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	for _, v := range m {
		if string(v) == "null" {
			return true
		}
	}
	return false
}

// A class cycle's money is read by the owner and billing.view_all holders
// only; its class teacher with billing.read gets the same 404 as a missing
// invoice. A teacher month's invoice follows the usual read scope.
func TestInvoiceDetailReadGate(t *testing.T) {
	f := newInvoiceFixture()
	ctx := context.Background()
	cycle := f.repo.addInvoice(PeriodKindClassCycle, f.teacher.TeacherID, f.center, 500_000, 0, InvoiceDraft)
	month := f.repo.addInvoice(PeriodKindTeacherMonth, f.teacher.TeacherID, f.center, 300_000, 0, InvoiceIssued)
	viewAll := authctx.Scope{TeacherID: id.New(), CenterID: f.center, Perms: authctx.BuildPermSet([]string{authctx.PermBillingRead, authctx.PermBillingViewAll}, nil, nil)}
	stranger := authctx.Scope{TeacherID: id.New(), CenterID: f.center, Perms: f.teacher.Perms}
	otherCenter := authctx.Scope{TeacherID: f.teacher.TeacherID, CenterID: id.New(), IsOwner: true}

	for name, tc := range map[string]struct {
		sc    authctx.Scope
		inv   uuid.UUID
		found bool
	}{
		"cycle: owner":          {f.owner, cycle.ID, true},
		"cycle: view_all":       {viewAll, cycle.ID, true},
		"cycle: class teacher":  {f.teacher, cycle.ID, false},
		"cycle: other center":   {otherCenter, cycle.ID, false},
		"month: its teacher":    {f.teacher, month.ID, true},
		"month: owner":          {f.owner, month.ID, true},
		"month: view_all":       {viewAll, month.ID, true},
		"month: another member": {stranger, month.ID, false},
		"missing":               {f.owner, id.New(), false},
	} {
		_, err := f.svc.InvoiceDetail(ctx, tc.sc, tc.inv)
		payErr := f.svc.InvoicePaymentsReadable(ctx, tc.sc, tc.inv)
		if tc.found {
			if err != nil || payErr != nil {
				t.Fatalf("%s: want readable, got %v / %v", name, err, payErr)
			}
			continue
		}
		if apperror.From(err).Code != apperror.CodeNotFound || apperror.From(payErr).Code != apperror.CodeNotFound {
			t.Fatalf("%s: want 404, got %v / %v", name, err, payErr)
		}
	}
}

func TestInvoiceDetailFlags(t *testing.T) {
	center := id.New()
	owner := authctx.Scope{TeacherID: id.New(), CenterID: center, IsOwner: true}
	adjuster := authctx.Scope{TeacherID: id.New(), CenterID: center, Perms: authctx.BuildPermSet([]string{authctx.PermBillingAdjustInvoice}, nil, nil)}
	reader := authctx.Scope{TeacherID: adjuster.TeacherID, CenterID: center, Perms: authctx.BuildPermSet([]string{authctx.PermBillingRead}, nil, nil)}
	due := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

	target := func(kind, status string, teacher uuid.UUID, dueOn *time.Time) *InvoiceTarget {
		t := &InvoiceTarget{Invoice: Invoice{TeacherID: teacher, CenterID: center, Status: status, DueOn: dueOn}, PeriodKind: kind}
		return t
	}
	for name, tc := range []struct {
		sc                   authctx.Scope
		t                    *InvoiceTarget
		edit, issue, discard bool
	}{
		{owner, target(PeriodKindClassCycle, InvoiceDraft, adjuster.TeacherID, &due), true, true, true},
		{owner, target(PeriodKindClassCycle, InvoiceDraft, adjuster.TeacherID, nil), true, false, true},
		{owner, target(PeriodKindClassCycle, InvoiceIssued, adjuster.TeacherID, &due), true, false, false},
		{owner, target(PeriodKindClassCycle, InvoicePaid, adjuster.TeacherID, &due), false, false, false},
		{owner, target(PeriodKindClassCycle, InvoiceVoid, adjuster.TeacherID, &due), false, false, false},
		{adjuster, target(PeriodKindClassCycle, InvoiceDraft, adjuster.TeacherID, &due), false, false, false},
		{adjuster, target(PeriodKindTeacherMonth, InvoiceIssued, adjuster.TeacherID, nil), true, false, false},
		{adjuster, target(PeriodKindTeacherMonth, InvoiceIssued, id.New(), nil), false, false, false},
		{reader, target(PeriodKindTeacherMonth, InvoiceIssued, adjuster.TeacherID, nil), false, false, false},
		{owner, target(PeriodKindTeacherMonth, InvoicePartiallyPaid, id.New(), nil), true, false, false},
		{owner, target(PeriodKindTeacherMonth, InvoiceDraft, id.New(), nil), true, false, false},
	} {
		d := buildInvoiceDetail(tc.t, nil, nil, invoiceEditable(tc.sc, tc.t))
		if d.CanEdit != tc.edit || d.CanIssue != tc.issue || d.CanDiscard != tc.discard {
			t.Fatalf("case %d: flags = %v %v %v, want %v %v %v", name, d.CanEdit, d.CanIssue, d.CanDiscard, tc.edit, tc.issue, tc.discard)
		}
		if d.Lines == nil {
			t.Fatalf("case %d: lines must be an empty array", name)
		}
	}
}

func TestInvoiceDetailPeriodLabelAndOutstanding(t *testing.T) {
	f := newInvoiceFixture()
	month := f.repo.addInvoice(PeriodKindTeacherMonth, f.teacher.TeacherID, f.center, 300_000, 400_000, InvoicePaid)
	d := buildInvoiceDetail(month, nil, nil, false)
	if d.Period.Label != "Tháng 12/2026" || d.Period.CycleNo != nil {
		t.Fatalf("month period = %+v", d.Period)
	}
	if d.Totals.Outstanding != 0 {
		t.Fatalf("overpaid outstanding must floor at zero, got %d", d.Totals.Outstanding)
	}
	void := f.repo.addInvoice(PeriodKindTeacherMonth, f.teacher.TeacherID, f.center, 300_000, 0, InvoiceVoid)
	if got := buildInvoiceDetail(void, nil, nil, false).Totals.Outstanding; got != 0 {
		t.Fatalf("a void invoice owes nothing, got %d", got)
	}
}

func newInvoiceHTTP(t *testing.T, f invoiceFixture) catalogHTTP {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	RegisterRoutes(r.Group("/api/v1"), NewHandler(f.svc),
		middleware.RequireAuth(config.JWTConfig{Secret: catalogTestSecret, AccessTTL: 15 * time.Minute}),
		middleware.ResolveScope(catalogScopeResolver{center: f.center, owner: f.owner.TeacherID}))
	return catalogHTTP{r: r, owner: f.owner.TeacherID}
}

// The invoice routes over HTTP: typed add, remove, and the detail read, with
// the owner gate on a cycle invoice and 404 for malformed ids.
func TestInvoiceRoutesHTTP(t *testing.T) {
	f := newInvoiceFixture()
	h := newInvoiceHTTP(t, f)
	inv := f.repo.addInvoice(PeriodKindClassCycle, f.teacher.TeacherID, f.center, 500_000, 0, InvoiceIssued)
	base := "/api/v1/invoices/" + inv.ID.String()

	code, env := h.do(t, f.owner.TeacherID, http.MethodPost, base+"/adjustments", `{"kind":"other_charge","reason":"Giáo trình","quantity":2,"unit_amount":50000}`)
	if code != http.StatusCreated {
		t.Fatalf("owner add: %d %+v", code, env.Error)
	}
	var added AdjustmentResponse
	if err := json.Unmarshal(env.Data, &added); err != nil {
		t.Fatal(err)
	}
	if added.Kind != AdjustmentOtherCharge || added.Amount != 100_000 || *added.Quantity != 2 || f.repo.inv(inv.ID).TotalDue != 600_000 {
		t.Fatalf("added = %+v", added)
	}

	code, env = h.do(t, f.owner.TeacherID, http.MethodPost, base+"/adjustments", `{"kind":"discount","amount":700000,"reason":"miễn toàn bộ"}`)
	if code != http.StatusConflict || env.Error == nil || env.Error.Code != CodeAdjustmentExceedsTotal {
		t.Fatalf("over-bound discount: %d %+v", code, env.Error)
	}

	// A member without ownership gets 403 on a cycle invoice, and the
	// detail is 404 for them.
	member := id.New()
	code, env = h.do(t, member, http.MethodPost, base+"/adjustments", `{"amount":-1,"reason":"sửa nhầm"}`)
	if code != http.StatusForbidden {
		t.Fatalf("member add: %d %+v", code, env.Error)
	}
	code, _ = h.do(t, member, http.MethodGet, base, "")
	if code != http.StatusNotFound {
		t.Fatalf("member read: %d", code)
	}

	code, env = h.do(t, f.owner.TeacherID, http.MethodGet, base, "")
	if code != http.StatusOK {
		t.Fatalf("owner read: %d %+v", code, env.Error)
	}
	var detail InvoiceDetailResponse
	if err := json.Unmarshal(env.Data, &detail); err != nil {
		t.Fatal(err)
	}
	if detail.ID != inv.ID || len(detail.Adjustments.OtherCharges) != 1 || detail.Totals.TotalDue != 600_000 {
		t.Fatalf("detail = %+v", detail)
	}

	adjPath := base + "/adjustments/" + added.ID.String()
	code, env = h.do(t, f.owner.TeacherID, http.MethodDelete, adjPath, "")
	if code != http.StatusOK {
		t.Fatalf("owner remove: %d %+v", code, env.Error)
	}
	var removed RemoveAdjustmentResponse
	if err := json.Unmarshal(env.Data, &removed); err != nil {
		t.Fatal(err)
	}
	if removed.Mode != RemoveModeReversed || removed.Reversal == nil || removed.Invoice.TotalDue != 500_000 {
		t.Fatalf("removed = %+v", removed)
	}
	code, env = h.do(t, f.owner.TeacherID, http.MethodDelete, adjPath, "")
	if code != http.StatusConflict || env.Error == nil || env.Error.Code != CodeAdjustmentNotRemovable {
		t.Fatalf("second remove: %d %+v", code, env.Error)
	}

	for _, path := range []string{
		"/api/v1/invoices/not-a-uuid",
		base + "/adjustments/not-a-uuid",
	} {
		method := http.MethodGet
		if path != "/api/v1/invoices/not-a-uuid" {
			method = http.MethodDelete
		}
		if code, _ := h.do(t, f.owner.TeacherID, method, path, ""); code != http.StatusNotFound {
			t.Fatalf("%s %s: want 404, got %d", method, path, code)
		}
	}
}
