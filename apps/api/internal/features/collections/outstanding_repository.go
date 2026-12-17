package collections

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/billing"
	"teka/apps/api/internal/features/billing/invoicestatus"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/likeq"
	"teka/apps/api/internal/shared/pagination"
)

// billedStatuses are the invoice statuses a parent was billed with: a draft
// is not debt yet and a void invoice is none.
var billedStatuses = []string{invoicestatus.Issued, invoicestatus.PartiallyPaid, invoicestatus.Paid}

// overdueSQL is a cycle invoice past its due date with money left. A month
// has no due date, so it is never overdue. Its one parameter is today.
const overdueSQL = `(bp.kind = 'class_cycle' AND i.due_on IS NOT NULL AND i.due_on < ? AND i.total_due > i.paid_amount)`

// outstandingQuery is the shared base of the count and the page. The read
// gate is part of the WHERE clause: a caller outside the cycle money gate
// (readWide here, the same owner-or-billing.view_all rule) reads only the
// teacher months of their own teacher, so a cycle invoice never reaches a
// count or a page it could leak through.
func (r *gormRepository) outstandingQuery(ctx context.Context, sc authctx.Scope, f OutstandingFilter, today time.Time) *gorm.DB {
	q := database.FromContext(ctx, r.db).
		Table("invoices AS i").
		Joins("JOIN billing_periods bp ON bp.id = i.period_id AND bp.center_id = i.center_id AND bp.deleted_at IS NULL").
		Joins("JOIN contacts c ON c.id = i.contact_id AND c.center_id = i.center_id").
		Where("i.center_id = ? AND i.status IN ?", sc.CenterID, billedStatuses)
	if !readWide(sc) {
		q = q.Where("bp.kind = ? AND i.teacher_id = ?", KindTeacherMonth, sc.TeacherID)
	}
	switch f.Status {
	case "":
		q = q.Where("i.total_due > i.paid_amount")
	case StatusPaid:
		q = q.Where(classPaymentStatusSQL+" = ?", f.Status)
	default:
		// Unpaid and partial are debt: an invoice with nothing left to
		// collect, a zero-total one included, is neither.
		q = q.Where(classPaymentStatusSQL+" = ? AND i.total_due > i.paid_amount", f.Status)
	}
	if f.Kind != "" {
		q = q.Where("bp.kind = ?", f.Kind)
	}
	if f.PeriodID != nil {
		q = q.Where("i.period_id = ?", *f.PeriodID)
	}
	if f.ClassID != nil {
		q = q.Where(`(bp.class_id = ? OR (bp.kind = 'teacher_month' AND EXISTS (
			SELECT 1 FROM invoice_lines il
			JOIN enrollments e ON e.id = il.enrollment_id AND e.center_id = il.center_id
			WHERE il.invoice_id = i.id AND il.center_id = i.center_id AND e.class_id = ?)))`,
			*f.ClassID, *f.ClassID)
	}
	if f.Overdue != nil {
		if *f.Overdue {
			q = q.Where(overdueSQL, today)
		} else {
			q = q.Where("NOT "+overdueSQL, today)
		}
	}
	if f.Query != "" {
		needle := likeq.Contains(f.Query)
		if sc.PhoneVisible() {
			q = q.Where(`(i.student_name ILIKE ? ESCAPE '\' OR i.contact_name ILIKE ? ESCAPE '\' OR c.phone ILIKE ? ESCAPE '\')`,
				needle, needle, needle)
		} else {
			q = q.Where(`(i.student_name ILIKE ? ESCAPE '\' OR i.contact_name ILIKE ? ESCAPE '\')`, needle, needle)
		}
	}
	return q
}

type outstandingScanRow struct {
	InvoiceID   uuid.UUID
	StudentID   uuid.UUID
	StudentName string
	ContactID   uuid.UUID
	ContactName string
	Phone       *string
	ClassID     *uuid.UUID
	ClassName   *string
	PeriodID    uuid.UUID
	PeriodKind  string
	CycleNo     *int
	PeriodYear  *int
	PeriodMonth *int
	TotalDue    int64
	PaidAmount  int64
	DueOn       *time.Time
	Status      string
	Overdue     bool
}

// OutstandingInvoices pages the billed invoices of the center the caller
// may read, overdue first, then by due date (months last), student name and
// id. today is the center's calendar date the overdue reading uses.
func (r *gormRepository) OutstandingInvoices(ctx context.Context, sc authctx.Scope, f OutstandingFilter, today time.Time, p pagination.Params) ([]OutstandingRow, int64, error) {
	var total int64
	if err := r.outstandingQuery(ctx, sc, f, today).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// The page is cut first, on the order keys alone, so the class lookups
	// below run for its rows only and not for every matching invoice.
	page := r.outstandingQuery(ctx, sc, f, today).
		Select(`i.id, `+overdueSQL+` AS overdue,
			CASE WHEN bp.kind = 'class_cycle' THEN i.due_on END AS due_on,
			i.student_name`, today).
		Order("overdue DESC, due_on ASC NULLS LAST, i.student_name, i.id").
		Scopes(p.Scope)

	var scanned []outstandingScanRow
	err := database.FromContext(ctx, r.db).
		Table("(?) AS pg", page).
		Joins("JOIN invoices i ON i.id = pg.id AND i.center_id = ?", sc.CenterID).
		Joins("JOIN billing_periods bp ON bp.id = i.period_id AND bp.center_id = i.center_id").
		Joins("JOIN contacts c ON c.id = i.contact_id AND c.center_id = i.center_id").
		// A month's class comes from its lines: the one class it bills, or
		// every class name when it bills several.
		Joins(`LEFT JOIN classes cl ON cl.id = bp.class_id AND cl.center_id = bp.center_id`).
		Joins(`LEFT JOIN LATERAL (
			SELECT CASE WHEN COUNT(DISTINCT e.class_id) = 1 THEN (array_agg(e.class_id))[1] END AS class_id,
			       string_agg(DISTINCT il.class_name, ', ' ORDER BY il.class_name) AS class_names
			FROM invoice_lines il
			LEFT JOIN enrollments e ON e.id = il.enrollment_id AND e.center_id = il.center_id
			WHERE il.invoice_id = i.id AND il.center_id = i.center_id
		) ml ON bp.kind = 'teacher_month'`).
		Select(`i.id AS invoice_id, i.student_id, i.student_name, i.contact_id, i.contact_name, c.phone,
			COALESCE(bp.class_id, ml.class_id) AS class_id, COALESCE(cl.name, ml.class_names) AS class_name,
			bp.id AS period_id, bp.kind AS period_kind, bp.cycle_no, bp.year AS period_year, bp.month AS period_month,
			i.total_due, i.paid_amount, pg.due_on, i.status, pg.overdue`).
		Order("pg.overdue DESC, pg.due_on ASC NULLS LAST, pg.student_name, pg.id").
		Scan(&scanned).Error
	if err != nil {
		return nil, 0, err
	}

	states, err := r.cycleNoticeStates(ctx, sc, scanned)
	if err != nil {
		return nil, 0, err
	}
	rows := make([]OutstandingRow, len(scanned))
	for i, sr := range scanned {
		row := OutstandingRow{
			InvoiceID:     sr.InvoiceID,
			StudentID:     sr.StudentID,
			StudentName:   sr.StudentName,
			ContactID:     sr.ContactID,
			ContactName:   sr.ContactName,
			Phone:         sr.Phone,
			ClassID:       sr.ClassID,
			ClassName:     sr.ClassName,
			PeriodID:      sr.PeriodID,
			PeriodKind:    sr.PeriodKind,
			PeriodLabel:   billing.PeriodLabel(sr.PeriodKind, sr.CycleNo, sr.PeriodYear, sr.PeriodMonth),
			CycleNo:       sr.CycleNo,
			PeriodYear:    sr.PeriodYear,
			PeriodMonth:   sr.PeriodMonth,
			TotalDue:      sr.TotalDue,
			PaidAmount:    sr.PaidAmount,
			Outstanding:   sr.TotalDue - sr.PaidAmount,
			Overdue:       sr.Overdue,
			Status:        sr.Status,
			PaymentStatus: derivePaymentStatus(sr.TotalDue, sr.PaidAmount),
		}
		if sr.DueOn != nil {
			d := sr.DueOn.Format(time.DateOnly)
			row.DueOn = &d
			if sr.Overdue {
				row.DaysOverdue = daysBetween(*sr.DueOn, today)
			}
		}
		if sr.PeriodKind == KindClassCycle {
			state := states[billing.NoticeKey{PeriodID: sr.PeriodID, ContactID: sr.ContactID}]
			row.NoticeState = &state
		}
		rows[i] = row
	}
	return rows, total, nil
}

// cycleNoticeStates reads the notice state of every (cycle, contact) on the
// page in two queries.
func (r *gormRepository) cycleNoticeStates(ctx context.Context, sc authctx.Scope, rows []outstandingScanRow) (map[billing.NoticeKey]string, error) {
	seen := map[billing.NoticeKey]bool{}
	var keys []billing.NoticeKey
	for _, sr := range rows {
		k := billing.NoticeKey{PeriodID: sr.PeriodID, ContactID: sr.ContactID}
		if sr.PeriodKind == KindClassCycle && !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	figures, err := billing.LoadCycleNoticeFigures(database.FromContext(ctx, r.db), sc.CenterID, keys)
	if err != nil {
		return nil, err
	}
	out := make(map[billing.NoticeKey]string, len(figures))
	for k, f := range figures {
		out[k] = f.State()
	}
	return out, nil
}
