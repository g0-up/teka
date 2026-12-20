// Package centers owns the tenant of the system: the center a teacher's data
// lives in. Membership is a history, not a flag — center_members keeps one
// row per (teacher, center) pair, and the business tables' guard FKs anchor
// into it so a teacher's rows STAY in a center after they leave. Schema lives
// in migration 000007; models mirror it and are never auto-migrated.
package centers

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Center mirrors centers: the tenant. Every teacher is the owner of exactly
// one live center at registration (their personal center); joining another
// center retires the empty personal one (soft delete).
type Center struct {
	ID      uuid.UUID `gorm:"type:uuid;primaryKey"`
	Name    string
	OwnerID uuid.UUID `gorm:"type:uuid"`
	// The transfer account parents pay to, printed in cycle notices. The
	// three columns are set or NULL together (chk_centers_transfer_account_complete);
	// NULL means none is set and the notice omits the line.
	TransferBankBIN       *string `gorm:"column:transfer_bank_bin"`
	TransferAccountNumber *string `gorm:"column:transfer_account_number"`
	TransferAccountHolder *string `gorm:"column:transfer_account_holder"`
	// TransferInfoUpdatedAt is when the transfer account last changed, shown
	// in every notice preview so a recent edit is visible before a send.
	TransferInfoUpdatedAt *time.Time
	// MonthlyDueDay is the day (1..28) of the following month by which a
	// month's tuition is due, printed in class group notices; nil when unset.
	MonthlyDueDay *int `gorm:"column:monthly_due_day"`
	CreatedAt     time.Time
	UpdatedAt     time.Time
	DeletedAt     gorm.DeletedAt
}

// TableName pins the table name explicitly.
func (Center) TableName() string { return "centers" }

// TransferAccount is the center's one transfer destination: the bank's NAPAS
// BIN, the account number and the holder's name as the owner typed it.
type TransferAccount struct {
	BankBIN       string
	AccountNumber string
	AccountHolder string
}

// TransferAccount returns the stored account, or nil when none is set.
func (c *Center) TransferAccount() *TransferAccount {
	if c.TransferBankBIN == nil || c.TransferAccountNumber == nil || c.TransferAccountHolder == nil {
		return nil
	}
	return &TransferAccount{
		BankBIN:       *c.TransferBankBIN,
		AccountNumber: *c.TransferAccountNumber,
		AccountHolder: *c.TransferAccountHolder,
	}
}

// Member mirrors center_members: one row per (teacher, center) pair. The
// live membership has left_at NULL (at most one per teacher —
// uq_center_members_active); rejoining the same center reopens the closed
// row and refreshes joined_at, so only the latest stint per pair survives.
// A closed row is never deleted, because the business tables' guard FKs
// cascade off it and deleting it would take the teacher's historical data
// with it.
type Member struct {
	TeacherID uuid.UUID `gorm:"type:uuid;primaryKey"`
	CenterID  uuid.UUID `gorm:"type:uuid;primaryKey"`
	JoinedAt  time.Time
	LeftAt    *time.Time
	// RoleID is the stint's center role. NULL means "no role permissions" —
	// the owner's stint always, and raw-insert paths that predate role
	// seeding. Reopening a membership resets it to the center's default
	// giao_vien role.
	RoleID *uuid.UUID `gorm:"type:uuid"`
}

// TableName pins the table name explicitly.
func (Member) TableName() string { return "center_members" }
