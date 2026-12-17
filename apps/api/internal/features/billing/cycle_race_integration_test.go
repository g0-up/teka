//go:build integration

package billing_test

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/features/attendance"
	"teka/apps/api/internal/features/billing"
	"teka/apps/api/internal/testutil"
)

// monthBilled is how many of the enrollment's sessions the month's live
// invoices bill.
func monthBilled(t *testing.T, d cycleDeps, monthID, enrollmentID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, d.db.Raw(`
		SELECT COALESCE(SUM(il.billable_count), 0)
		FROM invoice_lines il
		JOIN invoices i ON i.id = il.invoice_id
		WHERE i.period_id = ? AND il.enrollment_id = ? AND i.status <> ?`,
		monthID, enrollmentID, billing.InvoiceVoid).Scan(&n).Error)
	return n
}

func liveCycleCount(t *testing.T, d cycleDeps, classID uuid.UUID) int64 {
	t.Helper()
	var n int64
	require.NoError(t, d.db.Model(&billing.Cycle{}).
		Where("class_id = ? AND kind = ?", classID, billing.PeriodKindClassCycle).Count(&n).Error)
	return n
}

// Closing a month and opening a cycle over the same sessions serialize on
// the center's billing lock, in whichever order they arrive: either the
// month bills the sessions and the cycle is refused, or the cycle covers
// them and the month leaves them out. No session is billed by both, none
// by neither. Both orders run once on purpose, then the two race.
func TestMonthCloseAndCycleOpenNeverBillASessionTwice(t *testing.T) {
	t.Parallel()
	d := newCycleDeps(t)
	ctx := context.Background()
	const (
		closeFirst = "month first"
		openFirst  = "cycle first"
		race       = "concurrent"
	)
	observed := map[string]int{}

	for _, mode := range []string{closeFirst, openFirst, race, race, race, race} {
		_, owner := testutil.Teacher(t, d.db)
		sc := testutil.ScopeFor(t, d.db, owner.ID)
		start := hcmToday(t).AddDate(0, 0, -20)
		class, _ := dailyCycleClass(t, d.db, owner.ID, start, 4)
		an := enrol(t, d.db, owner.ID, class.ID, "An", start)
		confirmed := testutil.WithSessionAttendanceConfirmed(start.AddDate(0, 0, 4))
		dates := make([]string, 4)
		for i := range dates {
			sess := testutil.Session(t, d.db, owner.ID, class.ID, start.AddDate(0, 0, i), confirmed)
			testutil.AttendanceRecord(t, d.db, owner.ID, sess.ID, an.StudentID, an.ID,
				testutil.WithAttendanceStatus(attendance.StatusPresent), testutil.WithAttendanceBillable(true))
			dates[i] = day(sess.SessionDate)
		}
		month := insertOpenPeriod(t, d.db, sc, start, start.AddDate(0, 0, 3))

		var closeErr, openErr error
		closeMonth := func() { _, closeErr = d.billing.Close(ctx, sc, month.ID) }
		openCycle := func() {
			_, openErr = d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{
				CycleNo:      ptr(1),
				FirstSession: day(start), EnrollmentIDs: ids(an),
			})
		}
		switch mode {
		case closeFirst:
			closeMonth()
			openCycle()
		case openFirst:
			openCycle()
			closeMonth()
		default:
			var wg sync.WaitGroup
			gate := make(chan struct{})
			for _, run := range []func(){closeMonth, openCycle} {
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-gate
					run()
				}()
			}
			close(gate)
			wg.Wait()
		}

		require.NoError(t, closeErr, mode)
		billed := monthBilled(t, d, month.ID, an.ID)
		if openErr == nil {
			observed[openFirst]++
			require.NotEqual(t, closeFirst, mode)
			require.Zero(t, billed, "%s: the month must leave the cycle's sessions out", mode)
			require.EqualValues(t, 1, liveCycleCount(t, d, class.ID), mode)
		} else {
			observed[closeFirst]++
			require.NotEqual(t, openFirst, mode)
			require.Equal(t, dates, closedDetails(t, openErr).Dates, mode)
			require.Equal(t, 4, billed, "%s: the month bills every session the refused cycle would have covered", mode)
			require.Zero(t, liveCycleCount(t, d, class.ID), mode)
		}
	}
	t.Logf("orderings observed: %v", observed)
}
