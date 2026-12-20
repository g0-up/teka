package classgroups

import (
	"time"

	"github.com/google/uuid"
)

// GroupResponse is a class's bound group. group_name and picked_at are null
// when the class has none. group_id and state are present for the owner only.
type GroupResponse struct {
	GroupID   *string    `json:"group_id,omitempty"`
	GroupName *string    `json:"group_name"`
	PickedAt  *time.Time `json:"picked_at"`
	// State is ok, account_changed (the owner's linked Zalo account is not the
	// one the group was picked with) or not_linked. Owner only.
	State *string `json:"state,omitempty" enums:"ok,account_changed,not_linked"`
}

// BoundClassRef names a class of this center a group is bound to.
type BoundClassRef struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// CandidateGroup is one group of the owner's Zalo account. role and
// may_mention_all are relative to that account and can change; they inform
// the choice, they guarantee nothing at send time.
type CandidateGroup struct {
	GroupID       string `json:"group_id"`
	Name          string `json:"name"`
	MemberCount   int    `json:"member_count"`
	Role          string `json:"role" enums:"owner,deputy,member"`
	Community     bool   `json:"community"`
	E2EE          bool   `json:"e2ee"`
	Locked        bool   `json:"locked"`
	MayMentionAll bool   `json:"may_mention_all"`
	// BoundClass is the other class of this center holding the group.
	BoundClass *BoundClassRef `json:"bound_class"`
	// DisabledReason is "e2ee" for a group that cannot be bound.
	DisabledReason *string `json:"disabled_reason" enums:"e2ee"`
}

// CandidatesResponse is the owner's live group list.
type CandidatesResponse struct {
	Groups []CandidateGroup `json:"groups"`
}

// BindRequest names the group to bind. Everything else stored comes from Zalo.
type BindRequest struct {
	GroupID string `json:"group_id" binding:"required,max=50"`
}
