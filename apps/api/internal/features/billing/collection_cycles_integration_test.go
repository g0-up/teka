//go:build integration

package billing_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/billing"
	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/testutil"
)

// brokenCalendar is the real calendar except for one class, whose
// projection fails, or for every class when today fails. It counts the
// calendar-day reads.
type brokenCalendar struct {
	billing.CycleCalendar
	brokenClass uuid.UUID
	todayFails  bool
	onFailure   func()

	mu         sync.Mutex
	todayReads int
}

var errCalendarDown = errors.New("calendar down")

func (c *brokenCalendar) Today(ctx context.Context, teacherID uuid.UUID) (time.Time, error) {
	c.mu.Lock()
	c.todayReads++
	c.mu.Unlock()
	if c.todayFails {
		return time.Time{}, errCalendarDown
	}
	return c.CycleCalendar.Today(ctx, teacherID)
}

func (c *brokenCalendar) ProjectClassAnchored(ctx context.Context, class *classes.Class, from time.Time, count int) ([]classes.ProjectedSession, error) {
	if class.ID == c.brokenClass {
		if c.onFailure != nil {
			c.onFailure()
			return nil, ctx.Err()
		}
		return nil, errCalendarDown
	}
	return c.CycleCalendar.ProjectClassAnchored(ctx, class, from, count)
}

// collectionClasses is a center with two daily cycle classes of one
// teacher: "A chạy" two sessions into a running Đợt 1 of drafts, and
// "B nợ" whose Đợt 1 of 4 sessions has an issued invoice still owed.
type collectionClasses struct {
	sc        authctx.Scope
	running   uuid.UUID
	owed      *billing.Cycle
	owedClass uuid.UUID
}

func seedCollectionClasses(t *testing.T, d cycleDeps) (collectionClasses, func(cal billing.CycleCalendar) *billing.CycleService) {
	t.Helper()
	ctx := context.Background()
	_, owner := testutil.Teacher(t, d.db)
	sc := testutil.ScopeFor(t, d.db, owner.ID)
	start := hcmToday(t).AddDate(0, 0, -2)

	runningClass, _ := dailyCycleClass(t, d.db, owner.ID, start, 5)
	require.NoError(t, d.db.Model(runningClass).Update("name", "A chạy").Error)
	an := enrol(t, d.db, owner.ID, runningClass.ID, "An", start)
	opened, err := d.cycles.Open(ctx, sc, runningClass.ID, billing.OpenCycleRequest{
		CycleNo: ptr(1), FirstSession: day(start), EnrollmentIDs: ids(an),
	})
	require.NoError(t, err)

	owedClass, _ := dailyCycleClass(t, d.db, owner.ID, start, 4)
	require.NoError(t, d.db.Model(owedClass).Update("name", "B nợ").Error)
	binh := enrol(t, d.db, owner.ID, owedClass.ID, "Bình", start)
	owed := testutil.Cycle(t, d.db, owedClass.ID, 1, start,
		testutil.WithCycleTerms(4, 100_000, start.AddDate(0, 0, 7)),
		testutil.WithCycleSpan(start, start.AddDate(0, 0, 3)))
	testutil.CycleInvoice(t, d.db, owed, binh, billing.InvoiceIssued)

	build := func(cal billing.CycleCalendar) *billing.CycleService {
		return billing.NewCycleService(d.db, database.NewTxManager(d.db), cal, nil, nil)
	}
	return collectionClasses{sc: sc, running: opened.Cycle.ID, owed: owed, owedClass: owedClass.ID}, build
}

func listedByID(cycles []billing.CollectionCycle) map[uuid.UUID]billing.CollectionCycle {
	out := make(map[uuid.UUID]billing.CollectionCycle, len(cycles))
	for _, c := range cycles {
		out[c.ID] = c
	}
	return out
}

// A class whose calendar cannot be read keeps the page: its owed cycle is
// listed with no dates, nothing passed and every session left, not running
// and not ending soon, with its money intact; the other class reads live.
// One teacher's calendar day is read once for all their classes.
func TestCollectionCyclesSurviveAClassWhoseCalendarFails(t *testing.T) {
	t.Parallel()
	d := newCycleDeps(t)
	ctx := context.Background()
	fx, build := seedCollectionClasses(t, d)
	sc := fx.sc

	healthy, err := d.cycles.CollectionCycles(ctx, sc)
	require.NoError(t, err)
	live := listedByID(healthy)[fx.owed.ID]
	require.NotNil(t, live.First, "a readable calendar lays out the owed cycle")

	cal := &brokenCalendar{CycleCalendar: d.sessions, brokenClass: fx.owedClass}
	got, err := build(cal).CollectionCycles(ctx, sc)
	require.NoError(t, err, "one class's calendar does not fail the page")
	require.Equal(t, 1, cal.todayReads, "two classes of one teacher read today once")
	byID := listedByID(got)
	require.Len(t, byID, 2)

	running := byID[fx.running]
	require.True(t, running.Running)
	require.Equal(t, 3, running.Passed)
	require.NotNil(t, running.First)

	owed := byID[fx.owed.ID]
	require.Equal(t, "B nợ", owed.ClassName)
	require.Nil(t, owed.First)
	require.Nil(t, owed.Last)
	require.Zero(t, owed.Passed)
	require.Equal(t, 4, owed.Remaining)
	require.False(t, owed.Running)
	require.False(t, owed.EndingSoon)
	require.False(t, owed.Frozen)
	require.Equal(t, live.DueOn, owed.DueOn)
	require.Equal(t, live.Invoices, owed.Invoices, "the cycle's money does not depend on its calendar")
	require.EqualValues(t, 400_000, owed.Invoices.TotalRemaining)
}

// When no calendar day can be read, every class falls back: the owed cycle
// stays listed, and a running cycle with nothing owed cannot be told running
// and leaves the list.
func TestCollectionCyclesWhenTodayCannotBeRead(t *testing.T) {
	t.Parallel()
	d := newCycleDeps(t)
	fx, build := seedCollectionClasses(t, d)
	sc := fx.sc

	got, err := build(&brokenCalendar{CycleCalendar: d.sessions, todayFails: true}).CollectionCycles(context.Background(), sc)
	require.NoError(t, err)
	byID := listedByID(got)
	require.Len(t, byID, 1)
	require.Contains(t, byID, fx.owed.ID)
	require.Equal(t, 4, byID[fx.owed.ID].Remaining)
}

// A request cancelled while a class's calendar is read fails instead of
// listing that class without dates.
func TestCollectionCyclesFailWhenTheRequestIsCancelled(t *testing.T) {
	t.Parallel()
	d := newCycleDeps(t)
	fx, build := seedCollectionClasses(t, d)
	sc := fx.sc

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := build(&brokenCalendar{CycleCalendar: d.sessions, brokenClass: fx.owedClass, onFailure: cancel}).
		CollectionCycles(ctx, sc)
	require.Error(t, err)
}
