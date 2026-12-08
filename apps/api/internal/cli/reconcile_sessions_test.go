package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"teka/apps/api/internal/config"
	"teka/apps/api/internal/features/classes"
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
	setUnreachableDatabaseEnv(t, config.EnvProduction)
	logPath := filepath.Join(t.TempDir(), "reconcile.log")

	err := runReconcileCmd(t, "--center", uuid.NewString(), "--apply", "--log", logPath)
	if err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("production --apply without --force must be refused, got %v", err)
	}
	if _, statErr := os.Stat(logPath); !os.IsNotExist(statErr) {
		t.Fatalf("a refused run must not create the change log, stat: %v", statErr)
	}
}

// --log inside a git checkout is refused before the command connects (the
// URL points nowhere), and nothing is written there.
func TestReconcileSessionsRefusesALogInsideACheckoutBeforeConnecting(t *testing.T) {
	setUnreachableDatabaseEnv(t, config.EnvDevelopment)
	logPath := filepath.Join(fakeCheckout(t), "reconcile.log")

	err := runReconcileCmd(t, "--center", uuid.NewString(), "--log", logPath)
	if err == nil || !strings.Contains(err.Error(), "git checkout") {
		t.Fatalf("a change log inside a git checkout must be refused, got %v", err)
	}
	if _, statErr := os.Stat(logPath); !os.IsNotExist(statErr) {
		t.Fatalf("a refused run must not create the change log, stat: %v", statErr)
	}
}

func TestWriteChangeLogListsEverySessionOnceThenSyncs(t *testing.T) {
	centerID, classID := uuid.New(), uuid.New()
	removed, retimed, cleared := uuid.New(), uuid.New(), uuid.New()
	from, to := classes.TimeOfDay("18:00"), classes.TimeOfDay("19:30")
	res := sessions.ReconcileResult{
		Removed: []uuid.UUID{removed},
		Retimed: []sessions.Retime{{ID: retimed, From: &from, To: &to}, {ID: cleared, From: &from}},
	}
	log := &memLog{}
	if err := writeChangeLog(log, "apply", centerID, classID, res); err != nil {
		t.Fatalf("write: %v", err)
	}
	prefix := "apply\t%s\t" + centerID.String() + "\t" + classID.String() + "\t"
	want := fmt.Sprintf(prefix, "remove") + removed.String() + "\n" +
		fmt.Sprintf(prefix, "retime") + retimed.String() + "\t18:00\t19:30\n" +
		fmt.Sprintf(prefix, "retime") + cleared.String() + "\t18:00\tnone\n"
	if log.String() != want {
		t.Fatalf("change log:\n%q\nwant:\n%q", log.String(), want)
	}
	if log.syncs != 1 {
		t.Fatalf("the log must be synced once after the class's lines, got %d", log.syncs)
	}
	if err := writeChangeLog(nil, "apply", centerID, classID, res); err != nil {
		t.Fatalf("a nil change log must be a no-op, got %v", err)
	}
	empty := &memLog{}
	if err := writeChangeLog(empty, "apply", centerID, classID, sessions.ReconcileResult{}); err != nil || empty.Len() != 0 || empty.syncs != 0 {
		t.Fatalf("an empty result writes and syncs nothing, got err=%v len=%d syncs=%d", err, empty.Len(), empty.syncs)
	}
}

func TestWriteChangeLogReturnsWriteAndSyncErrors(t *testing.T) {
	res := sessions.ReconcileResult{Removed: []uuid.UUID{uuid.New()}}
	diskFull := errors.New("no space left on device")

	err := writeChangeLog(&memLog{writeErr: diskFull}, "apply", uuid.New(), uuid.New(), res)
	if !errors.Is(err, diskFull) {
		t.Fatalf("a failed write must be returned, got %v", err)
	}
	err = writeChangeLog(&memLog{syncErr: diskFull}, "apply", uuid.New(), uuid.New(), res)
	if !errors.Is(err, diskFull) || !strings.Contains(err.Error(), "sync") {
		t.Fatalf("a failed sync must be returned, got %v", err)
	}
}
