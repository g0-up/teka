package billing

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"teka/apps/api/internal/database"
)

var (
	// ErrRefundNotFound covers a missing, deleted or other-center refund.
	ErrRefundNotFound = errors.New("refund not found")
	// errRefundEnrollmentNotFound is a missing, deleted or other-center
	// enrollment reached through a refund endpoint.
	errRefundEnrollmentNotFound = errors.New("enrollment not found")
	// errLiveRefundExists is the uq_refunds_live violation: the invoice
	// already carries a live refund of the enrollment.
	errLiveRefundExists = errors.New("a live refund already exists")
	// errRefundReasonNotFound is a reason that is not a live refund_reason
	// item of the center.
	errRefundReasonNotFound = errors.New("refund reason not found")
)

// Payout states of a refund, read from its payout payment row.
const (
	// PayoutNone: no payout was recorded for the refund.
	PayoutNone = "none"
	// PayoutLive: the payout payment stands.
	PayoutLive = "live"
	// PayoutReversed: the payout payment was reversed; the money is back
	// with the center.
	PayoutReversed = "reversed"
)

// Refund is one refund of an enrollment on its cycle invoice. TeacherID and
// CenterID are the invoice's. AdjustmentID is the refund adjustment, nil
// when the amount is 0; PayoutPaymentID is the latest payout recorded for
// it, whose state is read from the payment row, never copied here.
type Refund struct {
	ID                uuid.UUID `gorm:"primaryKey"`
	TeacherID         uuid.UUID
	CenterID          uuid.UUID
	InvoiceID         uuid.UUID
	CycleID           uuid.UUID
	EnrollmentID      uuid.UUID
	ReasonItemID      uuid.UUID
	ReasonName        string
	EndedOn           time.Time
	RemainingSessions int
	SuggestedAmount   int64
	Amount            int64
	Note              *string
	AdjustmentID      *uuid.UUID
	PayoutPaymentID   *uuid.UUID
	CreatedBy         *uuid.UUID
	CancelledAt       *time.Time
	CancelledBy       *uuid.UUID
	CreatedAt         time.Time
	UpdatedAt         time.Time
	DeletedAt         gorm.DeletedAt
}

// TableName pins the table explicitly so a later model rename cannot
// silently break the mapping.
func (Refund) TableName() string { return "refunds" }

// RefundRow is a refund with the amount and reversal time of its payout
// payment, both nil when no payout was recorded.
type RefundRow struct {
	Refund
	PayoutAmount     *int64
	PayoutReversedAt *time.Time
}

// PayoutState tells whether the refund's payout stands, was reversed, or
// was never recorded.
func (r RefundRow) PayoutState() string {
	switch {
	case r.PayoutPaymentID == nil:
		return PayoutNone
	case r.PayoutReversedAt != nil:
		return PayoutReversed
	default:
		return PayoutLive
	}
}

// refundEnrollment is the enrollment a refund ends.
type refundEnrollment struct {
	ID        uuid.UUID
	ClassID   uuid.UUID
	StudentID uuid.UUID
	StartedOn time.Time
	EndedOn   *time.Time
}

// refundInvoiceRow is a non-void cycle invoice billing the enrollment, with
// its one line and whether a live refund of the enrollment rests on it.
type refundInvoiceRow struct {
	Invoice
	BillableCount int
	LineUnitPrice int64
	LineAmount    int64
	Refunded      bool
}

// gormRefundRepository is the persistence of refunds. Every query binds the
// center: a cycle's money is the center's, and the refund flow is the
// owner's alone.
type gormRefundRepository struct {
	db *gorm.DB
}

func newRefundRepository(db *gorm.DB) *gormRefundRepository {
	return &gormRefundRepository{db: db}
}

func (r *gormRefundRepository) conn(ctx context.Context) *gorm.DB {
	return database.FromContext(ctx, r.db)
}

// enrollment reads the live enrollment of the center.
func (r *gormRefundRepository) enrollment(ctx context.Context, centerID, enrollmentID uuid.UUID) (*refundEnrollment, error) {
	var rows []refundEnrollment
	err := r.conn(ctx).
		Table("enrollments").
		Select("id, class_id, student_id, started_on, ended_on").
		Where("center_id = ? AND id = ? AND deleted_at IS NULL", centerID, enrollmentID).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errRefundEnrollmentNotFound
	}
	return &rows[0], nil
}

// enrollmentInvoices lists the enrollment's non-void class-cycle invoices
// with their line, by cycle number.
func (r *gormRefundRepository) enrollmentInvoices(ctx context.Context, centerID, enrollmentID uuid.UUID) ([]refundInvoiceRow, error) {
	var out []refundInvoiceRow
	err := r.conn(ctx).
		Table("invoices").
		Select(`invoices.*,
			invoice_lines.billable_count AS billable_count,
			invoice_lines.unit_price AS line_unit_price,
			invoice_lines.amount AS line_amount,
			EXISTS (
				SELECT 1 FROM refunds
				WHERE refunds.invoice_id = invoices.id AND refunds.center_id = invoices.center_id
				  AND refunds.enrollment_id = invoice_lines.enrollment_id
				  AND refunds.cancelled_at IS NULL AND refunds.deleted_at IS NULL
			) AS refunded`).
		Joins("JOIN invoice_lines ON invoice_lines.invoice_id = invoices.id AND invoice_lines.center_id = invoices.center_id").
		Joins("JOIN billing_periods ON billing_periods.id = invoices.period_id AND billing_periods.center_id = invoices.center_id").
		Where("invoices.center_id = ? AND invoice_lines.enrollment_id = ?", centerID, enrollmentID).
		Where("billing_periods.kind = ? AND billing_periods.deleted_at IS NULL", PeriodKindClassCycle).
		Where("invoices.status <> ?", InvoiceVoid).
		Order("billing_periods.cycle_no, invoices.id").
		Scan(&out).Error
	return out, err
}

// refundReason reads a live refund_reason item of the center.
func (r *gormRefundRepository) refundReason(ctx context.Context, centerID, itemID uuid.UUID) (*CatalogItem, error) {
	var item CatalogItem
	err := r.conn(ctx).
		Where("billing_catalog_items.center_id = ? AND billing_catalog_items.id = ?", centerID, itemID).
		Where("billing_catalog_items.kind = ? AND billing_catalog_items.deleted_at IS NULL", CatalogRefundReason).
		Take(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errRefundReasonNotFound
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// insertRefund writes ref; errLiveRefundExists when the invoice already
// carries a live refund of the enrollment.
func (r *gormRefundRepository) insertRefund(ctx context.Context, ref *Refund) error {
	err := r.conn(ctx).Create(ref).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return errLiveRefundExists
	}
	return err
}

// refund reads one live refund of the center with its payout state.
func (r *gormRefundRepository) refund(ctx context.Context, centerID, refundID uuid.UUID) (*RefundRow, error) {
	rows, err := refundRows(r.conn(ctx), centerID, "refunds.id = ?", refundID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrRefundNotFound
	}
	return &rows[0], nil
}

// setPayout points the refund at its latest payout payment.
func (r *gormRefundRepository) setPayout(ctx context.Context, centerID, refundID, paymentID uuid.UUID) error {
	return r.updateLive(ctx, centerID, refundID, map[string]any{
		"payout_payment_id": paymentID,
		"updated_at":        gorm.Expr("now()"),
	})
}

// cancel marks the refund cancelled by actorID, freeing its unique slot.
func (r *gormRefundRepository) cancel(ctx context.Context, centerID, refundID, actorID uuid.UUID) error {
	return r.updateLive(ctx, centerID, refundID, map[string]any{
		"cancelled_at": gorm.Expr("now()"),
		"cancelled_by": actorID,
		"updated_at":   gorm.Expr("now()"),
	})
}

func (r *gormRefundRepository) updateLive(ctx context.Context, centerID, refundID uuid.UUID, cols map[string]any) error {
	res := r.conn(ctx).Model(&Refund{}).
		Where("refunds.center_id = ? AND refunds.id = ? AND refunds.cancelled_at IS NULL", centerID, refundID).
		Updates(cols)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrRefundNotFound
	}
	return nil
}

// InvoiceRefunds lists the refunds of one invoice of the center, cancelled
// ones included, oldest first, each with its payout state.
func (r *gormRepository) InvoiceRefunds(ctx context.Context, centerID, invoiceID uuid.UUID) ([]RefundRow, error) {
	return refundRows(database.FromContext(ctx, r.db), centerID, "refunds.invoice_id = ?", invoiceID)
}

// refundRows reads the center's live refund rows matching cond, joined to
// their payout payment.
func refundRows(db *gorm.DB, centerID uuid.UUID, cond string, arg any) ([]RefundRow, error) {
	var out []RefundRow
	err := db.
		Table("refunds").
		Select("refunds.*, payments.amount AS payout_amount, payments.reversed_at AS payout_reversed_at").
		Joins("LEFT JOIN payments ON payments.id = refunds.payout_payment_id AND payments.center_id = refunds.center_id").
		Where("refunds.center_id = ? AND refunds.deleted_at IS NULL", centerID).
		Where(cond, arg).
		Order("refunds.created_at, refunds.id").
		Scan(&out).Error
	return out, err
}
