package statements

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/shared/authctx"
)

// periodKindCycle is billing_periods.kind of a class cycle.
const periodKindCycle = "class_cycle"

// invoiceStatusDraft is an invoice that has not been issued yet: it never
// reaches a parent.
const invoiceStatusDraft = "draft"

// billedInvoiceStatuses are the invoice statuses a cycle notice may print:
// issued, then partly or fully paid. A draft has not been issued and a void
// was cancelled.
var billedInvoiceStatuses = []string{"issued", "partially_paid", "paid"}

// CycleTarget is one contact a cycle notice goes to, with the sum of
// total_due over their billed invoices of the cycle.
type CycleTarget struct {
	TargetContact
	TotalDue int64
}

// InvoicePeriodRef is what an invoice preview needs to find its cycle.
type InvoicePeriodRef struct {
	InvoiceID uuid.UUID
	PeriodID  uuid.UUID
	ContactID uuid.UUID
	Status    string
}

func (r *gormRepository) CycleTargets(ctx context.Context, a authctx.Anchor, periodID uuid.UUID) ([]CycleTarget, error) {
	var rows []CycleTarget
	err := database.FromContext(ctx, r.db).
		Table("invoices").
		Select(`invoices.contact_id AS contact_id, contacts.full_name AS full_name, contacts.phone AS phone,
			SUM(invoices.total_due) AS total_due`).
		Joins("JOIN contacts ON contacts.id = invoices.contact_id AND contacts.center_id = invoices.center_id").
		Where("invoices.center_id = ? AND invoices.teacher_id = ? AND invoices.period_id = ? AND invoices.status IN ?",
			a.CenterID, a.TeacherID, periodID, billedInvoiceStatuses).
		Group("invoices.contact_id, contacts.full_name, contacts.phone").
		Order("contacts.full_name, invoices.contact_id").
		Find(&rows).Error
	return rows, err
}

func (r *gormRepository) InvoicePeriod(ctx context.Context, sc authctx.Scope, invoiceID uuid.UUID) (InvoicePeriodRef, error) {
	var ref InvoicePeriodRef
	err := database.FromContext(ctx, r.db).
		Table("invoices").
		Select("id AS invoice_id, period_id, contact_id, status").
		Where("id = ? AND center_id = ?", invoiceID, sc.CenterID).
		Take(&ref).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return InvoicePeriodRef{}, ErrInvoiceNotFound
	}
	return ref, err
}
