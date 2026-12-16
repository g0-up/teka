package billing

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Cycle is one prepaid block of sessions of a class that collects by cycle:
// a billing_periods row of kind class_cycle. It shares the table with the
// monthly Period so invoices, statements, notification runs and payments keep
// one period_id foreign key, but the two shapes never mix — the
// chk_billing_periods_kind_shape CHECK keeps year and month NULL here and
// every cycle field present, and a cycle is always open.
//
// The cycles of a class form a chain from AnchorStart: while CoverageUntil
// is NULL every session of the class dated on or after AnchorStart is billed
// by the chain rather than by the monthly close (see cyclecover); once
// CoverageUntil is set, sessions after it fall back to the monthly close.
type Cycle struct {
	ID uuid.UUID `gorm:"primaryKey"`
	// TeacherID labels the teacher in charge of the class when the cycle
	// was opened; it carries no authority over the cycle.
	TeacherID uuid.UUID
	CenterID  uuid.UUID
	// Kind is always PeriodKindClassCycle; query through CycleRows so a
	// teacher month never loads into this shape.
	Kind    string
	ClassID uuid.UUID
	// CycleNo numbers the class's live cycles from 1; unique per class
	// among non-deleted rows.
	CycleNo int
	// SessionCount and UnitPrice are snapshots of the class's tuition
	// configuration when the cycle was opened.
	SessionCount int
	UnitPrice    int64
	// DueOn, AnchorStart, CoverageUntil, PeriodStart and PeriodEnd are
	// Postgres DATE columns.
	DueOn         time.Time
	AnchorStart   time.Time
	CoverageUntil *time.Time
	// PeriodStart/PeriodEnd bound the dates of the cycle's own sessions.
	PeriodStart time.Time
	PeriodEnd   time.Time
	Status      string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DeletedAt   gorm.DeletedAt
}

// TableName pins the table explicitly: Cycle and Period share it.
func (Cycle) TableName() string { return "billing_periods" }

// CycleRows narrows a billing_periods query to class cycles. Every query
// that loads a Cycle goes through it, the mirror of the teacher-month pin
// every Period query carries.
func CycleRows(db *gorm.DB) *gorm.DB {
	return db.Where("billing_periods.kind = ?", PeriodKindClassCycle)
}
