package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
	"gorm.io/gorm"

	"teka/apps/api/internal/config"
	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/centers"
	"teka/apps/api/internal/features/payments"
)

var (
	rebuildCenterFlags []string
	rebuildApply       bool
	rebuildForce       bool
	rebuildLogPath     string
)

var rebuildAllocationsCmd = &cobra.Command{
	Use:   "rebuild-allocations",
	Short: "Re-split payments oldest invoice first after the per-period invoice migration",
	Long: `rebuild-allocations repairs payment splits written while an invoice's
total carried the previous period's unpaid balance. For every contact of the
given centers that has an invoice with a carried balance, it replays the
contact's live payments oldest invoice first over the per-period totals,
rewrites the splits that differ, recomputes the touched invoices, and voids
an invoice that only carried an earlier balance and holds no allocation.

A contact is skipped, and counted by reason, when a person may have made its
splits deliberately: a hand-picked allocation, a student who changed contact,
a double count already fixed by hand (a voided invoice whose debt a later
invoice still carries, or a hand-entered negative adjustment), or a reversed
payment whose counter-entry does not cancel it invoice by invoice.

Each contact runs in its own transaction. Before it commits, the contact's
outstanding (every invoice's total less what it holds, summed without a
floor, so an invoice below zero nets against the others) must equal its true
debt (its own charges and adjustments less the money it handed over net of
reversals) plus the credit no invoice has room for, and no invoice may hold
more than its total floored at zero. A contact that misses is rolled back,
counted as mismatched, and the command exits non-zero after the run. The
summary also counts contacts holding an invoice whose total is below zero.

It is a dry run by default: every transaction is rolled back and the command
reports what it would change. --apply commits, requires --log, and in
production also requires --force. Stop the API first: the rebuild must not
race live payment writes. Output carries counts only.

The log gets tab-separated lines per contact, written and synced to disk
inside the contact's transaction before it commits:

  <mode> contact <center> <contact> <outcome> <outstanding> <true debt> <credit>
  <mode> skip    <center> <contact> <reason,...>
  <mode> move    <center> <contact> <payment> <invoice> <old amount> <new amount>
  <mode> void    <center> <contact> <invoice>
  <mode> review  <center> <contact> <invoice>
  <mode> untargeted <center> <contact> <payment>
  <mode> credit  <center> <contact> <amount>

"move" is undone by setting the payment's allocation on the invoice back to
<old amount> (0 means no row) and recomputing the invoice; "void" by
clearing the invoice's voided_at and void_reason and recomputing its status. "review" names a carried-only invoice left
in place because it still holds allocations. "untargeted" names a payment
recorded for a chosen invoice that is no longer billed; the replay placed
it oldest invoice first instead. The log file must not exist
yet — it is created exclusively and never overwritten — so a dry run and the
--apply that follows need different paths.`,
	RunE: func(cmd *cobra.Command, _ []string) (err error) {
		centerIDs, err := parseCenterIDs(rebuildCenterFlags)
		if err != nil {
			return err
		}
		if rebuildApply && rebuildLogPath == "" {
			return errors.New("--apply requires --log: the log is the only record of which splits were rewritten")
		}

		cfg, err := config.Load()
		if err != nil {
			return err
		}
		if err := checkProductionForce(cfg, rebuildApply, rebuildForce); err != nil {
			return err
		}

		log, closeLog, err := openOptionalChangeLog(cmd, rebuildLogPath, "log")
		if err != nil {
			return err
		}
		defer closeLog(&err)

		c, err := connectOperator(cmd, cfg)
		if err != nil {
			return err
		}
		defer c.Close()

		ctx := cmd.Context()

		run, err := runRebuild(ctx, newRebuildDeps(c.DB, c.TxManager, c.Centers), centerIDs, rebuildApply, cmd.OutOrStdout(), log)
		if err != nil {
			return err
		}
		if run.Total.Mismatched > 0 {
			return fmt.Errorf("%d contacts did not come out at their true debt and were rolled back; the log lists them", run.Total.Mismatched)
		}
		return nil
	},
}

func init() {
	rebuildAllocationsCmd.Flags().StringArrayVar(&rebuildCenterFlags, "center", nil, "center id to rebuild (repeatable, at least one)")
	rebuildAllocationsCmd.Flags().BoolVar(&rebuildApply, "apply", false, "commit the changes (default is a rolled-back dry run)")
	rebuildAllocationsCmd.Flags().BoolVar(&rebuildForce, "force", false, "allow --apply in production")
	rebuildAllocationsCmd.Flags().StringVar(&rebuildLogPath, "log", "", "new file (created 0600, outside any git checkout) to write the per-contact log to")
}

// rebuildDeps is everything runRebuild touches, so the integration test can
// drive it against a real database without building app.Container.
type rebuildDeps struct {
	centerRepo centerLookup
	centers    *centers.Service
	rebuilder  *payments.Rebuilder
}

func newRebuildDeps(db *gorm.DB, tx database.TxManager, centersSvc *centers.Service) rebuildDeps {
	return rebuildDeps{
		centerRepo: centers.NewRepository(db),
		centers:    centersSvc,
		rebuilder:  payments.NewRebuilder(payments.NewRebuildRepository(db), tx),
	}
}

// rebuildRun is the run-wide tally runRebuild prints and returns.
type rebuildRun struct {
	Centers        int
	SkippedCenters []uuid.UUID
	Total          payments.RebuildSummary
}

// runRebuild rebuilds every in-scope contact of each center, one transaction
// per contact, rolling each back unless apply is set. A center that is
// dissolved or whose owner can no longer sign in is skipped and reported.
// When log is non-nil every contact is written to it and synced inside the
// contact's transaction, so a failed write rolls the contact back instead of
// committing a change the log does not record. The converse can happen — a
// synced line whose commit then fails — and the run stops with that error.
// out receives counts only; contact, payment and invoice ids go to the log.
func runRebuild(ctx context.Context, deps rebuildDeps, centerIDs []uuid.UUID, apply bool, out io.Writer, log changeLog) (rebuildRun, error) {
	mode := "dry-run"
	if apply {
		mode = "apply"
	}
	rep := &reportWriter{w: out}
	rep.printf("mode: %s\n", mode)
	if !apply {
		rep.printf("no changes are written; re-run with --apply to commit\n")
	}

	var run rebuildRun
	for _, centerID := range centerIDs {
		if rep.err != nil {
			return run, rep.err
		}
		sc, reason, err := resolveCenterOwner(ctx, deps.centerRepo, deps.centers, centerID)
		if err != nil {
			return run, fmt.Errorf("center %s: %w", centerID, err)
		}
		if reason != "" {
			run.SkippedCenters = append(run.SkippedCenters, centerID)
			rep.printf("center %s: skipped (%s)\n", centerID, reason)
			continue
		}
		run.Centers++

		record := func(c payments.ContactRebuild) error {
			return writeRebuildLog(log, mode, centerID, c)
		}
		summary, err := deps.rebuilder.RebuildCenter(ctx, sc, apply, record)
		if err != nil {
			return run, fmt.Errorf("center %s: %w", centerID, err)
		}
		run.Total.Merge(summary)
		printRebuildSummary(rep, fmt.Sprintf("center %s", centerID), summary)
	}
	rep.printf("total (%s): centers %d, skipped centers %d\n", mode, run.Centers, len(run.SkippedCenters))
	printRebuildSummary(rep, "total", run.Total)
	return run, rep.err
}

// printRebuildSummary prints one summary as two lines of counts.
func printRebuildSummary(r *reportWriter, label string, s payments.RebuildSummary) {
	skipped := make([]string, 0, len(payments.SkipReasons))
	for _, reason := range payments.SkipReasons {
		skipped = append(skipped, fmt.Sprintf("%s %d", reason, s.SkippedBy[reason]))
	}
	r.printf("%s: contacts %d, changed %d, unchanged %d, mismatched %d, skipped %d (%s)\n",
		label, s.Contacts, s.Changed, s.Unchanged, s.Mismatched, s.Skipped, strings.Join(skipped, ", "))
	r.printf("  invoices changed %d, money moved %d, invoices voided %d, carried-only kept for review %d, contacts with credit moved forward %d, contacts with an invoice below zero %d, payments whose chosen invoice is gone %d\n",
		s.InvoicesChanged, s.MoneyMoved, s.InvoicesVoided, s.CarriedKept, s.CreditForward, s.NegativeTotal, s.UntargetedPayments)
}

// writeRebuildLog appends the contact's lines — its outcome, then any skip
// reasons, moved splits, voided and kept invoices, payments whose chosen
// invoice is gone, and applied credit — and syncs the log. A nil log writes nothing.
func writeRebuildLog(log changeLog, mode string, centerID uuid.UUID, c payments.ContactRebuild) error {
	if log == nil {
		return nil
	}
	prefix := func(kind string) string {
		return fmt.Sprintf("%s\t%s\t%s\t%s", mode, kind, centerID, c.ContactID)
	}
	lines := []string{fmt.Sprintf("%s\t%s\t%d\t%d\t%d", prefix("contact"), c.Outcome, c.Outstanding, c.TrueDebt, c.Credit)}
	if len(c.SkipReasons) > 0 {
		lines = append(lines, prefix("skip")+"\t"+strings.Join(c.SkipReasons, ","))
	}
	for _, m := range c.Moves {
		lines = append(lines, fmt.Sprintf("%s\t%s\t%s\t%d\t%d", prefix("move"), m.PaymentID, m.InvoiceID, m.From, m.To))
	}
	for _, invoiceID := range c.Voided {
		lines = append(lines, prefix("void")+"\t"+invoiceID.String())
	}
	for _, invoiceID := range c.CarriedKept {
		lines = append(lines, prefix("review")+"\t"+invoiceID.String())
	}
	for _, paymentID := range c.UntargetedPayments {
		lines = append(lines, prefix("untargeted")+"\t"+paymentID.String())
	}
	if c.CreditApplied > 0 {
		lines = append(lines, fmt.Sprintf("%s\t%d", prefix("credit"), c.CreditApplied))
	}
	for _, line := range lines {
		if _, err := log.Write([]byte(line + "\n")); err != nil {
			return fmt.Errorf("write log: %w", err)
		}
	}
	if err := log.Sync(); err != nil {
		return fmt.Errorf("sync log: %w", err)
	}
	return nil
}
