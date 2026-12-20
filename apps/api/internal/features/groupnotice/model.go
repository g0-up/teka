package groupnotice

import (
	"time"

	"github.com/google/uuid"
)

// Template is one stored group notice template: a center's when ClassID is
// nil, else the class's own.
type Template struct {
	ID        uuid.UUID
	CenterID  uuid.UUID
	ClassID   *uuid.UUID
	Model     Model
	Body      string
	UpdatedBy *uuid.UUID
	UpdatedAt time.Time
}
