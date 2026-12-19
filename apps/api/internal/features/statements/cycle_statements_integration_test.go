//go:build integration

package statements_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"teka/apps/api/internal/features/billing"
	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/enrollments"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/pagination"
	"teka/apps/api/internal/testutil"
)

// cycleFixture is one owned center with a member teacher running a cycle
// class "TA3" (Mondays and Thursdays) and its first cycle: 8 sessions at
// 150 000đ, due 2026-11-06.
type cycleFixture struct {
	owner   uuid.UUID
	teacher uuid.UUID
	center  uuid.UUID
	class   *classes.Class
	cycle   *billing.Cycle
}

func seedCycleFixture(t *testing.T, db *gorm.DB) cycleFixture {
	t.Helper()
	_, owner := testutil.Teacher(t, db)
	center := testutil.ScopeFor(t, db, owner.ID).CenterID
	_, teacher := testutil.Teacher(t, db)
	testutil.JoinCenter(t, db, teacher.ID, center)
	class := testutil.Class(t, db, teacher.ID,
		testutil.WithClassCode("TA3"),
		testutil.WithClassName("Tiếng Anh 3"),
		testutil.WithClassStartDate(date("2026-11-02")),
		testutil.WithClassCycleTuition(8, 4, 2))
	testutil.Schedule(t, db, class, 1, "18:00")
	testutil.Schedule(t, db, class, 4, "18:00")
	cycle := testutil.Cycle(t, db, class.ID, 1, date("2026-11-02"),
		testutil.WithCycleTerms(8, 150_000, date("2026-11-06")),
		testutil.WithCycleSpan(date("2026-11-02"), date("2026-11-26")))
	return cycleFixture{owner: owner.ID, teacher: teacher.ID, center: center, class: class, cycle: cycle}
}

// enrol adds a student of contactID to the fixture class.
func (fx cycleFixture) enrol(t *testing.T, db *gorm.DB, class *classes.Class, contactID uuid.UUID, name string) *enrollments.Enrollment {
	t.Helper()
	student := testutil.Student(t, db, fx.teacher, contactID, testutil.WithStudentFullName(name))
	return testutil.Enrollment(t, db, fx.teacher, student.ID, class.ID, class.StartDate)
}

func (fx cycleFixture) ownerScope(t *testing.T, db *gorm.DB) authctx.Scope {
	return testutil.ScopeFor(t, db, fx.owner)
}

// One issued and one draft invoice under the same contact give exactly one
// message carrying the issued figures only, and a contact whose only invoice
// is a draft gets nothing.
func TestCycleClassCopyTargetsIssuedInvoicesOnly(t *testing.T) {
	t.Parallel()
	statementsSvc, _, db := newIntegrationDeps(t)
	ctx := context.Background()
	fx := seedCycleFixture(t, db)
	sc := fx.ownerScope(t, db)

	parentA := testutil.Contact(t, db, fx.teacher, testutil.WithContactFullName("Phụ huynh A"), testutil.WithContactPhone("+84907000001"))
	parentB := testutil.Contact(t, db, fx.teacher, testutil.WithContactFullName("Phụ huynh B"), testutil.WithContactPhone("+84907000002"))
	issued := testutil.CycleInvoice(t, db, fx.cycle, fx.enrol(t, db, fx.class, parentA.ID, "Bé An"), billing.InvoiceIssued)
	testutil.CycleInvoice(t, db, fx.cycle, fx.enrol(t, db, fx.class, parentA.ID, "Bé Bình"), billing.InvoiceDraft)
	testutil.CycleInvoice(t, db, fx.cycle, fx.enrol(t, db, fx.class, parentB.ID, "Bé Chi"), billing.InvoiceDraft)

	gen, err := statementsSvc.GenerateForSendClass(ctx, sc, fx.cycle.ID, fx.class.ID)
	require.NoError(t, err)
	require.Len(t, gen.Statements, 1, "only the contact with an issued invoice is a target")
	row := gen.Statements[0]
	require.Equal(t, parentA.ID, row.ContactID)
	require.EqualValues(t, issued.TotalDue, row.TotalDue, "the statement carries the issued invoice only")
	require.NotNil(t, row.ClassID)
	require.Equal(t, fx.class.ID, *row.ClassID)

	figures, err := statementsSvc.PeriodFiguresClass(ctx, sc, fx.cycle.ID, fx.class.ID)
	require.NoError(t, err)
	require.Len(t, figures, 1)
	cf := figures[parentA.ID]
	require.NotNil(t, cf.Cycle)
	require.Len(t, cf.Cycle.Input.Children, 1)
	require.Equal(t, "Bé An", cf.Cycle.Input.Children[0].StudentName)
	require.EqualValues(t, 1_200_000, cf.TotalDue)
	require.EqualValues(t, 1_200_000, cf.Outstanding)
	require.Equal(t, "Đợt 1", cf.PeriodLabel)

	msg := cf.Cycle.Render(false, time.Now(), 1000)
	require.False(t, msg.TooLong)
	require.Contains(t, msg.Text, "[THÔNG BÁO HỌC PHÍ · TA3 · ĐỢT 1]")
	require.Contains(t, msg.Text, "Ba mẹ bé An thân mến,")
	require.Contains(t, msg.Text, "học T2 và T5")
	require.Contains(t, msg.Text, "8 buổi × 150.000 = 1.200.000 đ")
	require.NotContains(t, msg.Text, "Bình", "a draft never reaches the parent")
	require.NotContains(t, msg.Text, "Chuyển khoản", "no transfer line while the center has none")

	// A resend refreshes the same row instead of adding one.
	again, err := statementsSvc.GenerateForSendClass(ctx, sc, fx.cycle.ID, fx.class.ID)
	require.NoError(t, err)
	require.Equal(t, 1, again.Refreshed)
	require.Equal(t, row.ID, again.Statements[0].ID)
}

// A cycle has no closed state: it needs at least one issued invoice, its own
// class, and a class-scoped path.
func TestCycleClassCopyNeedsIssuedInvoiceAndItsOwnClass(t *testing.T) {
	t.Parallel()
	statementsSvc, _, db := newIntegrationDeps(t)
	ctx := context.Background()
	fx := seedCycleFixture(t, db)
	sc := fx.ownerScope(t, db)
	parent := testutil.Contact(t, db, fx.teacher)
	draft := testutil.CycleInvoice(t, db, fx.cycle, fx.enrol(t, db, fx.class, parent.ID, "Bé Dũng"), billing.InvoiceDraft)

	_, err := statementsSvc.GenerateForSendClass(ctx, sc, fx.cycle.ID, fx.class.ID)
	require.Equal(t, apperror.CodeConflict, apperror.From(err).Code, "drafts only: nothing to send yet")

	require.NoError(t, db.Model(&billing.Invoice{}).Where("id = ?", draft.ID).Update("status", billing.InvoiceIssued).Error)
	_, err = statementsSvc.GenerateForSendClass(ctx, sc, fx.cycle.ID, fx.class.ID)
	require.NoError(t, err)

	other := testutil.Class(t, db, fx.teacher, testutil.WithClassName("Lớp khác"))
	_, err = statementsSvc.GenerateForSendClass(ctx, sc, fx.cycle.ID, other.ID)
	require.Equal(t, apperror.CodeNotFound, apperror.From(err).Code, "a cycle is sent under its own class only")

	_, err = statementsSvc.Generate(ctx, testutil.ScopeFor(t, db, fx.teacher), fx.cycle.ID)
	require.Equal(t, apperror.CodeNotFound, apperror.From(err).Code, "the class teacher cannot see the cycle's money")
	_, err = statementsSvc.GenerateForSend(ctx, sc, fx.cycle.ID)
	require.Equal(t, apperror.CodeConflict, apperror.From(err).Code, "a cycle has no family statement")
}

// A student who has left the class but still owes stays a target, and the
// figures carry what is still unpaid.
func TestCycleWithdrawnDebtorStaysTargeted(t *testing.T) {
	t.Parallel()
	statementsSvc, _, db := newIntegrationDeps(t)
	ctx := context.Background()
	fx := seedCycleFixture(t, db)
	sc := fx.ownerScope(t, db)
	parent := testutil.Contact(t, db, fx.teacher, testutil.WithContactPhone("+84907000003"))
	enrolment := fx.enrol(t, db, fx.class, parent.ID, "Bé Em")
	inv := testutil.CycleInvoice(t, db, fx.cycle, enrolment, billing.InvoiceIssued)
	require.NoError(t, db.Exec("UPDATE enrollments SET ended_on = ? WHERE id = ?", date("2026-11-10"), enrolment.ID).Error)
	require.NoError(t, db.Exec("UPDATE invoices SET paid_amount = 500000, status = ? WHERE id = ?", billing.InvoicePartiallyPaid, inv.ID).Error)

	gen, err := statementsSvc.GenerateForSendClass(ctx, sc, fx.cycle.ID, fx.class.ID)
	require.NoError(t, err)
	require.Len(t, gen.Statements, 1)
	require.Equal(t, parent.ID, gen.Statements[0].ContactID)

	figures, err := statementsSvc.PeriodFiguresClass(ctx, sc, fx.cycle.ID, fx.class.ID)
	require.NoError(t, err)
	cf := figures[parent.ID]
	require.EqualValues(t, 700_000, cf.Outstanding)

	reminder := cf.Cycle.Render(true, time.Date(2026, 11, 9, 3, 0, 0, 0, time.UTC), 1000)
	require.Contains(t, reminder.Text, "[NHẮC HỌC PHÍ · TA3 · ĐỢT 1]")
	require.Contains(t, reminder.Text, "còn 700.000 đ")
	require.Contains(t, reminder.Text, "đã qua 3 ngày")
}

// One parent with a child in each of two cycle classes gets two statements,
// one per class, each with its own class's money.
func TestCycleTwoClassesGiveTwoStatements(t *testing.T) {
	t.Parallel()
	statementsSvc, _, db := newIntegrationDeps(t)
	ctx := context.Background()
	fx := seedCycleFixture(t, db)
	sc := fx.ownerScope(t, db)
	second := testutil.Class(t, db, fx.teacher, testutil.WithClassCode("TO5"),
		testutil.WithClassStartDate(date("2026-11-03")), testutil.WithClassCycleTuition(4, 4, 1))
	secondCycle := testutil.Cycle(t, db, second.ID, 1, date("2026-11-03"),
		testutil.WithCycleTerms(4, 200_000, date("2026-11-07")))
	parent := testutil.Contact(t, db, fx.teacher)
	testutil.CycleInvoice(t, db, fx.cycle, fx.enrol(t, db, fx.class, parent.ID, "Bé Giang"), billing.InvoiceIssued)
	testutil.CycleInvoice(t, db, secondCycle, fx.enrol(t, db, second, parent.ID, "Bé Hà"), billing.InvoiceIssued)

	first, err := statementsSvc.GenerateForSendClass(ctx, sc, fx.cycle.ID, fx.class.ID)
	require.NoError(t, err)
	other, err := statementsSvc.GenerateForSendClass(ctx, sc, secondCycle.ID, second.ID)
	require.NoError(t, err)
	require.Len(t, first.Statements, 1)
	require.Len(t, other.Statements, 1)
	require.NotEqual(t, first.Statements[0].ID, other.Statements[0].ID)
	require.EqualValues(t, 1_200_000, first.Statements[0].TotalDue)
	require.EqualValues(t, 800_000, other.Statements[0].TotalDue)
}

// Typed adjustments print by kind; a charge removed after issue leaves a
// reversal pair the parent never reads; siblings share one notice.
func TestCycleFiguresPrintAdjustmentsBySiblings(t *testing.T) {
	t.Parallel()
	statementsSvc, billingSvc, db := newIntegrationDeps(t)
	ctx := context.Background()
	fx := seedCycleFixture(t, db)
	sc := fx.ownerScope(t, db)
	parent := testutil.Contact(t, db, fx.teacher)
	first := testutil.CycleInvoice(t, db, fx.cycle, fx.enrol(t, db, fx.class, parent.ID, "Bé Khoa"), billing.InvoiceIssued)
	testutil.CycleInvoice(t, db, fx.cycle, fx.enrol(t, db, fx.class, parent.ID, "Bé Lan"), billing.InvoiceIssued)
	require.NoError(t, db.Exec(`UPDATE centers SET transfer_bank_bin = ?, transfer_account_number = ?,
		transfer_account_holder = ? WHERE id = ?`, "970436", "0123456789", "Trung tâm Bình Minh", fx.center).Error)

	qty, unit := 2, int64(45_000)
	_, _, err := billingSvc.AddTypedAdjustment(ctx, sc, first.ID, billing.AdjustmentRequest{
		Kind: billing.AdjustmentOtherCharge, Reason: "Sách bài tập", Quantity: &qty, UnitAmount: &unit,
	})
	require.NoError(t, err)
	_, _, err = billingSvc.AddTypedAdjustment(ctx, sc, first.ID, billing.AdjustmentRequest{
		Kind: billing.AdjustmentDiscount, Amount: 50_000, Reason: "Giảm anh chị em",
	})
	require.NoError(t, err)
	removed, _, err := billingSvc.AddTypedAdjustment(ctx, sc, first.ID, billing.AdjustmentRequest{
		Kind: billing.AdjustmentOtherCharge, Reason: "Đồng phục", Quantity: new(1), UnitAmount: new(int64(120_000)),
	})
	require.NoError(t, err)
	_, err = billingSvc.RemoveAdjustment(ctx, sc, first.ID, removed.ID)
	require.NoError(t, err)

	figures, err := statementsSvc.PeriodFiguresClass(ctx, sc, fx.cycle.ID, fx.class.ID)
	require.NoError(t, err)
	require.Len(t, figures, 1, "siblings in one class share one notice")
	cf := figures[parent.ID]
	require.Len(t, cf.Cycle.Input.Children, 2)
	require.EqualValues(t, 1_200_000+90_000-50_000+1_200_000, cf.TotalDue)

	msg := cf.Cycle.Render(false, time.Now(), 1000)
	require.Contains(t, msg.Text, "• Sách bài tập: 2 × 45.000 = 90.000 đ")
	require.Contains(t, msg.Text, "• Giảm anh chị em: -50.000 đ")
	require.NotContains(t, msg.Text, "Đồng phục", "a charge taken back is not shown, nor its reversal")
	require.Contains(t, msg.Text, "Tổng cần đóng: 2.440.000 đ")
	require.Contains(t, msg.Text, "Chuyển khoản: Vietcombank · STK 0123456789 · Trung tâm Bình Minh, nội dung “Bé Khoa và Bé Lan TA3 Đ1”.")
	require.Equal(t, 1, strings.Count(msg.Text, "Tổng cần đóng"))
}

// The cycle money gate stacks on the class send gate: the owner and a
// billing.view_all holder reach the cycle; a sending-role member without it
// gets 404 everywhere a cycle is keyed by period, the cycle's own class
// teacher included, while the same member keeps full monthly access.
func TestCycleStatementsFollowTheMoneyGate(t *testing.T) {
	t.Parallel()
	statementsSvc, billingSvc, db := newIntegrationDeps(t)
	ctx := context.Background()
	fx := seedCycleFixture(t, db)
	owner := fx.ownerScope(t, db)
	parent := testutil.Contact(t, db, fx.teacher, testutil.WithContactPhone("+84907000004"))
	inv := testutil.CycleInvoice(t, db, fx.cycle, fx.enrol(t, db, fx.class, parent.ID, "Bé Mai"), billing.InvoiceIssued)

	// A monthly class of the owner's own, closed for April.
	monthParent := testutil.Contact(t, db, fx.owner)
	monthClass := seedChild(t, db, fx.owner, monthParent.ID, "MonthClass", date("2026-04-01"), 2)
	april, err := billingSvc.EnsurePeriod(ctx, owner, 2026, 4)
	require.NoError(t, err)
	_, err = billingSvc.Close(ctx, owner, april.ID)
	require.NoError(t, err)

	page := pagination.Params{Page: 1, PerPage: 20}
	_, err = statementsSvc.GenerateForSendClass(ctx, owner, fx.cycle.ID, fx.class.ID)
	require.NoError(t, err)

	_, secretary := testutil.Secretary(t, db, fx.center)
	_, viewer := testutil.Teacher(t, db)
	testutil.JoinCenter(t, db, viewer.ID, fx.center)
	testutil.StaffAssignment(t, db, fx.class, viewer.ID, "hoc_vu")
	require.NoError(t, db.Exec(`INSERT INTO center_member_permissions (teacher_id, center_id, permission_key, allowed)
		VALUES (?, ?, ?, TRUE)`, viewer.ID, fx.center, authctx.PermBillingViewAll).Error)

	for name, sc := range map[string]authctx.Scope{
		"owner":            owner,
		"reports sender":   testutil.ScopeFor(t, db, secretary.ID),
		"billing view all": testutil.ScopeFor(t, db, viewer.ID),
	} {
		gen, err := statementsSvc.GenerateForSendClass(ctx, sc, fx.cycle.ID, fx.class.ID)
		require.NoError(t, err, name)
		require.Len(t, gen.Statements, 1, name)
		rows, total, err := statementsSvc.ListClass(ctx, sc, fx.cycle.ID, fx.class.ID, page)
		require.NoError(t, err, name)
		require.EqualValues(t, 1, total, name)
		require.Len(t, rows, 1, name)
		_, err = statementsSvc.PeriodFiguresClass(ctx, sc, fx.cycle.ID, fx.class.ID)
		require.NoError(t, err, name)
		notice, err := statementsSvc.InvoiceNotice(ctx, sc, inv.ID)
		require.NoError(t, err, name)
		require.Equal(t, fx.class.ID, notice.ClassID, name)
	}

	_, sender := testutil.Teacher(t, db)
	testutil.JoinCenter(t, db, sender.ID, fx.center)
	testutil.StaffAssignment(t, db, fx.class, sender.ID, "hoc_vu")
	testutil.StaffAssignment(t, db, monthClass, sender.ID, "hoc_vu")
	for name, sc := range map[string]authctx.Scope{
		"sending role without billing view all": testutil.ScopeFor(t, db, sender.ID),
		"the cycle class's own teacher":         testutil.ScopeFor(t, db, fx.teacher),
	} {
		notFound := func(err error, what string) {
			t.Helper()
			require.Equal(t, apperror.CodeNotFound, apperror.From(err).Code, "%s: %s", name, what)
		}
		_, err := statementsSvc.GenerateForSendClass(ctx, sc, fx.cycle.ID, fx.class.ID)
		notFound(err, "generate")
		_, _, err = statementsSvc.ListClass(ctx, sc, fx.cycle.ID, fx.class.ID, page)
		notFound(err, "class list")
		_, err = statementsSvc.PeriodFiguresClass(ctx, sc, fx.cycle.ID, fx.class.ID)
		notFound(err, "figures")
		_, err = statementsSvc.InvoiceNotice(ctx, sc, inv.ID)
		notFound(err, "preview")
		_, _, err = statementsSvc.List(ctx, sc, fx.cycle.ID, page)
		notFound(err, "period list")
	}

	// The same sender keeps the monthly class send.
	senderScope := testutil.ScopeFor(t, db, sender.ID)
	gen, err := statementsSvc.GenerateForSendClass(ctx, senderScope, april.ID, monthClass.ID)
	require.NoError(t, err)
	require.Len(t, gen.Statements, 1)
	_, total, err := statementsSvc.ListClass(ctx, senderScope, april.ID, monthClass.ID, page)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
}

// The preview of one invoice shows that invoice even as a draft, beside the
// contact's issued siblings; a monthly or void invoice has no notice.
func TestInvoiceNoticePreviewsTheDraftWithItsIssuedSiblings(t *testing.T) {
	t.Parallel()
	statementsSvc, billingSvc, db := newIntegrationDeps(t)
	ctx := context.Background()
	fx := seedCycleFixture(t, db)
	sc := fx.ownerScope(t, db)
	parent := testutil.Contact(t, db, fx.teacher)
	stranger := testutil.Contact(t, db, fx.teacher)
	testutil.CycleInvoice(t, db, fx.cycle, fx.enrol(t, db, fx.class, parent.ID, "Bé Nam"), billing.InvoiceIssued)
	draft := testutil.CycleInvoice(t, db, fx.cycle, fx.enrol(t, db, fx.class, parent.ID, "Bé Oanh"), billing.InvoiceDraft)
	testutil.CycleInvoice(t, db, fx.cycle, fx.enrol(t, db, fx.class, parent.ID, "Bé Phúc"), billing.InvoiceDraft)
	testutil.CycleInvoice(t, db, fx.cycle, fx.enrol(t, db, fx.class, stranger.ID, "Bé Quân"), billing.InvoiceIssued)

	notice, err := statementsSvc.InvoiceNotice(ctx, sc, draft.ID)
	require.NoError(t, err)
	require.Equal(t, billing.InvoiceDraft, notice.Status)
	require.Equal(t, fx.cycle.ID, notice.PeriodID)
	var names []string
	for _, child := range notice.Figures.Cycle.Input.Children {
		names = append(names, child.StudentName)
	}
	require.ElementsMatch(t, []string{"Bé Nam", "Bé Oanh"}, names,
		"the previewed draft and the issued sibling; never another draft or another contact")

	require.NoError(t, db.Exec("UPDATE invoices SET status = ?, void_reason = 'nhập nhầm học sinh', voided_at = now() WHERE id = ?",
		billing.InvoiceVoid, draft.ID).Error)
	_, err = statementsSvc.InvoiceNotice(ctx, sc, draft.ID)
	require.Equal(t, apperror.CodeConflict, apperror.From(err).Code, "a void invoice has no notice")

	monthParent := testutil.Contact(t, db, fx.owner)
	seedChild(t, db, fx.owner, monthParent.ID, "MonthPreview", date("2026-04-01"), 1)
	april, err := billingSvc.EnsurePeriod(ctx, sc, 2026, 4)
	require.NoError(t, err)
	_, err = billingSvc.Close(ctx, sc, april.ID)
	require.NoError(t, err)
	var monthInvoice billing.Invoice
	require.NoError(t, db.Where("period_id = ?", april.ID).Take(&monthInvoice).Error)
	_, err = statementsSvc.InvoiceNotice(ctx, sc, monthInvoice.ID)
	require.Equal(t, apperror.CodeConflict, apperror.From(err).Code, "a teacher-month invoice has no notice of its own")

	_, err = statementsSvc.InvoiceNotice(ctx, sc, uuid.New())
	require.Equal(t, apperror.CodeNotFound, apperror.From(err).Code)

	// Outside the cycle money gate every id is the same 404: a month
	// invoice, even one the caller bills, is not told apart from a missing
	// one or a cycle's.
	_, member := testutil.Teacher(t, db)
	testutil.JoinCenter(t, db, member.ID, fx.center)
	memberParent := testutil.Contact(t, db, member.ID)
	seedChild(t, db, member.ID, memberParent.ID, "MemberMonth", date("2026-04-01"), 1)
	memberScope := testutil.ScopeFor(t, db, member.ID)
	require.False(t, memberScope.CenterWideFor(authctx.PermBillingViewAll))
	memberApril, err := billingSvc.EnsurePeriod(ctx, memberScope, 2026, 4)
	require.NoError(t, err)
	_, err = billingSvc.Close(ctx, memberScope, memberApril.ID)
	require.NoError(t, err)
	var ownMonth billing.Invoice
	require.NoError(t, db.Where("period_id = ?", memberApril.ID).Take(&ownMonth).Error)
	missing := apperror.From(func() error { _, err := statementsSvc.InvoiceNotice(ctx, memberScope, uuid.New()); return err }())
	require.Equal(t, apperror.CodeNotFound, missing.Code)
	for what, invoiceID := range map[string]uuid.UUID{
		"another teacher's month": monthInvoice.ID,
		"their own month":         ownMonth.ID,
		"a cycle":                 draft.ID,
	} {
		_, err = statementsSvc.InvoiceNotice(ctx, memberScope, invoiceID)
		require.Equal(t, missing, apperror.From(err), what)
	}
}
