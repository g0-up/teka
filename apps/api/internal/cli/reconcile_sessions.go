package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
	"gorm.io/gorm"

	"teka/apps/api/internal/app"
	"teka/apps/api/internal/config"
	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/centers"
	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/classstaff"
	"teka/apps/api/internal/features/enrollments"
	"teka/apps/api/internal/features/sessions"
	"teka/apps/api/internal/features/teachers"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/pagination"
)

var (
	reconcileCenterIDs []string
	reconcileApply     bool
	reconcileForce     bool
	reconcileLogPath   string
)

var reconcileSessionsCmd = &cobra.Command{
	Use:   "reconcile-sessions",
	Short: "Align untouched future sessions with each class's current timetable",
	Long: `reconcile-sessions walks every active and archived class of the given
centers and aligns their untouched sessions dated from tomorrow on (in the
class teacher's timezone) with the class's current window and schedules: a
session whose date the timetable no longer produces is soft-deleted, one
whose start time changed is retimed, and every untouched future session of an
archived class is soft-deleted. A session with attendance, a note, a mark or
a score is never touched.

It is a dry run by default: each class runs in its own transaction that is
rolled back, and the command reports what it would change. --apply commits,
requires --log, and in production also requires --force. Output carries ids
and counts only.

The change log gets one tab-separated line per affected session, written and
synced to disk inside the class's transaction before it commits:

  <mode> remove <center> <class> <session>
  <mode> retime <center> <class> <session> <old start> <new start>

A removal is undone by clearing the session's deleted_at, a retime by
setting start_time back to <old start> ("none" means no start time). The log
file must not exist yet — it is created exclusively and never overwritten —
so a dry run and the --apply that follows need different paths. When the
command runs inside a container, point --log at a mounted, persistent path:
a log written to the container's own filesystem is lost with the container.`,
	RunE: func(cmd *cobra.Command, _ []string) (err error) {
		centerIDs, err := parseCenterIDs(reconcileCenterIDs)
		if err != nil {
			return err
		}
		if reconcileApply && reconcileLogPath == "" {
			return errors.New("--apply requires --log: the change log is the only record of which sessions were removed")
		}

		cfg, err := config.Load()
		if err != nil {
			return err
		}
		if err := checkReconcileForce(cfg, reconcileApply, reconcileForce); err != nil {
			return err
		}

		var log changeLog
		if reconcileLogPath != "" {
			f, openErr := openChangeLog(reconcileLogPath)
			if openErr != nil {
				return openErr
			}
			// err is the named result here, so a failed close of an
			// otherwise clean run still exits non-zero.
			defer func() {
				cerr := f.Close()
				switch {
				case cerr == nil:
				case err == nil:
					err = fmt.Errorf("close change log: %w", cerr)
				default:
					cmd.PrintErrln("close change log:", cerr)
				}
			}()
			log = f
		}

		c, err := app.NewContainer(cfg)
		if err != nil {
			return err
		}
		defer c.Close()

		ctx := cmd.Context()
		target, err := describeTarget(ctx, c.DB)
		if err != nil {
			return err
		}
		cmd.Println("target database:", target)

		deps := newReconcileDeps(c.DB, c.TxManager, c.Teachers, c.Centers)
		_, err = runReconcile(ctx, deps, centerIDs, reconcileApply, cmd.OutOrStdout(), log)
		return err
	},
}

func init() {
	reconcileSessionsCmd.Flags().StringArrayVar(&reconcileCenterIDs, "center", nil, "center id to reconcile (repeatable, at least one)")
	reconcileSessionsCmd.Flags().BoolVar(&reconcileApply, "apply", false, "commit the changes (default is a rolled-back dry run)")
	reconcileSessionsCmd.Flags().BoolVar(&reconcileForce, "force", false, "allow --apply in production")
	reconcileSessionsCmd.Flags().StringVar(&reconcileLogPath, "log", "", "new file (created 0600, outside any git checkout) to write the change log to")
}

// changeLog is where the per-session changes are recorded. Sync must make
// what was written durable: it runs before each class's transaction commits.
type changeLog interface {
	io.Writer
	Sync() error
}

// errDryRunRollback aborts a dry-run class transaction after the reconcile
// has run, so its writes are rolled back; runReconcile swallows it.
var errDryRunRollback = errors.New("dry run: roll back")

// centerLookup is the one centers repository read the command needs: the
// row, so a dissolved center (soft-deleted) is told apart from a live one.
type centerLookup interface {
	GetCenter(ctx context.Context, centerID uuid.UUID) (*centers.Center, error)
}

// reconcileDeps is everything runReconcile touches, so the integration test
// can drive it against a real database without building app.Container.
type reconcileDeps struct {
	tx         database.TxManager
	centerRepo centerLookup
	centers    *centers.Service
	classes    *classes.Service
	sessions   *sessions.Service
}

// newReconcileDeps wires the classes and sessions services the same way the
// router does. Enrollments and class staff are only constructor inputs here:
// reconciliation never creates a class or reads a roster.
func newReconcileDeps(db *gorm.DB, tx database.TxManager, teachersSvc *teachers.Service, centersSvc *centers.Service) reconcileDeps {
	classesSvc := classes.NewService(classes.NewRepository(db), tx, classstaff.NewRepository(db))
	sessionsSvc := sessions.NewService(sessions.NewRepository(db), classesSvc, teachersSvc,
		enrollments.NewService(enrollments.NewRepository(db), nil))
	return reconcileDeps{
		tx:         tx,
		centerRepo: centers.NewRepository(db),
		centers:    centersSvc,
		classes:    classesSvc,
		sessions:   sessionsSvc,
	}
}

// reconcileTotals is the run-wide tally runReconcile prints and returns.
type reconcileTotals struct {
	Centers        int
	SkippedCenters []uuid.UUID
	Classes        int
	Removed        int
	Retimed        int
}

// runReconcile reconciles every active and archived class of each center,
// one transaction per class, rolling each back unless apply is set. A center
// that is dissolved or whose owner can no longer sign in is skipped and
// reported; a class deleted mid-run is skipped. When log is non-nil every
// affected session is written to it and synced inside the class's
// transaction, so a failed write rolls the class back instead of committing
// a change the log does not record. The converse can happen — a synced line
// whose commit then fails — and the run stops with that error.
func runReconcile(ctx context.Context, deps reconcileDeps, centerIDs []uuid.UUID, apply bool, out io.Writer, log changeLog) (reconcileTotals, error) {
	mode := "dry-run"
	if apply {
		mode = "apply"
	}
	rep := &reportWriter{w: out}
	rep.printf("mode: %s\n", mode)
	if !apply {
		rep.printf("no changes are written; re-run with --apply to commit\n")
	}

	var totals reconcileTotals
	for _, centerID := range centerIDs {
		if rep.err != nil {
			return totals, rep.err
		}
		sc, reason, err := resolveCenterOwner(ctx, deps, centerID)
		if err != nil {
			return totals, fmt.Errorf("center %s: %w", centerID, err)
		}
		if reason != "" {
			totals.SkippedCenters = append(totals.SkippedCenters, centerID)
			rep.printf("center %s: skipped (%s)\n", centerID, reason)
			continue
		}
		totals.Centers++

		classIDs, err := centerClassIDs(ctx, deps.classes, sc)
		if err != nil {
			return totals, fmt.Errorf("center %s: list classes: %w", centerID, err)
		}
		var centerRemoved, centerRetimed int
		for _, classID := range classIDs {
			if rep.err != nil {
				return totals, rep.err
			}
			record := func(res sessions.ReconcileResult) error {
				return writeChangeLog(log, mode, centerID, classID, res)
			}
			res, status, err := reconcileClass(ctx, deps, sc, classID, apply, record)
			if apperror.From(err).Code == apperror.CodeNotFound {
				rep.printf("  class %s: skipped (deleted during the run)\n", classID)
				continue
			}
			if err != nil {
				return totals, fmt.Errorf("center %s class %s: %w", centerID, classID, err)
			}
			totals.Classes++
			if len(res.Removed) == 0 && len(res.Retimed) == 0 {
				continue
			}
			rep.printf("  class %s (%s): remove %d, retime %d\n", classID, status, len(res.Removed), len(res.Retimed))
			centerRemoved += len(res.Removed)
			centerRetimed += len(res.Retimed)
		}
		totals.Removed += centerRemoved
		totals.Retimed += centerRetimed
		rep.printf("center %s: %d classes, remove %d, retime %d\n", centerID, len(classIDs), centerRemoved, centerRetimed)
	}
	rep.printf("total (%s): centers %d, skipped %d, classes %d, remove %d, retime %d\n",
		mode, totals.Centers, len(totals.SkippedCenters), totals.Classes, totals.Removed, totals.Retimed)
	return totals, rep.err
}

// reportWriter keeps the first write error, so a broken output stream stops
// the run at the next class instead of being silently dropped.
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
func resolveCenterOwner(ctx context.Context, deps reconcileDeps, centerID uuid.UUID) (authctx.Scope, string, error) {
	center, err := deps.centerRepo.GetCenter(ctx, centerID)
	if errors.Is(err, centers.ErrNotFound) {
		return authctx.Scope{}, "dissolved or unknown center", nil
	}
	if err != nil {
		return authctx.Scope{}, "", err
	}
	sc, err := deps.centers.ResolveScope(ctx, center.OwnerID)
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

// centerClassIDs lists the center's live classes, active and archived, in id
// order. Each status is read in one page sized to its count so no offset
// paging runs over an unordered result.
func centerClassIDs(ctx context.Context, svc *classes.Service, sc authctx.Scope) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	for _, status := range []string{classes.StatusActive, classes.StatusArchived} {
		filter := classes.ListFilter{Status: status}
		_, total, err := svc.List(ctx, sc, filter, pagination.Params{Page: 1, PerPage: 1})
		if err != nil {
			return nil, err
		}
		if total == 0 {
			continue
		}
		rows, _, err := svc.List(ctx, sc, filter, pagination.Params{Page: 1, PerPage: int(total)})
		if err != nil {
			return nil, err
		}
		for _, c := range rows {
			ids = append(ids, c.ID)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	return ids, nil
}

// reconcileClass runs one class's reconciliation in its own transaction:
// lock the class and read its timetable, reconcile, hand the result to
// record, then commit (apply) or roll back (dry run). An error from record
// rolls the class back. It returns the class's status as locked.
func reconcileClass(ctx context.Context, deps reconcileDeps, sc authctx.Scope, classID uuid.UUID, apply bool, record func(sessions.ReconcileResult) error) (sessions.ReconcileResult, string, error) {
	var (
		res    sessions.ReconcileResult
		status string
	)
	err := deps.tx.WithinTx(ctx, func(ctx context.Context) error {
		class, schedules, err := deps.classes.LockForReconcile(ctx, sc, classID)
		if err != nil {
			return err
		}
		status = class.Status
		res, err = deps.sessions.Reconcile(ctx, authctx.Anchor{TeacherID: class.TeacherID, CenterID: class.CenterID}, *class, schedules)
		if err != nil {
			return err
		}
		if err := record(res); err != nil {
			return err
		}
		if !apply {
			return errDryRunRollback
		}
		return nil
	})
	if errors.Is(err, errDryRunRollback) {
		err = nil
	}
	if err != nil {
		return sessions.ReconcileResult{}, "", err
	}
	return res, status, nil
}

// writeChangeLog appends one tab-separated line per affected session —
// mode, action, center id, class id, session id, and for a retime the old
// and new start time — then syncs the log. A nil log or an empty result
// writes nothing.
func writeChangeLog(log changeLog, mode string, centerID, classID uuid.UUID, res sessions.ReconcileResult) error {
	if log == nil || (len(res.Removed) == 0 && len(res.Retimed) == 0) {
		return nil
	}
	for _, sessionID := range res.Removed {
		if _, err := fmt.Fprintf(log, "%s\tremove\t%s\t%s\t%s\n", mode, centerID, classID, sessionID); err != nil {
			return fmt.Errorf("write change log: %w", err)
		}
	}
	for _, r := range res.Retimed {
		if _, err := fmt.Fprintf(log, "%s\tretime\t%s\t%s\t%s\t%s\t%s\n", mode, centerID, classID, r.ID, logTime(r.From), logTime(r.To)); err != nil {
			return fmt.Errorf("write change log: %w", err)
		}
	}
	if err := log.Sync(); err != nil {
		return fmt.Errorf("sync change log: %w", err)
	}
	return nil
}

// logTime renders an optional start time for the change log.
func logTime(t *classes.TimeOfDay) string {
	if t == nil {
		return "none"
	}
	return string(*t)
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

// checkReconcileForce refuses --apply against production without --force;
// a dry run is always allowed since it rolls back.
func checkReconcileForce(cfg *config.Config, apply, force bool) error {
	if apply && cfg.IsProduction() && !force {
		return errors.New("refusing to apply against a production database; re-run with --force to confirm")
	}
	return nil
}

// openChangeLog creates the change log as a new 0600 file. It refuses a path
// inside a git checkout — the log holds production ids and the repository is
// public — and refuses to overwrite an existing file.
func openChangeLog(path string) (*os.File, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("--log: %w", err)
	}
	if root, ok := enclosingCheckout(filepath.Dir(abs)); ok {
		return nil, fmt.Errorf("--log %s is inside the git checkout %s; write it outside any repository", abs, root)
	}
	f, err := os.OpenFile(abs, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // operator-chosen output path, refused inside a checkout, never overwritten
	if err != nil {
		return nil, fmt.Errorf("--log: %w", err)
	}
	return f, nil
}

// enclosingCheckout walks up from dir looking for a .git entry (a directory
// in a clone, a file in a worktree).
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
