//go:build integration

package billing_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/features/billing"
	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/enrollments"
	"teka/apps/api/internal/features/sessions"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/testutil"
)

func perSessionTuition(price int64, mode *string) classes.UpdateTuitionRequest {
	return classes.UpdateTuitionRequest{Model: classes.TuitionPerSession, DefaultUnitPrice: &price, EnrollmentPriceMode: mode}
}

func cycleTuition(n int, price int64) classes.UpdateTuitionRequest {
	due, remind := 7, 2
	return classes.UpdateTuitionRequest{Model: classes.TuitionCycle, DefaultUnitPrice: &price, SessionCount: &n, DueDays: &due, RemindAt: &remind}
}

// Returning to per-session tuition freezes the chain at its last session:
// its dates no longer move and it takes no new invoice. Back on cycles, the
// class starts a new chain after that coverage, numbered on from the old.
func TestSwitchRoundTripFreezesTheChainAndStartsANewOne(t *testing.T) {
	t.Parallel()
	d := newCycleDeps(t)
	ctx := context.Background()
	_, owner := testutil.Teacher(t, d.db)
	sc := testutil.ScopeFor(t, d.db, owner.ID)
	today := hcmToday(t)
	start := today.AddDate(0, 0, -20)
	class, _ := dailyCycleClass(t, d.db, owner.ID, start, 4)
	an := enrol(t, d.db, owner.ID, class.ID, "An", start)
	first, err := d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{CycleNo: ptr(1), FirstSession: day(start), EnrollmentIDs: ids(an)})
	require.NoError(t, err)
	coverage := start.AddDate(0, 0, 3)

	preview, err := d.cycles.SwitchPreview(ctx, sc, class.ID, billing.SwitchPreviewQuery{})
	require.NoError(t, err)
	require.True(t, preview.Allowed)
	require.Equal(t, day(coverage), *preview.CoverageUntil)
	require.Empty(t, preview.PriceMismatches)

	_, err = d.classes.UpdateTuition(ctx, sc, class.ID, perSessionTuition(100_000, nil))
	require.NoError(t, err)
	frozen := storedCycle(t, d.db, first.Cycle.ID)
	require.NotNil(t, frozen.CoverageUntil)
	require.Equal(t, day(coverage), day(*frozen.CoverageUntil))

	// A session the frozen chain billed cannot change; one after it can.
	_, err = d.sessions.CancelOnDate(ctx, sc, class.ID, sessions.CancelOnDateRequest{Date: day(start.AddDate(0, 0, 1)), Reason: "x"})
	requireCode(t, err, billing.CodeCycleChainFrozen)
	_, err = d.sessions.CancelOnDate(ctx, sc, class.ID, sessions.CancelOnDateRequest{Date: day(coverage.AddDate(0, 0, 2)), Reason: "x"})
	require.NoError(t, err)
	_, _, err = d.cycles.AddInvoice(ctx, sc, first.Cycle.ID, billing.CreateCycleInvoiceRequest{EnrollmentID: an.ID.String()})
	requireCode(t, err, billing.CodeCycleChainFrozen)
	requireCode(t, d.cycles.DeleteCycle(ctx, sc, first.Cycle.ID), billing.CodeCycleChainFrozen)

	_, err = d.classes.UpdateTuition(ctx, sc, class.ID, cycleTuition(4, 100_000))
	require.NoError(t, err)
	_, err = d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{CycleNo: ptr(2), FirstSession: day(coverage), EnrollmentIDs: ids(an)})
	requireInvalid(t, err, "first_session")
	second, err := d.cycles.Open(ctx, sc, class.ID, billing.OpenCycleRequest{CycleNo: ptr(2), FirstSession: day(today), EnrollmentIDs: ids(an)})
	require.NoError(t, err)
	require.Equal(t, 2, second.Cycle.No)
	require.Equal(t, day(today), second.Cycle.AnchorStart)

	list, err := d.cycles.List(ctx, sc, class.ID)
	require.NoError(t, err)
	require.Len(t, list.Cycles, 2)
	require.True(t, list.Cycles[0].Frozen)
	require.Equal(t, day(coverage), *list.Cycles[0].CoverageUntil)
	require.False(t, list.Cycles[1].Frozen)
	require.Equal(t, day(start), *list.Cycles[0].First, "a frozen cycle keeps its stored dates")

	// The old chain's dates are history: cancelling inside them is refused
	// even though the class collects by cycle again.
	_, err = d.sessions.CancelOnDate(ctx, sc, class.ID, sessions.CancelOnDateRequest{Date: day(start.AddDate(0, 0, 2)), Reason: "x"})
	requireCode(t, err, billing.CodeCycleChainFrozen)
}

// The model stays cycle while the latest cycle has sessions to come, and
// while a closed month holds sessions after the chain's last one — nobody
// would bill those. Neither refusal writes anything.
func TestSwitchIsRefusedWhileACycleRunsOrAClosedMonthFollows(t *testing.T) {
	t.Parallel()
	d := newCycleDeps(t)
	ctx := context.Background()
	_, owner := testutil.Teacher(t, d.db)
	sc := testutil.ScopeFor(t, d.db, owner.ID)
	today := hcmToday(t)

	runningStart := today.AddDate(0, 0, -1)
	running, _ := dailyCycleClass(t, d.db, owner.ID, runningStart, 4)
	an := enrol(t, d.db, owner.ID, running.ID, "An", runningStart)
	_, err := d.cycles.Open(ctx, sc, running.ID, billing.OpenCycleRequest{CycleNo: ptr(1), FirstSession: day(runningStart), EnrollmentIDs: ids(an)})
	require.NoError(t, err)
	preview, err := d.cycles.SwitchPreview(ctx, sc, running.ID, billing.SwitchPreviewQuery{})
	require.NoError(t, err)
	require.False(t, preview.Allowed)
	require.Equal(t, 1, *preview.RunningCycleNo)
	_, err = d.classes.UpdateTuition(ctx, sc, running.ID, perSessionTuition(100_000, nil))
	requireCode(t, err, billing.CodeCycleRunning)
	requireModel(t, d, running.ID, classes.TuitionCycle)

	start := today.AddDate(0, 0, -20)
	ended, _ := dailyCycleClass(t, d.db, owner.ID, start, 4)
	binh := enrol(t, d.db, owner.ID, ended.ID, "Bình", start)
	opened, err := d.cycles.Open(ctx, sc, ended.ID, billing.OpenCycleRequest{CycleNo: ptr(1), FirstSession: day(start), EnrollmentIDs: ids(binh)})
	require.NoError(t, err)
	after := start.AddDate(0, 0, 5)
	testutil.Session(t, d.db, owner.ID, ended.ID, after, testutil.WithSessionStatus(sessions.StatusHeld))
	closedMonth(t, d.db, sc, start.AddDate(0, 0, 4), start.AddDate(0, 0, 6))

	preview, err = d.cycles.SwitchPreview(ctx, sc, ended.ID, billing.SwitchPreviewQuery{})
	require.NoError(t, err)
	require.False(t, preview.Allowed)
	require.Equal(t, []string{day(after)}, preview.BlockingDates)
	_, err = d.classes.UpdateTuition(ctx, sc, ended.ID, perSessionTuition(100_000, nil))
	require.Equal(t, []string{day(after)}, closedDetails(t, err).Dates)
	requireModel(t, d, ended.ID, classes.TuitionCycle)
	require.Nil(t, storedCycle(t, d.db, opened.Cycle.ID).CoverageUntil)
}

func requireModel(t *testing.T, d cycleDeps, classID uuid.UUID, model string) {
	t.Helper()
	var got string
	require.NoError(t, d.db.Raw(`SELECT tuition_model FROM classes WHERE id = ?`, classID).Scan(&got).Error)
	require.Equal(t, model, got)
}

func unitPrice(t *testing.T, d cycleDeps, e *enrollments.Enrollment) int64 {
	t.Helper()
	var price int64
	require.NoError(t, d.db.Raw(`SELECT unit_price FROM enrollments WHERE id = ?`, e.ID).Scan(&price).Error)
	return price
}

// Students priced other than the class need an answer before the class
// returns to per-session tuition: keep their prices, or apply the class's
// and record how many changed.
func TestSwitchAsksHowToPriceEnrollmentsAndRealigns(t *testing.T) {
	t.Parallel()
	d := newCycleDeps(t)
	ctx := context.Background()
	_, owner := testutil.Teacher(t, d.db)
	sc := testutil.ScopeFor(t, d.db, owner.ID)
	start := hcmToday(t).AddDate(0, 0, -5)

	twoPriced := func() (uuid.UUID, *enrollments.Enrollment, *enrollments.Enrollment) {
		class, _ := dailyCycleClass(t, d.db, owner.ID, start, 4)
		same := enrol(t, d.db, owner.ID, class.ID, "Cùng giá", start)
		other := enrol(t, d.db, owner.ID, class.ID, "Khác giá", start)
		require.NoError(t, d.db.Exec(`UPDATE enrollments SET unit_price = 120000 WHERE id = ?`, other.ID).Error)
		return class.ID, same, other
	}

	keptID, _, keptOther := twoPriced()

	preview, err := d.cycles.SwitchPreview(ctx, sc, keptID, billing.SwitchPreviewQuery{})
	require.NoError(t, err)
	require.True(t, preview.Allowed)
	require.Len(t, preview.PriceMismatches, 1)
	require.Equal(t, keptOther.ID, preview.PriceMismatches[0].EnrollmentID)

	_, err = d.classes.UpdateTuition(ctx, sc, keptID, perSessionTuition(100_000, nil))
	requireCode(t, err, billing.CodeEnrollmentPriceModeRequired)
	require.Contains(t, apperror.From(err).Fields, "enrollment_price_mode")
	details := mismatchDetails(t, err)
	require.Len(t, details.Enrollments, 1)
	require.Equal(t, keptOther.ID, details.Enrollments[0].EnrollmentID)
	require.EqualValues(t, 120_000, details.Enrollments[0].UnitPrice)
	requireModel(t, d, keptID, classes.TuitionCycle)

	bogus := "everyone"
	_, err = d.classes.UpdateTuition(ctx, sc, keptID, perSessionTuition(100_000, &bogus))
	requireInvalid(t, err, "enrollment_price_mode")

	keep := billing.PriceModeKeep
	_, err = d.classes.UpdateTuition(ctx, sc, keptID, perSessionTuition(100_000, &keep))
	require.NoError(t, err)
	requireModel(t, d, keptID, classes.TuitionPerSession)
	require.EqualValues(t, 120_000, unitPrice(t, d, keptOther))
	require.Empty(t, d.events.realignments())

	appliedID, appliedSame, appliedOther := twoPriced()
	apply := billing.PriceModeApplyClassPrice
	_, err = d.classes.UpdateTuition(ctx, sc, appliedID, perSessionTuition(100_000, &apply))
	require.NoError(t, err)
	require.EqualValues(t, 100_000, unitPrice(t, d, appliedOther))
	require.EqualValues(t, 100_000, unitPrice(t, d, appliedSame))
	realigned := d.events.realignments()
	require.Len(t, realigned, 1)
	require.Equal(t, appliedID, realigned[0].ClassID)
	require.EqualValues(t, 1, realigned[0].Count)
	require.EqualValues(t, 100_000, realigned[0].UnitPrice)
	require.Equal(t, owner.ID, realigned[0].ActorID)
}

// mismatchDetails reads the enrollments an ENROLLMENT_PRICE_MODE_REQUIRED
// error lists.
func mismatchDetails(t *testing.T, err error) billing.PriceMismatchDetails {
	t.Helper()
	var detailed *billing.DetailedError
	require.True(t, errors.As(err, &detailed))
	details, ok := detailed.Details.(billing.PriceMismatchDetails)
	require.True(t, ok)
	return details
}
