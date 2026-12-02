package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"teka/apps/api/internal/config"
	"teka/apps/api/internal/features/sessions"
)

func resetReconcileFlags() {
	reconcileCenterIDs = nil
	reconcileApply = false
	reconcileForce = false
	reconcileLogPath = ""
}

// runReconcileCmd executes the command with args. Every case here must fail
// before the command connects to a database.
func runReconcileCmd(t *testing.T, args ...string) error {
	t.Helper()
	resetReconcileFlags()
	t.Cleanup(resetReconcileFlags)
	rootCmd.SetArgs(append([]string{"reconcile-sessions"}, args...))
	return rootCmd.Execute()
}

func TestReconcileSessionsRejectsBadFlagsBeforeConnecting(t *testing.T) {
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
			err := runReconcileCmd(t, tc.args...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want an error containing %q, got %v", tc.want, err)
			}
		})
	}
}

// The whole command, configured for production: --apply without --force is
// refused after the config loads and before the change log is created or a
// database connection is attempted (the URL points nowhere).
func TestReconcileSessionsRefusesProductionApplyWithoutForce(t *testing.T) {
	t.Setenv("API_ENV", config.EnvProduction)
	t.Setenv("API_DATABASE_URL", "postgres://u:p@127.0.0.1:1/none?sslmode=disable&connect_timeout=1")
	t.Setenv("API_JWT_SECRET", strings.Repeat("s", 64))
	t.Setenv("API_STATEMENTS_TOKEN_KEY", strings.Repeat("ab", 32))
	t.Setenv("API_ZALO_CRED_KEY", strings.Repeat("cd", 32))
	logPath := filepath.Join(t.TempDir(), "reconcile.log")

	err := runReconcileCmd(t, "--center", uuid.NewString(), "--apply", "--log", logPath)
	if err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("production --apply without --force must be refused, got %v", err)
	}
	if _, statErr := os.Stat(logPath); !os.IsNotExist(statErr) {
		t.Fatalf("a refused run must not create the change log, stat: %v", statErr)
	}
}

func TestParseCenterIDsDeduplicatesInOrder(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	got, err := parseCenterIDs([]string{a.String(), b.String(), a.String()})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(got) != 2 || got[0] != a || got[1] != b {
		t.Fatalf("want [%s %s], got %v", a, b, got)
	}
}

func TestCheckReconcileForceGuardsOnlyProductionApply(t *testing.T) {
	prod := &config.Config{Env: config.EnvProduction}
	dev := &config.Config{Env: config.EnvDevelopment}
	if err := checkReconcileForce(prod, true, false); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("production --apply without --force must be refused, got %v", err)
	}
	for name, err := range map[string]error{
		"production apply with force": checkReconcileForce(prod, true, true),
		"production dry run":          checkReconcileForce(prod, false, false),
		"development apply":           checkReconcileForce(dev, true, false),
	} {
		if err != nil {
			t.Fatalf("%s must be allowed, got %v", name, err)
		}
	}
}

func TestOpenChangeLogCreatesAPrivateFileOutsideAnyCheckout(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "reconcile.log")
	f, err := openChangeLog(path)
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
		t.Fatalf("change log must be 0600, got %o", perm)
	}

	if _, err := openChangeLog(path); err == nil {
		t.Fatalf("an existing change log must never be overwritten")
	}

	checkout := t.TempDir()
	if err := os.Mkdir(filepath.Join(checkout, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(checkout, "plans", "reports")
	if err := os.MkdirAll(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := openChangeLog(filepath.Join(nested, "reconcile.log")); err == nil || !strings.Contains(err.Error(), "git checkout") {
		t.Fatalf("a change log inside a git checkout must be refused, got %v", err)
	}
}

func TestWriteChangeLogListsEverySessionOnce(t *testing.T) {
	centerID, classID := uuid.New(), uuid.New()
	removed, retimed := uuid.New(), uuid.New()
	var buf bytes.Buffer
	res := sessions.ReconcileResult{Removed: []uuid.UUID{removed}, Retimed: []uuid.UUID{retimed}}
	if err := writeChangeLog(&buf, "apply", centerID, classID, res); err != nil {
		t.Fatalf("write: %v", err)
	}
	want := "apply\tremove\t" + centerID.String() + "\t" + classID.String() + "\t" + removed.String() + "\n" +
		"apply\tretime\t" + centerID.String() + "\t" + classID.String() + "\t" + retimed.String() + "\n"
	if buf.String() != want {
		t.Fatalf("change log:\n%q\nwant:\n%q", buf.String(), want)
	}
	if err := writeChangeLog(nil, "apply", centerID, classID, res); err != nil {
		t.Fatalf("a nil change log must be a no-op, got %v", err)
	}
}
