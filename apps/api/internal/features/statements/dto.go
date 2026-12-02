package statements

import (
	"time"

	"github.com/google/uuid"
)

// StatementResponse is the teacher-facing statement shape. Phone is null
// unless the caller may see the contact's phone (owner or contacts.view_all,
// which reports oversight implies — no class assignment opens it).
type StatementResponse struct {
	ID          uuid.UUID `json:"id"`
	ContactID   uuid.UUID `json:"contact_id"`
	ContactName string    `json:"contact_name"`
	Phone       *string   `json:"phone"`
	// ClassID is null on a family statement and set on a class-scoped copy —
	// see the Statement model.
	ClassID *uuid.UUID `json:"class_id"`
	// TotalDue is a snapshot taken when the statement was last generated, and
	// its meaning depends on ClassID. On a family statement (ClassID null) it
	// is the amount still to pay: earlier periods' debt plus what is left of
	// this period, net of payments, never below zero. On a class copy it is
	// that class's billed charges for the period, before payments.
	TotalDue int64 `json:"total_due"`
	// URL is always empty: parents no longer receive a statement link. The
	// field stays on the wire until the deprecated response fields are
	// removed together in a later release.
	//
	// Deprecated: always "", will be removed from the response.
	URL           string     `json:"url"`
	RevokedAt     *time.Time `json:"revoked_at"`
	ViewCount     int        `json:"view_count"`
	FirstViewedAt *time.Time `json:"first_viewed_at"`
	LastViewedAt  *time.Time `json:"last_viewed_at"`
}

// GenerateResponse is the result of one POST .../statements/generate call.
type GenerateResponse struct {
	Created        int                 `json:"created"`
	Refreshed      int                 `json:"refreshed"`
	SkippedRevoked int                 `json:"skipped_revoked"`
	Statements     []StatementResponse `json:"statements"`
}
