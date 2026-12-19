package schedulelinks

import "time"

const dateLayout = "2006-01-02"

// LinkResponse is the owner's view of a class's share link. All of url,
// created_at and expires_on are null when the class has no link; expires_on
// is also null for a class with no end date, whose link does not expire.
type LinkResponse struct {
	URL       *string    `json:"url"`
	CreatedAt *time.Time `json:"created_at"`
	// ExpiresOn is the last date (YYYY-MM-DD) the link opens.
	ExpiresOn *string `json:"expires_on"`
	// Active is false when there is no link, or the class is archived or
	// past ExpiresOn, so the stored link opens nothing right now.
	Active bool `json:"active"`
}

// ViewRequest is the public read's body: the token from the shared URL and,
// optionally, the month (YYYY-MM) to show. A missing or malformed month
// means the current one; a month outside the class's bounds is moved to the
// nearest bound.
type ViewRequest struct {
	Token string `json:"token"`
	Month string `json:"month"`
}

// PublicSchedule is everything the public page may show. It is written out
// field by field and embeds no class or session type, so a column added to
// either can never reach an anonymous reader by accident.
type PublicSchedule struct {
	CenterName string `json:"center_name"`
	ClassName  string `json:"class_name"`
	Room       string `json:"room"`
	// Month is the month shown (YYYY-MM); MinMonth and MaxMonth are the
	// first and last months the link pages to.
	Month    string `json:"month"`
	MinMonth string `json:"min_month"`
	MaxMonth string `json:"max_month"`
	// Today is the center's calendar date (YYYY-MM-DD, Vietnam time).
	Today string `json:"today"`
	// From and To bound the listed sessions (YYYY-MM-DD, inclusive): the
	// Monday-to-Sunday weeks covering Month, cut at the class's end date.
	From      string               `json:"from"`
	To        string               `json:"to"`
	Timetable []PublicTimetableRow `json:"timetable"`
	Sessions  []PublicSession      `json:"sessions"`
}

// PublicTimetableRow is one weekly slot; weekday 0 is Sunday.
type PublicTimetableRow struct {
	Weekday     int    `json:"weekday"`
	StartTime   string `json:"start_time"`
	DurationMin int    `json:"duration_min"`
}

// PublicSession is one date of the class's calendar. Status is planned, held
// or cancelled; a cancelled session carries no reason. Makeup marks a session
// held outside the weekly timetable.
type PublicSession struct {
	Date        string  `json:"date"`
	StartTime   *string `json:"start_time"`
	DurationMin *int    `json:"duration_min"`
	Status      string  `json:"status"`
	Makeup      bool    `json:"makeup"`
}
