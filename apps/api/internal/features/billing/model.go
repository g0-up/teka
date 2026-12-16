// Package billing owns billing_periods, invoices, invoice_lines, and
// invoice_adjustments: the monthly close and the money it produces. PRD R3:
// "fee = billable sessions in period × enrollment unit price, computed per
// student independently." An earlier period's unpaid debt stays on that
// period's own invoice; it is never copied into a later one.
package billing

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"teka/apps/api/internal/features/billing/cyclecover"
	"teka/apps/api/internal/features/billing/invoicestatus"
)

// Billing period kinds — mirrors billing_periods.kind CHECK. A teacher month
// is the monthly close; a class cycle is one prepaid block of a class that
// collects by cycle (see Cycle). Every query with a monthly meaning pins
// PeriodKindTeacherMonth; queries keyed by a period id see both kinds.
const (
	PeriodKindTeacherMonth = cyclecover.KindTeacherMonth
	PeriodKindClassCycle   = cyclecover.KindClassCycle
)

// Billing period status values — mirrors billing_periods.status CHECK.
const (
	PeriodOpen   = "open"
	PeriodClosed = "closed"
)

// Invoice status values — mirrors invoices.status CHECK. invoicestatus owns
// them along with the rule that moves an invoice among them.
const (
	InvoiceDraft         = invoicestatus.Draft
	InvoiceIssued        = invoicestatus.Issued
	InvoicePartiallyPaid = invoicestatus.PartiallyPaid
	InvoicePaid          = invoicestatus.Paid
	InvoiceVoid          = invoicestatus.Void
)

// Period is one teacher's calendar month close. At most one row per
// (teacher_id, year, month) among live teacher-month rows. It maps only the
// teacher-month shape of billing_periods: every query that loads a Period
// pins kind = teacher_month, so Year and Month are never NULL here. Class
// cycles in the same table load through Cycle.
type Period struct {
	ID        uuid.UUID `gorm:"primaryKey"`
	TeacherID uuid.UUID
	// CenterID anchors the row in the center it was created in; it never
	// changes, even when the creating teacher later moves centers.
	CenterID uuid.UUID
	Year     int16
	Month    int16
	// PeriodStart/PeriodEnd are Postgres DATE columns: the first and last
	// calendar day of the month, resolved in the teacher's timezone.
	PeriodStart time.Time
	PeriodEnd   time.Time
	Status      string
	ClosedAt    *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DeletedAt   gorm.DeletedAt
}

// TableName pins the table explicitly so a later model rename cannot silently
// break the mapping.
func (Period) TableName() string { return "billing_periods" }

// Invoice is one student's debt for one billing period — an immutable
// snapshot once the period closes.
//
// Deliberately has no gorm.DeletedAt: this table has no deleted_at column.
// Voiding an invoice uses status='void', never a soft delete — a soft-deleted
// financial row would make the money already reported to a parent
// unreconcilable (schema note (i), docs/schema_design.sql:512).
type Invoice struct {
	ID        uuid.UUID `gorm:"primaryKey"`
	TeacherID uuid.UUID
	// CenterID is inherited from the period this invoice belongs to, never
	// from whichever caller (possibly a center owner) triggered its creation.
	CenterID  uuid.UUID
	PeriodID  uuid.UUID
	StudentID uuid.UUID
	ContactID uuid.UUID
	// StudentName/ContactName are snapshots taken at close time so a hard
	// delete of students/contacts (retention) never orphans a historical
	// invoice.
	StudentName string
	ContactName string
	// opening_balance is deliberately not mapped: the column is no longer
	// read or written (its old values stay in place until it is dropped), and
	// total_due = current_charge + adjustment_total.
	CurrentCharge   int64
	AdjustmentTotal int64
	TotalDue        int64
	PaidAmount      int64
	Status          string
	VoidReason      *string
	VoidedAt        *time.Time
	// DueOn is the payment deadline of a class-cycle invoice (a DATE
	// column); monthly invoices leave it NULL.
	DueOn     *time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}

// TableName pins the table explicitly so a later model rename cannot silently
// break the mapping.
func (Invoice) TableName() string { return "invoices" }

// InvoiceLine is one enrollment's charge within an invoice — one row per
// enrollment, so a student in two classes gets two lines under one invoice.
//
// Deliberately has no gorm.DeletedAt and no UpdatedAt: soft-deleting a line
// would make the invoice total no longer explainable by its own detail rows.
// Corrections use invoice_adjustments instead, which carries a reason.
type InvoiceLine struct {
	ID        uuid.UUID `gorm:"primaryKey"`
	TeacherID uuid.UUID
	// CenterID is inherited from the invoice this line belongs to, never from
	// whichever caller (possibly a center owner) triggered its creation.
	CenterID      uuid.UUID
	InvoiceID     uuid.UUID
	EnrollmentID  uuid.UUID
	ClassName     string
	BillableCount int
	AbsentCount   int
	UnitPrice     int64
	Amount        int64
	CreatedAt     time.Time
}

// TableName pins the table explicitly so a later model rename cannot silently
// break the mapping.
func (InvoiceLine) TableName() string { return "invoice_lines" }

// InvoiceAdjustment is a manual correction to an invoice, always carrying a
// reason (R4). Reversing one never deletes it — a counter-signed adjustment
// is created instead; deleted_at exists only for a same-session data-entry
// mistake made before any notification went out.
type InvoiceAdjustment struct {
	ID        uuid.UUID `gorm:"primaryKey"`
	TeacherID uuid.UUID
	// CenterID is inherited from the invoice this adjustment belongs to,
	// never from whichever caller (possibly a center owner) recorded it.
	CenterID        uuid.UUID
	InvoiceID       uuid.UUID
	Amount          int64
	Reason          string
	SourceSessionID *uuid.UUID
	CreatedAt       time.Time
	DeletedAt       gorm.DeletedAt
}

// TableName pins the table explicitly so a later model rename cannot silently
// break the mapping.
func (InvoiceAdjustment) TableName() string { return "invoice_adjustments" }
