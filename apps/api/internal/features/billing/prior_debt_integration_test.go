//go:build integration

package billing_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/billing"
	"teka/apps/api/internal/features/payments"
	"teka/apps/api/internal/features/statements"
	"teka/apps/api/internal/shared/id"
	"teka/apps/api/internal/testutil"
)

// TestPreviewShowsLivePriorDebtUntilItIsPaid follows one student from
// October into November: October's unpaid invoice shows on November's
// review as prior debt beside, never inside, November's own total, and
// paying October off brings it back to zero on the next read.
func TestPreviewShowsLivePriorDebtUntilItIsPaid(t *testing.T) {
	t.Parallel()
	svc, _, _, _, db := newIntegrationDeps(t)
	ctx := context.Background()
	fx := seedDebtFixture(t, db,
		"2026-10-05", "2026-10-12", "2026-10-19", "2026-10-26", "2026-10-28",
		"2026-11-02", "2026-11-09", "2026-11-16", "2026-11-23", "2026-11-30")

	oct, err := svc.EnsurePeriod(ctx, fx.scope, 2026, 10)
	require.NoError(t, err)
	_, err = svc.Close(ctx, fx.scope, oct.ID)
	require.NoError(t, err)
	nov, err := svc.EnsurePeriod(ctx, fx.scope, 2026, 11)
	require.NoError(t, err)

	preview, err := svc.Preview(ctx, fx.scope, nov.ID)
	require.NoError(t, err)
	require.Len(t, preview.Invoices, 1)
	row := preview.Invoices[0]
	require.Equal(t, fx.student, row.StudentID)
	require.EqualValues(t, 500_000, row.PriorOutstanding, "October's unpaid 500k is November's prior debt")
	require.EqualValues(t, 500_000, row.TotalDue, "November's total is November's own five sessions only")
	require.EqualValues(t, 500_000, preview.Totals.TotalPriorOutstanding)
	require.EqualValues(t, 500_000, preview.Totals.TotalDue)

	paymentsSvc := payments.NewService(payments.NewRepository(db), database.NewTxManager(db), svc)
	_, err = paymentsSvc.Record(ctx, fx.scope, payments.RecordPaymentRequest{
		ContactID: fx.contact, Amount: 500_000, Method: "cash", ReceivedOn: "2026-11-10",
	})
	require.NoError(t, err)

	preview, err = svc.Preview(ctx, fx.scope, nov.ID)
	require.NoError(t, err)
	require.Len(t, preview.Invoices, 1)
	require.Zero(t, preview.Invoices[0].PriorOutstanding, "October paid in full leaves no prior debt")
	require.Zero(t, preview.Totals.TotalPriorOutstanding)
}

// TestPreviewListsADepartedStudentWhoStillOwes follows a student who
// attended October only and then left: November's review has no invoice
// for them, yet lists them under prior_only with their live names, and the
// review's earlier-debt total equals what November's statements ask the
// family for. Paying October off clears the list.
func TestPreviewListsADepartedStudentWhoStillOwes(t *testing.T) {
	t.Parallel()
	svc, _, _, _, db := newIntegrationDeps(t)
	ctx := context.Background()
	fx := seedDebtFixture(t, db, "2026-10-05", "2026-10-12")

	oct, err := svc.EnsurePeriod(ctx, fx.scope, 2026, 10)
	require.NoError(t, err)
	_, err = svc.Close(ctx, fx.scope, oct.ID)
	require.NoError(t, err)
	require.NoError(t, db.Exec(`UPDATE students SET deleted_at = now() WHERE id = ?`, fx.student).Error)
	nov, err := svc.EnsurePeriod(ctx, fx.scope, 2026, 11)
	require.NoError(t, err)

	var names struct {
		StudentName string
		ContactName string
	}
	require.NoError(t, db.Raw(`SELECT s.full_name AS student_name, c.full_name AS contact_name
		FROM students s JOIN contacts c ON c.id = s.contact_id WHERE s.id = ?`, fx.student).Scan(&names).Error)

	preview, err := svc.Preview(ctx, fx.scope, nov.ID)
	require.NoError(t, err)
	require.Empty(t, preview.Invoices, "a departed student has no fee in November")
	require.Equal(t, []billing.PriorOnlyStudent{{
		StudentID: fx.student, ContactID: fx.contact,
		StudentName: names.StudentName, ContactName: names.ContactName,
		PriorOutstanding: 200_000,
	}}, preview.PriorOnly)
	require.Zero(t, preview.Totals.StudentCount)
	require.Zero(t, preview.Totals.TotalDue)
	require.EqualValues(t, 200_000, preview.Totals.TotalPriorOutstanding)

	byContact, err := statements.NewRepository(db).PriorOutstandingByContact(ctx, fx.scope.AnchorTo(fx.scope.TeacherID), nov.ID)
	require.NoError(t, err)
	var asked int64
	for _, debt := range byContact {
		asked += debt.Amount
	}
	require.Equal(t, asked, preview.Totals.TotalPriorOutstanding, "the review's earlier debt matches what the statements ask for")

	paymentsSvc := payments.NewService(payments.NewRepository(db), database.NewTxManager(db), svc)
	_, err = paymentsSvc.Record(ctx, fx.scope, payments.RecordPaymentRequest{
		ContactID: fx.contact, Amount: 200_000, Method: "cash", ReceivedOn: "2026-11-10",
	})
	require.NoError(t, err)

	preview, err = svc.Preview(ctx, fx.scope, nov.ID)
	require.NoError(t, err)
	require.NotNil(t, preview.PriorOnly)
	require.Empty(t, preview.PriorOnly, "a settled departed student drops off the review")
	require.Zero(t, preview.Totals.TotalPriorOutstanding)
}

// priorByStudent keys PriorDebts' result by student, failing if a student
// appears under more than one contact: callers use it where every student
// kept one contact throughout.
func priorByStudent(t *testing.T, debts []billing.PriorDebt) map[uuid.UUID]billing.PriorDebt {
	t.Helper()
	out := make(map[uuid.UUID]billing.PriorDebt, len(debts))
	for _, debt := range debts {
		_, dup := out[debt.StudentID]
		require.False(t, dup, "student %s listed under two contacts", debt.StudentID)
		out[debt.StudentID] = debt
	}
	return out
}

// priorAmounts reduces PriorDebts' result to the amounts per student, for
// assertions that only care about the sums.
func priorAmounts(t *testing.T, debts []billing.PriorDebt) map[uuid.UUID]int64 {
	t.Helper()
	out := make(map[uuid.UUID]int64, len(debts))
	for studentID, debt := range priorByStudent(t, debts) {
		out[studentID] = debt.Amount
	}
	return out
}

// priorDebtLedger seeds billing periods and invoices straight into the
// tables, so one test can lay out every status, period order and teacher
// the prior-debt rule has to tell apart.
// TestPreviewKeepsEarlierDebtWithTheContactItWasBilledTo follows a student
// whose family hands over to a new contact between October and November.
// November's invoice goes to the new contact and shows no earlier debt;
// October's unpaid fee stays with the old contact — who November's
// statements remind — and the review lists it under prior_only with the old
// contact, not the student's current one.
func TestPreviewKeepsEarlierDebtWithTheContactItWasBilledTo(t *testing.T) {
	t.Parallel()
	svc, _, _, _, db := newIntegrationDeps(t)
	ctx := context.Background()
	fx := seedDebtFixture(t, db, "2026-10-05", "2026-10-12", "2026-11-02")

	oct, err := svc.EnsurePeriod(ctx, fx.scope, 2026, 10)
	require.NoError(t, err)
	_, err = svc.Close(ctx, fx.scope, oct.ID)
	require.NoError(t, err)

	newContact := testutil.Contact(t, db, fx.scope.TeacherID, testutil.WithContactFullName("Anh Minh"))
	require.NoError(t, db.Exec(`UPDATE students SET contact_id = ? WHERE id = ?`, newContact.ID, fx.student).Error)
	nov, err := svc.EnsurePeriod(ctx, fx.scope, 2026, 11)
	require.NoError(t, err)

	var names struct {
		StudentName string
		ContactName string
	}
	require.NoError(t, db.Raw(`SELECT s.full_name AS student_name, c.full_name AS contact_name
		FROM students s JOIN contacts c ON c.id = ? WHERE s.id = ?`, fx.contact, fx.student).Scan(&names).Error)

	preview, err := svc.Preview(ctx, fx.scope, nov.ID)
	require.NoError(t, err)
	require.Len(t, preview.Invoices, 1)
	row := preview.Invoices[0]
	require.Equal(t, newContact.ID, row.ContactID, "November bills the new contact")
	require.Zero(t, row.PriorOutstanding, "the new contact owes nothing from October")
	require.Equal(t, []billing.PriorOnlyStudent{{
		StudentID: fx.student, ContactID: fx.contact,
		StudentName: names.StudentName, ContactName: names.ContactName,
		PriorOutstanding: 200_000,
	}}, preview.PriorOnly, "October's debt stays with the contact it was billed to")
	require.EqualValues(t, 200_000, preview.Totals.TotalPriorOutstanding)

	byContact, err := statements.NewRepository(db).PriorOutstandingByContact(ctx, fx.scope.AnchorTo(fx.scope.TeacherID), nov.ID)
	require.NoError(t, err)
	require.Len(t, byContact, 1)
	require.EqualValues(t, 200_000, byContact[fx.contact].Amount, "the statements remind the old contact")
}

// TestPreviewPriorTotalMatchesWhatTheRemindersPrint closes November with
// three families behind it: one billed in November who still owes on
// October, one who left owing, and one who left in credit. The review's
// earlier-debt total equals the sum of the prior figures across the
// statements' recipients — the departed family in credit gets no message,
// so its credit is listed on the review but not counted.
func TestPreviewPriorTotalMatchesWhatTheRemindersPrint(t *testing.T) {
	t.Parallel()
	svc, _, _, _, db := newIntegrationDeps(t)
	ctx := context.Background()
	fx := seedDebtFixture(t, db, "2026-10-05", "2026-10-12", "2026-11-02")
	teacherID := fx.scope.TeacherID

	oct, err := svc.EnsurePeriod(ctx, fx.scope, 2026, 10)
	require.NoError(t, err)
	_, err = svc.Close(ctx, fx.scope, oct.ID)
	require.NoError(t, err)

	owingContact := testutil.Contact(t, db, teacherID)
	owing := testutil.Student(t, db, teacherID, owingContact.ID)
	creditContact := testutil.Contact(t, db, teacherID)
	inCredit := testutil.Student(t, db, teacherID, creditContact.ID)
	l := priorDebtLedger{t: t, db: db, centerID: fx.scope.CenterID}
	l.invoice(teacherID, oct.ID, owing.ID, owingContact.ID, billing.InvoiceIssued, 300_000, 0)
	l.invoice(teacherID, oct.ID, inCredit.ID, creditContact.ID, billing.InvoicePaid, 100_000, 160_000)

	nov, err := svc.EnsurePeriod(ctx, fx.scope, 2026, 11)
	require.NoError(t, err)
	_, err = svc.Close(ctx, fx.scope, nov.ID)
	require.NoError(t, err)

	preview, err := svc.Preview(ctx, fx.scope, nov.ID)
	require.NoError(t, err)
	require.Len(t, preview.Invoices, 1)
	require.EqualValues(t, 200_000, preview.Invoices[0].PriorOutstanding)
	priorOnly := map[uuid.UUID]int64{}
	for _, row := range preview.PriorOnly {
		priorOnly[row.ContactID] += row.PriorOutstanding
	}
	require.Equal(t, map[uuid.UUID]int64{owingContact.ID: 300_000, creditContact.ID: -60_000}, priorOnly,
		"both departed families are listed, the credit included")
	require.EqualValues(t, 500_000, preview.Totals.TotalPriorOutstanding, "the unreminded credit is not counted")

	figures, err := statements.NewService(statements.NewRepository(db), database.NewTxManager(db)).
		PeriodFigures(ctx, fx.scope, nov.ID)
	require.NoError(t, err)
	require.Len(t, figures, 2, "the reminders go to the billed family and the departed one who owes")
	require.NotContains(t, figures, creditContact.ID)
	var printed int64
	for _, f := range figures {
		printed += f.PriorOutstanding
	}
	require.Equal(t, printed, preview.Totals.TotalPriorOutstanding, "the review's earlier debt equals what the reminders print")
}

type priorDebtLedger struct {
	t        *testing.T
	db       *gorm.DB
	centerID uuid.UUID
}

func (l priorDebtLedger) period(teacherID uuid.UUID, month int) uuid.UUID {
	l.t.Helper()
	periodID := id.New()
	start := time.Date(2026, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, -1)
	require.NoError(l.t, l.db.Exec(
		`INSERT INTO billing_periods (id, teacher_id, center_id, year, month, period_start, period_end, status, closed_at)
		 VALUES (?, ?, ?, 2026, ?, ?, ?, 'closed', now())`,
		periodID, teacherID, l.centerID, month, start, end).Error)
	return periodID
}

func (l priorDebtLedger) invoice(teacherID, periodID, studentID, contactID uuid.UUID, status string, due, paid int64) {
	l.t.Helper()
	var voidedAt *time.Time
	if status == billing.InvoiceVoid {
		now := time.Now()
		voidedAt = &now
	}
	require.NoError(l.t, l.db.Exec(
		`INSERT INTO invoices (id, teacher_id, center_id, period_id, student_id, contact_id, student_name, contact_name,
		                       current_charge, total_due, paid_amount, status, voided_at)
		 VALUES (?, ?, ?, ?, ?, ?, 'Fixture Student', 'Fixture Contact', ?, ?, ?, ?, ?)`,
		id.New(), teacherID, l.centerID, periodID, studentID, contactID, due, due, paid, status, voidedAt).Error)
}

// TestPriorDebtCountsOnlyBilledEarlierInvoicesOfThePeriodsTeacher pins the
// one formula both prior-debt queries share — per student on the review,
// per contact on statements and messages — and what it leaves out: a draft
// (not billed yet), a void (cancelled), a later period, the period itself,
// and another teacher's period in the same center. A partly paid invoice
// counts its remainder and an overpaid one counts as a credit.
func TestPriorDebtCountsOnlyBilledEarlierInvoicesOfThePeriodsTeacher(t *testing.T) {
	t.Parallel()
	_, repo, _, _, db := newIntegrationDeps(t)
	ctx := context.Background()
	_, owner := testutil.Teacher(t, db)
	sc := testutil.ScopeFor(t, db, owner.ID)
	_, member := testutil.Teacher(t, db)
	testutil.JoinCenter(t, db, member.ID, sc.CenterID)

	contact := testutil.Contact(t, db, owner.ID, testutil.WithContactFullName("Chị Hoa"))
	debtor := testutil.Student(t, db, owner.ID, contact.ID)
	cancelled := testutil.Student(t, db, owner.ID, contact.ID)
	overpaid := testutil.Student(t, db, owner.ID, contact.ID)

	l := priorDebtLedger{t: t, db: db, centerID: sc.CenterID}
	sep, oct, nov, dec := l.period(owner.ID, 9), l.period(owner.ID, 10), l.period(owner.ID, 11), l.period(owner.ID, 12)
	memberOct := l.period(member.ID, 10)

	l.invoice(owner.ID, sep, debtor.ID, contact.ID, billing.InvoicePaid, 200_000, 200_000)          // settled: 0
	l.invoice(owner.ID, oct, debtor.ID, contact.ID, billing.InvoicePartiallyPaid, 500_000, 100_000) // counts 400k
	l.invoice(owner.ID, sep, cancelled.ID, contact.ID, billing.InvoiceDraft, 300_000, 0)            // not billed
	l.invoice(owner.ID, oct, cancelled.ID, contact.ID, billing.InvoiceVoid, 900_000, 0)             // cancelled
	l.invoice(owner.ID, oct, overpaid.ID, contact.ID, billing.InvoicePaid, 100_000, 160_000)        // credit -60k
	l.invoice(owner.ID, nov, debtor.ID, contact.ID, billing.InvoiceIssued, 1_000_000, 0)            // this period
	l.invoice(owner.ID, dec, debtor.ID, contact.ID, billing.InvoiceIssued, 700_000, 0)              // later period
	l.invoice(member.ID, memberOct, cancelled.ID, contact.ID, billing.InvoiceIssued, 800_000, 0)    // other teacher

	a := sc.AnchorTo(owner.ID)
	debts, err := repo.PriorDebts(ctx, a, nov)
	require.NoError(t, err)
	byStudent := priorByStudent(t, debts)
	require.Equal(t, map[uuid.UUID]int64{debtor.ID: 400_000, overpaid.ID: -60_000}, priorAmounts(t, debts),
		"students with nothing counted are left out")
	require.Equal(t, contact.ID, byStudent[debtor.ID].ContactID)
	require.Equal(t, debtor.FullName, byStudent[debtor.ID].StudentName)
	require.Equal(t, "Chị Hoa", byStudent[debtor.ID].ContactName)

	byContact, err := statements.NewRepository(db).PriorOutstandingByContact(ctx, a, nov)
	require.NoError(t, err)
	require.Len(t, byContact, 1)
	got := byContact[contact.ID]
	require.EqualValues(t, 340_000, got.Amount, "the family owes the sum of its children's prior debt")
	require.Equal(t, "Chị Hoa", got.FullName)
	require.Equal(t, contact.Phone, got.Phone)

	// The first period has nothing before it.
	first, err := repo.PriorDebts(ctx, a, sep)
	require.NoError(t, err)
	require.Empty(t, first)

	// The member's own period reads only the member's earlier invoices —
	// none — never the owner's.
	memberNov := l.period(member.ID, 11)
	memberSide, err := statements.NewRepository(db).PriorOutstandingByContact(ctx, sc.AnchorTo(member.ID), memberNov)
	require.NoError(t, err)
	require.Len(t, memberSide, 1)
	require.EqualValues(t, 800_000, memberSide[contact.ID].Amount, "the member sees only their own October invoice")
}

// A soft-deleted period may share its month with the live one recreated in
// its place: neither prior-debt query counts the deleted one's invoices,
// and a deleted current period has no prior debt at all.
func TestPriorDebtIgnoresSoftDeletedPeriods(t *testing.T) {
	t.Parallel()
	_, repo, _, _, db := newIntegrationDeps(t)
	ctx := context.Background()
	_, owner := testutil.Teacher(t, db)
	sc := testutil.ScopeFor(t, db, owner.ID)
	contact := testutil.Contact(t, db, owner.ID)
	student := testutil.Student(t, db, owner.ID, contact.ID)

	l := priorDebtLedger{t: t, db: db, centerID: sc.CenterID}
	deletedOct := l.period(owner.ID, 10)
	l.invoice(owner.ID, deletedOct, student.ID, contact.ID, billing.InvoiceIssued, 900_000, 0)
	require.NoError(t, db.Exec(`UPDATE billing_periods SET deleted_at = now() WHERE id = ?`, deletedOct).Error)
	oct := l.period(owner.ID, 10)
	l.invoice(owner.ID, oct, student.ID, contact.ID, billing.InvoiceIssued, 300_000, 0)
	nov := l.period(owner.ID, 11)

	a := sc.AnchorTo(owner.ID)
	debts, err := repo.PriorDebts(ctx, a, nov)
	require.NoError(t, err)
	require.Equal(t, map[uuid.UUID]int64{student.ID: 300_000}, priorAmounts(t, debts))
	byContact, err := statements.NewRepository(db).PriorOutstandingByContact(ctx, a, nov)
	require.NoError(t, err)
	require.Len(t, byContact, 1)
	require.EqualValues(t, 300_000, byContact[contact.ID].Amount)

	require.NoError(t, db.Exec(`UPDATE billing_periods SET deleted_at = now() WHERE id = ?`, nov).Error)
	debts, err = repo.PriorDebts(ctx, a, nov)
	require.NoError(t, err)
	require.Empty(t, debts)
	byContact, err = statements.NewRepository(db).PriorOutstandingByContact(ctx, a, nov)
	require.NoError(t, err)
	require.Empty(t, byContact)
}
