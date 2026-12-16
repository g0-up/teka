//go:build integration

package billing_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"teka/apps/api/internal/features/attendance"
	"teka/apps/api/internal/features/billing"
	"teka/apps/api/internal/features/sessions"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/id"
	"teka/apps/api/internal/testutil"
)

// monthlyGoldenFixture is one teacher billing two per-session classes over
// February and March 2026. February is closed and left unpaid, so March
// carries earlier debt; March mixes full attendance, a billable late, an
// excused absence, a cancelled session, a student with nothing billable, a
// student in both classes, and a manual adjustment.
type monthlyGoldenFixture struct {
	teacherID uuid.UUID
	scope     authctx.Scope
	march     *billing.Period
	binh      uuid.UUID
}

func seedMonthlyGoldenFixture(t *testing.T, db *gorm.DB, svc *billing.Service) monthlyGoldenFixture {
	t.Helper()
	ctx := context.Background()
	_, teacher := testutil.Teacher(t, db)
	sc := testutil.ScopeFor(t, db, teacher.ID)

	maths := testutil.Class(t, db, teacher.ID, testutil.WithClassName("Toán 6"),
		testutil.WithClassStartDate(date("2026-02-01")), testutil.WithClassUnitPrice(150_000))
	english := testutil.Class(t, db, teacher.ID, testutil.WithClassName("Anh 6"),
		testutil.WithClassStartDate(date("2026-02-01")), testutil.WithClassUnitPrice(120_000))

	enrol := func(studentID, classID uuid.UUID, price int64) uuid.UUID {
		e := testutil.Enrollment(t, db, teacher.ID, studentID, classID, date("2026-02-01"))
		require.NoError(t, db.Exec(`UPDATE enrollments SET unit_price = ? WHERE id = ?`, price, e.ID).Error)
		return e.ID
	}
	student := func(name string) uuid.UUID {
		contact := testutil.Contact(t, db, teacher.ID, testutil.WithContactFullName("PH "+name))
		return testutil.Student(t, db, teacher.ID, contact.ID, testutil.WithStudentFullName(name)).ID
	}
	an, binh, chi := student("An"), student("Bình"), student("Chi")
	anMaths, anEnglish := enrol(an, maths.ID, 150_000), enrol(an, english.ID, 120_000)
	binhMaths, chiMaths := enrol(binh, maths.ID, 150_000), enrol(chi, maths.ID, 150_000)

	confirmed := testutil.WithSessionAttendanceConfirmed(time.Date(2026, 3, 31, 12, 0, 0, 0, time.UTC))
	held := func(classID uuid.UUID, day string) uuid.UUID {
		return testutil.Session(t, db, teacher.ID, classID, date(day), confirmed).ID
	}
	mark := func(sessionID, studentID, enrollmentID uuid.UUID, status string, billable bool) {
		testutil.AttendanceRecord(t, db, teacher.ID, sessionID, studentID, enrollmentID,
			testutil.WithAttendanceStatus(status), testutil.WithAttendanceBillable(billable))
	}
	const present, late, absent, excused = attendance.StatusPresent, attendance.StatusLate, attendance.StatusAbsent, attendance.StatusExcused

	// February: maths twice, English once.
	feb1, feb2, febEn := held(maths.ID, "2026-02-03"), held(maths.ID, "2026-02-10"), held(english.ID, "2026-02-05")
	mark(feb1, an, anMaths, present, true)
	mark(feb2, an, anMaths, present, true)
	mark(feb1, binh, binhMaths, present, true)
	mark(feb2, binh, binhMaths, absent, false)
	mark(feb1, chi, chiMaths, present, true)
	mark(feb2, chi, chiMaths, present, true)
	mark(febEn, an, anEnglish, present, true)
	february, err := svc.EnsurePeriod(ctx, sc, 2026, 2)
	require.NoError(t, err)
	_, err = svc.Close(ctx, sc, february.ID)
	require.NoError(t, err)

	// March: maths three times plus one cancelled date, English twice.
	mar1, mar2, mar3 := held(maths.ID, "2026-03-03"), held(maths.ID, "2026-03-10"), held(maths.ID, "2026-03-17")
	testutil.Session(t, db, teacher.ID, maths.ID, date("2026-03-24"),
		testutil.WithSessionStatus(sessions.StatusCancelled), testutil.WithSessionCancelReason("nghỉ lễ"))
	marEn1, marEn2 := held(english.ID, "2026-03-05"), held(english.ID, "2026-03-12")
	mark(mar1, an, anMaths, present, true)
	mark(mar2, an, anMaths, late, true)
	mark(mar3, an, anMaths, present, true)
	mark(mar1, binh, binhMaths, present, true)
	mark(mar2, binh, binhMaths, excused, false)
	mark(mar3, binh, binhMaths, present, true)
	mark(mar1, chi, chiMaths, absent, false)
	mark(mar2, chi, chiMaths, absent, false)
	mark(mar3, chi, chiMaths, absent, false)
	mark(marEn1, an, anEnglish, present, true)
	mark(marEn2, an, anEnglish, absent, false)
	march, err := svc.EnsurePeriod(ctx, sc, 2026, 3)
	require.NoError(t, err)

	return monthlyGoldenFixture{teacherID: teacher.ID, scope: sc, march: march, binh: binh}
}

// goldenPreview renders a draft response as stable text: no ids, no
// timestamps, invoices already sorted by student name.
func goldenPreview(resp *billing.PreviewResponse) []string {
	out := make([]string, 0, len(resp.Invoices)+len(resp.PriorOnly)+1)
	for _, inv := range resp.Invoices {
		lines := make([]string, 0, len(inv.Lines))
		for _, l := range inv.Lines {
			lines = append(lines, fmt.Sprintf("%s %dx%d=%d present=%d absent=%d",
				l.ClassName, l.BillableCount, l.UnitPrice, l.Amount, l.PresentCount, l.AbsentCount))
		}
		out = append(out, fmt.Sprintf("invoice %s/%s opening=%d charge=%d adjustment=%d due=%d prior=%d [%s]",
			inv.StudentName, inv.ContactName, inv.OpeningBalance, inv.CurrentCharge, inv.AdjustmentTotal,
			inv.TotalDue, inv.PriorOutstanding, strings.Join(lines, "; ")))
	}
	for _, p := range resp.PriorOnly {
		out = append(out, fmt.Sprintf("prior-only %s/%s %d", p.StudentName, p.ContactName, p.PriorOutstanding))
	}
	tt := resp.Totals
	return append(out, fmt.Sprintf("totals students=%d opening=%d charge=%d adjustment=%d due=%d prior=%d",
		tt.StudentCount, tt.TotalOpening, tt.TotalCharge, tt.TotalAdjustment, tt.TotalDue, tt.TotalPriorOutstanding))
}

// goldenStoredInvoices renders the period's stored invoices and lines, as
// the database holds them, ordered by student name then class name.
func goldenStoredInvoices(t *testing.T, db *gorm.DB, periodID uuid.UUID) []string {
	t.Helper()
	var rows []string
	require.NoError(t, db.Raw(`
		SELECT format('%s %s opening=%s charge=%s adjustment=%s due=%s paid=%s [%s]',
		         i.student_name, i.status, i.opening_balance, i.current_charge, i.adjustment_total,
		         i.total_due, i.paid_amount,
		         COALESCE((SELECT string_agg(format('%s %sx%s=%s absent=%s', l.class_name, l.billable_count,
		                                            l.unit_price, l.amount, l.absent_count), '; '
		                                     ORDER BY l.class_name)
		                   FROM invoice_lines l WHERE l.invoice_id = i.id), ''))
		FROM invoices i
		WHERE i.period_id = ?
		ORDER BY i.student_name`, periodID).Scan(&rows).Error)
	return rows
}

// Closing a month of per-session classes produces these exact figures. The
// expected values were captured from the monthly close before classes could
// collect by cycle; any change to them is a change to how a month is billed.
func TestMonthlyDraftAndCloseGolden(t *testing.T) {
	t.Parallel()
	svc, _, _, _, db := newIntegrationDeps(t)
	fx := seedMonthlyGoldenFixture(t, db, svc)
	ctx := context.Background()

	first, err := svc.Draft(ctx, fx.scope, fx.march.ID)
	require.NoError(t, err)
	var binhInvoice uuid.UUID
	for _, inv := range first.Invoices {
		if inv.StudentID == fx.binh {
			binhInvoice = *inv.InvoiceID
		}
	}
	require.NotEqual(t, uuid.Nil, binhInvoice)
	require.NoError(t, db.Create(&billing.InvoiceAdjustment{
		ID: id.New(), TeacherID: fx.teacherID, CenterID: fx.march.CenterID, InvoiceID: binhInvoice,
		Amount: -30_000, Reason: "giảm học phí tháng 3",
	}).Error)

	drafted, err := svc.Draft(ctx, fx.scope, fx.march.ID)
	require.NoError(t, err)
	require.Equal(t, []string{
		"invoice An/PH An opening=0 charge=570000 adjustment=0 due=570000 prior=420000 [Anh 6 1x120000=120000 present=1 absent=1; Toán 6 3x150000=450000 present=3 absent=0]",
		"invoice Bình/PH Bình opening=0 charge=300000 adjustment=-30000 due=270000 prior=150000 [Toán 6 2x150000=300000 present=2 absent=1]",
		"invoice Chi/PH Chi opening=0 charge=0 adjustment=0 due=0 prior=300000 [Toán 6 0x150000=0 present=0 absent=3]",
		"totals students=3 opening=0 charge=870000 adjustment=-30000 due=840000 prior=870000",
	}, goldenPreview(drafted))

	closed, err := svc.Close(ctx, fx.scope, fx.march.ID)
	require.NoError(t, err)
	require.Equal(t, "issued=2 voided=1 due=840000 future=0",
		fmt.Sprintf("issued=%d voided=%d due=%d future=%d",
			closed.IssuedCount, closed.VoidedCount, closed.TotalDue, len(closed.Warnings.FutureUnconfirmedSessions)))
	require.Equal(t, []string{
		"An issued opening=0 charge=570000 adjustment=0 due=570000 paid=0 [Anh 6 1x120000=120000 absent=1; Toán 6 3x150000=450000 absent=0]",
		"Bình issued opening=0 charge=300000 adjustment=-30000 due=270000 paid=0 [Toán 6 2x150000=300000 absent=1]",
		"Chi void opening=0 charge=0 adjustment=0 due=0 paid=0 [Toán 6 0x150000=0 absent=3]",
	}, goldenStoredInvoices(t, db, fx.march.ID))
}
