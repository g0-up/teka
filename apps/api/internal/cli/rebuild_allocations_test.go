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
	t.Setenv("API_ENV", config.EnvProduction)
	t.Setenv("API_DATABASE_URL", "postgres://u:p@127.0.0.1:1/none?sslmode=disable&connect_timeout=1")
	t.Setenv("API_JWT_SECRET", strings.Repeat("s", 64))
	t.Setenv("API_ZALO_CRED_KEY", strings.Repeat("cd", 32))
	logPath := filepath.Join(t.TempDir(), "rebuild.log")

	err := runRebuildCmd(t, "--center", uuid.NewString(), "--apply", "--log", logPath)
	if err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("production --apply without --force must be refused, got %v", err)
	}
	if _, statErr := os.Stat(logPath); !os.IsNotExist(statErr) {
		t.Fatalf("a refused run must not create the log, stat: %v", statErr)
	}
}

func TestParseRebuildCentersDeduplicatesInOrder(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	got, err := parseRebuildCenters([]string{a.String(), b.String(), a.String()})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(got) != 2 || got[0] != a || got[1] != b {
		t.Fatalf("want [%s %s], got %v", a, b, got)
	}
}

func TestCheckRebuildForceGuardsOnlyProductionApply(t *testing.T) {
	prod := &config.Config{Env: config.EnvProduction}
	dev := &config.Config{Env: config.EnvDevelopment}
	if err := checkRebuildForce(prod, true, false); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("production --apply without --force must be refused, got %v", err)
	}
	for name, err := range map[string]error{
		"production apply with force": checkRebuildForce(prod, true, true),
		"production dry run":          checkRebuildForce(prod, false, false),
		"development apply":           checkRebuildForce(dev, true, false),
	} {
		if err != nil {
			t.Fatalf("%s must be allowed, got %v", name, err)
		}
	}
}

func TestOpenRebuildLogCreatesAPrivateFileOutsideAnyCheckout(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rebuild.log")
	f, err := openRebuildLog(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("log must be 0600, got %o", perm)
	}

	if _, err := openRebuildLog(path); err == nil {
		t.Fatalf("an existing log must never be overwritten")
	}

	checkout := t.TempDir()
	// A worktree marks its root with a .git file rather than a directory.
	if err := os.WriteFile(filepath.Join(checkout, ".git"), []byte("gitdir: elsewhere\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(checkout, "plans", "reports")
	if err := os.MkdirAll(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := openRebuildLog(filepath.Join(nested, "rebuild.log")); err == nil || !strings.Contains(err.Error(), "git checkout") {
		t.Fatalf("a log inside a git checkout must be refused, got %v", err)
	}
}

// rebuildMemLog is an in-memory log that counts syncs and can be told to fail
// a write or a sync.
type rebuildMemLog struct {
	bytes.Buffer
	syncs    int
	writeErr error
	syncErr  error
}

func (l *rebuildMemLog) Write(p []byte) (int, error) {
	if l.writeErr != nil {
		return 0, l.writeErr
	}
	return l.Buffer.Write(p)
}

func (l *rebuildMemLog) Sync() error {
	l.syncs++
	return l.syncErr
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
	log := &rebuildMemLog{}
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

	skipped := &rebuildMemLog{}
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

	err := writeRebuildLog(&rebuildMemLog{writeErr: diskFull}, "apply", uuid.New(), c)
	if !errors.Is(err, diskFull) {
		t.Fatalf("a failed write must be returned, got %v", err)
	}
	err = writeRebuildLog(&rebuildMemLog{syncErr: diskFull}, "apply", uuid.New(), c)
	if !errors.Is(err, diskFull) || !strings.Contains(err.Error(), "sync") {
		t.Fatalf("a failed sync must be returned, got %v", err)
	}
}

func TestRebuildReportKeepsTheFirstWriteError(t *testing.T) {
	broken := errors.New("broken pipe")
	rep := &rebuildReport{w: failingWriter{err: broken}}
	rep.printf("one\n")
	rep.printSummary("total", payments.RebuildSummary{})
	if !errors.Is(rep.err, broken) {
		t.Fatalf("want the write error kept, got %v", rep.err)
	}

	var out bytes.Buffer
	rep = &rebuildReport{w: &out}
	rep.printSummary("total", payments.RebuildSummary{
		Contacts: 3, Changed: 1, Unchanged: 1, Skipped: 1,
		SkippedBy: map[string]int{payments.SkipContactChanged: 1}, InvoicesChanged: 2, MoneyMoved: 500_000,
		NegativeTotal: 1,
	})
	want := "total: contacts 3, changed 1, unchanged 1, mismatched 0, skipped 1 " +
		"(manual_allocation 0, contact_changed 1, hand_fixed 0, reversal_mismatch 0)\n" +
		"  invoices changed 2, money moved 500000, invoices voided 0, carried-only kept for review 0, contacts with credit moved forward 0, contacts with an invoice below zero 1\n"
	if out.String() != want {
		t.Fatalf("summary:\n%q\nwant:\n%q", out.String(), want)
	}
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }
