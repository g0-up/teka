package schedulelinks

import (
	"time"

	"teka/apps/api/internal/features/classes"
)

// graceDays is how long a link keeps working after the class's end date, so a
// family can still check the last sessions.
const graceDays = 3

// ExpiresOn is the last calendar date a link of a class ending on endDate
// still opens; nil for a class with no end date, whose link does not expire.
// The date is never stored: moving the end date moves it.
func ExpiresOn(endDate *time.Time) *time.Time {
	if endDate == nil {
		return nil
	}
	y, m, d := endDate.Date()
	last := time.Date(y, m, d+graceDays, 0, 0, 0, 0, time.UTC)
	return &last
}

// Expired reports whether today (the center's calendar date) is past the last
// day a link of a class ending on endDate opens.
func Expired(endDate *time.Time, today time.Time) bool {
	last := ExpiresOn(endDate)
	return last != nil && today.After(*last)
}

// Shareable reports whether a class in this state may show its calendar
// today: an archived class never does, whatever its dates say.
func Shareable(status string, endDate *time.Time, today time.Time) bool {
	return status != classes.StatusArchived && !Expired(endDate, today)
}
