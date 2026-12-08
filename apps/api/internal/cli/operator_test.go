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
)

// setUnreachableDatabaseEnv configures a loadable config for env whose
// database URL points nowhere, so a command test proves its guard fires
// before any connection is attempted.
func setUnreachableDatabaseEnv(t *testing.T, env string) {
	t.Helper()
	t.Setenv("API_ENV", env)
	t.Setenv("API_DATABASE_URL", "postgres://u:p@127.0.0.1:1/none?sslmode=disable&connect_timeout=1")
	t.Setenv("API_JWT_SECRET", strings.Repeat("s", 64))
	t.Setenv("API_STATEMENTS_TOKEN_KEY", strings.Repeat("ab", 32))
	t.Setenv("API_ZALO_CRED_KEY", strings.Repeat("cd", 32))
}

// fakeCheckout returns a directory nested inside a fresh git checkout root.
func fakeCheckout(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "plans", "reports")
	if err := os.MkdirAll(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	return nested
}

// memLog is an in-memory change log that counts syncs and can be told to
// fail a write or a sync.
type memLog struct {
	bytes.Buffer
	syncs    int
	writeErr error
	syncErr  error
}

func (l *memLog) Write(p []byte) (int, error) {
	if l.writeErr != nil {
		return 0, l.writeErr
	}
	return l.Buffer.Write(p)
}

func (l *memLog) Sync() error {
	l.syncs++
	return l.syncErr
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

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

func TestCheckProductionForceGuardsOnlyProductionApply(t *testing.T) {
	prod := &config.Config{Env: config.EnvProduction}
	dev := &config.Config{Env: config.EnvDevelopment}
	if err := checkProductionForce(prod, true, false); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("production --apply without --force must be refused, got %v", err)
	}
	for name, err := range map[string]error{
		"production apply with force": checkProductionForce(prod, true, true),
		"production dry run":          checkProductionForce(prod, false, false),
		"development apply":           checkProductionForce(dev, true, false),
	} {
		if err != nil {
			t.Fatalf("%s must be allowed, got %v", name, err)
		}
	}
}

func TestOpenChangeLogCreatesAPrivateFileOutsideAnyCheckout(t *testing.T) {
	path := filepath.Join(t.TempDir(), "operator.log")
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
}

func TestOpenChangeLogRefusesAPathInsideACheckout(t *testing.T) {
	t.Run("clone", func(t *testing.T) {
		if _, err := openChangeLog(filepath.Join(fakeCheckout(t), "operator.log")); err == nil || !strings.Contains(err.Error(), "git checkout") {
			t.Fatalf("a change log inside a git checkout must be refused, got %v", err)
		}
	})
	t.Run("worktree", func(t *testing.T) {
		// A worktree marks its root with a .git file rather than a directory.
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: elsewhere\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := openChangeLog(filepath.Join(root, "operator.log")); err == nil || !strings.Contains(err.Error(), "git checkout") {
			t.Fatalf("a change log inside a git worktree must be refused, got %v", err)
		}
	})
	t.Run("through a symlinked directory", func(t *testing.T) {
		inside := fakeCheckout(t)
		link := filepath.Join(t.TempDir(), "reports")
		if err := os.Symlink(inside, link); err != nil {
			t.Fatal(err)
		}
		logPath := filepath.Join(link, "operator.log")
		if _, err := openChangeLog(logPath); err == nil || !strings.Contains(err.Error(), "git checkout") {
			t.Fatalf("a symlink from outside into a checkout must be refused, got %v", err)
		}
		if _, err := os.Lstat(filepath.Join(inside, "operator.log")); !os.IsNotExist(err) {
			t.Fatalf("a refused log must not be created inside the checkout, stat: %v", err)
		}
	})
	t.Run("missing directory", func(t *testing.T) {
		if _, err := openChangeLog(filepath.Join(t.TempDir(), "missing", "operator.log")); err == nil {
			t.Fatalf("a log whose directory does not exist must be refused")
		}
	})
}

func TestReportWriterKeepsTheFirstWriteError(t *testing.T) {
	broken := errors.New("broken pipe")
	rep := &reportWriter{w: failingWriter{err: broken}}
	rep.printf("one\n")
	rep.printf("two\n")
	if !errors.Is(rep.err, broken) {
		t.Fatalf("want the write error kept, got %v", rep.err)
	}
}
