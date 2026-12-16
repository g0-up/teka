//go:build integration

package collections_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/billing"
	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/collections"
	"teka/apps/api/internal/features/enrollments"
	"teka/apps/api/internal/features/payments"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/id"
	"teka/apps/api/internal/testutil"
)

// hcmToday is the center's calendar date, the one the overdue reading uses.
func hcmToday(t *testing.T) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	require.NoError(t, err)
	now := time.Now().In(loc)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

func ptr[T any](v T) *T { return &v }

// outstandingFixture is one owned center with a member teacher. The member
// runs cycle class TA3 (Mondays and Thursdays, cycle 1 of 8 sessions at
// 150 000đ due 2026-11-06, all sessions past) and cycle class TB1 (cycle 1
// due ten days from today, not started), and closed January 2026 with one
// session for one child. The owner closed January 2026 for a child of their
// own.
type outstandingFixture struct {
	owner, member, secretary uuid.UUID
	ta3, tb1                 *billing.Cycle
	ta3Class                 *classes.Class

	an, binh, chi, dung, giang *billing.Invoice
	anContact, binhContact     uuid.UUID
	memberMonth, ownerMonth    billing.Invoice
	memberPeriod               uuid.UUID
}

func seedOutstanding(t *testing.T, d deps) outstandingFixture {
	t.Helper()
	ctx := context.Background()
	db := d.db
	_, owner := testutil.Teacher(t, db)
	center := testutil.ScopeFor(t, db, owner.ID).CenterID
	_, member := testutil.Teacher(t, db)
	testutil.JoinCenter(t, db, member.ID, center)
	_, secretary := testutil.Secretary(t, db, center)
	fx := outstandingFixture{owner: owner.ID, member: member.ID, secretary: secretary.ID}
	ownerScope := testutil.ScopeFor(t, db, owner.ID)
	memberScope := testutil.ScopeFor(t, db, member.ID)

	fx.ta3Class = testutil.Class(t, db, member.ID,
		testutil.WithClassCode("TA3"), testutil.WithClassName("Tiếng Anh 3"),
		testutil.WithClassStartDate(date("2026-11-02")),
		testutil.WithClassCycleTuition(8, 4, 2))
	testutil.Schedule(t, db, fx.ta3Class, 1, "18:00")
	testutil.Schedule(t, db, fx.ta3Class, 4, "18:00")
	fx.ta3 = testutil.Cycle(t, db, fx.ta3Class.ID, 1, date("2026-11-02"),
		testutil.WithCycleTerms(8, 150_000, date("2026-11-06")),
		testutil.WithCycleSpan(date("2026-11-02"), date("2026-11-26")))

	tb1Start := hcmToday(t).AddDate(0, 0, 3)
	tb1Class := testutil.Class(t, db, member.ID,
		testutil.WithClassCode("TB1"), testutil.WithClassName("Toán B1"),
		testutil.WithClassStartDate(tb1Start),
		testutil.WithClassCycleTuition(8, 7, 2))
	testutil.Schedule(t, db, tb1Class, 2, "18:00")
	fx.tb1 = testutil.Cycle(t, db, tb1Class.ID, 1, tb1Start,
		testutil.WithCycleTerms(8, 100_000, hcmToday(t).AddDate(0, 0, 10)),
		testutil.WithCycleSpan(tb1Start, tb1Start.AddDate(0, 0, 49)))

	enrol := func(class *classes.Class, contactName, phone, studentName string) (*enrollments.Enrollment, uuid.UUID) {
		contact := testutil.Contact(t, db, member.ID, testutil.WithContactFullName(contactName), testutil.WithContactPhone(phone))
		student := testutil.Student(t, db, member.ID, contact.ID, testutil.WithStudentFullName(studentName))
		return testutil.Enrollment(t, db, member.ID, student.ID, class.ID, class.StartDate), contact.ID
	}
	anEnr, anContact := enrol(fx.ta3Class, "PH An", "+84901110001", "Bé An")
	binhEnr, binhContact := enrol(fx.ta3Class, "PH Bình", "+84901110002", "Bé Bình")
	chiEnr, chiContact := enrol(fx.ta3Class, "PH Chi", "+84901110003", "Bé Chi")
	dungEnr, _ := enrol(fx.ta3Class, "PH Dung", "+84901110004", "Bé Dung")
	giangEnr, _ := enrol(tb1Class, "PH Giang", "+84901110005", "Bé Giang")
	fx.anContact, fx.binhContact = anContact, binhContact

	fx.an = testutil.CycleInvoice(t, db, fx.ta3, anEnr, billing.InvoiceIssued)
	fx.binh = testutil.CycleInvoice(t, db, fx.ta3, binhEnr, billing.InvoiceIssued)
	fx.chi = testutil.CycleInvoice(t, db, fx.ta3, chiEnr, billing.InvoiceIssued)
	fx.dung = testutil.CycleInvoice(t, db, fx.ta3, dungEnr, billing.InvoiceIssued)
	fx.giang = testutil.CycleInvoice(t, db, fx.tb1, giangEnr, billing.InvoiceIssued)
	// A fully waived invoice: issued, nothing to collect.
	require.NoError(t, db.Model(&billing.Invoice{}).Where("id = ?", fx.dung.ID).
		Updates(map[string]any{"current_charge": 0, "total_due": 0}).Error)

	for _, pay := range []struct {
		contact uuid.UUID
		amount  int64
	}{{binhContact, 200_000}, {chiContact, 1_200_000}} {
		_, err := d.payments.Record(ctx, ownerScope, payments.RecordPaymentRequest{
			ContactID: pay.contact, Amount: pay.amount, Method: payments.MethodCash, ReceivedOn: "2026-11-10",
		})
		require.NoError(t, err)
	}

	monthContact := testutil.Contact(t, db, member.ID, testutil.WithContactFullName("PH Hà"), testutil.WithContactPhone("+84901110006"))
	monthChild := seedChild(t, db, member.ID, monthContact.ID, "Month", date("2026-01-01"), 1)
	period, err := d.billing.EnsurePeriod(ctx, memberScope, 2026, 1)
	require.NoError(t, err)
	_, err = d.billing.Close(ctx, memberScope, period.ID)
	require.NoError(t, err)
	fx.memberPeriod = period.ID
	fx.memberMonth = getInvoiceByStudent(t, db, member.ID, monthChild.StudentID)

	ownerContact := testutil.Contact(t, db, owner.ID, testutil.WithContactFullName("PH Khoa"))
	ownerChild := seedChild(t, db, owner.ID, ownerContact.ID, "Own", date("2026-01-01"), 2)
	ownerPeriod, err := d.billing.EnsurePeriod(ctx, ownerScope, 2026, 1)
	require.NoError(t, err)
	_, err = d.billing.Close(ctx, ownerScope, ownerPeriod.ID)
	require.NoError(t, err)
	fx.ownerMonth = getInvoiceByStudent(t, db, owner.ID, ownerChild.StudentID)
	return fx
}

// recordNotice stores a delivered cycle notice of cycle to contactID that
// stated renderedTotal due on renderedDueOn.
func recordNotice(t *testing.T, db *gorm.DB, cycle *billing.Cycle, contactID uuid.UUID, renderedTotal int64, renderedDueOn string) {
	t.Helper()
	statementID := id.New()
	require.NoError(t, db.Exec(`INSERT INTO statements
		(id, teacher_id, center_id, contact_id, period_id, class_id, token_hash, expires_at, total_due)
		VALUES (?, ?, ?, ?, ?, ?, ?, now() + interval '30 days', ?)`,
		statementID, cycle.TeacherID, cycle.CenterID, contactID, cycle.ID, cycle.ClassID,
		[]byte(statementID.String()), renderedTotal).Error)
	require.NoError(t, db.Exec(`INSERT INTO notifications
		(id, teacher_id, center_id, statement_id, channel, purpose, status, sent_at, rendered_total_due, rendered_due_on)
		VALUES (?, ?, ?, ?, 'zalo_manual', 'statements', 'sent', now(), ?, ?)`,
		id.New(), cycle.TeacherID, cycle.CenterID, statementID, renderedTotal, renderedDueOn).Error)
}

func invoiceIDs(rows []collections.OutstandingRow) []uuid.UUID {
	out := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		out[i] = r.InvoiceID
	}
	return out
}

func outstanding(t *testing.T, d deps, sc authctx.Scope, f collections.OutstandingFilter, query string) ([]collections.OutstandingRow, int64) {
	t.Helper()
	rows, total, err := d.collections.Outstanding(context.Background(), sc, f, listParams(t, nil, "", query))
	require.NoError(t, err)
	return rows, total
}

func rowOf(t *testing.T, rows []collections.OutstandingRow, invoiceID uuid.UUID) collections.OutstandingRow {
	t.Helper()
	for _, r := range rows {
		if r.InvoiceID == invoiceID {
			return r
		}
	}
	t.Fatalf("invoice %s is not on the page", invoiceID)
	return collections.OutstandingRow{}
}

// The owner's default list holds every invoice with money left, cycle and
// month alike, overdue first, then by due date, months last, by name; a
// settled invoice and a zero-total one are not debt and stay off it.
func TestOutstandingListsDebtOverdueFirstWithRowFigures(t *testing.T) {
	t.Parallel()
	d := newDeps(t)
	fx := seedOutstanding(t, d)
	owner := testutil.ScopeFor(t, d.db, fx.owner)
	recordNotice(t, d.db, fx.ta3, fx.anContact, 1_200_000, "2026-11-06")
	recordNotice(t, d.db, fx.ta3, fx.binhContact, 1_100_000, "2026-11-06")

	rows, total := outstanding(t, d, owner, collections.OutstandingFilter{}, "")
	require.EqualValues(t, 5, total)
	require.Equal(t, []uuid.UUID{fx.an.ID, fx.binh.ID, fx.giang.ID, fx.memberMonth.ID, fx.ownerMonth.ID}, invoiceIDs(rows),
		"overdue first, then due date, months (no due date) last, then student name")
	require.NotContains(t, invoiceIDs(rows), fx.dung.ID, "a zero-total issued invoice is never debt")
	require.NotContains(t, invoiceIDs(rows), fx.chi.ID, "a settled invoice is not listed by default")

	today := hcmToday(t)
	an := rows[0]
	require.Equal(t, "Bé An", an.StudentName)
	require.Equal(t, "PH An", an.ContactName)
	require.Equal(t, fx.anContact, an.ContactID)
	require.NotNil(t, an.Phone, "the owner sees phones")
	require.Equal(t, "+84901110001", *an.Phone)
	require.Equal(t, fx.ta3Class.ID, *an.ClassID)
	require.Equal(t, "Tiếng Anh 3", *an.ClassName)
	require.Equal(t, fx.ta3.ID, an.PeriodID)
	require.Equal(t, collections.KindClassCycle, an.PeriodKind)
	require.Equal(t, "Đợt 1", an.PeriodLabel)
	require.Equal(t, 1, *an.CycleNo)
	require.EqualValues(t, 1_200_000, an.TotalDue)
	require.EqualValues(t, 0, an.PaidAmount)
	require.EqualValues(t, 1_200_000, an.Outstanding)
	require.Equal(t, "2026-11-06", *an.DueOn)
	require.True(t, an.Overdue)
	require.Equal(t, int(today.Sub(date("2026-11-06")).Hours()/24), an.DaysOverdue)
	require.Equal(t, billing.InvoiceIssued, an.Status)
	require.Equal(t, collections.StatusUnpaid, an.PaymentStatus)
	require.Equal(t, billing.NoticeStateSent, *an.NoticeState)

	binh := rows[1]
	require.EqualValues(t, 200_000, binh.PaidAmount)
	require.EqualValues(t, 1_000_000, binh.Outstanding)
	require.Equal(t, billing.InvoicePartiallyPaid, binh.Status)
	require.Equal(t, collections.StatusPartial, binh.PaymentStatus)
	require.Equal(t, billing.NoticeStateChangedAfterSend, *binh.NoticeState,
		"the notice stated a total the invoice no longer has")

	giang := rows[2]
	require.False(t, giang.Overdue, "a due date ahead of today is not overdue")
	require.Zero(t, giang.DaysOverdue)
	require.Equal(t, today.AddDate(0, 0, 10).Format(time.DateOnly), *giang.DueOn)
	require.Equal(t, billing.NoticeStateNotSent, *giang.NoticeState)

	month := rows[3]
	require.Equal(t, collections.KindTeacherMonth, month.PeriodKind)
	require.Equal(t, "Tháng 1/2026", month.PeriodLabel)
	require.Nil(t, month.DueOn, "a month has no due date")
	require.False(t, month.Overdue, "a month is never overdue")
	require.Zero(t, month.DaysOverdue)
	require.Nil(t, month.NoticeState, "a month carries no cycle notice state")
	require.Nil(t, month.CycleNo)
	require.Equal(t, 2026, *month.PeriodYear)
	require.Equal(t, 1, *month.PeriodMonth)
	require.NotNil(t, month.ClassID, "a month billing one class names it")
	require.Equal(t, "Month", *month.ClassName)
	require.EqualValues(t, 100_000, month.Outstanding)

	// Pages share the order and the total.
	page2, total2 := outstanding(t, d, owner, collections.OutstandingFilter{}, "page=2&per_page=2")
	require.EqualValues(t, 5, total2)
	require.Equal(t, []uuid.UUID{fx.giang.ID, fx.memberMonth.ID}, invoiceIDs(page2))
}

// Each filter narrows the same base list: kind, period, class (a cycle's
// class or the class a month bills), payment status, overdue and the search.
func TestOutstandingFiltersAndSearch(t *testing.T) {
	t.Parallel()
	d := newDeps(t)
	fx := seedOutstanding(t, d)
	owner := testutil.ScopeFor(t, d.db, fx.owner)

	cases := []struct {
		name string
		f    collections.OutstandingFilter
		want []uuid.UUID
	}{
		{"kind cycle", collections.OutstandingFilter{Kind: collections.KindClassCycle}, []uuid.UUID{fx.an.ID, fx.binh.ID, fx.giang.ID}},
		{"kind month", collections.OutstandingFilter{Kind: collections.KindTeacherMonth}, []uuid.UUID{fx.memberMonth.ID, fx.ownerMonth.ID}},
		{"period cycle", collections.OutstandingFilter{PeriodID: &fx.tb1.ID}, []uuid.UUID{fx.giang.ID}},
		{"period month", collections.OutstandingFilter{PeriodID: &fx.memberPeriod}, []uuid.UUID{fx.memberMonth.ID}},
		{"class of a cycle", collections.OutstandingFilter{ClassID: &fx.ta3Class.ID}, []uuid.UUID{fx.an.ID, fx.binh.ID}},
		{"status paid", collections.OutstandingFilter{Status: collections.StatusPaid}, []uuid.UUID{fx.chi.ID}},
		{"status unpaid", collections.OutstandingFilter{Status: collections.StatusUnpaid}, []uuid.UUID{fx.an.ID, fx.giang.ID, fx.memberMonth.ID, fx.ownerMonth.ID}},
		{"status partial", collections.OutstandingFilter{Status: collections.StatusPartial}, []uuid.UUID{fx.binh.ID}},
		{"overdue", collections.OutstandingFilter{Overdue: ptr(true)}, []uuid.UUID{fx.an.ID, fx.binh.ID}},
		{"not overdue", collections.OutstandingFilter{Overdue: ptr(false)}, []uuid.UUID{fx.giang.ID, fx.memberMonth.ID, fx.ownerMonth.ID}},
		{"student name", collections.OutstandingFilter{Query: "bé bình"}, []uuid.UUID{fx.binh.ID}},
		{"contact name", collections.OutstandingFilter{Query: "PH Giang"}, []uuid.UUID{fx.giang.ID}},
		{"phone", collections.OutstandingFilter{Query: "1110006"}, []uuid.UUID{fx.memberMonth.ID}},
		{"wildcards are literal", collections.OutstandingFilter{Query: "%"}, []uuid.UUID{}},
		{"filters combine", collections.OutstandingFilter{Kind: collections.KindClassCycle, Overdue: ptr(false)}, []uuid.UUID{fx.giang.ID}},
	}
	for _, tc := range cases {
		rows, total := outstanding(t, d, owner, tc.f, "")
		require.Equal(t, tc.want, invoiceIDs(rows), tc.name)
		require.EqualValues(t, len(tc.want), total, tc.name)
	}

	// A month is found through the class it bills.
	monthClass := rowOf(t, func() []collections.OutstandingRow {
		rows, _ := outstanding(t, d, owner, collections.OutstandingFilter{}, "")
		return rows
	}(), fx.memberMonth.ID).ClassID
	rows, _ := outstanding(t, d, owner, collections.OutstandingFilter{ClassID: monthClass}, "")
	require.Equal(t, []uuid.UUID{fx.memberMonth.ID}, invoiceIDs(rows))

	// The settled row reads as paid with nothing outstanding.
	paid, _ := outstanding(t, d, owner, collections.OutstandingFilter{Status: collections.StatusPaid}, "")
	require.Equal(t, billing.InvoicePaid, paid[0].Status)
	require.Zero(t, paid[0].Outstanding)
	require.False(t, paid[0].Overdue, "a settled invoice past its due date is not overdue")

	// The phone is neither searched nor shown for a caller who may not see
	// phones.
	viewer := owner
	viewer.IsOwner = false
	viewer.TeacherID = fx.member
	viewer.Perms = authctx.BuildPermSet(nil, []string{authctx.PermBillingRead, authctx.PermBillingViewAll}, nil)
	require.False(t, viewer.PhoneVisible())
	rows, total := outstanding(t, d, viewer, collections.OutstandingFilter{Query: "1110006"}, "")
	require.Empty(t, rows, "a hidden phone cannot be searched")
	require.Zero(t, total)
	rows, _ = outstanding(t, d, viewer, collections.OutstandingFilter{}, "")
	require.Len(t, rows, 5, "billing.view_all reads every row, cycles included")
	for _, r := range rows {
		require.Nil(t, r.Phone, "the phone stays hidden without contacts.view_all")
	}
}

// Outside the cycle money gate a caller reads only its own teacher's
// months: no cycle row reaches the page or the total, kind=class_cycle is an
// empty page and the cycle list is a 404. billing.view_all opens both.
func TestOutstandingReadGate(t *testing.T) {
	t.Parallel()
	d := newDeps(t)
	ctx := context.Background()
	fx := seedOutstanding(t, d)

	member := testutil.ScopeFor(t, d.db, fx.member)
	require.False(t, member.IsOwner)
	require.False(t, member.CenterWideFor(authctx.PermBillingViewAll))
	rows, total := outstanding(t, d, member, collections.OutstandingFilter{}, "")
	require.Equal(t, []uuid.UUID{fx.memberMonth.ID}, invoiceIDs(rows), "own teacher's months only")
	require.EqualValues(t, 1, total)
	rows, total = outstanding(t, d, member, collections.OutstandingFilter{Kind: collections.KindClassCycle}, "")
	require.Empty(t, rows)
	require.Zero(t, total)
	rows, _ = outstanding(t, d, member, collections.OutstandingFilter{PeriodID: &fx.ta3.ID}, "")
	require.Empty(t, rows, "naming a cycle does not open it")
	_, err := d.collections.Cycles(ctx, member)
	requireNotFound(t, err)

	// A secretary whose send-reports grant is withdrawn holds billing.read
	// alone: no cycle rows, no other teacher's months, no cycle list.
	secretary := testutil.ScopeFor(t, d.db, fx.secretary)
	require.True(t, secretary.CenterWideFor(authctx.PermBillingViewAll), "send-reports implies billing.view_all")
	rows, _ = outstanding(t, d, secretary, collections.OutstandingFilter{}, "")
	require.Len(t, rows, 5)
	secretary.Perms = authctx.BuildPermSet(nil, []string{authctx.PermBillingRead}, nil)
	rows, total = outstanding(t, d, secretary, collections.OutstandingFilter{}, "")
	require.Empty(t, rows)
	require.Zero(t, total)
	_, err = d.collections.Cycles(ctx, secretary)
	requireNotFound(t, err)

	granted := member
	granted.Perms = authctx.BuildPermSet(nil, []string{authctx.PermBillingRead, authctx.PermBillingViewAll}, nil)
	rows, _ = outstanding(t, d, granted, collections.OutstandingFilter{Kind: collections.KindClassCycle}, "")
	require.Equal(t, []uuid.UUID{fx.an.ID, fx.binh.ID, fx.giang.ID}, invoiceIDs(rows))
	cycles, err := d.collections.Cycles(ctx, granted)
	require.NoError(t, err)
	require.Len(t, cycles, 2)
}

func requireNotFound(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	var ae *apperror.AppError
	require.ErrorAs(t, err, &ae)
	require.Equal(t, http.StatusNotFound, ae.Status)
}

// The cycle list holds every cycle still owed money on an issued invoice and
// the running cycle of each class, with the class's sums; a fully collected
// cycle that has ended is gone.
func TestCollectionCyclesListsOwedAndRunningCycles(t *testing.T) {
	t.Parallel()
	d := newDeps(t)
	ctx := context.Background()
	fx := seedOutstanding(t, d)
	owner := testutil.ScopeFor(t, d.db, fx.owner)

	// A daily class two sessions into its first cycle, its invoices still
	// drafts: running, no money owed yet.
	today := hcmToday(t)
	start := today.AddDate(0, 0, -2)
	daily := testutil.Class(t, d.db, fx.owner,
		testutil.WithClassName("Lớp ngày"),
		testutil.WithClassStartDate(start),
		testutil.WithClassUnitPrice(100_000),
		testutil.WithClassCycleTuition(5, 7, 2))
	for wd := time.Sunday; wd <= time.Saturday; wd++ {
		testutil.Schedule(t, d.db, daily, int16(wd), "18:00")
	}
	contact := testutil.Contact(t, d.db, fx.owner, testutil.WithContactFullName("PH Lan"))
	student := testutil.Student(t, d.db, fx.owner, contact.ID, testutil.WithStudentFullName("Bé Lan"))
	enr := testutil.Enrollment(t, d.db, fx.owner, student.ID, daily.ID, start)
	opened, err := d.cycles.Open(ctx, owner, daily.ID, billing.OpenCycleRequest{
		CycleNo: ptr(1), FirstSession: start.Format(time.DateOnly), EnrollmentIDs: []string{enr.ID.String()},
	})
	require.NoError(t, err)

	// A finished cycle whose only invoice is settled leaves the list.
	settledClass := testutil.Class(t, d.db, fx.member,
		testutil.WithClassName("Đã thu"),
		testutil.WithClassStartDate(date("2026-10-05")),
		testutil.WithClassCycleTuition(4, 4, 1))
	testutil.Schedule(t, d.db, settledClass, 1, "18:00")
	settled := testutil.Cycle(t, d.db, settledClass.ID, 1, date("2026-10-05"),
		testutil.WithCycleTerms(4, 100_000, date("2026-10-05")),
		testutil.WithCycleSpan(date("2026-10-05"), date("2026-10-26")))
	sContact := testutil.Contact(t, d.db, fx.member)
	sStudent := testutil.Student(t, d.db, fx.member, sContact.ID)
	sEnr := testutil.Enrollment(t, d.db, fx.member, sStudent.ID, settledClass.ID, settledClass.StartDate)
	testutil.CycleInvoice(t, d.db, settled, sEnr, billing.InvoiceIssued)
	_, err = d.payments.Record(ctx, owner, payments.RecordPaymentRequest{
		ContactID: sContact.ID, Amount: 400_000, Method: payments.MethodCash, ReceivedOn: "2026-10-06",
	})
	require.NoError(t, err)

	cycles, err := d.collections.Cycles(ctx, owner)
	require.NoError(t, err)
	got := map[uuid.UUID]billing.CollectionCycle{}
	order := make([]uuid.UUID, len(cycles))
	for i, c := range cycles {
		got[c.ID] = c
		order[i] = c.ID
	}
	require.Equal(t, []uuid.UUID{opened.Cycle.ID, fx.ta3.ID, fx.tb1.ID}, order, "class name order")
	require.NotContains(t, got, settled.ID, "a finished, fully collected cycle is not listed")

	ta3 := got[fx.ta3.ID]
	require.Equal(t, "Tiếng Anh 3", ta3.ClassName)
	require.Equal(t, "Đợt 1", ta3.Label)
	require.Equal(t, 1, ta3.No)
	require.Equal(t, "2026-11-06", ta3.DueOn)
	require.False(t, ta3.Running, "every session has passed")
	require.Zero(t, ta3.Remaining)
	require.Equal(t, 8, ta3.Passed)
	require.Equal(t, 4, ta3.Invoices.Count)
	require.EqualValues(t, 3*1_200_000, ta3.Invoices.TotalDue, "the waived invoice adds nothing")
	require.EqualValues(t, 1_400_000, ta3.Invoices.TotalPaid)
	require.EqualValues(t, 2_200_000, ta3.Invoices.TotalRemaining)

	tb1 := got[fx.tb1.ID]
	require.False(t, tb1.Running, "not started yet")
	require.Equal(t, 8, tb1.Remaining)
	require.EqualValues(t, 800_000, tb1.Invoices.TotalRemaining)

	run := got[opened.Cycle.ID]
	require.True(t, run.Running)
	require.Equal(t, 3, run.Passed, "sessions up to and including today have passed")
	require.Equal(t, 2, run.Remaining)
	require.True(t, run.EndingSoon, "two sessions left is within remind_at")
	require.Equal(t, 1, run.Invoices.Draft)
	require.Zero(t, run.Invoices.TotalRemaining)
}

// The handler binds the outstanding filters (unknown values 422, malformed
// ids 400), pages in the standard envelope, and gates the cycle list.
func TestOutstandingAndCyclesHandlers(t *testing.T) {
	t.Parallel()
	d := newDeps(t)
	fx := seedOutstanding(t, d)
	gin.SetMode(gin.TestMode)

	serve := func(sc authctx.Scope) func(path string) *httptest.ResponseRecorder {
		r := gin.New()
		collections.RegisterRoutes(r.Group("/api/v1"), collections.NewHandler(d.collections),
			func(c *gin.Context) { authctx.SetScope(c, sc) })
		return func(path string) *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1"+path, nil))
			return w
		}
	}
	owner := serve(testutil.ScopeFor(t, d.db, fx.owner))
	member := serve(testutil.ScopeFor(t, d.db, fx.member))

	for _, q := range []string{"status=owing", "kind=yearly", "overdue=maybe"} {
		require.Equal(t, http.StatusUnprocessableEntity, owner("/collections/outstanding?"+q).Code, q)
	}
	for _, q := range []string{"class_id=nope", "period_id=123"} {
		require.Equal(t, http.StatusBadRequest, owner("/collections/outstanding?"+q).Code, q)
	}

	w := owner("/collections/outstanding?kind=class_cycle&overdue=true&per_page=1")
	require.Equal(t, http.StatusOK, w.Code)
	var page struct {
		Data []map[string]any `json:"data"`
		Meta struct {
			Total      int64 `json:"total"`
			TotalPages int   `json:"total_pages"`
		} `json:"meta"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &page))
	require.Len(t, page.Data, 1)
	require.EqualValues(t, 2, page.Meta.Total)
	require.Equal(t, 2, page.Meta.TotalPages)
	require.Equal(t, fx.an.ID.String(), page.Data[0]["invoice_id"])
	require.Equal(t, "2026-11-06", page.Data[0]["due_on"])
	require.Equal(t, "not_sent", page.Data[0]["notice_state"])

	w = member("/collections/outstanding?kind=class_cycle")
	require.Equal(t, http.StatusOK, w.Code)
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &page))
	require.NotNil(t, page.Data, "an empty page serializes as [], not null")
	require.Empty(t, page.Data)
	require.Zero(t, page.Meta.Total)

	require.Equal(t, http.StatusOK, owner("/collections/cycles").Code)
	require.Equal(t, http.StatusNotFound, member("/collections/cycles").Code)

	// The month board's child invoices carry due_on, null on a month.
	w = member("/billing-periods/" + fx.memberPeriod.String() + "/collections?view=contact")
	require.Equal(t, http.StatusOK, w.Code)
	var board struct {
		Data []struct {
			Invoices []map[string]any `json:"invoices"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &board))
	require.Len(t, board.Data, 1)
	require.Len(t, board.Data[0].Invoices, 1)
	inv := board.Data[0].Invoices[0]
	require.Contains(t, inv, "due_on")
	require.Nil(t, inv["due_on"])
}

// An invoice falls overdue the day after its due date on the center's
// calendar, whatever TimeZone the database session runs in: due today is
// not overdue yet, due yesterday is one day overdue.
func TestOutstandingOverdueIgnoresTheSessionTimeZone(t *testing.T) {
	t.Parallel()
	d := newDeps(t)
	fx := seedOutstanding(t, d)
	owner := testutil.ScopeFor(t, d.db, fx.owner)
	today := hcmToday(t)
	require.NoError(t, d.db.Model(&billing.Invoice{}).Where("id = ?", fx.giang.ID).
		Update("due_on", today.Format(time.DateOnly)).Error)
	require.NoError(t, d.db.Model(&billing.Invoice{}).Where("id = ?", fx.binh.ID).
		Update("due_on", today.AddDate(0, 0, -1).Format(time.DateOnly)).Error)

	tx := database.NewTxManager(d.db)
	for _, zone := range []string{"UTC", "Asia/Ho_Chi_Minh", "Pacific/Kiritimati", "America/Los_Angeles"} {
		var rows, overdue []collections.OutstandingRow
		err := tx.WithinTx(context.Background(), func(ctx context.Context) error {
			if err := database.FromContext(ctx, d.db).Exec("SELECT set_config('TimeZone', ?, true)", zone).Error; err != nil {
				return err
			}
			var err error
			if rows, _, err = d.collections.Outstanding(ctx, owner, collections.OutstandingFilter{}, listParams(t, nil, "", "")); err != nil {
				return err
			}
			overdue, _, err = d.collections.Outstanding(ctx, owner, collections.OutstandingFilter{Overdue: ptr(true)}, listParams(t, nil, "", ""))
			return err
		})
		require.NoError(t, err, zone)

		dueToday := rowOf(t, rows, fx.giang.ID)
		require.False(t, dueToday.Overdue, "%s: due today is not overdue yet", zone)
		require.Zero(t, dueToday.DaysOverdue, zone)
		dueYesterday := rowOf(t, rows, fx.binh.ID)
		require.True(t, dueYesterday.Overdue, "%s: due yesterday is overdue", zone)
		require.Equal(t, 1, dueYesterday.DaysOverdue, zone)
		require.ElementsMatch(t, []uuid.UUID{fx.an.ID, fx.binh.ID}, invoiceIDs(overdue), zone)
	}
}
