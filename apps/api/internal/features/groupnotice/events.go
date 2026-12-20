package groupnotice

import (
	"time"

	"github.com/google/uuid"
)

// Levels a template is stored or resolved at.
const (
	LevelClass  = "class"
	LevelCenter = "center"
	LevelSystem = "system"
)

// Actions of TemplateChanged.
const (
	ActionUpdate = "update"
	ActionReset  = "reset"
)

// TemplateChanged records the owner saving or resetting a group
// notice template, published after the write. Level is center or class;
// ClassID is set for a class template only. The whole before and after
// bodies are kept: they answer "who changed the notice". The audit trail is a
// center-level record, read by the owner and by staff the owner granted audit
// reading, and a template holds no family data by construction. BeforeBody is
// "" when that level had no template, AfterBody is "" after a reset.
type TemplateChanged struct {
	OccurredAt time.Time
	CenterID   uuid.UUID
	ClassID    uuid.UUID
	ActorID    uuid.UUID
	Level      string
	Model      Model
	Action     string
	BeforeBody string
	AfterBody  string
}

// EventName implements events.Event.
func (TemplateChanged) EventName() string {
	return "groupnotice.template_changed"
}

// ClassGroupNoticeSent records one send of a class's notice into its Zalo
// group, or the owner's record of having pasted it by hand, published after
// the row reaches its final status. It names the notice and the outcome,
// never the text or the group: the history holds those for the owner.
type ClassGroupNoticeSent struct {
	OccurredAt time.Time
	CenterID   uuid.UUID
	ClassID    uuid.UUID
	PeriodID   uuid.UUID
	ActorID    uuid.UUID
	RecordID   uuid.UUID
	NoticeKey  string
	// Channel is ChannelZaloGroup or ChannelZaloManual.
	Channel string
	// Status is StatusSent, StatusFailed or StatusUnknown.
	Status string
	// ErrorCode is the failure's code; "" unless Status is StatusFailed.
	ErrorCode string
}

// EventName implements events.Event.
func (ClassGroupNoticeSent) EventName() string {
	return "groupnotice.sent"
}
