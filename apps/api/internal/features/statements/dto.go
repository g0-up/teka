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
	ClassID  *uuid.UUID `json:"class_id"`
	TotalDue int64      `json:"total_due"`
	// URL is always empty: parents no longer receive a statement link. Kept
	// on the wire for one release so a browser tab still running the previous
	// web build, which requires the field, keeps parsing the response.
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
