// Package classgroups binds a class to one of the center owner's Zalo groups
// (class_zalo_groups). The owner lists the groups of their own linked account,
// binds one to a class or unbinds it; staff of the class read the bound
// group's name. Within a center a group belongs to at most one class.
//
// The owner's group list is personal: it is fetched live, returned to the
// owner, and never stored, logged or audited. Only the bound group is kept.
package classgroups

import (
	"time"

	"github.com/google/uuid"
)

// Binding is one class_zalo_groups row. GroupName and ZaloUID come from Zalo
// when the group was picked, never from the client: ZaloUID is the owner's
// account at that time, which later sends are checked against.
type Binding struct {
	ClassID   uuid.UUID
	CenterID  uuid.UUID
	GroupID   string
	GroupName string
	ZaloUID   string
	PickedBy  *uuid.UUID
	PickedAt  time.Time
}

// TableName pins the table name.
func (Binding) TableName() string { return "class_zalo_groups" }

// BoundClass is the class a group is bound to within a center.
type BoundClass struct {
	GroupID   string
	ClassID   uuid.UUID
	ClassName string
}

// Owner-facing states of a class's binding.
const (
	// StateOK means nothing is known to block a send.
	StateOK = "ok"
	// StateAccountChanged means the owner's linked Zalo account is not the
	// one the group was picked with; the group must be picked again.
	StateAccountChanged = "account_changed"
	// StateNotLinked means the owner has no linked Zalo account.
	StateNotLinked = "not_linked"
)

// DisabledReasonE2EE marks a candidate group that cannot be bound because it
// is end-to-end encrypted.
const DisabledReasonE2EE = "e2ee"
