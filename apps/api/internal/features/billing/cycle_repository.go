package billing

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/sessions"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/classscope"
)

var (
	// ErrCycleNotFound covers a missing, soft-deleted or other-center cycle.
	ErrCycleNotFound = errors.New("billing cycle not found")
	// errDuplicateCycle is the uq_billing_periods_cycle violation: another
	// request opened the same cycle number of the class first.
	errDuplicateCycle = errors.New("billing cycle already exists")
)

// centerBillingLockKey names the per-center advisory lock that serialises a
// monthly close with every cycle write that moves a session between the
// monthly tally and a cycle.
const centerBillingLockKey = "billing-cycle-close:"

// lockCenterBilling takes the center's billing advisory lock for the rest of
// the transaction on db. Monthly Close and the cycle writes take it before
// any row lock, so the two never wait on each other in opposite orders.
func lockCenterBilling(db *gorm.DB, centerID uuid.UUID) error {
	return db.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", centerBillingLockKey+centerID.String()).Error
}

// classReadableByStint reports whether sc holds any class_staff stint on the
// live class of its center; ErrClassNotFound when no such class exists.
func classReadableByStint(db *gorm.DB, sc authctx.Scope, classID uuid.UUID) (bool, error) {
	readFrag, _ := classscope.ReadExists("classes.id")
	var rows []struct{ Readable bool }
	err := db.
		Table("classes").
		Select(readFrag+" AS readable", sc.TeacherID, sc.CenterID).
		Where("classes.id = ? AND classes.center_id = ? AND classes.deleted_at IS NULL", classID, sc.CenterID).
		Find(&rows).Error
	if err != nil {
		return false, err
	}
	if len(rows) == 0 {
		return false, ErrClassNotFound
	}
	return rows[0].Readable, nil
}

// cycleEnrollee is one enrollment of a cycle class with the student and
// contact snapshot an invoice copies. Students and contacts are joined by
// center, never by teacher, so a student anchored to another teacher of the
// center still resolves.
type cycleEnrollee struct {
	EnrollmentID uuid.UUID
	StudentID    uuid.UUID
	ContactID    uuid.UUID
	StudentName  string
	ContactName  string
	StartedOn    time.Time
	EndedOn      *time.Time
	UnitPrice    int64
}

// cycleInvoiceRow is one invoice of a cycle with the line it carries. A
// cycle invoice has exactly one line: one enrollment of the cycle's class.
type cycleInvoiceRow struct {
	Invoice
	EnrollmentID  *uuid.UUID
	BillableCount *int
	LineUnitPrice *int64
}

// heldDate is a stored session of a class inside a closed teacher month.
type heldDate struct {
	SessionDate time.Time
}

// gormCycleRepository is the persistence of class cycles and their
// invoices. Every query binds the center; cycle money is never narrowed by
// teacher because the cycle's teacher_id is a label, not an owner.
type gormCycleRepository struct {
	db *gorm.DB
}

func newCycleRepository(db *gorm.DB) *gormCycleRepository {
	return &gormCycleRepository{db: db}
}

func (r *gormCycleRepository) conn(ctx context.Context) *gorm.DB {
	return database.FromContext(ctx, r.db)
}

func (r *gormCycleRepository) lockCenter(ctx context.Context, centerID uuid.UUID) error {
	return lockCenterBilling(r.conn(ctx), centerID)
}

func (r *gormCycleRepository) classReadable(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (bool, error) {
	return classReadableByStint(r.conn(ctx), sc, classID)
}

// loadClass reads the live class of the center, FOR UPDATE when lock is set.
func (r *gormCycleRepository) loadClass(ctx context.Context, centerID, classID uuid.UUID, lock string) (*classes.Class, error) {
	q := r.conn(ctx).
		Where("classes.id = ? AND classes.center_id = ? AND classes.deleted_at IS NULL", classID, centerID)
	if lock != "" {
		q = q.Clauses(clause.Locking{Strength: lock, Table: clause.Table{Name: "classes"}})
	}
	var c classes.Class
	err := q.Take(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrClassNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// liveClasses reads the center's live classes among ids in one query, keyed
// by id; a deleted or foreign id is simply absent.
func (r *gormCycleRepository) liveClasses(ctx context.Context, centerID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]*classes.Class, error) {
	out := make(map[uuid.UUID]*classes.Class, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []classes.Class
	err := r.conn(ctx).
		Where("classes.id IN ? AND classes.center_id = ? AND classes.deleted_at IS NULL", ids, centerID).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	for i := range rows {
		out[rows[i].ID] = &rows[i]
	}
	return out, nil
}

func (r *gormCycleRepository) cycles(ctx context.Context, centerID uuid.UUID) *gorm.DB {
	return CycleRows(r.conn(ctx)).
		Where("billing_periods.center_id = ? AND billing_periods.deleted_at IS NULL", centerID)
}

// hasLiveCycles reports whether the class has any live cycle, of the active
// chain or a frozen one.
func (r *gormCycleRepository) hasLiveCycles(ctx context.Context, centerID, classID uuid.UUID) (bool, error) {
	var found []uuid.UUID
	err := r.cycles(ctx, centerID).
		Model(&Cycle{}).
		Where("billing_periods.class_id = ?", classID).
		Limit(1).
		Pluck("billing_periods.id", &found).Error
	return len(found) > 0, err
}

// liveCycles lists the class's live cycles of every chain by number. With
// lock set the rows are locked FOR UPDATE in that order.
func (r *gormCycleRepository) liveCycles(ctx context.Context, centerID, classID uuid.UUID, lock bool) ([]Cycle, error) {
	q := r.cycles(ctx, centerID).Where("billing_periods.class_id = ?", classID)
	if lock {
		q = q.Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate})
	}
	var out []Cycle
	err := q.Order("billing_periods.cycle_no").Find(&out).Error
	return out, err
}

// getCycle reads one live cycle of the center, locked with strength when it
// is not empty.
func (r *gormCycleRepository) getCycle(ctx context.Context, centerID, cycleID uuid.UUID, strength string) (*Cycle, error) {
	q := r.cycles(ctx, centerID).Where("billing_periods.id = ?", cycleID)
	if strength != "" {
		q = q.Clauses(clause.Locking{Strength: strength})
	}
	var c Cycle
	err := q.Take(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrCycleNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// lockMonthsHoldingClass locks FOR UPDATE, in id order, every teacher month
// of the center whose range holds a live session of the class dated on or
// after from — the periods whose tally the write is about to change.
func (r *gormCycleRepository) lockMonthsHoldingClass(ctx context.Context, centerID, classID uuid.UUID, from time.Time) error {
	var ids []uuid.UUID
	return r.conn(ctx).Raw(`
		SELECT bp.id FROM billing_periods bp
		WHERE bp.center_id = ? AND bp.kind = ? AND bp.deleted_at IS NULL
		  AND EXISTS (
		    SELECT 1 FROM class_sessions cs
		    WHERE cs.class_id = ? AND cs.center_id = bp.center_id AND cs.deleted_at IS NULL
		      AND cs.session_date >= ?
		      AND cs.session_date BETWEEN bp.period_start AND bp.period_end)
		ORDER BY bp.id
		FOR UPDATE OF bp`,
		centerID, PeriodKindTeacherMonth, classID, from).Scan(&ids).Error
}

// closedMonthDates lists the dates of the class's live, non-cancelled
// sessions dated on or after from (after from when strict) that a closed
// teacher month of any teacher of the center already holds. Those sessions
// were or would have been billed by that month.
func (r *gormCycleRepository) closedMonthDates(ctx context.Context, centerID, classID uuid.UUID, from time.Time, strict bool) ([]time.Time, error) {
	cmp := ">="
	if strict {
		cmp = ">"
	}
	var rows []heldDate
	err := r.conn(ctx).Raw(`
		SELECT DISTINCT cs.session_date AS session_date
		FROM class_sessions cs
		JOIN billing_periods bp
		  ON bp.center_id = cs.center_id AND bp.kind = ? AND bp.status = ? AND bp.deleted_at IS NULL
		 AND cs.session_date BETWEEN bp.period_start AND bp.period_end
		WHERE cs.center_id = ? AND cs.class_id = ? AND cs.deleted_at IS NULL
		  AND cs.status <> ? AND cs.session_date `+cmp+` ?
		ORDER BY cs.session_date`,
		PeriodKindTeacherMonth, PeriodClosed, centerID, classID, sessions.StatusCancelled, from).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]time.Time, len(rows))
	for i, row := range rows {
		out[i] = row.SessionDate
	}
	return out, nil
}

func (r *gormCycleRepository) insertCycle(ctx context.Context, c *Cycle) error {
	err := r.conn(ctx).Create(c).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return errDuplicateCycle
	}
	return err
}

// saveSnapshot rewrites the dates of the cycle's own sessions.
func (r *gormCycleRepository) saveSnapshot(ctx context.Context, centerID, cycleID uuid.UUID, start, end time.Time) error {
	return r.cycles(ctx, centerID).Model(&Cycle{}).
		Where("billing_periods.id = ?", cycleID).
		Updates(map[string]any{"period_start": start, "period_end": end, "updated_at": gorm.Expr("now()")}).Error
}

// stampCoverage freezes the given cycles at until.
func (r *gormCycleRepository) stampCoverage(ctx context.Context, centerID uuid.UUID, cycleIDs []uuid.UUID, until time.Time) error {
	if len(cycleIDs) == 0 {
		return nil
	}
	return r.cycles(ctx, centerID).Model(&Cycle{}).
		Where("billing_periods.id IN ?", cycleIDs).
		Updates(map[string]any{"coverage_until": until, "updated_at": gorm.Expr("now()")}).Error
}

func (r *gormCycleRepository) softDeleteCycle(ctx context.Context, centerID, cycleID uuid.UUID) error {
	res := r.cycles(ctx, centerID).Where("billing_periods.id = ?", cycleID).Delete(&Cycle{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrCycleNotFound
	}
	return nil
}

// enrollees lists the class's live enrollments with their snapshot, only
// the given ones when ids is not empty.
func (r *gormCycleRepository) enrollees(ctx context.Context, centerID, classID uuid.UUID, ids []uuid.UUID) ([]cycleEnrollee, error) {
	q := r.conn(ctx).
		Table("enrollments").
		Select(`enrollments.id AS enrollment_id,
			enrollments.student_id AS student_id,
			students.contact_id AS contact_id,
			students.full_name AS student_name,
			contacts.full_name AS contact_name,
			enrollments.started_on AS started_on,
			enrollments.ended_on AS ended_on,
			enrollments.unit_price AS unit_price`).
		Joins("JOIN students ON students.id = enrollments.student_id AND students.center_id = enrollments.center_id AND students.deleted_at IS NULL").
		Joins("JOIN contacts ON contacts.id = students.contact_id AND contacts.center_id = students.center_id").
		Where("enrollments.center_id = ? AND enrollments.class_id = ? AND enrollments.deleted_at IS NULL", centerID, classID)
	if len(ids) > 0 {
		q = q.Where("enrollments.id IN ?", ids)
	}
	var out []cycleEnrollee
	err := q.Order("students.full_name, enrollments.id").Scan(&out).Error
	return out, err
}

// cycleInvoices lists the invoices of the given cycles with their line,
// ordered by student name.
func (r *gormCycleRepository) cycleInvoices(ctx context.Context, centerID uuid.UUID, cycleIDs []uuid.UUID, lock bool) ([]cycleInvoiceRow, error) {
	if len(cycleIDs) == 0 {
		return nil, nil
	}
	q := r.conn(ctx).
		Table("invoices").
		Select(`invoices.*,
			invoice_lines.enrollment_id AS enrollment_id,
			invoice_lines.billable_count AS billable_count,
			invoice_lines.unit_price AS line_unit_price`).
		Joins("LEFT JOIN invoice_lines ON invoice_lines.invoice_id = invoices.id AND invoice_lines.center_id = invoices.center_id").
		Where("invoices.center_id = ? AND invoices.period_id IN ?", centerID, cycleIDs)
	if lock {
		q = q.Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate, Table: clause.Table{Name: "invoices"}})
	}
	var out []cycleInvoiceRow
	err := q.Order("invoices.student_name, invoices.id").Scan(&out).Error
	return out, err
}

// insertCycleInvoice writes a draft invoice with its one line. It returns
// false without writing when the cycle already bills the student.
func (r *gormCycleRepository) insertCycleInvoice(ctx context.Context, inv *Invoice, line *InvoiceLine) (bool, error) {
	db := r.conn(ctx)
	res := db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "period_id"}, {Name: "student_id"}},
		DoNothing: true,
	}).Create(inv)
	if res.Error != nil {
		return false, res.Error
	}
	if res.RowsAffected == 0 {
		return false, nil
	}
	line.InvoiceID = inv.ID
	if err := db.Create(line).Error; err != nil {
		return false, err
	}
	return true, nil
}

// cycleInvoice reads one invoice of a class cycle of the center with its
// cycle, locked FOR UPDATE when lock is set. ErrInvoiceNotFound when the
// invoice does not exist; errNotCycleInvoice when it belongs to a month.
func (r *gormCycleRepository) cycleInvoice(ctx context.Context, centerID, invoiceID uuid.UUID, lock bool) (*Invoice, *Cycle, error) {
	q := r.conn(ctx).Where("invoices.id = ? AND invoices.center_id = ?", invoiceID, centerID)
	if lock {
		q = q.Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate})
	}
	var inv Invoice
	err := q.Take(&inv).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, ErrInvoiceNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	// A live invoice always has a live cycle: deleting a cycle removes its
	// (all-draft) invoices in the same transaction.
	var c Cycle
	err = r.cycles(ctx, centerID).
		Where("billing_periods.id = ?", inv.PeriodID).
		Take(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &inv, nil, errNotCycleInvoice
	}
	if err != nil {
		return nil, nil, err
	}
	return &inv, &c, nil
}

// issueInvoice moves a draft cycle invoice to issued and recomputes its
// totals and status in the same statement order RecalcInvoiceTotals uses.
func (r *gormCycleRepository) issueInvoice(ctx context.Context, inv *Invoice) error {
	db := r.conn(ctx)
	res := db.Model(&Invoice{}).
		Where("invoices.id = ? AND invoices.center_id = ? AND invoices.status = ?", inv.ID, inv.CenterID, InvoiceDraft).
		Updates(map[string]any{"status": InvoiceIssued, "updated_at": gorm.Expr("now()")})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrInvoiceNotDraft
	}
	res = db.Exec(recalcInvoiceTotalsQuery, inv.ID, inv.CenterID, inv.ID, inv.CenterID, inv.TeacherID)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrInvoiceNotFound
	}
	return nil
}

func (r *gormCycleRepository) setInvoiceDueOn(ctx context.Context, inv *Invoice, dueOn time.Time) error {
	return r.conn(ctx).Model(&Invoice{}).
		Where("invoices.id = ? AND invoices.center_id = ?", inv.ID, inv.CenterID).
		Updates(map[string]any{"due_on": dueOn, "updated_at": gorm.Expr("now()")}).Error
}

// deleteDraftInvoices removes draft invoices; their lines and adjustments go
// with them (ON DELETE CASCADE). A draft never received money, and invoices
// have no deleted_at, so a discarded draft leaves no row behind.
func (r *gormCycleRepository) deleteDraftInvoices(ctx context.Context, centerID uuid.UUID, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	res := r.conn(ctx).
		Where("invoices.center_id = ? AND invoices.id IN ? AND invoices.status = ?", centerID, ids, InvoiceDraft).
		Delete(&Invoice{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != int64(len(ids)) {
		return ErrInvoiceNotDraft
	}
	return nil
}

// cycleClassRow is a class of the center that has live cycles, deleted or
// not: a deleted class's unpaid cycle invoices are still owed.
type cycleClassRow struct {
	ID      uuid.UUID
	Name    string
	Deleted bool
}

// cycleClasses lists the center's classes that have a live cycle, by name.
func (r *gormCycleRepository) cycleClasses(ctx context.Context, centerID uuid.UUID) ([]cycleClassRow, error) {
	var out []cycleClassRow
	err := r.conn(ctx).Raw(`SELECT cl.id, cl.name, cl.deleted_at IS NOT NULL AS deleted
		FROM classes cl
		WHERE cl.center_id = ?
		  AND EXISTS (SELECT 1 FROM billing_periods bp
		              WHERE bp.class_id = cl.id AND bp.center_id = cl.center_id
		                AND bp.kind = ? AND bp.deleted_at IS NULL)
		ORDER BY cl.name, cl.id`, centerID, PeriodKindClassCycle).Scan(&out).Error
	return out, err
}

// centerCycles lists every live cycle of the center by class and number.
func (r *gormCycleRepository) centerCycles(ctx context.Context, centerID uuid.UUID) ([]Cycle, error) {
	var out []Cycle
	err := r.cycles(ctx, centerID).
		Order("billing_periods.class_id, billing_periods.cycle_no").
		Find(&out).Error
	return out, err
}
