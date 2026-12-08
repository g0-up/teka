package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
	"gorm.io/gorm"

	"teka/apps/api/internal/app"
	"teka/apps/api/internal/config"
	"teka/apps/api/internal/features/centers"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
)

// The guards in this file are shared by every operator command that writes
// production data (reconcile-sessions, rebuild-allocations), so a fix to one
// guard reaches all of them.

// changeLog is where an operator command records each change. Sync must make
// what was written durable: it runs before each unit of work commits.
type changeLog interface {
	io.Writer
	Sync() error
}

// centerLookup is the one centers repository read the commands need: the
// row, so a dissolved center (soft-deleted) is told apart from a live one.
type centerLookup interface {
	GetCenter(ctx context.Context, centerID uuid.UUID) (*centers.Center, error)
}

// parseCenterIDs validates and de-duplicates --center, keeping first-seen
// order.
func parseCenterIDs(raw []string) ([]uuid.UUID, error) {
	if len(raw) == 0 {
		return nil, errors.New("at least one --center is required")
	}
	seen := make(map[uuid.UUID]bool, len(raw))
	out := make([]uuid.UUID, 0, len(raw))
	for _, v := range raw {
		parsed, err := uuid.Parse(v)
		if err != nil {
			return nil, fmt.Errorf("--center %q is not a uuid", v)
		}
		if !seen[parsed] {
			seen[parsed] = true
			out = append(out, parsed)
		}
	}
	return out, nil
}

// checkProductionForce refuses --apply against production without --force;
// a dry run is always allowed since it rolls back.
func checkProductionForce(cfg *config.Config, apply, force bool) error {
	if apply && cfg.IsProduction() && !force {
		return errors.New("refusing to apply against a production database; re-run with --force to confirm")
	}
	return nil
}

// openChangeLog creates the log as a new 0600 file. It refuses a path inside
// a git checkout — the log holds production ids and the repository is public
// — and refuses to overwrite an existing file. The directory is resolved
// through symlinks before the check, so a link from outside into a checkout
// is refused too, and the file is created in the resolved directory rather
// than through the link the operator typed. The guard is against operator
// mistakes, not a hostile local user: whoever can write to a parent of that
// directory can still swap a path component between the check and the
// create. The file name itself needs no resolving: O_EXCL fails on an
// existing symlink.
func openChangeLog(path string) (*os.File, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("--log: %w", err)
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return nil, fmt.Errorf("--log %s: resolve its directory: %w", abs, err)
	}
	if root, ok := enclosingCheckout(dir); ok {
		return nil, fmt.Errorf("--log %s is inside the git checkout %s; write it outside any repository", abs, root)
	}
	f, err := os.OpenFile(filepath.Join(dir, filepath.Base(abs)), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // operator-chosen output path, refused inside a checkout, never overwritten
	if err != nil {
		return nil, fmt.Errorf("--log: %w", err)
	}
	return f, nil
}

// openOptionalChangeLog opens path through openChangeLog when it is set and
// returns a nil log when it is not. Defer the returned close with the
// command's named error result: a failed close turns an otherwise clean run
// into a non-zero exit, and is printed when the run already failed. label
// names the log in those messages.
func openOptionalChangeLog(cmd *cobra.Command, path, label string) (changeLog, func(runErr *error), error) {
	if path == "" {
		return nil, func(*error) {}, nil
	}
	f, err := openChangeLog(path)
	if err != nil {
		return nil, nil, err
	}
	closeLog := func(runErr *error) {
		cerr := f.Close()
		switch {
		case cerr == nil:
		case *runErr == nil:
			*runErr = fmt.Errorf("close %s: %w", label, cerr)
		default:
			cmd.PrintErrln("close "+label+":", cerr)
		}
	}
	return f, closeLog, nil
}

// enclosingCheckout walks up from dir looking for a .git entry (a directory
// in a clone, a file in a worktree) and returns the checkout root.
func enclosingCheckout(dir string) (string, bool) {
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// connectOperator builds the app container and prints the database it is
// connected to before the command does anything with it. The caller closes
// the returned container.
func connectOperator(cmd *cobra.Command, cfg *config.Config) (*app.Container, error) {
	c, err := app.NewContainer(cfg)
	if err != nil {
		return nil, err
	}
	target, err := describeTarget(cmd.Context(), c.DB)
	if err != nil {
		c.Close()
		return nil, err
	}
	cmd.Println("target database:", target)
	return c, nil
}

// describeTarget names the database the command is connected to, as the
// server reports it, so the operator sees where writes will land before any
// happen. No credentials are printed.
func describeTarget(ctx context.Context, db *gorm.DB) (string, error) {
	var row struct {
		Name string
		Host string
		Port int
	}
	err := db.WithContext(ctx).Raw(`SELECT current_database() AS name,
		COALESCE(host(inet_server_addr()), 'local socket') AS host,
		COALESCE(inet_server_port(), 0) AS port`).Scan(&row).Error
	if err != nil {
		return "", fmt.Errorf("describe target database: %w", err)
	}
	return fmt.Sprintf("%s on %s:%d", row.Name, row.Host, row.Port), nil
}

// reportWriter keeps the first write error, so a broken output stream stops
// the run at the next unit of work instead of being silently dropped.
type reportWriter struct {
	w   io.Writer
	err error
}

func (r *reportWriter) printf(format string, args ...any) {
	if r.err != nil {
		return
	}
	if _, err := fmt.Fprintf(r.w, format, args...); err != nil {
		r.err = fmt.Errorf("write report: %w", err)
	}
}

// resolveCenterOwner returns the center owner's scope, or a non-empty skip
// reason when the center is dissolved or its owner cannot sign in. The scope
// comes from centers.Service.ResolveScope — the same resolution a request
// carries — never a hand-built one.
func resolveCenterOwner(ctx context.Context, lookup centerLookup, centersSvc *centers.Service, centerID uuid.UUID) (authctx.Scope, string, error) {
	center, err := lookup.GetCenter(ctx, centerID)
	if errors.Is(err, centers.ErrNotFound) {
		return authctx.Scope{}, "dissolved or unknown center", nil
	}
	if err != nil {
		return authctx.Scope{}, "", err
	}
	sc, err := centersSvc.ResolveScope(ctx, center.OwnerID)
	if apperror.From(err).Code == apperror.CodeUnauthorized {
		return authctx.Scope{}, "owner account is not active", nil
	}
	if err != nil {
		return authctx.Scope{}, "", err
	}
	// The owner's teacher row points at their current center; an owner who
	// moved elsewhere no longer resolves into this one.
	if sc.CenterID != centerID || !sc.IsOwner {
		return authctx.Scope{}, "owner no longer belongs to the center", nil
	}
	return sc, "", nil
}
