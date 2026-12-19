//go:build integration

package notifications_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"teka/apps/api/internal/features/billing"
	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/enrollments"
	"teka/apps/api/internal/features/notifications"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/testutil"
)

// cycleSendFixture is one owned center with a member teacher running cycle
// class code (Mondays and Thursdays) and its first cycle: 8 sessions at
// 150 000đ, due 2026-11-06.
type cycleSendFixture struct {
	owner   uuid.UUID
	teacher uuid.UUID
	center  uuid.UUID
	class   *classes.Class
	cycle   *billing.Cycle
}

func seedCycleSend(t *testing.T, db *gorm.DB) cycleSendFixture {
	t.Helper()
	_, owner := testutil.Teacher(t, db)
	center := testutil.ScopeFor(t, db, owner.ID).CenterID
	_, teacher := testutil.Teacher(t, db)
	testutil.JoinCenter(t, db, teacher.ID, center)
	fx := cycleSendFixture{owner: owner.ID, teacher: teacher.ID, center: center}
	fx.class, fx.cycle = fx.addCycleClass(t, db, "TA3", "Tiếng Anh 3")
	return fx
}

// addCycleClass opens another cycle class of the fixture teacher with the
// same terms.
func (fx cycleSendFixture) addCycleClass(t *testing.T, db *gorm.DB, code, name string) (*classes.Class, *billing.Cycle) {
	t.Helper()
	class := testutil.Class(t, db, fx.teacher,
		testutil.WithClassCode(code),
		testutil.WithClassName(name),
		testutil.WithClassStartDate(date("2026-11-02")),
		testutil.WithClassCycleTuition(8, 4, 2))
	testutil.Schedule(t, db, class, 1, "18:00")
	testutil.Schedule(t, db, class, 4, "18:00")
	cycle := testutil.Cycle(t, db, class.ID, 1, date("2026-11-02"),
		testutil.WithCycleTerms(8, 150_000, date("2026-11-06")),
		testutil.WithCycleSpan(date("2026-11-02"), date("2026-11-26")))
	return class, cycle
}

func (fx cycleSendFixture) enrol(t *testing.T, db *gorm.DB, class *classes.Class, contactID uuid.UUID, name string) *enrollments.Enrollment {
	t.Helper()
	student := testutil.Student(t, db, fx.teacher, contactID, testutil.WithStudentFullName(name))
	return testutil.Enrollment(t, db, fx.teacher, student.ID, class.ID, class.StartDate)
}

func noticeState(t *testing.T, d *deps, sc authctx.Scope, invoiceID uuid.UUID) string {
	t.Helper()
	detail, err := d.billing.InvoiceDetail(context.Background(), sc, invoiceID)
	require.NoError(t, err)
	require.NotNil(t, detail.NoticeState, "a cycle invoice always carries a notice state")
	return *detail.NoticeState
}

// sendCycle sends the cycle notice of fx's class on the owner's Zalo session
// and waits for the run to finish.
func sendCycle(t *testing.T, d *deps, sc authctx.Scope, fx cycleSendFixture, class *classes.Class, cycle *billing.Cycle, contactIDs ...uuid.UUID) *notifications.BulkSendResponse {
	t.Helper()
	resp, err := d.notifications.BulkSend(context.Background(), sc, cycle.ID, notifications.BulkSendRequest{
		Purpose:    notifications.PurposeStatements,
		Channel:    notifications.ChannelZaloPersonal,
		ClassID:    &class.ID,
		ContactIDs: contactIDs,
	})
	require.NoError(t, err)
	if resp.RunID != nil {
		require.Equal(t, notifications.RunStatusCompleted, waitForRunOutcome(t, d.db, *resp.RunID))
	}
	return resp
}

// Sending for one invoice reaches only its contact, stores the figures the
// text states, and the invoice's notice state follows the money: a discount
// makes the delivered notice stale, a resend makes it current, and adding
// then removing the same charge leaves it current.
func TestCycleSendForOneInvoiceTracksTheNoticeState(t *testing.T) {
	t.Parallel()
	fake := &fakeZaloSender{}
	d := newDepsWithZalo(t, testutil.StartPostgres(t), fake)
	ctx := context.Background()
	fx := seedCycleSend(t, d.db)
	owner := testutil.ScopeFor(t, d.db, fx.owner)

	parentA := testutil.Contact(t, d.db, fx.teacher, testutil.WithContactFullName("Phụ huynh A"))
	parentB := testutil.Contact(t, d.db, fx.teacher, testutil.WithContactFullName("Phụ huynh B"))
	parentC := testutil.Contact(t, d.db, fx.teacher, testutil.WithContactFullName("Phụ huynh C"))
	mapContact(t, d.db, parentA.ID, "uid-a")
	mapContact(t, d.db, parentB.ID, "uid-b")
	mapContact(t, d.db, parentC.ID, "uid-c")
	invA := testutil.CycleInvoice(t, d.db, fx.cycle, fx.enrol(t, d.db, fx.class, parentA.ID, "Bé An"), billing.InvoiceIssued)
	invB := testutil.CycleInvoice(t, d.db, fx.cycle, fx.enrol(t, d.db, fx.class, parentB.ID, "Bé Bảo"), billing.InvoiceIssued)
	draftC := testutil.CycleInvoice(t, d.db, fx.cycle, fx.enrol(t, d.db, fx.class, parentC.ID, "Bé Cúc"), billing.InvoiceDraft)

	require.Equal(t, billing.NoticeStateNotSent, noticeState(t, d, owner, invA.ID))
	require.Equal(t, billing.NoticeStateNotSent, noticeState(t, d, owner, draftC.ID))

	// A contact whose only invoice is a draft is not a target, so naming it
	// (or an unknown id) sends nothing.
	resp := sendCycle(t, d, owner, fx, fx.class, fx.cycle, parentC.ID, uuid.New())
	require.Zero(t, resp.QueuedCount)
	require.Nil(t, resp.RunID)

	resp = sendCycle(t, d, owner, fx, fx.class, fx.cycle, parentA.ID)
	require.Equal(t, 1, resp.QueuedCount)
	require.Equal(t, parentA.ID, resp.Rows[0].ContactID)
	uids, texts := fake.sent()
	require.Equal(t, []string{"uid-a"}, uids, "contact_ids narrows the send to that invoice's contact")
	require.Contains(t, texts[0], "[THÔNG BÁO HỌC PHÍ · TA3 · ĐỢT 1]")
	require.Contains(t, texts[0], "Ba mẹ bé An thân mến,")

	var stored struct {
		RenderedTotalDue *int64
		RenderedDueOn    *time.Time
	}
	require.NoError(t, d.db.Table("notifications").Select("rendered_total_due, rendered_due_on").
		Where("id = ?", resp.Rows[0].NotificationID).Take(&stored).Error)
	require.NotNil(t, stored.RenderedTotalDue)
	require.EqualValues(t, invA.TotalDue, *stored.RenderedTotalDue)
	require.NotNil(t, stored.RenderedDueOn)
	require.Equal(t, "2026-11-06", stored.RenderedDueOn.Format(time.DateOnly))

	require.Equal(t, billing.NoticeStateSent, noticeState(t, d, owner, invA.ID))
	require.Equal(t, billing.NoticeStateNotSent, noticeState(t, d, owner, invB.ID), "B was not part of the send")

	_, _, err := d.billing.AddTypedAdjustment(ctx, owner, invA.ID, billing.AdjustmentRequest{
		Kind: billing.AdjustmentDiscount, Amount: 100_000, Reason: "Giảm học bổng",
	})
	require.NoError(t, err)
	require.Equal(t, billing.NoticeStateChangedAfterSend, noticeState(t, d, owner, invA.ID))

	// A second run on the same cycle and class starts once the first is done.
	resp = sendCycle(t, d, owner, fx, fx.class, fx.cycle, parentA.ID)
	require.Equal(t, 1, resp.QueuedCount)
	_, texts = fake.sent()
	require.Len(t, texts, 2)
	require.Contains(t, texts[1], "Giảm học bổng")
	require.Equal(t, billing.NoticeStateSent, noticeState(t, d, owner, invA.ID))

	added, _, err := d.billing.AddTypedAdjustment(ctx, owner, invA.ID, billing.AdjustmentRequest{
		Kind: billing.AdjustmentOtherCharge, Reason: "Đồng phục", Quantity: new(1), UnitAmount: new(int64(120_000)),
	})
	require.NoError(t, err)
	require.Equal(t, billing.NoticeStateChangedAfterSend, noticeState(t, d, owner, invA.ID))
	_, err = d.billing.RemoveAdjustment(ctx, owner, invA.ID, added.ID)
	require.NoError(t, err)
	require.Equal(t, billing.NoticeStateSent, noticeState(t, d, owner, invA.ID),
		"the state compares figures, so a charge taken back leaves the notice current")

	// A due date moved after the send also makes the notice stale.
	require.NoError(t, d.db.Exec("UPDATE invoices SET due_on = ? WHERE id = ?", date("2026-11-09"), invA.ID).Error)
	require.Equal(t, billing.NoticeStateChangedAfterSend, noticeState(t, d, owner, invA.ID))
}

// A copy-paste notice still waiting to be marked sent, or a DM the provider
// refused, never counts as delivered.
func TestCycleNoticeStateIgnoresQueuedAndFailedRows(t *testing.T) {
	t.Parallel()
	fake := &fakeZaloSender{send: func(int, string) (string, error) { return "", errors.New("friend request pending") }}
	d := newDepsWithZalo(t, testutil.StartPostgres(t), fake)
	ctx := context.Background()
	fx := seedCycleSend(t, d.db)
	owner := testutil.ScopeFor(t, d.db, fx.owner)
	parent := testutil.Contact(t, d.db, fx.teacher)
	inv := testutil.CycleInvoice(t, d.db, fx.cycle, fx.enrol(t, d.db, fx.class, parent.ID, "Bé Duy"), billing.InvoiceIssued)

	manual, err := d.notifications.BulkSend(ctx, owner, fx.cycle.ID, notifications.BulkSendRequest{
		Purpose: notifications.PurposeStatements, Channel: notifications.ChannelZaloManual, ClassID: &fx.class.ID,
	})
	require.NoError(t, err)
	require.Equal(t, 1, manual.QueuedCount)
	require.Equal(t, billing.NoticeStateNotSent, noticeState(t, d, owner, inv.ID), "queued is not sent")

	mapContact(t, d.db, parent.ID, "uid-duy")
	failed := sendCycle(t, d, owner, fx, fx.class, fx.cycle)
	require.NotNil(t, failed.RunID)
	require.Equal(t, billing.NoticeStateNotSent, noticeState(t, d, owner, inv.ID), "failed is not sent")

	require.NoError(t, d.notifications.MarkSent(ctx, owner, []uuid.UUID{manual.Rows[0].NotificationID}))
	require.Equal(t, billing.NoticeStateSent, noticeState(t, d, owner, inv.ID), "a copy-paste row marked sent counts")

	// A teacher-month invoice has no notice state.
	monthParent := testutil.Contact(t, d.db, fx.owner)
	seedChild(t, d.db, fx.owner, monthParent.ID, "MonthNotice", date("2026-04-01"), 1)
	april, err := d.billing.EnsurePeriod(ctx, owner, 2026, 4)
	require.NoError(t, err)
	_, err = d.billing.Close(ctx, owner, april.ID)
	require.NoError(t, err)
	var monthInvoice billing.Invoice
	require.NoError(t, d.db.Where("period_id = ?", april.ID).Take(&monthInvoice).Error)
	detail, err := d.billing.InvoiceDetail(ctx, owner, monthInvoice.ID)
	require.NoError(t, err)
	require.Nil(t, detail.NoticeState)
}

// One parent with a child in each of two cycle classes gets one statement
// and one message per class, each with its own class's header and money.
func TestCycleSendTwoClassesForOneParentGiveTwoMessages(t *testing.T) {
	t.Parallel()
	fake := &fakeZaloSender{}
	d := newDepsWithZalo(t, testutil.StartPostgres(t), fake)
	fx := seedCycleSend(t, d.db)
	owner := testutil.ScopeFor(t, d.db, fx.owner)
	otherClass, otherCycle := fx.addCycleClass(t, d.db, "TO5", "Toán 5")

	parent := testutil.Contact(t, d.db, fx.teacher)
	mapContact(t, d.db, parent.ID, "uid-two")
	testutil.CycleInvoice(t, d.db, fx.cycle, fx.enrol(t, d.db, fx.class, parent.ID, "Bé Giang"), billing.InvoiceIssued)
	testutil.CycleInvoice(t, d.db, otherCycle, fx.enrol(t, d.db, otherClass, parent.ID, "Bé Hà"), billing.InvoiceIssued)

	first := sendCycle(t, d, owner, fx, fx.class, fx.cycle)
	second := sendCycle(t, d, owner, fx, otherClass, otherCycle)
	require.Equal(t, 1, first.QueuedCount)
	require.Equal(t, 1, second.QueuedCount)

	uids, texts := fake.sent()
	require.Equal(t, []string{"uid-two", "uid-two"}, uids)
	require.Contains(t, texts[0], "[THÔNG BÁO HỌC PHÍ · TA3 · ĐỢT 1]")
	require.Contains(t, texts[0], "bé Giang")
	require.NotContains(t, texts[0], "bé Hà")
	require.Contains(t, texts[1], "[THÔNG BÁO HỌC PHÍ · TO5 · ĐỢT 1]")
	require.Contains(t, texts[1], "bé Hà")
	require.NotContains(t, texts[1], "bé Giang")

	var statementCount int64
	require.NoError(t, d.db.Table("statements").
		Where("contact_id = ? AND class_id IS NOT NULL AND deleted_at IS NULL", parent.ID).
		Count(&statementCount).Error)
	require.EqualValues(t, 2, statementCount)
}

// A reminder on a cycle asks only contacts who still owe on issued invoices,
// a family whose child has left the class included.
func TestCycleReminderReachesAWithdrawnDebtorOnly(t *testing.T) {
	t.Parallel()
	d := newDeps(t)
	ctx := context.Background()
	fx := seedCycleSend(t, d.db)
	owner := testutil.ScopeFor(t, d.db, fx.owner)

	debtor := testutil.Contact(t, d.db, fx.teacher)
	enrolment := fx.enrol(t, d.db, fx.class, debtor.ID, "Bé Em")
	owed := testutil.CycleInvoice(t, d.db, fx.cycle, enrolment, billing.InvoiceIssued)
	require.NoError(t, d.db.Exec("UPDATE enrollments SET ended_on = ? WHERE id = ?", date("2026-11-10"), enrolment.ID).Error)
	require.NoError(t, d.db.Exec("UPDATE invoices SET paid_amount = 500000, status = ? WHERE id = ?",
		billing.InvoicePartiallyPaid, owed.ID).Error)

	settled := testutil.Contact(t, d.db, fx.teacher)
	paid := testutil.CycleInvoice(t, d.db, fx.cycle, fx.enrol(t, d.db, fx.class, settled.ID, "Bé Phương"), billing.InvoiceIssued)
	require.NoError(t, d.db.Exec("UPDATE invoices SET paid_amount = total_due, status = ? WHERE id = ?",
		billing.InvoicePaid, paid.ID).Error)

	drafted := testutil.Contact(t, d.db, fx.teacher)
	testutil.CycleInvoice(t, d.db, fx.cycle, fx.enrol(t, d.db, fx.class, drafted.ID, "Bé Quế"), billing.InvoiceDraft)

	resp, err := d.notifications.BulkSend(ctx, owner, fx.cycle.ID, notifications.BulkSendRequest{
		Purpose: notifications.PurposeReminder, Channel: notifications.ChannelZaloManual, ClassID: &fx.class.ID,
	})
	require.NoError(t, err)
	require.Equal(t, 1, resp.QueuedCount)
	require.Equal(t, 1, resp.SkippedPaidCount, "the settled family is skipped")
	require.Equal(t, debtor.ID, resp.Rows[0].ContactID)
	require.Equal(t, notifications.PurposeReminder, resp.Rows[0].Purpose)
	require.Contains(t, resp.Rows[0].MessageText, "[NHẮC HỌC PHÍ · TA3 · ĐỢT 1]")
	require.Contains(t, resp.Rows[0].MessageText, "còn 700.000 đ")
}

// A notice that cannot fit even without its optional lines is refused with
// NOTICE_TOO_LONG naming the longest charges, and nothing is written; the
// preview reports the same instead of refusing.
func TestCycleNoticeTooLongIsRefusedBeforeWriting(t *testing.T) {
	t.Parallel()
	d := newDeps(t)
	ctx := context.Background()
	fx := seedCycleSend(t, d.db)
	owner := testutil.ScopeFor(t, d.db, fx.owner)
	parent := testutil.Contact(t, d.db, fx.teacher)
	inv := testutil.CycleInvoice(t, d.db, fx.cycle, fx.enrol(t, d.db, fx.class, parent.ID, "Bé Lâm"), billing.InvoiceIssued)
	for i := range 8 {
		name := strings.Repeat(string(rune('A'+i)), billing.CatalogNameMaxLen)
		_, _, err := d.billing.AddTypedAdjustment(ctx, owner, inv.ID, billing.AdjustmentRequest{
			Kind: billing.AdjustmentOtherCharge, Reason: name, Quantity: new(1), UnitAmount: new(int64(10_000)),
		})
		require.NoError(t, err)
	}

	_, err := d.notifications.BulkSend(ctx, owner, fx.cycle.ID, notifications.BulkSendRequest{
		Purpose: notifications.PurposeStatements, Channel: notifications.ChannelZaloManual, ClassID: &fx.class.ID,
	})
	appErr := apperror.From(err)
	require.Equal(t, notifications.CodeNoticeTooLong, appErr.Code)
	require.Equal(t, http.StatusUnprocessableEntity, appErr.Status)
	var details interface{ ErrorDetails() any }
	require.ErrorAs(t, err, &details)
	longest := details.ErrorDetails().(notifications.NoticeTooLongDetails).LongestCharges
	require.NotEmpty(t, longest)
	require.Equal(t, int64(0), notificationCount(t, d.db, fx.cycle.ID), "a refused send writes nothing")

	preview, err := d.notifications.NoticePreview(ctx, owner, inv.ID, notifications.PurposeStatements)
	require.NoError(t, err)
	require.True(t, preview.TooLong)
	require.Equal(t, longest, preview.LongestCharges)
	require.Equal(t, []string{"contact", "thanks", "greeting"}, preview.Trimmed)
	require.Greater(t, preview.CharCount, preview.MaxLength)
}

// The period-keyed calls keep their shape rules: a cycle is sent per class,
// and contact_ids only narrows a cycle send.
func TestCycleSendRequestShapeRules(t *testing.T) {
	t.Parallel()
	d := newDeps(t)
	ctx := context.Background()
	fx := seedCycleSend(t, d.db)
	owner := testutil.ScopeFor(t, d.db, fx.owner)
	parent := testutil.Contact(t, d.db, fx.teacher)
	testutil.CycleInvoice(t, d.db, fx.cycle, fx.enrol(t, d.db, fx.class, parent.ID, "Bé Mai"), billing.InvoiceIssued)

	_, err := d.notifications.BulkSend(ctx, owner, fx.cycle.ID, notifications.BulkSendRequest{
		Purpose: notifications.PurposeStatements, Channel: notifications.ChannelZaloManual,
	})
	require.Equal(t, apperror.CodeConflict, apperror.From(err).Code, "a cycle needs class_id")
	_, err = d.notifications.SendPreview(ctx, owner, fx.cycle.ID, notifications.PurposeStatements, nil)
	require.Equal(t, apperror.CodeConflict, apperror.From(err).Code, "a cycle preview needs class_id")

	monthParent := testutil.Contact(t, d.db, fx.owner)
	seedChild(t, d.db, fx.owner, monthParent.ID, "MonthShape", date("2026-04-01"), 1)
	april, err := d.billing.EnsurePeriod(ctx, owner, 2026, 4)
	require.NoError(t, err)
	_, err = d.billing.Close(ctx, owner, april.ID)
	require.NoError(t, err)
	_, err = d.notifications.BulkSend(ctx, owner, april.ID, notifications.BulkSendRequest{
		Purpose: notifications.PurposeStatements, Channel: notifications.ChannelZaloManual,
		ContactIDs: []uuid.UUID{monthParent.ID},
	})
	require.Equal(t, apperror.CodeBadRequest, apperror.From(err).Code)
	require.Equal(t, int64(0), notificationCount(t, d.db, april.ID))
}

// The preview renders an invoice even as a draft, carries the transfer line
// and its update time, and counts characters, not bytes.
func TestCycleNoticePreviewShowsTheDraftAndTheTransferLine(t *testing.T) {
	t.Parallel()
	d := newDeps(t)
	ctx := context.Background()
	fx := seedCycleSend(t, d.db)
	owner := testutil.ScopeFor(t, d.db, fx.owner)
	parent := testutil.Contact(t, d.db, fx.teacher)
	draft := testutil.CycleInvoice(t, d.db, fx.cycle, fx.enrol(t, d.db, fx.class, parent.ID, "Bé Ngọc"), billing.InvoiceDraft)

	preview, err := d.notifications.NoticePreview(ctx, owner, draft.ID, notifications.PurposeStatements)
	require.NoError(t, err)
	require.Nil(t, preview.TransferInfoUpdatedAt)
	require.NotContains(t, preview.Text, "Chuyển khoản")

	require.NoError(t, d.db.Exec(`UPDATE centers SET transfer_bank_bin = ?, transfer_account_number = ?,
		transfer_account_holder = ?, transfer_info_updated_at = now() WHERE id = ?`,
		"970407", "19033344455566", "Trung tâm", fx.center).Error)
	preview, err = d.notifications.NoticePreview(ctx, owner, draft.ID, notifications.PurposeStatements)
	require.NoError(t, err)
	require.Equal(t, draft.ID, preview.InvoiceID)
	require.Equal(t, fx.cycle.ID, preview.PeriodID)
	require.Equal(t, fx.class.ID, preview.ClassID)
	require.Equal(t, parent.ID, preview.ContactID)
	require.Equal(t, billing.InvoiceDraft, preview.InvoiceStatus)
	require.Equal(t, notifications.PurposeStatements, preview.Purpose)
	require.Contains(t, preview.Text, "[THÔNG BÁO HỌC PHÍ · TA3 · ĐỢT 1]")
	require.Contains(t, preview.Text, "Chuyển khoản: Techcombank · STK 19033344455566 · Trung tâm, nội dung “Bé Ngọc TA3 Đ1”.")
	require.Equal(t, utf8.RuneCountInString(preview.Text), preview.CharCount)
	require.Equal(t, 1000, preview.MaxLength)
	require.False(t, preview.TooLong)
	require.Empty(t, preview.Trimmed)
	require.Empty(t, preview.LongestCharges)
	require.NotNil(t, preview.TransferInfoUpdatedAt)
	require.EqualValues(t, 1_200_000, preview.TotalDue)
	require.EqualValues(t, 1_200_000, preview.AmountToPay)
	require.NotNil(t, preview.DueOn)
	require.Equal(t, "2026-11-06", *preview.DueOn)

	reminder, err := d.notifications.NoticePreview(ctx, owner, draft.ID, notifications.PurposeReminder)
	require.NoError(t, err)
	require.Equal(t, notifications.PurposeReminder, reminder.Purpose)
	require.Contains(t, reminder.Text, "[NHẮC HỌC PHÍ · TA3 · ĐỢT 1]")
}

// The cycle money gate stacks on the class send gate for every
// notifications call keyed by a cycle: the owner, a reports sender and a
// billing.view_all holder reach it; a sending-role member without
// billing.view_all gets 404 on all of them, the cycle class's own teacher
// included, while that member keeps monthly sends.
func TestCycleNotificationsFollowTheMoneyGate(t *testing.T) {
	t.Parallel()
	d := newDeps(t)
	ctx := context.Background()
	fx := seedCycleSend(t, d.db)
	owner := testutil.ScopeFor(t, d.db, fx.owner)
	parent := testutil.Contact(t, d.db, fx.teacher)
	inv := testutil.CycleInvoice(t, d.db, fx.cycle, fx.enrol(t, d.db, fx.class, parent.ID, "Bé Oanh"), billing.InvoiceIssued)

	monthParent := testutil.Contact(t, d.db, fx.owner)
	monthClass, _ := classWithBilledContactFor(t, d, fx.owner, monthParent.ID, "MonthGate")
	april, err := d.billing.EnsurePeriod(ctx, owner, 2026, 6)
	require.NoError(t, err)
	_, err = d.billing.Close(ctx, owner, april.ID)
	require.NoError(t, err)

	_, secretary := testutil.Secretary(t, d.db, fx.center)
	_, viewer := testutil.Teacher(t, d.db)
	testutil.JoinCenter(t, d.db, viewer.ID, fx.center)
	testutil.StaffAssignment(t, d.db, fx.class, viewer.ID, "hoc_vu")
	require.NoError(t, d.db.Exec(`INSERT INTO center_member_permissions (teacher_id, center_id, permission_key, allowed)
		VALUES (?, ?, ?, TRUE)`, viewer.ID, fx.center, authctx.PermBillingViewAll).Error)

	// The ledger itself keeps the notifications visibility rule: the owner and
	// a reports sender read it center-wide, a stint holder passes the gate but
	// sees only the ledger of periods they own.
	for name, c := range map[string]struct {
		sc         authctx.Scope
		seesLedger bool
	}{
		"owner":            {owner, true},
		"reports sender":   {testutil.ScopeFor(t, d.db, secretary.ID), true},
		"billing view all": {testutil.ScopeFor(t, d.db, viewer.ID), false},
	} {
		sc := c.sc
		resp, err := d.notifications.BulkSend(ctx, sc, fx.cycle.ID, notifications.BulkSendRequest{
			Purpose: notifications.PurposeStatements, Channel: notifications.ChannelZaloManual, ClassID: &fx.class.ID,
		})
		require.NoError(t, err, name)
		require.Equal(t, 1, resp.QueuedCount, name)
		_, err = d.notifications.SendPreview(ctx, sc, fx.cycle.ID, notifications.PurposeStatements, &fx.class.ID)
		require.NoError(t, err, name)
		rows, err := d.notifications.List(ctx, sc, fx.cycle.ID, notifications.ListFilter{})
		require.NoError(t, err, name)
		require.Equal(t, c.seesLedger, len(rows) > 0, name)
		_, err = d.notifications.RunSnapshot(ctx, sc, fx.cycle.ID, &fx.class.ID)
		require.NoError(t, err, name)
		_, err = d.notifications.NoticePreview(ctx, sc, inv.ID, notifications.PurposeStatements)
		require.NoError(t, err, name)
	}

	_, sender := testutil.Teacher(t, d.db)
	testutil.JoinCenter(t, d.db, sender.ID, fx.center)
	testutil.StaffAssignment(t, d.db, fx.class, sender.ID, "hoc_vu")
	testutil.StaffAssignment(t, d.db, monthClass, sender.ID, "hoc_vu")
	before := notificationCount(t, d.db, fx.cycle.ID)
	for name, sc := range map[string]authctx.Scope{
		"sending role without billing view all": testutil.ScopeFor(t, d.db, sender.ID),
		"the cycle class's own teacher":         testutil.ScopeFor(t, d.db, fx.teacher),
	} {
		notFound := func(err error, what string) {
			t.Helper()
			require.Equal(t, apperror.CodeNotFound, apperror.From(err).Code, "%s: %s", name, what)
		}
		_, err := d.notifications.BulkSend(ctx, sc, fx.cycle.ID, notifications.BulkSendRequest{
			Purpose: notifications.PurposeStatements, Channel: notifications.ChannelZaloManual, ClassID: &fx.class.ID,
		})
		notFound(err, "send")
		_, err = d.notifications.SendPreview(ctx, sc, fx.cycle.ID, notifications.PurposeStatements, &fx.class.ID)
		notFound(err, "send preview")
		_, err = d.notifications.List(ctx, sc, fx.cycle.ID, notifications.ListFilter{})
		notFound(err, "list")
		_, err = d.notifications.RunSnapshot(ctx, sc, fx.cycle.ID, &fx.class.ID)
		notFound(err, "class run snapshot")
		_, err = d.notifications.RunSnapshot(ctx, sc, fx.cycle.ID, nil)
		notFound(err, "period run snapshot")
		_, err = d.notifications.ResumeRun(ctx, sc, fx.cycle.ID, &fx.class.ID)
		notFound(err, "resume")
		_, err = d.notifications.NoticePreview(ctx, sc, inv.ID, notifications.PurposeStatements)
		notFound(err, "notice preview")
	}
	require.Equal(t, before, notificationCount(t, d.db, fx.cycle.ID), "a refused caller writes nothing")

	// The same sender keeps the monthly class send.
	senderScope := testutil.ScopeFor(t, d.db, sender.ID)
	resp, err := d.notifications.BulkSend(ctx, senderScope, april.ID, notifications.BulkSendRequest{
		Purpose: notifications.PurposeStatements, Channel: notifications.ChannelZaloManual, ClassID: &monthClass.ID,
	})
	require.NoError(t, err)
	require.Equal(t, 1, resp.QueuedCount)
	_, err = d.notifications.SendPreview(ctx, senderScope, april.ID, notifications.PurposeStatements, &monthClass.ID)
	require.NoError(t, err)
	_, err = d.notifications.RunSnapshot(ctx, senderScope, april.ID, &monthClass.ID)
	require.NoError(t, err)
}

// classWithBilledContactFor is classWithBilledContact for an existing
// contact: one confirmed June-2026 session of a new class of teacherID.
func classWithBilledContactFor(t *testing.T, d *deps, teacherID, contactID uuid.UUID, name string) (*classes.Class, uuid.UUID) {
	t.Helper()
	classStart := date("2026-06-01")
	class := testutil.Class(t, d.db, teacherID, testutil.WithClassName(name), testutil.WithClassStartDate(classStart))
	student := testutil.Student(t, d.db, teacherID, contactID, testutil.WithStudentFullName(name+"-student"))
	enrollment := testutil.Enrollment(t, d.db, teacherID, student.ID, class.ID, classStart)
	sess := testutil.Session(t, d.db, teacherID, class.ID, classStart.AddDate(0, 0, 1),
		testutil.WithSessionAttendanceConfirmed(time.Now()))
	testutil.AttendanceRecord(t, d.db, teacherID, sess.ID, student.ID, enrollment.ID)
	return class, contactID
}

// The preview route validates purpose and answers with the preview body; a
// too-long send answers 422 with the charge names under error.details.
func TestCycleNoticeRoutesOverHTTP(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)
	d := newDeps(t)
	ctx := context.Background()
	fx := seedCycleSend(t, d.db)
	owner := testutil.ScopeFor(t, d.db, fx.owner)
	parent := testutil.Contact(t, d.db, fx.teacher)
	inv := testutil.CycleInvoice(t, d.db, fx.cycle, fx.enrol(t, d.db, fx.class, parent.ID, "Bé Phúc"), billing.InvoiceIssued)

	r := gin.New()
	notifications.RegisterRoutes(r.Group("/api/v1"), notifications.NewHandler(d.notifications), func(c *gin.Context) {
		authctx.SetScope(c, owner)
		c.Next()
	})
	do := func(method, path, body string) *httptest.ResponseRecorder {
		var req *http.Request
		if body == "" {
			req = httptest.NewRequest(method, path, nil)
		} else {
			req = httptest.NewRequest(method, path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	w := do(http.MethodGet, "/api/v1/invoices/"+inv.ID.String()+"/notice-preview?purpose=bogus", "")
	require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())

	w = do(http.MethodGet, "/api/v1/invoices/"+inv.ID.String()+"/notice-preview", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var body struct {
		Data notifications.NoticePreviewResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Equal(t, notifications.PurposeStatements, body.Data.Purpose)
	require.Equal(t, inv.ID, body.Data.InvoiceID)

	w = do(http.MethodGet, "/api/v1/invoices/"+uuid.NewString()+"/notice-preview", "")
	require.Equal(t, http.StatusNotFound, w.Code, w.Body.String())

	for i := range 8 {
		_, _, err := d.billing.AddTypedAdjustment(ctx, owner, inv.ID, billing.AdjustmentRequest{
			Kind:   billing.AdjustmentOtherCharge,
			Reason: strings.Repeat(string(rune('K'+i)), billing.CatalogNameMaxLen), Quantity: new(1), UnitAmount: new(int64(5_000)),
		})
		require.NoError(t, err)
	}
	w = do(http.MethodPost, "/api/v1/billing-periods/"+fx.cycle.ID.String()+"/notifications/bulk",
		`{"purpose":"statements","channel":"zalo_manual","class_id":"`+fx.class.ID.String()+`","contact_ids":["`+parent.ID.String()+`"]}`)
	require.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	var failure struct {
		Error struct {
			Code    string `json:"code"`
			Details struct {
				LongestCharges []string `json:"longest_charges"`
			} `json:"details"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &failure))
	require.Equal(t, notifications.CodeNoticeTooLong, failure.Error.Code)
	require.NotEmpty(t, failure.Error.Details.LongestCharges)
}
