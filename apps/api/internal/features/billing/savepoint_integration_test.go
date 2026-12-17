//go:build integration

package billing_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/database"
)

// A failed savepoint releases the invoice lock taken under it and undoes its
// write, while the enclosing transaction keeps going and still commits what
// it did outside the savepoint. A post-close carry relies on this to start
// over when it must take its locks in a different order.
func TestFailedSavepointReleasesItsInvoiceLock(t *testing.T) {
	t.Parallel()
	svc, repo, _, _, db := newIntegrationDeps(t)
	fx := seedClosedJanuaryFixture(t, db, svc)
	a := fx.scope.AnchorTo(fx.teacher.ID)
	ctx := context.Background()
	startOver := errors.New("start over")

	// Nothing inside the transaction fails the test on the spot: a test
	// stopped mid-transaction would leave its row locks to its cleanup.
	var spErr, lockErr, probeErr error
	var studentName string
	err := database.NewTxManager(db).WithinTx(ctx, func(txCtx context.Context) error {
		if err := database.FromContext(txCtx, db).
			Exec("UPDATE billing_periods SET updated_at = '2000-01-01' WHERE id = ?", fx.period.ID).Error; err != nil {
			return err
		}
		spErr = repo.WithinSavepoint(txCtx, func(spCtx context.Context) error {
			if _, lockErr = repo.LockInvoice(spCtx, a, fx.invoiceID); lockErr != nil {
				return lockErr
			}
			if err := database.FromContext(spCtx, db).
				Exec("UPDATE invoices SET student_name = 'inside' WHERE id = ?", fx.invoiceID).Error; err != nil {
				return err
			}
			return startOver
		})

		other := db.Begin()
		probeErr = other.Exec("SET LOCAL lock_timeout = '2s'").Error
		if probeErr == nil {
			var probed int
			probeErr = other.Raw("SELECT 1 FROM invoices WHERE id = ? FOR UPDATE NOWAIT", fx.invoiceID).Scan(&probed).Error
		}
		if err := other.Rollback().Error; err != nil {
			return err
		}
		return database.FromContext(txCtx, db).
			Raw("SELECT student_name FROM invoices WHERE id = ?", fx.invoiceID).Scan(&studentName).Error
	})
	require.NoError(t, err)
	require.NoError(t, lockErr)
	require.ErrorIs(t, spErr, startOver)
	require.NoError(t, probeErr, "the lock taken under the savepoint must be released by its rollback")
	require.NotEqual(t, "inside", studentName, "the savepoint's write must be undone")

	var outerWrites int64
	require.NoError(t, db.Raw("SELECT count(*) FROM billing_periods WHERE id = ? AND updated_at = '2000-01-01'",
		fx.period.ID).Scan(&outerWrites).Error)
	require.EqualValues(t, 1, outerWrites, "the enclosing transaction commits its own write")
}
