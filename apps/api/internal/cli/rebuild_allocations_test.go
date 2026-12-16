package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"teka/apps/api/internal/config"
	"teka/apps/api/internal/features/payments"
)

func resetRebuildFlags() {
	rebuildCenterFlags = nil
	rebuildApply = false
	rebuildForce = false
	rebuildLogPath = ""
}

// runRebuildCmd executes the command with args. Every case here must fail
// before the command connects to a database.
func runRebuildCmd(t *testing.T, args ...string) error {
	t.Helper()
	resetRebuildFlags()
	t.Cleanup(resetRebuildFlags)
	rootCmd.SetArgs(append([]string{"rebuild-allocations"}, args...))
	return rootCmd.Execute()
}

func TestRebuildAllocationsRejectsBadFlagsBeforeConnecting(t *testing.T) {
	cases := map[string]struct {
		args []string
		want string
	}{
		"no center":         {nil, "at least one --center"},
		"malformed center":  {[]string{"--center", "nope"}, "is not a uuid"},
		"apply without log": {[]string{"--center", uuid.NewString(), "--apply"}, "--apply requires --log"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := runRebuildCmd(t, tc.args...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want an error containing %q, got %v", tc.want, err)
			}
		})
	}
}

// The whole command, configured for production: --apply without --force is
// refused after the config loads and before the log is created or a database
// connection is attempted (the URL points nowhere).
func TestRebuildAllocationsRefusesProductionApplyWithoutForce(t *testing.T) {
	setUnreachableDatabaseEnv(t, config.EnvProduction)
	logPath := filepath.Join(t.TempDir(), "rebuild.log")

	err := runRebuildCmd(t, "--center", uuid.NewString(), "--apply", "--log", logPath)
	if err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("production --apply without --force must be refused, got %v", err)
	}
	if _, statErr := os.Stat(logPath); !os.IsNotExist(statErr) {
		t.Fatalf("a refused run must not create the log, stat: %v", statErr)
	}
}

// --log inside a git checkout is refused before the command connects (the
// URL points nowhere), and nothing is written there.
func TestRebuildAllocationsRefusesALogInsideACheckoutBeforeConnecting(t *testing.T) {
	setUnreachableDatabaseEnv(t, config.EnvDevelopment)
	logPath := filepath.Join(fakeCheckout(t), "rebuild.log")

	err := runRebuildCmd(t, "--center", uuid.NewString(), "--log", logPath)
	if err == nil || !strings.Contains(err.Error(), "git checkout") {
		t.Fatalf("a log inside a git checkout must be refused, got %v", err)
	}
	if _, statErr := os.Stat(logPath); !os.IsNotExist(statErr) {
		t.Fatalf("a refused run must not create the log, stat: %v", statErr)
	}
}

func TestWriteRebuildLogRecordsTheContactThenSyncs(t *testing.T) {
	centerID, contactID := uuid.New(), uuid.New()
	payment, oct, nov, voided, kept := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	c := payments.ContactRebuild{
		ContactID: contactID,
		Outcome:   payments.RebuildChanged,
		Moves: []payments.AllocationMove{
			{PaymentID: payment, InvoiceID: oct, From: 0, To: 500_000},
			{PaymentID: payment, InvoiceID: nov, From: 1_000_000, To: 500_000},
		},
		Voided:        []uuid.UUID{voided},
		CarriedKept:   []uuid.UUID{kept},
		CreditApplied: 200_000,
		Outstanding:   300_000,
		TrueDebt:      100_000,
		Credit:        200_000,
	}
	log := &memLog{}
	if err := writeRebuildLog(log, "apply", centerID, c); err != nil {
		t.Fatalf("write: %v", err)
	}
	prefix := func(kind string) string {
		return "apply\t" + kind + "\t" + centerID.String() + "\t" + contactID.String() + "\t"
	}
	want := prefix("contact") + "changed\t300000\t100000\t200000\n" +
		prefix("move") + payment.String() + "\t" + oct.String() + "\t0\t500000\n" +
		prefix("move") + payment.String() + "\t" + nov.String() + "\t1000000\t500000\n" +
		prefix("void") + voided.String() + "\n" +
		prefix("review") + kept.String() + "\n" +
		prefix("credit") + "200000\n"
	if log.String() != want {
		t.Fatalf("log:\n%q\nwant:\n%q", log.String(), want)
	}
	if log.syncs != 1 {
		t.Fatalf("the log must be synced once after the contact's lines, got %d", log.syncs)
	}

	skipped := &memLog{}
	err := writeRebuildLog(skipped, "dry-run", centerID, payments.ContactRebuild{
		ContactID:   contactID,
		Outcome:     payments.RebuildSkipped,
		SkipReasons: []string{payments.SkipManualAllocation, payments.SkipHandFixed},
	})
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	wantSkipped := "dry-run\tcontact\t" + centerID.String() + "\t" + contactID.String() + "\tskipped\t0\t0\t0\n" +
		"dry-run\tskip\t" + centerID.String() + "\t" + contactID.String() + "\tmanual_allocation,hand_fixed\n"
	if skipped.String() != wantSkipped {
		t.Fatalf("log:\n%q\nwant:\n%q", skipped.String(), wantSkipped)
	}

	if err := writeRebuildLog(nil, "apply", centerID, c); err != nil {
		t.Fatalf("a nil log must be a no-op, got %v", err)
	}
}

func TestWriteRebuildLogReturnsWriteAndSyncErrors(t *testing.T) {
	c := payments.ContactRebuild{ContactID: uuid.New(), Outcome: payments.RebuildUnchanged}
	diskFull := errors.New("no space left on device")

	err := writeRebuildLog(&memLog{writeErr: diskFull}, "apply", uuid.New(), c)
	if !errors.Is(err, diskFull) {
		t.Fatalf("a failed write must be returned, got %v", err)
	}
	err = writeRebuildLog(&memLog{syncErr: diskFull}, "apply", uuid.New(), c)
	if !errors.Is(err, diskFull) || !strings.Contains(err.Error(), "sync") {
		t.Fatalf("a failed sync must be returned, got %v", err)
	}
}

func TestPrintRebuildSummaryPrintsTwoLinesOfCounts(t *testing.T) {
	var out bytes.Buffer
	rep := &reportWriter{w: &out}
	printRebuildSummary(rep, "total", payments.RebuildSummary{
		Contacts: 3, Changed: 1, Unchanged: 1, Skipped: 1,
		SkippedBy: map[string]int{payments.SkipContactChanged: 1}, InvoicesChanged: 2, MoneyMoved: 500_000,
		NegativeTotal: 1,
	})
	want := "total: contacts 3, changed 1, unchanged 1, mismatched 0, skipped 1 " +
		"(manual_allocation 0, contact_changed 1, hand_fixed 0, reversal_mismatch 0)\n" +
		"  invoices changed 2, money moved 500000, invoices voided 0, carried-only kept for review 0, contacts with credit moved forward 0, contacts with an invoice below zero 1, payments whose chosen invoice is gone 0\n"
	if out.String() != want {
		t.Fatalf("summary:\n%q\nwant:\n%q", out.String(), want)
	}
}
