package imports

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

// PlaceholderCreated records one placeholder teacher account a committed
// roster import created. The request audit row names only the endpoint; this
// event names the account, because a placeholder reserves its phone across
// every center until it is claimed. Published after the import commits.
type PlaceholderCreated struct {
	OccurredAt  time.Time
	CenterID    uuid.UUID
	ActorID     uuid.UUID
	TeacherID   uuid.UUID
	PhoneMasked string
}

// EventName implements events.Event.
func (PlaceholderCreated) EventName() string { return "imports.placeholder_created" }

// maskPhone keeps the country code and the last three digits of an E.164
// phone, e.g. "+84901234567" becomes "+84******567": enough to tell the audit
// rows apart, not enough to read the number back out of the log.
func maskPhone(phone string) string {
	const prefixLen, visibleSuffix = len("+84"), 3
	if len(phone) <= prefixLen+visibleSuffix {
		return strings.Repeat("*", len(phone))
	}
	return phone[:prefixLen] + strings.Repeat("*", len(phone)-prefixLen-visibleSuffix) + phone[len(phone)-visibleSuffix:]
}
