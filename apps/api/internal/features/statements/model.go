// Package statements generates per-contact billing statements for a closed
// period, and renders the message text a statement is sent to parents as.
// Generation and every read here are authenticated and center-scoped, with
// owner oversight over every teacher's own statements in the center.
package statements

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Statement is one contact's billing summary for one period, plus its
// revocation and (historical) view tracking. TokenHash and ExpiresAt fill
// NOT NULL columns left from when parents received a link; nothing resolves
// a statement by them any more (see token.go).
type Statement struct {
	ID        uuid.UUID `gorm:"primaryKey"`
	TeacherID uuid.UUID
	// CenterID is inherited from the statement's billing period at creation
	// (see Service.generate's periodAnchor), never the acting caller's.
	CenterID  uuid.UUID
	ContactID uuid.UUID
	PeriodID  uuid.UUID
	// ClassID is nil on a family statement (the whole family's bill for the
	// period — the original unit) and set on a class-scoped statement, which
	// carries only that class's charges.
	ClassID   *uuid.UUID
	TokenHash []byte
	ExpiresAt time.Time
	// TotalDue means the amount still to pay on a family statement and the
	// class's billed charges on a class copy — see StatementResponse.TotalDue.
	TotalDue int64

	FirstViewedAt *time.Time
	LastViewedAt  *time.Time
	ViewCount     int

	RevokedAt *time.Time

	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt gorm.DeletedAt
}

// TableName pins the table explicitly so a later model rename cannot silently
// break the mapping.
func (Statement) TableName() string { return "statements" }
