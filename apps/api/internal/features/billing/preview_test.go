package billing

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/id"
)

// previewFakeRepository extends the base fakeRepository (service_test.go)
// with in-memory storage that actually reproduces upsert-on-natural-key
// semantics for invoices/invoice_lines, so Draft's idempotency and conflict
// guards are meaningfully exercised without a real database.
type previewFakeRepository struct {
	*fakeRepository
	tallies     map[uuid.UUID][]AttendanceTally // by period id
	invoices    map[uuid.UUID]*Invoice          // by invoice id
	lines       map[uuid.UUID]*InvoiceLine      // by line id
	adjustments map[uuid.UUID]int64             // by invoice id, test-seeded directly
}

func newPreviewFakeRepository() *previewFakeRepository {
	return &previewFakeRepository{
		fakeRepository: newFakeRepository(),
		tallies:        map[uuid.UUID][]AttendanceTally{},
		invoices:       map[uuid.UUID]*Invoice{},
		lines:          map[uuid.UUID]*InvoiceLine{},
		adjustments:    map[uuid.UUID]int64{},
	}
}

// TallyAttendance is keyed by period id in this fake's fixtures, but the
// real Repository takes the period's own start/end directly (no periodID) —
// tests always seed exactly one period per start/end pair, so resolving the
// id from f.periods first reproduces the same lookup.
func (f *previewFakeRepository) TallyAttendance(_ context.Context, _ authctx.Anchor, periodStart, periodEnd time.Time) ([]AttendanceTally, error) {
	for _, p := range f.periods {
		if p.PeriodStart.Equal(periodStart) && p.PeriodEnd.Equal(periodEnd) {
			return f.tallies[p.ID], nil
		}
	}
	return nil, nil
}

func (f *previewFakeRepository) AdjustmentTotals(_ context.Context, _ authctx.Anchor, periodID uuid.UUID) (map[uuid.UUID]int64, error) {
	out := map[uuid.UUID]int64{}
	for _, inv := range f.invoices {
		if inv.PeriodID != periodID {
			continue
		}
		if total, ok := f.adjustments[inv.ID]; ok {
			out[inv.ID] = total
		}
	}
	return out, nil
}

// PriorDebts mirrors the real query over the fake's invoices: billed
// invoices of the same teacher and center on periods that start before
// periodID's, summed per student and invoice contact, zero sums left out.
// With no student or contact rows to read, names come from the invoices'
// own snapshots.
func (f *previewFakeRepository) PriorDebts(_ context.Context, a authctx.Anchor, periodID uuid.UUID) ([]PriorDebt, error) {
	cur, ok := f.periods[periodID]
	if !ok || cur.TeacherID != a.TeacherID || cur.CenterID != a.CenterID {
		return nil, nil
	}
	sums := map[studentContact]PriorDebt{}
	var order []studentContact
	for _, inv := range f.invoices {
		bp, ok := f.periods[inv.PeriodID]
		if !ok || bp.TeacherID != cur.TeacherID || bp.CenterID != cur.CenterID || !bp.PeriodStart.Before(cur.PeriodStart) {
			continue
		}
		switch inv.Status {
		case InvoiceIssued, InvoicePartiallyPaid, InvoicePaid:
			key := studentContact{inv.StudentID, inv.ContactID}
			debt, seen := sums[key]
			if !seen {
				order = append(order, key)
			}
			debt.StudentID = inv.StudentID
			debt.ContactID = inv.ContactID
			debt.StudentName = inv.StudentName
			debt.ContactName = inv.ContactName
			debt.Amount += inv.TotalDue - inv.PaidAmount
			sums[key] = debt
		}
	}
	var out []PriorDebt
	for _, key := range order {
		if debt := sums[key]; debt.Amount != 0 {
			out = append(out, debt)
		}
	}
	return out, nil
}

func (f *previewFakeRepository) UpsertInvoice(_ context.Context, inv *Invoice) error {
	for _, existing := range f.invoices {
		if existing.PeriodID != inv.PeriodID || existing.StudentID != inv.StudentID {
			continue
		}
		if existing.Status != InvoiceDraft {
			return ErrInvoiceNotDraft
		}
		inv.ID = existing.ID
		inv.Status = existing.Status
		inv.CreatedAt = existing.CreatedAt
		cp := *inv
		f.invoices[inv.ID] = &cp
		return nil
	}
	cp := *inv
	f.invoices[inv.ID] = &cp
	return nil
}

func (f *previewFakeRepository) UpsertInvoiceLine(_ context.Context, line *InvoiceLine) error {
	for _, existing := range f.lines {
		if existing.InvoiceID != line.InvoiceID || existing.EnrollmentID != line.EnrollmentID {
			continue
		}
		line.ID = existing.ID
		cp := *line
		f.lines[line.ID] = &cp
		return nil
	}
	cp := *line
	f.lines[line.ID] = &cp
	return nil
}

func (f *previewFakeRepository) ZeroUnmatchedLines(_ context.Context, _ authctx.Anchor, invoiceID uuid.UUID, keepEnrollmentIDs []uuid.UUID) error {
	keep := make(map[uuid.UUID]bool, len(keepEnrollmentIDs))
	for _, eid := range keepEnrollmentIDs {
		keep[eid] = true
	}
	for _, line := range f.lines {
		if line.InvoiceID != invoiceID || keep[line.EnrollmentID] {
			continue
		}
		line.BillableCount, line.AbsentCount, line.Amount = 0, 0, 0
	}
	return nil
}

func (f *previewFakeRepository) ListInvoices(_ context.Context, _ authctx.Anchor, periodID uuid.UUID) ([]Invoice, error) {
	var out []Invoice
	for _, inv := range f.invoices {
		if inv.PeriodID == periodID {
			out = append(out, *inv)
		}
	}
	return out, nil
}

func (f *previewFakeRepository) GetInvoiceWithLines(_ context.Context, _ authctx.Anchor, invoiceID uuid.UUID) (*Invoice, []InvoiceLine, error) {
	inv, ok := f.invoices[invoiceID]
	if !ok {
		return nil, nil, ErrInvoiceNotFound
	}
	var lines []InvoiceLine
	for _, l := range f.lines {
		if l.InvoiceID == invoiceID {
			lines = append(lines, *l)
		}
	}
	cp := *inv
	return &cp, lines, nil
}

func newPreviewTestService() (*Service, *previewFakeRepository) {
	repo := newPreviewFakeRepository()
	return NewService(repo, noopTx{}, &fakePendingSource{}, nil), repo
}

// openPeriod inserts a period directly into the fake's map, bypassing
// EnsurePeriod so tests control period_start/period_end exactly.
func openPeriod(repo *previewFakeRepository, teacherID uuid.UUID, start, end time.Time, status string) Period {
	p := Period{
		ID: id.New(), TeacherID: teacherID, CenterID: id.New(), Year: int16(start.Year()), Month: int16(start.Month()), //nolint:gosec // test fixture, bounded input
		PeriodStart: start, PeriodEnd: end, Status: status,
	}
	repo.periods[p.ID] = p
	return p
}

// TestPreviewNeverCopiesEarlierPeriodDebt pins the per-period debt model: a
// student who still owes on the previous closed period's invoice but has no
// attendance this period gets no invoice here, and the enrolled student's
// preview carries only this period's charge. The old debt stays on its own
// invoice and is never counted a second time; it is only shown beside this
// period's figures as the live prior debt.
func TestPreviewNeverCopiesEarlierPeriodDebt(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPreviewTestService()
	teacherID := id.New()

	prev := openPeriod(repo, teacherID, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC), PeriodClosed)
	period := openPeriod(repo, teacherID, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC), PeriodOpen)
	period.CenterID = prev.CenterID
	repo.periods[period.ID] = period
	sc := authctx.Scope{TeacherID: teacherID, CenterID: period.CenterID}

	enrolledStudent, enrolledContact := id.New(), id.New()
	enrollmentID := id.New()
	classID := id.New()
	repo.tallies[period.ID] = []AttendanceTally{{
		EnrollmentID: enrollmentID, StudentID: enrolledStudent, ContactID: enrolledContact,
		StudentName: "Nguyen An", ContactName: "Mother of An",
		ClassID: classID, ClassName: "Toán 5", ClassStartDate: time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC),
		UnitPrice: 100_000, BillableCount: 4, AbsentCount: 1, PresentCount: 3,
	}}

	// Both students still owe on January's issued invoices.
	for sid, contactID := range map[uuid.UUID]uuid.UUID{enrolledStudent: enrolledContact, id.New(): id.New()} {
		inv := &Invoice{
			ID: id.New(), TeacherID: teacherID, CenterID: prev.CenterID, PeriodID: prev.ID,
			StudentID: sid, ContactID: contactID, CurrentCharge: 250_000, TotalDue: 250_000,
			Status: InvoiceIssued,
		}
		repo.invoices[inv.ID] = inv
	}

	resp, err := svc.Preview(ctx, sc, period.ID)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(resp.Invoices) != 1 {
		t.Fatalf("want only the enrolled student (no copied debtor), got %d invoices", len(resp.Invoices))
	}
	enrolled := resp.Invoices[0]
	if enrolled.StudentID != enrolledStudent {
		t.Fatalf("invoice must be the enrolled student, got %s", enrolled.StudentID)
	}
	if len(enrolled.Lines) != 1 {
		t.Fatalf("enrolled student must have exactly one line, got %d", len(enrolled.Lines))
	}
	line := enrolled.Lines[0]
	if line.ClassID != classID {
		t.Fatalf("line.class_id = %s, want %s (must come from the tally, not invoice_lines)", line.ClassID, classID)
	}
	if line.PresentCount != 3 {
		t.Fatalf("line.present_count = %d, want 3 (must come from the tally, not invoice_lines)", line.PresentCount)
	}
	if enrolled.OpeningBalance != 0 || enrolled.CurrentCharge != 400_000 || enrolled.TotalDue != 400_000 {
		t.Fatalf("want opening_balance=0 current_charge=400000 total_due=400000, got %+v", enrolled)
	}
	if resp.Totals.StudentCount != 1 || resp.Totals.TotalOpening != 0 || resp.Totals.TotalDue != 400_000 {
		t.Fatalf("totals must cover this period only, got %+v", resp.Totals)
	}
	if enrolled.PriorOutstanding != 250_000 {
		t.Fatalf("want January's debt shown as prior_outstanding=250000 beside, not inside, total_due; got %d", enrolled.PriorOutstanding)
	}
	// The other student owes only on January: listed apart, not copied into
	// an invoice, but still counted in the earlier-debt total.
	if len(resp.PriorOnly) != 1 || resp.PriorOnly[0].PriorOutstanding != 250_000 || resp.Totals.TotalPriorOutstanding != 500_000 {
		t.Fatalf("want the departed debtor in prior_only and both debts in total_prior_outstanding=500000; got prior_only=%+v total=%d",
			resp.PriorOnly, resp.Totals.TotalPriorOutstanding)
	}
	if enrolled.InvoiceID != nil {
		t.Fatalf("preview must never populate invoice_id, got %v", enrolled.InvoiceID)
	}
}

// TestPreviewPriorDebtCountsOnlyBilledEarlierInvoicesOfThisTeacher covers
// what the prior debt leaves out: a draft (not billed yet), a void
// (cancelled), a later period, and another teacher's period. A partly paid
// invoice counts its remainder and an overpaid one counts as a credit.
func TestPreviewPriorDebtCountsOnlyBilledEarlierInvoicesOfThisTeacher(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPreviewTestService()
	teacherID, otherTeacher := id.New(), id.New()
	day := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, time.UTC) }

	jan := openPeriod(repo, teacherID, day(1, 1), day(1, 31), PeriodClosed)
	feb := openPeriod(repo, teacherID, day(2, 1), day(2, 28), PeriodClosed)
	mar := openPeriod(repo, teacherID, day(3, 1), day(3, 31), PeriodOpen)
	apr := openPeriod(repo, teacherID, day(4, 1), day(4, 30), PeriodClosed)
	other := openPeriod(repo, otherTeacher, day(1, 1), day(1, 31), PeriodClosed)
	for _, p := range []*Period{&feb, &mar, &apr, &other} {
		p.CenterID = jan.CenterID
		repo.periods[p.ID] = *p
	}
	sc := authctx.Scope{TeacherID: teacherID, CenterID: jan.CenterID}

	debtor, creditor, enrollmentID := id.New(), id.New(), id.New()
	contactOf := map[uuid.UUID]uuid.UUID{debtor: id.New(), creditor: id.New()}
	repo.tallies[mar.ID] = []AttendanceTally{
		{EnrollmentID: enrollmentID, StudentID: debtor, ContactID: contactOf[debtor], StudentName: "An", UnitPrice: 100_000, BillableCount: 2},
		{EnrollmentID: id.New(), StudentID: creditor, ContactID: contactOf[creditor], StudentName: "Bình", UnitPrice: 100_000, BillableCount: 2},
	}
	seed := func(period Period, student uuid.UUID, status string, due, paid int64) {
		inv := &Invoice{
			ID: id.New(), TeacherID: period.TeacherID, CenterID: period.CenterID, PeriodID: period.ID,
			StudentID: student, ContactID: contactOf[student], CurrentCharge: due, TotalDue: due, PaidAmount: paid, Status: status,
		}
		repo.invoices[inv.ID] = inv
	}
	seed(jan, debtor, InvoicePartiallyPaid, 300_000, 100_000) // counts 200k
	seed(feb, debtor, InvoiceIssued, 150_000, 0)              // counts 150k
	seed(feb, debtor, InvoiceVoid, 900_000, 0)                // cancelled
	seed(apr, debtor, InvoiceIssued, 700_000, 0)              // later period
	seed(other, debtor, InvoiceIssued, 800_000, 0)            // another teacher
	seed(feb, creditor, InvoicePaid, 100_000, 160_000)        // overpaid: -60k

	resp, err := svc.Preview(ctx, sc, mar.ID)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	got := map[uuid.UUID]int64{}
	for _, inv := range resp.Invoices {
		got[inv.StudentID] = inv.PriorOutstanding
		if inv.TotalDue != 200_000 {
			t.Fatalf("prior debt must never enter total_due, got %+v", inv)
		}
	}
	if got[debtor] != 350_000 || got[creditor] != -60_000 {
		t.Fatalf("prior_outstanding = %v, want debtor 350000 and creditor -60000", got)
	}
	if resp.Totals.TotalPriorOutstanding != 290_000 {
		t.Fatalf("total_prior_outstanding = %d, want 290000", resp.Totals.TotalPriorOutstanding)
	}
}

// TestPreviewListsStudentsWhoOnlyOweOnEarlierPeriods pins that a student
// with earlier debt but no fee this period still shows on the review: in
// prior_only, not as an invoice row, and inside total_prior_outstanding, so
// the review's earlier-debt total matches what the reminders ask for. A
// departed family holding only a credit is listed too, but gets no
// reminder, so its credit stays out of the total.
func TestPreviewListsStudentsWhoOnlyOweOnEarlierPeriods(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPreviewTestService()
	teacherID := id.New()
	day := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, time.UTC) }
	jan := openPeriod(repo, teacherID, day(1, 1), day(1, 31), PeriodClosed)
	feb := openPeriod(repo, teacherID, day(2, 1), day(2, 28), PeriodOpen)
	feb.CenterID = jan.CenterID
	repo.periods[feb.ID] = feb
	sc := authctx.Scope{TeacherID: teacherID, CenterID: jan.CenterID}

	staying, leftOwing, leftInCredit, leftPaid := id.New(), id.New(), id.New(), id.New()
	stayingContact, leftOwingContact := id.New(), id.New()
	repo.tallies[feb.ID] = []AttendanceTally{
		{EnrollmentID: id.New(), StudentID: staying, ContactID: stayingContact, StudentName: "An", UnitPrice: 100_000, BillableCount: 2},
	}
	seed := func(student, contact uuid.UUID, name string, due, paid int64, status string) {
		inv := &Invoice{
			ID: id.New(), TeacherID: teacherID, CenterID: jan.CenterID, PeriodID: jan.ID,
			StudentID: student, ContactID: contact, StudentName: name, ContactName: "Phụ huynh " + name,
			CurrentCharge: due, TotalDue: due, PaidAmount: paid, Status: status,
		}
		repo.invoices[inv.ID] = inv
	}
	seed(staying, stayingContact, "An", 100_000, 0, InvoiceIssued)
	seed(leftOwing, leftOwingContact, "Cường", 300_000, 0, InvoiceIssued)
	seed(leftInCredit, id.New(), "Bảo", 100_000, 150_000, InvoicePaid)
	seed(leftPaid, id.New(), "Dung", 200_000, 200_000, InvoicePaid)

	resp, err := svc.Preview(ctx, sc, feb.ID)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(resp.Invoices) != 1 || resp.Invoices[0].StudentID != staying || resp.Invoices[0].PriorOutstanding != 100_000 {
		t.Fatalf("only the student billed this period is an invoice row, got %+v", resp.Invoices)
	}
	if len(resp.PriorOnly) != 2 {
		t.Fatalf("want the departed debtor and the departed creditor in prior_only (a settled one is left out), got %+v", resp.PriorOnly)
	}
	credit, owing := resp.PriorOnly[0], resp.PriorOnly[1] // sorted by name: Bảo, Cường
	if owing.StudentID != leftOwing || owing.ContactID != leftOwingContact || owing.StudentName != "Cường" ||
		owing.ContactName != "Phụ huynh Cường" || owing.PriorOutstanding != 300_000 {
		t.Fatalf("departed debtor row = %+v", owing)
	}
	if credit.StudentID != leftInCredit || credit.PriorOutstanding != -50_000 {
		t.Fatalf("departed creditor row = %+v", credit)
	}
	if resp.Totals.StudentCount != 1 || resp.Totals.TotalDue != 200_000 {
		t.Fatalf("prior-only students must not count as billed students, got %+v", resp.Totals)
	}
	if resp.Totals.TotalPriorOutstanding != 400_000 {
		t.Fatalf("total_prior_outstanding = %d, want 400000 (100000 + 300000; the unreminded credit left out)", resp.Totals.TotalPriorOutstanding)
	}

	first, err := svc.Preview(ctx, sc, jan.ID)
	if err != nil {
		t.Fatalf("preview of the first period: %v", err)
	}
	if first.PriorOnly == nil || len(first.PriorOnly) != 0 {
		t.Fatalf("a period with no earlier debt must send an empty prior_only list, got %#v", first.PriorOnly)
	}
}

// TestPreviewKeepsEarlierDebtWithTheContactItWasBilledTo pins that earlier
// debt follows the contact its invoices were addressed to — the one the
// period's reminder for it goes to — not the student's current contact. A
// student billed this period under a new contact shows no earlier debt on
// the row; the old contact's debt is listed under prior_only with that old
// contact.
func TestPreviewKeepsEarlierDebtWithTheContactItWasBilledTo(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPreviewTestService()
	teacherID := id.New()
	day := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, time.UTC) }
	jan := openPeriod(repo, teacherID, day(1, 1), day(1, 31), PeriodClosed)
	feb := openPeriod(repo, teacherID, day(2, 1), day(2, 28), PeriodOpen)
	feb.CenterID = jan.CenterID
	repo.periods[feb.ID] = feb
	sc := authctx.Scope{TeacherID: teacherID, CenterID: jan.CenterID}

	student, oldContact, newContact := id.New(), id.New(), id.New()
	repo.tallies[feb.ID] = []AttendanceTally{
		{EnrollmentID: id.New(), StudentID: student, ContactID: newContact, StudentName: "An", ContactName: "Anh Minh", UnitPrice: 100_000, BillableCount: 2},
	}
	inv := &Invoice{
		ID: id.New(), TeacherID: teacherID, CenterID: jan.CenterID, PeriodID: jan.ID,
		StudentID: student, ContactID: oldContact, StudentName: "An", ContactName: "Chị Hoa",
		CurrentCharge: 300_000, TotalDue: 300_000, Status: InvoiceIssued,
	}
	repo.invoices[inv.ID] = inv

	resp, err := svc.Preview(ctx, sc, feb.ID)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(resp.Invoices) != 1 || resp.Invoices[0].ContactID != newContact || resp.Invoices[0].PriorOutstanding != 0 {
		t.Fatalf("want February's row under the new contact with no earlier debt, got %+v", resp.Invoices)
	}
	want := []PriorOnlyStudent{{
		StudentID: student, ContactID: oldContact, StudentName: "An", ContactName: "Chị Hoa", PriorOutstanding: 300_000,
	}}
	if len(resp.PriorOnly) != 1 || resp.PriorOnly[0] != want[0] {
		t.Fatalf("prior_only = %+v, want %+v", resp.PriorOnly, want)
	}
	if resp.Totals.TotalPriorOutstanding != 300_000 {
		t.Fatalf("total_prior_outstanding = %d, want 300000", resp.Totals.TotalPriorOutstanding)
	}
}

// TestRemindedPriorTotalCountsTheFamiliesTheRemindersGoTo pins the review
// footer to the reminders: earlier debt is netted per contact, a contact
// billed this period counts whatever its sign (the message prints its debt
// or its credit), and any other contact counts only while it owes. An
// invoice with nothing charged or adjusted is voided at close, so it does
// not make its contact billed.
func TestRemindedPriorTotalCountsTheFamiliesTheRemindersGoTo(t *testing.T) {
	billedFamily, owingFamily, creditFamily, nettedFamily := id.New(), id.New(), id.New(), id.New()
	emptyInvoiceFamily, adjustedOnlyFamily := id.New(), id.New()
	compute := &PeriodCompute{
		Invoices: []ComputedInvoice{
			{StudentID: id.New(), ContactID: billedFamily, CurrentCharge: 200_000, TotalDue: 200_000},
			// Enrolled with no billable session: voided at close, no reminder.
			{StudentID: id.New(), ContactID: emptyInvoiceFamily},
			// No session but an adjustment: issued at close, reminded.
			{StudentID: id.New(), ContactID: adjustedOnlyFamily, AdjustmentTotal: -30_000, TotalDue: -30_000},
		},
		PriorDebts: []PriorDebt{
			// The billed family's two children: one in credit, one departed
			// and owing. The family nets to a credit and still counts.
			{StudentID: id.New(), ContactID: billedFamily, Amount: -80_000},
			{StudentID: id.New(), ContactID: billedFamily, Amount: 30_000},
			// Not billed this period: reminded while it owes.
			{StudentID: id.New(), ContactID: owingFamily, Amount: 200_000},
			// Not billed and only in credit: no reminder.
			{StudentID: id.New(), ContactID: creditFamily, Amount: -40_000},
			// Not billed, one child owing and one in credit, netting to a
			// credit: no reminder either.
			{StudentID: id.New(), ContactID: nettedFamily, Amount: 50_000},
			{StudentID: id.New(), ContactID: nettedFamily, Amount: -70_000},
			// Only an empty invoice this period and a credit: no reminder.
			{StudentID: id.New(), ContactID: emptyInvoiceFamily, Amount: -25_000},
			// An adjustment-only invoice bills the family: its credit counts.
			{StudentID: id.New(), ContactID: adjustedOnlyFamily, Amount: -10_000},
		},
	}
	if got := remindedPriorTotal(compute); got != 140_000 {
		t.Fatalf("remindedPriorTotal = %d, want 140000 (-50000 billed - 10000 adjusted-only + 200000 owing)", got)
	}
	resp := buildPreviewResponse(compute, nil)
	if resp.Totals.TotalPriorOutstanding != 140_000 {
		t.Fatalf("total_prior_outstanding = %d, want 140000", resp.Totals.TotalPriorOutstanding)
	}
	if len(resp.PriorOnly) != 8 {
		t.Fatalf("every earlier debt no invoice row shows is listed, credits included; got %d", len(resp.PriorOnly))
	}
}

func TestPreviewOmitsZeroedLineFromResponse(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPreviewTestService()
	teacherID := id.New()
	period := openPeriod(repo, teacherID, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC), PeriodOpen)
	sc := authctx.Scope{TeacherID: teacherID, CenterID: period.CenterID}

	studentID, contactID, enrollmentID, classID := id.New(), id.New(), id.New(), id.New()
	repo.tallies[period.ID] = []AttendanceTally{{
		EnrollmentID: enrollmentID, StudentID: studentID, ContactID: contactID,
		StudentName: "Le Chi", ContactName: "Mother of Chi",
		ClassID: classID, ClassName: "Văn 5", UnitPrice: 100_000,
		BillableCount: 0, AbsentCount: 0, PresentCount: 0,
	}}

	resp, err := svc.Preview(ctx, sc, period.ID)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(resp.Invoices) != 1 {
		t.Fatalf("want 1 invoice, got %d", len(resp.Invoices))
	}
	if len(resp.Invoices[0].Lines) != 0 {
		t.Fatalf("a line with billable_count=0 and absent_count=0 must be omitted, got %+v", resp.Invoices[0].Lines)
	}
}

func TestPreviewCrossTenantIsNotFound(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPreviewTestService()
	owner, stranger := id.New(), id.New()
	period := openPeriod(repo, owner, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC), PeriodOpen)

	_, err := svc.Preview(ctx, authctx.Scope{TeacherID: stranger, CenterID: period.CenterID}, period.ID)
	if apperror.From(err).Code != apperror.CodeNotFound {
		t.Fatalf("another teacher's period must read as 404, got %v", err)
	}
}

func TestDraftRefusesClosedPeriod(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPreviewTestService()
	teacherID := id.New()
	period := openPeriod(repo, teacherID, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC), PeriodClosed)
	sc := authctx.Scope{TeacherID: teacherID, CenterID: period.CenterID}

	_, err := svc.Draft(ctx, sc, period.ID)
	if apperror.From(err).Code != apperror.CodeConflict {
		t.Fatalf("draft on a closed period must be 409, got %v", err)
	}
	if len(repo.invoices) != 0 {
		t.Fatalf("a refused draft must write nothing, got %d invoices", len(repo.invoices))
	}
}

func TestDraftIsIdempotentAcrossCalls(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPreviewTestService()
	teacherID := id.New()
	period := openPeriod(repo, teacherID, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC), PeriodOpen)
	sc := authctx.Scope{TeacherID: teacherID, CenterID: period.CenterID}

	studentID, contactID, enrollmentID, classID := id.New(), id.New(), id.New(), id.New()
	repo.tallies[period.ID] = []AttendanceTally{{
		EnrollmentID: enrollmentID, StudentID: studentID, ContactID: contactID,
		StudentName: "Pham Dung", ContactName: "Mother of Dung",
		ClassID: classID, ClassName: "Anh 5", UnitPrice: 120_000,
		BillableCount: 3, AbsentCount: 0, PresentCount: 3,
	}}

	first, err := svc.Draft(ctx, sc, period.ID)
	if err != nil {
		t.Fatalf("first draft: %v", err)
	}
	second, err := svc.Draft(ctx, sc, period.ID)
	if err != nil {
		t.Fatalf("second draft: %v", err)
	}

	if len(repo.invoices) != 1 {
		t.Fatalf("a second draft must not create a second invoice, got %d", len(repo.invoices))
	}
	if len(repo.lines) != 1 {
		t.Fatalf("a second draft must not create a second line, got %d", len(repo.lines))
	}
	if first.Invoices[0].InvoiceID == nil || second.Invoices[0].InvoiceID == nil {
		t.Fatalf("draft must populate invoice_id")
	}
	if *first.Invoices[0].InvoiceID != *second.Invoices[0].InvoiceID {
		t.Fatalf("re-drafting must keep the same invoice id, got %s then %s",
			*first.Invoices[0].InvoiceID, *second.Invoices[0].InvoiceID)
	}
	if first.Invoices[0].TotalDue != 360_000 || second.Invoices[0].TotalDue != 360_000 {
		t.Fatalf("total_due must be 3*120000=360000, got %d then %d",
			first.Invoices[0].TotalDue, second.Invoices[0].TotalDue)
	}

	invoice, ok := repo.invoices[*first.Invoices[0].InvoiceID]
	if !ok {
		t.Fatalf("drafted invoice must be persisted")
	}
	if invoice.CenterID != sc.CenterID {
		t.Fatalf("drafted invoice must inherit the period's own center_id, got %s want %s", invoice.CenterID, sc.CenterID)
	}
}

func TestDraftRefusesWhenInvoiceAlreadyIssued(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPreviewTestService()
	teacherID := id.New()
	period := openPeriod(repo, teacherID, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC), PeriodOpen)
	sc := authctx.Scope{TeacherID: teacherID, CenterID: period.CenterID}

	studentID, contactID, enrollmentID, classID := id.New(), id.New(), id.New(), id.New()
	repo.tallies[period.ID] = []AttendanceTally{{
		EnrollmentID: enrollmentID, StudentID: studentID, ContactID: contactID,
		StudentName: "Vo Em", ContactName: "Mother of Em",
		ClassID: classID, ClassName: "Lý 5", UnitPrice: 100_000,
		BillableCount: 2, AbsentCount: 0, PresentCount: 2,
	}}
	issued := &Invoice{
		ID: id.New(), TeacherID: teacherID, CenterID: period.CenterID, PeriodID: period.ID, StudentID: studentID, ContactID: contactID,
		StudentName: "Vo Em", ContactName: "Mother of Em",
		CurrentCharge: 200_000, TotalDue: 200_000, Status: InvoiceIssued,
	}
	repo.invoices[issued.ID] = issued

	_, err := svc.Draft(ctx, sc, period.ID)
	if apperror.From(err).Code != apperror.CodeConflict {
		t.Fatalf("draft against an issued invoice must be 409, got %v", err)
	}
	if len(repo.invoices) != 1 {
		t.Fatalf("nothing must be mutated on refusal, got %d invoices", len(repo.invoices))
	}
	if repo.invoices[issued.ID].Status != InvoiceIssued || repo.invoices[issued.ID].TotalDue != 200_000 {
		t.Fatalf("the existing issued invoice must be untouched, got %+v", repo.invoices[issued.ID])
	}
}

func TestDraftReflectsAdjustmentTotalIntoTotalDue(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPreviewTestService()
	teacherID := id.New()
	period := openPeriod(repo, teacherID, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC), PeriodOpen)
	sc := authctx.Scope{TeacherID: teacherID, CenterID: period.CenterID}

	studentID, contactID, enrollmentID, classID := id.New(), id.New(), id.New(), id.New()
	repo.tallies[period.ID] = []AttendanceTally{{
		EnrollmentID: enrollmentID, StudentID: studentID, ContactID: contactID,
		StudentName: "Do Giang", ContactName: "Mother of Giang",
		ClassID: classID, ClassName: "Hóa 5", UnitPrice: 100_000,
		BillableCount: 2, AbsentCount: 0, PresentCount: 2,
	}}

	first, err := svc.Draft(ctx, sc, period.ID)
	if err != nil {
		t.Fatalf("first draft: %v", err)
	}
	if first.Invoices[0].TotalDue != 200_000 {
		t.Fatalf("total_due before any adjustment = %d, want 200000", first.Invoices[0].TotalDue)
	}

	// Simulate an adjustment recorded directly against the drafted invoice,
	// bypassing phase 4's own service — the point being asserted is that a
	// re-draft never destroys it and folds it into total_due.
	invoiceID := *first.Invoices[0].InvoiceID
	repo.adjustments[invoiceID] = -20_000

	second, err := svc.Draft(ctx, sc, period.ID)
	if err != nil {
		t.Fatalf("second draft: %v", err)
	}
	if second.Invoices[0].AdjustmentTotal != -20_000 {
		t.Fatalf("adjustment_total = %d, want -20000", second.Invoices[0].AdjustmentTotal)
	}
	if second.Invoices[0].TotalDue != 180_000 {
		t.Fatalf("total_due = %d, want 200000-20000=180000", second.Invoices[0].TotalDue)
	}
	if len(repo.invoices) != 1 {
		t.Fatalf("re-draft must not create a second invoice, got %d", len(repo.invoices))
	}
}
