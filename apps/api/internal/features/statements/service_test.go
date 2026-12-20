package statements

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/id"
	"teka/apps/api/internal/shared/pagination"
)

// --- noopTx ---

// noopTx runs fn directly — the fakeRepository below has no real transaction
// boundary to join, so Generate's WithinTx wrapper is a pass-through in unit
// tests.
type noopTx struct{}

func (noopTx) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}

// --- fakeRepository ---

type statementKey struct {
	contactID uuid.UUID
	periodID  uuid.UUID
	// classID is uuid.Nil for a family statement — mirroring how the two
	// partial unique indexes keep family rows and class copies from ever
	// conflicting with each other.
	classID uuid.UUID
}

// classPeriodKey addresses the class-scoped fixtures (targets, totals,
// lines) the class copy queries are keyed by.
type classPeriodKey struct {
	periodID uuid.UUID
	classID  uuid.UUID
}

// classAccessEntry is one class's existence + the caller's stint standing on
// it, as ClassSendAccess reports them.
type classAccessEntry struct {
	sendable bool
	readable bool
}

// fakeRepository is an in-memory Repository enforcing the same upsert
// invariant the SQL layer's partial unique index and guarded ON CONFLICT do:
// one row per (contact_id, period_id), a revoked row is never resurrected,
// and a refresh never touches token_hash.
type fakeRepository struct {
	periods map[uuid.UUID]PeriodInfo
	targets map[uuid.UUID][]TargetContact
	totals  map[uuid.UUID]map[uuid.UUID]int64
	prior   map[uuid.UUID]map[uuid.UUID]PriorDebt

	byKey map[statementKey]*Statement
	byID  map[uuid.UUID]*Statement

	periodInvoiceLines map[uuid.UUID][]InvoiceLineRow

	classAccess            map[uuid.UUID]classAccessEntry
	classTargets           map[classPeriodKey][]TargetContact
	classTotals            map[classPeriodKey]map[uuid.UUID]int64
	classPeriodInvoiceRows map[classPeriodKey][]InvoiceLineRow
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{
		periods: map[uuid.UUID]PeriodInfo{},
		targets: map[uuid.UUID][]TargetContact{},
		totals:  map[uuid.UUID]map[uuid.UUID]int64{},
		prior:   map[uuid.UUID]map[uuid.UUID]PriorDebt{},
		byKey:   map[statementKey]*Statement{},
		byID:    map[uuid.UUID]*Statement{},

		periodInvoiceLines: map[uuid.UUID][]InvoiceLineRow{},

		classAccess:            map[uuid.UUID]classAccessEntry{},
		classTargets:           map[classPeriodKey][]TargetContact{},
		classTotals:            map[classPeriodKey]map[uuid.UUID]int64{},
		classPeriodInvoiceRows: map[classPeriodKey][]InvoiceLineRow{},
	}
}

// setPeriod records a billing period's status and owning teacher — the
// GetPeriodStatus fixture every Generate/Revoke test needs, mirroring the
// (status, teacher_id) pair the real repository reads off billing_periods.
func (f *fakeRepository) setPeriod(periodID uuid.UUID, status string, teacherID uuid.UUID) {
	f.periods[periodID] = PeriodInfo{Status: status, TeacherID: teacherID, Year: new(2026), Month: new(11)}
}

func (f *fakeRepository) GetPeriodStatus(_ context.Context, sc authctx.Scope, periodID uuid.UUID) (PeriodInfo, error) {
	info, ok := f.periods[periodID]
	if !ok {
		return PeriodInfo{}, ErrPeriodNotFound
	}
	if !sc.IsOwner && info.TeacherID != sc.TeacherID {
		return PeriodInfo{}, ErrPeriodNotFound
	}
	return info, nil
}

func (f *fakeRepository) GetPeriodStatusRead(_ context.Context, sc authctx.Scope, periodID uuid.UUID) (PeriodInfo, error) {
	info, ok := f.periods[periodID]
	if !ok {
		return PeriodInfo{}, ErrPeriodNotFound
	}
	if !sc.CenterWideFor(authctx.PermStatementsViewAll) && info.TeacherID != sc.TeacherID {
		return PeriodInfo{}, ErrPeriodNotFound
	}
	return info, nil
}

func (f *fakeRepository) GetPeriodStatusCenter(_ context.Context, _ authctx.Scope, periodID uuid.UUID) (PeriodInfo, error) {
	info, ok := f.periods[periodID]
	if !ok {
		return PeriodInfo{}, ErrPeriodNotFound
	}
	return info, nil
}

func (f *fakeRepository) ClassSendAccess(_ context.Context, _ authctx.Scope, classID uuid.UUID, _ []string) (bool, bool, error) {
	entry, ok := f.classAccess[classID]
	if !ok {
		return false, false, ErrClassNotFound
	}
	return entry.sendable, entry.readable, nil
}

func (f *fakeRepository) TargetContacts(_ context.Context, _ authctx.Anchor, periodID uuid.UUID) ([]TargetContact, error) {
	return f.targets[periodID], nil
}

func (f *fakeRepository) TargetContactsClass(_ context.Context, _ authctx.Anchor, periodID, classID uuid.UUID) ([]TargetContact, error) {
	return f.classTargets[classPeriodKey{periodID: periodID, classID: classID}], nil
}

func (f *fakeRepository) ContactClassTotals(_ context.Context, _ authctx.Anchor, periodID, classID uuid.UUID) (map[uuid.UUID]int64, error) {
	return f.classTotals[classPeriodKey{periodID: periodID, classID: classID}], nil
}

func (f *fakeRepository) ContactOutstanding(_ context.Context, _ authctx.Anchor, periodID uuid.UUID) (map[uuid.UUID]int64, error) {
	return f.totals[periodID], nil
}

func (f *fakeRepository) PriorOutstandingByContact(_ context.Context, _ authctx.Anchor, periodID uuid.UUID) (map[uuid.UUID]PriorDebt, error) {
	return f.prior[periodID], nil
}

func (f *fakeRepository) UpsertStatement(_ context.Context, a authctx.Anchor, stmt *Statement) (created, skippedRevoked bool, err error) {
	stmt.TeacherID = a.TeacherID
	stmt.CenterID = a.CenterID
	key := statementKey{contactID: stmt.ContactID, periodID: stmt.PeriodID}
	if stmt.ClassID != nil {
		key.classID = *stmt.ClassID
	}

	existing, ok := f.byKey[key]
	if !ok {
		row := *stmt
		f.byKey[key] = &row
		f.byID[row.ID] = &row
		return true, false, nil
	}
	if existing.RevokedAt != nil {
		return false, true, nil
	}
	// Refresh only total_due/updated_at; the persisted id/token_hash win over
	// the freshly-built candidate, exactly like the SQL upsert's RETURNING.
	existing.TotalDue = stmt.TotalDue
	existing.UpdatedAt = time.Now()
	*stmt = *existing
	return false, false, nil
}

func (f *fakeRepository) ListByPeriod(_ context.Context, sc authctx.Scope, periodID uuid.UUID, _ pagination.Params) ([]Row, int64, error) {
	var out []Row
	for _, s := range f.byID {
		if (sc.IsOwner || s.TeacherID == sc.TeacherID) && s.PeriodID == periodID && s.ClassID == nil {
			out = append(out, Row{Statement: *s})
		}
	}
	return out, int64(len(out)), nil
}

func (f *fakeRepository) ListByPeriodClass(_ context.Context, _ authctx.Scope, periodID, classID uuid.UUID, _ pagination.Params) ([]Row, int64, error) {
	var out []Row
	for _, s := range f.byID {
		if s.PeriodID == periodID && s.ClassID != nil && *s.ClassID == classID {
			out = append(out, Row{Statement: *s})
		}
	}
	return out, int64(len(out)), nil
}

func (f *fakeRepository) GetByID(_ context.Context, sc authctx.Scope, statementID uuid.UUID) (*Row, error) {
	s, ok := f.byID[statementID]
	if !ok || (!sc.IsOwner && s.TeacherID != sc.TeacherID) {
		return nil, ErrNotFound
	}
	return &Row{Statement: *s}, nil
}

func (f *fakeRepository) Revoke(_ context.Context, sc authctx.Scope, statementID uuid.UUID) error {
	s, ok := f.byID[statementID]
	if !ok || (!sc.IsOwner && s.TeacherID != sc.TeacherID) {
		return ErrNotFound
	}
	if s.RevokedAt == nil {
		now := time.Now()
		s.RevokedAt = &now
	}
	return nil
}

func (f *fakeRepository) PeriodInvoiceLines(_ context.Context, _ authctx.Anchor, periodID uuid.UUID) ([]InvoiceLineRow, error) {
	return f.periodInvoiceLines[periodID], nil
}

func (f *fakeRepository) PeriodClassInvoiceLines(_ context.Context, _ authctx.Anchor, periodID, classID uuid.UUID) ([]InvoiceLineRow, error) {
	return f.classPeriodInvoiceRows[classPeriodKey{periodID: periodID, classID: classID}], nil
}

// The cycle reads are exercised against Postgres; the fake knows no cycle.

func (f *fakeRepository) CycleTargets(context.Context, authctx.Anchor, uuid.UUID) ([]CycleTarget, error) {
	return nil, nil
}

func (f *fakeRepository) CycleHeader(context.Context, authctx.Anchor, uuid.UUID) (CycleHeader, error) {
	return CycleHeader{}, ErrPeriodNotFound
}

func (f *fakeRepository) CycleWeekdays(context.Context, authctx.Anchor, uuid.UUID, time.Time, time.Time) ([]int, error) {
	return nil, nil
}

func (f *fakeRepository) GroupNoticeCycleTerms(context.Context, authctx.Anchor, uuid.UUID) (groupNoticeCycleTerms, error) {
	return groupNoticeCycleTerms{}, ErrPeriodNotFound
}

func (f *fakeRepository) GroupNoticeMonth(context.Context, authctx.Anchor, uuid.UUID, uuid.UUID) (groupNoticeMonthRow, error) {
	return groupNoticeMonthRow{}, ErrPeriodNotFound
}

func (f *fakeRepository) LatestGroupNoticePeriod(context.Context, authctx.Scope, uuid.UUID, bool) (uuid.UUID, bool, error) {
	return uuid.UUID{}, false, nil
}

func (f *fakeRepository) CycleInvoices(context.Context, authctx.Anchor, uuid.UUID, CycleInvoiceFilter) ([]CycleInvoiceRow, error) {
	return nil, nil
}

func (f *fakeRepository) CycleAdjustments(context.Context, authctx.Anchor, []uuid.UUID) ([]CycleAdjustmentRow, error) {
	return nil, nil
}

func (f *fakeRepository) InvoicePeriod(context.Context, authctx.Scope, uuid.UUID) (InvoicePeriodRef, error) {
	return InvoicePeriodRef{}, ErrInvoiceNotFound
}

// --- tests ---

func TestGenerateOpenPeriodIsConflict(t *testing.T) {
	repo := newFakeRepository()
	teacherID, centerID, periodID := id.New(), id.New(), id.New()
	repo.setPeriod(periodID, "open", teacherID)
	svc := NewService(repo, noopTx{})
	sc := authctx.Scope{TeacherID: teacherID, CenterID: centerID}

	_, err := svc.Generate(context.Background(), sc, periodID)
	if apperror.From(err).Code != apperror.CodeConflict {
		t.Fatalf("want CONFLICT for an open period, got %v", err)
	}
}

func TestGenerateUnknownPeriodIsNotFound(t *testing.T) {
	repo := newFakeRepository()
	svc := NewService(repo, noopTx{})
	sc := authctx.Scope{TeacherID: id.New(), CenterID: id.New()}

	_, err := svc.Generate(context.Background(), sc, id.New())
	if apperror.From(err).Code != apperror.CodeNotFound {
		t.Fatalf("want NOT_FOUND for an unknown period, got %v", err)
	}
}

func TestGenerateCreatesOneStatementPerTargetContact(t *testing.T) {
	repo := newFakeRepository()
	teacherID, centerID, periodID := id.New(), id.New(), id.New()
	contactA, contactB := id.New(), id.New()
	repo.setPeriod(periodID, periodStatusClosed, teacherID)
	repo.targets[periodID] = []TargetContact{
		{ContactID: contactA, FullName: "Chị Hoa", Phone: new("+84912345678")},
		{ContactID: contactB, FullName: "Anh Tuấn", Phone: new("+84912345679")},
	}
	repo.totals[periodID] = map[uuid.UUID]int64{contactA: 500_000, contactB: 750_000}
	svc := NewService(repo, noopTx{})
	sc := authctx.Scope{TeacherID: teacherID, CenterID: centerID}

	result, err := svc.Generate(context.Background(), sc, periodID)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if result.Created != 2 || result.Refreshed != 0 || result.SkippedRevoked != 0 {
		t.Fatalf("want 2 created, 0 refreshed, 0 skipped, got %+v", result)
	}
	if len(result.Statements) != 2 {
		t.Fatalf("want 2 statements returned, got %d", len(result.Statements))
	}
	if len(result.Statements[0].TokenHash) != 32 || string(result.Statements[0].TokenHash) == string(result.Statements[1].TokenHash) {
		t.Fatal("every new statement must get its own random 32-byte token_hash")
	}
	for _, row := range result.Statements {
		if row.TeacherID != teacherID {
			t.Fatalf("statement must carry the calling teacher, got %s", row.TeacherID)
		}
		want := repo.totals[periodID][row.ContactID]
		if row.TotalDue != want {
			t.Fatalf("contact %s: total_due = %d, want %d", row.ContactID, row.TotalDue, want)
		}
	}
}

func TestGenerateTwiceRefreshesTotalDueKeepsToken(t *testing.T) {
	repo := newFakeRepository()
	teacherID, centerID, periodID := id.New(), id.New(), id.New()
	contactID := id.New()
	repo.setPeriod(periodID, periodStatusClosed, teacherID)
	repo.targets[periodID] = []TargetContact{{ContactID: contactID, FullName: "Chị Hoa", Phone: new("+84912345678")}}
	repo.totals[periodID] = map[uuid.UUID]int64{contactID: 500_000}
	svc := NewService(repo, noopTx{})
	sc := authctx.Scope{TeacherID: teacherID, CenterID: centerID}
	ctx := context.Background()

	first, err := svc.Generate(ctx, sc, periodID)
	if err != nil {
		t.Fatalf("first generate: %v", err)
	}
	firstStatement := first.Statements[0]

	repo.totals[periodID] = map[uuid.UUID]int64{contactID: 900_000}
	second, err := svc.Generate(ctx, sc, periodID)
	if err != nil {
		t.Fatalf("second generate: %v", err)
	}
	if second.Created != 0 || second.Refreshed != 1 {
		t.Fatalf("want 0 created, 1 refreshed on the second run, got %+v", second)
	}
	secondStatement := second.Statements[0]

	if secondStatement.ID != firstStatement.ID {
		t.Fatalf("refresh must keep the same statement id, got %s want %s", secondStatement.ID, firstStatement.ID)
	}
	if string(secondStatement.TokenHash) != string(firstStatement.TokenHash) {
		t.Fatal("refresh must never rotate token_hash")
	}
	if secondStatement.TotalDue != 900_000 {
		t.Fatalf("total_due must be refreshed, got %d", secondStatement.TotalDue)
	}
}

func TestGenerateSkipsRevokedStatementWithoutResurrectingIt(t *testing.T) {
	repo := newFakeRepository()
	teacherID, centerID, periodID := id.New(), id.New(), id.New()
	contactID := id.New()
	repo.setPeriod(periodID, periodStatusClosed, teacherID)
	repo.targets[periodID] = []TargetContact{{ContactID: contactID, FullName: "Chị Hoa", Phone: new("+84912345678")}}
	repo.totals[periodID] = map[uuid.UUID]int64{contactID: 500_000}
	svc := NewService(repo, noopTx{})
	sc := authctx.Scope{TeacherID: teacherID, CenterID: centerID}
	ctx := context.Background()

	first, err := svc.Generate(ctx, sc, periodID)
	if err != nil {
		t.Fatalf("first generate: %v", err)
	}
	if err := svc.Revoke(ctx, sc, first.Statements[0].ID); err != nil {
		t.Fatalf("revoke: %v", err)
	}

	repo.totals[periodID] = map[uuid.UUID]int64{contactID: 999_000}
	second, err := svc.Generate(ctx, sc, periodID)
	if err != nil {
		t.Fatalf("second generate: %v", err)
	}
	if second.Created != 0 || second.Refreshed != 0 || second.SkippedRevoked != 1 {
		t.Fatalf("want the revoked statement skipped not resurrected, got %+v", second)
	}
	if len(second.Statements) != 0 {
		t.Fatalf("a skipped-revoked statement must not appear in the returned list, got %d", len(second.Statements))
	}

	stored, err := repo.GetByID(ctx, sc, first.Statements[0].ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if stored.TotalDue != 500_000 {
		t.Fatalf("a revoked statement's total_due must stay frozen, got %d", stored.TotalDue)
	}
}

// TestGenerateAddsFamiliesWhoOnlyOweOnEarlierPeriods covers a child who
// left: the family has no invoice this period but still owes on an earlier
// one, so it gets a statement whose total is that debt. A family whose only
// balance is a credit gets none.
func TestGenerateAddsFamiliesWhoOnlyOweOnEarlierPeriods(t *testing.T) {
	repo := newFakeRepository()
	teacherID, centerID, periodID := id.New(), id.New(), id.New()
	billed, debtor, creditor := id.New(), id.New(), id.New()
	repo.setPeriod(periodID, periodStatusClosed, teacherID)
	repo.targets[periodID] = []TargetContact{{ContactID: billed, FullName: "Chị Hoa", Phone: new("+84912345678")}}
	repo.totals[periodID] = map[uuid.UUID]int64{billed: 400_000}
	repo.prior[periodID] = map[uuid.UUID]PriorDebt{
		billed:   {TargetContact: TargetContact{ContactID: billed, FullName: "Chị Hoa"}, Amount: 250_000},
		debtor:   {TargetContact: TargetContact{ContactID: debtor, FullName: "Anh Tuấn", Phone: new("+84912345679")}, Amount: 100_000},
		creditor: {TargetContact: TargetContact{ContactID: creditor, FullName: "Chị Mai"}, Amount: -50_000},
	}
	svc := NewService(repo, noopTx{})
	sc := authctx.Scope{TeacherID: teacherID, CenterID: centerID}

	result, err := svc.Generate(context.Background(), sc, periodID)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	totals := map[uuid.UUID]int64{}
	for _, row := range result.Statements {
		totals[row.ContactID] = row.TotalDue
	}
	want := map[uuid.UUID]int64{billed: 650_000, debtor: 100_000}
	if len(totals) != len(want) {
		t.Fatalf("statements = %v, want %v", totals, want)
	}
	for contactID, amount := range want {
		if totals[contactID] != amount {
			t.Fatalf("contact %s: total_due = %d, want %d", contactID, totals[contactID], amount)
		}
	}
}

func TestGenerateSnapshotNeverGoesBelowZero(t *testing.T) {
	repo := newFakeRepository()
	teacherID, centerID, periodID, contactID := id.New(), id.New(), id.New(), id.New()
	repo.setPeriod(periodID, periodStatusClosed, teacherID)
	repo.targets[periodID] = []TargetContact{{ContactID: contactID, FullName: "Chị Hoa", Phone: new("+84912345678")}}
	repo.totals[periodID] = map[uuid.UUID]int64{contactID: 100_000}
	repo.prior[periodID] = map[uuid.UUID]PriorDebt{
		contactID: {TargetContact: TargetContact{ContactID: contactID, FullName: "Chị Hoa"}, Amount: -300_000},
	}
	svc := NewService(repo, noopTx{})

	result, err := svc.Generate(context.Background(), authctx.Scope{TeacherID: teacherID, CenterID: centerID}, periodID)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if got := result.Statements[0].TotalDue; got != 0 {
		t.Fatalf("a credit covering the period must snapshot 0, got %d", got)
	}
}

func TestPeriodFiguresCarriesPriorDebtAndPriorOnlyFamilies(t *testing.T) {
	repo := newFakeRepository()
	teacherID, centerID, periodID := id.New(), id.New(), id.New()
	billed, debtor, creditor, invoiceID := id.New(), id.New(), id.New(), id.New()
	repo.setPeriod(periodID, periodStatusClosed, teacherID)
	repo.periodInvoiceLines[periodID] = []InvoiceLineRow{{
		InvoiceID: invoiceID, ContactID: billed, StudentName: "An", ContactName: "Chị Hoa",
		CurrentCharge: 400_000, TotalDue: 400_000, PaidAmount: 100_000,
	}}
	repo.prior[periodID] = map[uuid.UUID]PriorDebt{
		billed:   {TargetContact: TargetContact{ContactID: billed, FullName: "Chị Hoa"}, Amount: 250_000},
		debtor:   {TargetContact: TargetContact{ContactID: debtor, FullName: "Anh Tuấn"}, Amount: 100_000},
		creditor: {TargetContact: TargetContact{ContactID: creditor, FullName: "Chị Mai"}, Amount: -50_000},
	}
	svc := NewService(repo, noopTx{})

	figures, err := svc.PeriodFigures(context.Background(), authctx.Scope{TeacherID: teacherID, CenterID: centerID}, periodID)
	if err != nil {
		t.Fatalf("period figures: %v", err)
	}
	if len(figures) != 2 {
		t.Fatalf("want the billed family and the prior-only debtor, got %d entries", len(figures))
	}
	hoa := figures[billed]
	if hoa.Outstanding != 300_000 || hoa.PriorOutstanding != 250_000 || hoa.AmountToPay() != 550_000 {
		t.Fatalf("billed family figures = %+v", hoa)
	}
	if hoa.PeriodLabel != "11/2026" || len(hoa.Children) != 1 {
		t.Fatalf("billed family label/children = %q/%d", hoa.PeriodLabel, len(hoa.Children))
	}
	tuan := figures[debtor]
	if tuan.ContactName != "Anh Tuấn" || tuan.PeriodLabel != "11/2026" || len(tuan.Children) != 0 {
		t.Fatalf("prior-only family = %+v", tuan)
	}
	if tuan.Outstanding != 0 || tuan.AmountToPay() != 100_000 {
		t.Fatalf("prior-only family must owe exactly its prior debt, got %+v", tuan)
	}
	if _, ok := figures[creditor]; ok {
		t.Fatal("a family with only a credit has nothing to be asked for")
	}
}

func TestListTranslatesUnknownPeriodAsNotFound(t *testing.T) {
	svc := NewService(newFakeRepository(), noopTx{})
	sc := authctx.Scope{TeacherID: id.New(), CenterID: id.New()}

	_, _, err := svc.List(context.Background(), sc, id.New(), pagination.Params{})
	if apperror.From(err).Code != apperror.CodeNotFound {
		t.Fatalf("want NOT_FOUND, got %v", err)
	}
}

func TestRevokeIsIdempotent(t *testing.T) {
	repo := newFakeRepository()
	teacherID, centerID, periodID, contactID := id.New(), id.New(), id.New(), id.New()
	repo.setPeriod(periodID, periodStatusClosed, teacherID)
	repo.targets[periodID] = []TargetContact{{ContactID: contactID, FullName: "Chị Hoa", Phone: new("+84912345678")}}
	repo.totals[periodID] = map[uuid.UUID]int64{contactID: 500_000}
	svc := NewService(repo, noopTx{})
	sc := authctx.Scope{TeacherID: teacherID, CenterID: centerID}
	ctx := context.Background()

	result, err := svc.Generate(ctx, sc, periodID)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	statementID := result.Statements[0].ID

	if err := svc.Revoke(ctx, sc, statementID); err != nil {
		t.Fatalf("first revoke: %v", err)
	}
	if err := svc.Revoke(ctx, sc, statementID); err != nil {
		t.Fatalf("second revoke must be a no-op success, got %v", err)
	}
}

func TestRevokeOtherTeachersStatementIsNotFound(t *testing.T) {
	repo := newFakeRepository()
	teacherID, centerID, periodID, contactID := id.New(), id.New(), id.New(), id.New()
	repo.setPeriod(periodID, periodStatusClosed, teacherID)
	repo.targets[periodID] = []TargetContact{{ContactID: contactID, FullName: "Chị Hoa", Phone: new("+84912345678")}}
	repo.totals[periodID] = map[uuid.UUID]int64{contactID: 500_000}
	svc := NewService(repo, noopTx{})
	sc := authctx.Scope{TeacherID: teacherID, CenterID: centerID}
	ctx := context.Background()

	result, err := svc.Generate(ctx, sc, periodID)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	otherSc := authctx.Scope{TeacherID: id.New(), CenterID: centerID}
	err = svc.Revoke(ctx, otherSc, result.Statements[0].ID)
	if apperror.From(err).Code != apperror.CodeNotFound {
		t.Fatalf("cross-tenant revoke must be NOT_FOUND, got %v", err)
	}
}

// Parents no longer receive a statement link, so the deprecated url field is
// empty for every caller — owner and oversight included.
func TestToResponseURLIsAlwaysEmpty(t *testing.T) {
	svc := NewService(newFakeRepository(), noopTx{})
	row := Row{Statement: Statement{ID: id.New(), TotalDue: 500_000}}

	resp := svc.ToResponse(authctx.Scope{IsOwner: true}, row)
	if resp.URL != "" {
		t.Fatalf("url = %q, want empty", resp.URL)
	}
}

func TestToResponseMasksPhoneWithoutContactsViewAll(t *testing.T) {
	svc := NewService(newFakeRepository(), noopTx{})
	row := Row{Statement: Statement{ID: id.New(), TotalDue: 500_000}, ContactPhone: new("+84900000000")}

	resp := svc.ToResponse(authctx.Scope{}, row)
	if resp.Phone != nil {
		t.Fatalf("a caller without contacts.view_all must not see the phone, got %q", *resp.Phone)
	}

	viewer := authctx.Scope{Perms: authctx.BuildPermSet(nil, []string{authctx.PermContactsViewAll}, nil)}
	granted := svc.ToResponse(viewer, row)
	if granted.Phone == nil || *granted.Phone != "+84900000000" {
		t.Fatalf("a contacts.view_all holder must see the phone, got %v", granted.Phone)
	}
}

func TestFormatPeriodLabel(t *testing.T) {
	cases := []struct {
		name                 string
		year, month, cycleNo *int
		want                 string
	}{
		{name: "teacher month", year: new(2026), month: new(3), want: "03/2026"},
		{name: "class cycle", cycleNo: new(2), want: "Đợt 2"},
		{name: "neither", want: ""},
		{name: "half a month", year: new(2026), want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatPeriodLabel(tc.year, tc.month, tc.cycleNo); got != tc.want {
				t.Fatalf("formatPeriodLabel = %q, want %q", got, tc.want)
			}
		})
	}
}
