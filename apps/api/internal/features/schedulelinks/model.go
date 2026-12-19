// Package schedulelinks lets the center owner share one class's timetable
// with families through a link that needs no login (class_schedule_links).
// The owner issues, rotates and revokes the link; anyone holding it reads a
// fixed, narrow view of that class's calendar and nothing else.
package schedulelinks

import (
	"time"

	"github.com/google/uuid"
)

// Link is one class_schedule_links row: the single live share link of a class.
type Link struct {
	ClassID   uuid.UUID
	CenterID  uuid.UUID
	Token     string
	CreatedBy *uuid.UUID
	CreatedAt time.Time
}

// TableName pins the table name.
func (Link) TableName() string { return "class_schedule_links" }

// SharedClass is what a token resolves to: the class behind the link, as
// little of it as the public calendar needs, and its center's name.
type SharedClass struct {
	ClassID    uuid.UUID
	TeacherID  uuid.UUID
	CenterID   uuid.UUID
	ClassName  string
	Room       string
	StartDate  time.Time
	EndDate    *time.Time
	CenterName string
}
