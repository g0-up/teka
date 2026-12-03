//go:build integration

package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"teka/apps/api/internal/features/teachers"
	"teka/apps/api/internal/shared/id"
	"teka/apps/api/internal/testutil"
)

// misallocatedCenter is a center as the per-period migration leaves it:
// October owes 500k, November carries that 500k as an opening balance on top
// of its own 1,000k, and a 1,000k payment sits wholly on November.
type misallocatedCenter struct {
	centerID, contactID, payment, oct, nov uuid.UUID
}

func newMisallocatedCenter(t *testing.T, db *gorm.DB) misallocatedCenter {
	t.Helper()
	_, owner := testutil.Teacher(t, db)
	contact := testutil.Contact(t, db, owner.ID)
	student := testutil.Student(t, db, owner.ID, contact.ID)
	m := misallocatedCenter{centerID: owner.CenterID, contactID: contact.ID, payment: id.New()}

	invoice := func(month int, opening, current, paid int64, status string) uuid.UUID {
		periodID, invoiceID := id.New(), id.New()
		start := time.Date(2026, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
		require.NoError(t, db.Exec(
			`INSERT INTO billing_periods (id, teacher_id, center_id, year, month, period_start, period_end, status, closed_at)
			 VALUES (?, ?, ?, 2026, ?, ?, ?, 'closed', now())`,
			periodID, owner.ID, owner.CenterID, month, start, start.AddDate(0, 1, -1)).Error)
		require.NoError(t, db.Exec(
			`INSERT INTO invoices (id, teacher_id, center_id, period_id, student_id, contact_id, student_name, contact_name,
			                       opening_balance, current_charge, total_due, paid_amount, status)
			 VALUES (?, ?, ?, ?, ?, ?, 'Fixture Student', 'Fixture Contact', ?, ?, ?, ?, ?)`,
			invoiceID, owner.ID, owner.CenterID, periodID, student.ID, contact.ID,
			opening, current, current, paid, status).Error)
		return invoiceID
	}
	m.oct = invoice(10, 0, 500_000, 0, "issued")
	m.nov = invoice(11, 500_000, 1_000_000, 1_000_000, "paid")
	require.NoError(t, db.Exec(
		`INSERT INTO payments (id, teacher_id, center_id, contact_id, amount, method, received_on)
		 VALUES (?, ?, ?, ?, 1000000, 'cash', '2026-11-10')`,
		m.payment, owner.ID, owner.CenterID, contact.ID).Error)
	require.NoError(t, db.Exec(
		`INSERT INTO payment_allocations (id, teacher_id, center_id, payment_id, invoice_id, amount, allocated_by)
		 VALUES (?, ?, ?, ?, ?, 1000000, 'auto')`,
		id.New(), owner.ID, owner.CenterID, m.payment, m.nov).Error)
	return m
}

func rebuildPaidAmount(t *testing.T, db *gorm.DB, invoiceID uuid.UUID) int64 {
	t.Helper()
	var paid int64
	require.NoError(t, db.Raw(`SELECT paid_amount FROM invoices WHERE id = ?`, invoiceID).Scan(&paid).Error)
	return paid
}

func openTestRebuildLog(t *testing.T, name string) (*os.File, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	f, err := openRebuildLog(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = f.Close() })
	return f, path
}

func TestRebuildAllocationsDryRunThenApplyThenNothingLeft(t *testing.T) {
	t.Parallel()
	e := newCLIEnv(t)
	ctx := context.Background()
	deps := newRebuildDeps(e.db, e.tx, e.centersSvc)
	m := newMisallocatedCenter(t, e.db)
	_, disabledOwner := testutil.Teacher(t, e.db, testutil.WithStatus(teachers.StatusDisabled))
	unknown := uuid.New()
	centerIDs := []uuid.UUID{m.centerID, disabledOwner.CenterID, unknown}

	var out bytes.Buffer
	dryLog, dryPath := openTestRebuildLog(t, "dry.log")
	dry, err := runRebuild(ctx, deps, centerIDs, false, &out, dryLog)
	require.NoError(t, err)
	require.Equal(t, 1, dry.Centers)
	require.Equal(t, []uuid.UUID{disabledOwner.CenterID, unknown}, dry.SkippedCenters)
	require.Equal(t, 1, dry.Total.Changed)
	require.EqualValues(t, 500_000, dry.Total.MoneyMoved)
	require.EqualValues(t, 1_000_000, rebuildPaidAmount(t, e.db, m.nov), "a dry run writes nothing")
	require.Zero(t, rebuildPaidAmount(t, e.db, m.oct))

	report := out.String()
	require.Contains(t, report, "mode: dry-run")
	require.Contains(t, report, "center "+disabledOwner.CenterID.String()+": skipped (owner account is not active)")
	require.Contains(t, report, "center "+unknown.String()+": skipped (dissolved or unknown center)")
	require.Contains(t, report, "center "+m.centerID.String()+": contacts 1, changed 1, unchanged 0, mismatched 0, skipped 0")
	require.Contains(t, report, "invoices changed 2, money moved 500000")
	require.NotContains(t, report, m.contactID.String(), "per-contact detail goes to the log only")
	require.NotContains(t, report, "Fixture")

	dryLines, err := os.ReadFile(dryPath)
	require.NoError(t, err)
	require.Contains(t, string(dryLines), "dry-run\tmove\t"+m.centerID.String()+"\t"+m.contactID.String()+"\t"+m.payment.String()+"\t"+m.oct.String()+"\t0\t500000\n")

	out.Reset()
	applyLog, applyPath := openTestRebuildLog(t, "apply.log")
	applied, err := runRebuild(ctx, deps, centerIDs, true, &out, applyLog)
	require.NoError(t, err)
	require.Equal(t, dry.Total, applied.Total, "apply does what the dry run reported")
	require.EqualValues(t, 500_000, rebuildPaidAmount(t, e.db, m.oct))
	require.EqualValues(t, 500_000, rebuildPaidAmount(t, e.db, m.nov))
	require.Contains(t, out.String(), "mode: apply")
	applyLines, err := os.ReadFile(applyPath)
	require.NoError(t, err)
	require.Contains(t, string(applyLines), "apply\tcontact\t"+m.centerID.String()+"\t"+m.contactID.String()+"\tchanged\t500000\t500000\t0\n")

	out.Reset()
	again, err := runRebuild(ctx, deps, []uuid.UUID{m.centerID}, true, &out, nil)
	require.NoError(t, err)
	require.Zero(t, again.Total.Changed)
	require.Equal(t, 1, again.Total.Unchanged)
	require.True(t, strings.Contains(out.String(), "money moved 0"), out.String())
}

func TestRebuildAllocationsRollsBackAContactWhoseLogCannotBeSynced(t *testing.T) {
	t.Parallel()
	e := newCLIEnv(t)
	m := newMisallocatedCenter(t, e.db)

	var out bytes.Buffer
	_, err := runRebuild(context.Background(), newRebuildDeps(e.db, e.tx, e.centersSvc),
		[]uuid.UUID{m.centerID}, true, &out, &rebuildMemLog{syncErr: os.ErrClosed})
	require.ErrorIs(t, err, os.ErrClosed)
	require.EqualValues(t, 1_000_000, rebuildPaidAmount(t, e.db, m.nov), "an unlogged change is never committed")
	require.Zero(t, rebuildPaidAmount(t, e.db, m.oct))
}
