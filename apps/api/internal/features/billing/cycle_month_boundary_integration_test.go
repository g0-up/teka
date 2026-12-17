//go:build integration

package billing_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/billing"
	"teka/apps/api/internal/features/statements"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/testutil"
)

func unconfirmedIDs(items []billing.UnconfirmedSession) []uuid.UUID {
	out := make([]uuid.UUID, len(items))
	for i, item := range items {
		out[i] = item.SessionID
	}
	return out
}

// The close page reads the same list the close refuses on: a per-session
// class's past unconfirmed session blocks the month, the cycle class's do
// not, and a cycle is no month to ask about.
func TestBlockingSessionsAreTheListCloseRefusesOn(t *testing.T) {
	t.Parallel()
	svc, _, _, _, db := newIntegrationDeps(t)
	fx := seedMixedMonthFixture(t, db, svc)
	ctx := context.Background()
	mathsPending := testutil.Session(t, db, fx.teacherID, fx.perSession, date("2026-03-20")).ID

	blocking, err := svc.BlockingSessions(ctx, fx.scope, fx.march.ID)
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{mathsPending}, unconfirmedIDs(blocking.Items))

	_, err = svc.Close(ctx, fx.scope, fx.march.ID)
	var refused *billing.ErrUnconfirmedSessions
	require.True(t, errors.As(err, &refused), "close must refuse on the per-session session: %v", err)
	require.Equal(t, blocking.Items, refused.Sessions)

	_, err = svc.BlockingSessions(ctx, fx.scope, fx.cycle.ID)
	require.Equal(t, apperror.CodeNotFound, apperror.From(err).Code)
}

// The list is the period teacher's, whoever reads it: the owner reading a
// member's month sees the member's sessions, not every unconfirmed session
// in the center, and the member cannot read the owner's month at all.
func TestBlockingSessionsFollowThePeriodsTeacher(t *testing.T) {
	t.Parallel()
	svc, _, _, _, db := newIntegrationDeps(t)
	ctx := context.Background()
	_, owner := testutil.Teacher(t, db)
	ownerScope := testutil.ScopeFor(t, db, owner.ID)
	_, member := testutil.Teacher(t, db)
	testutil.JoinCenter(t, db, member.ID, ownerScope.CenterID)
	memberScope := testutil.ScopeFor(t, db, member.ID)
	today := hcmToday(t)
	start, end := today.AddDate(0, 0, -5), today.AddDate(0, 0, 5)
	memberClass := testutil.Class(t, db, member.ID, testutil.WithClassStartDate(start))
	ownerClass := testutil.Class(t, db, owner.ID, testutil.WithClassStartDate(start))
	memberPending := testutil.Session(t, db, member.ID, memberClass.ID, today.AddDate(0, 0, -2)).ID
	testutil.Session(t, db, owner.ID, ownerClass.ID, today.AddDate(0, 0, -2))
	memberMonth := insertOpenPeriod(t, db, memberScope, start, end)
	ownerMonth := insertOpenPeriod(t, db, ownerScope, start, end)

	blocking, err := svc.BlockingSessions(ctx, ownerScope, memberMonth.ID)
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{memberPending}, unconfirmedIDs(blocking.Items))

	_, err = svc.BlockingSessions(ctx, memberScope, ownerMonth.ID)
	require.Equal(t, apperror.CodeNotFound, apperror.From(err).Code)
}

// A close's warning about sessions still to come inside the month leaves
// out the ones a cycle covers, as its block does.
func TestCloseWarnsOnlyAboutFutureSessionsTheMonthBills(t *testing.T) {
	t.Parallel()
	svc, _, _, _, db := newIntegrationDeps(t)
	ctx := context.Background()
	_, teacher := testutil.Teacher(t, db)
	sc := testutil.ScopeFor(t, db, teacher.ID)
	today := hcmToday(t)
	start := today.AddDate(0, 0, -3)
	perSession := testutil.Class(t, db, teacher.ID, testutil.WithClassStartDate(start))
	cycled := testutil.Class(t, db, teacher.ID, testutil.WithClassStartDate(start), testutil.WithClassCycleTuition(8, 7, 2))
	testutil.Cycle(t, db, cycled.ID, 1, start)
	tomorrow := today.AddDate(0, 0, 1)
	monthly := testutil.Session(t, db, teacher.ID, perSession.ID, tomorrow).ID
	testutil.Session(t, db, teacher.ID, cycled.ID, tomorrow)
	period := insertOpenPeriod(t, db, sc, start, today.AddDate(0, 0, 3))

	closed, err := svc.Close(ctx, sc, period.ID)
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{monthly}, unconfirmedIDs(closed.Warnings.FutureUnconfirmedSessions))
}

// A cycle's figures carry no monthly debt: the months its label teacher
// billed earlier are not the cycle's, nor are the families who owe only on
// them. A later month still carries both.
func TestCycleFiguresCarryNoMonthlyPriorDebt(t *testing.T) {
	t.Parallel()
	svc, repo, _, _, db := newIntegrationDeps(t)
	fx := seedMixedMonthFixture(t, db, svc)
	ctx := context.Background()
	_, err := svc.Close(ctx, fx.scope, fx.march.ID)
	require.NoError(t, err)
	anchor := authctx.Anchor{TeacherID: fx.teacherID, CenterID: fx.scope.CenterID}

	stmts := statements.NewService(statements.NewRepository(db), database.NewTxManager(db))
	figures, err := stmts.PeriodFigures(ctx, fx.scope, fx.cycle.ID)
	require.NoError(t, err)
	require.NotContains(t, figures, fx.xuanContact, "a family owing only on a month is not the cycle's")
	require.Contains(t, figures, fx.yenContact)
	require.Zero(t, figures[fx.yenContact].PriorOutstanding)
	cycleDebts, err := repo.PriorDebts(ctx, anchor, fx.cycle.ID)
	require.NoError(t, err)
	require.Empty(t, cycleDebts)

	april, err := svc.EnsurePeriod(ctx, fx.scope, 2026, 4)
	require.NoError(t, err)
	aprilFigures, err := stmts.PeriodFigures(ctx, fx.scope, april.ID)
	require.NoError(t, err)
	require.EqualValues(t, 150_000, aprilFigures[fx.xuanContact].PriorOutstanding)
	require.EqualValues(t, 100_000, aprilFigures[fx.yenContact].PriorOutstanding)
	aprilDebts, err := repo.PriorDebts(ctx, anchor, april.ID)
	require.NoError(t, err)
	require.Len(t, aprilDebts, 2)
}

// Whether a cycle covers a session is answered inside the caller's center
// only.
func TestSessionCycleCoveredStaysInsideTheCenter(t *testing.T) {
	t.Parallel()
	svc, repo, _, _, db := newIntegrationDeps(t)
	fx := seedMixedMonthFixture(t, db, svc)
	ctx := context.Background()

	covered, err := repo.SessionCycleCovered(ctx, fx.scope, fx.covered)
	require.NoError(t, err)
	require.True(t, covered)

	_, stranger := testutil.Teacher(t, db)
	covered, err = repo.SessionCycleCovered(ctx, testutil.ScopeFor(t, db, stranger.ID), fx.covered)
	require.NoError(t, err)
	require.False(t, covered)
}
