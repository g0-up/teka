package classgroups

import (
	"time"

	"github.com/google/uuid"
)

// Actions of ClassZaloGroupChanged.
const (
	ActionBind   = "bind"
	ActionUnbind = "unbind"
)

// ClassZaloGroupChanged records the owner binding a group to a class or
// unbinding it, published after the write. Names say what a reader of the
// audit trail needs, the owner and staff the owner granted audit reading; a
// group name holds no family data, and group ids stay out. BeforeName is ""
// when the class had no group, AfterName is "" after an unbind.
type ClassZaloGroupChanged struct {
	OccurredAt time.Time
	CenterID   uuid.UUID
	ClassID    uuid.UUID
	ActorID    uuid.UUID
	Action     string
	BeforeName string
	AfterName  string
}

// EventName implements events.Event.
func (ClassZaloGroupChanged) EventName() string { return "classgroups.zalo_group_changed" }
