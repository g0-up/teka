package schedulelinks

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/sessions"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
)

const monthLayout = "2006-01"

// openEndedMonths is how many months past the current one a class with no
// end date may be paged to.
const openEndedMonths = 6

// monthPattern is the only month spelling the public read honours; anything
// else is ignored in favour of the current month.
var monthPattern = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

// ClassReader resolves a class the caller's scope may read.
type ClassReader interface {
	Get(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*classes.Class, error)
}

// CalendarReader reads a class's calendar without generating sessions.
type CalendarReader interface {
	CalendarWindowAnchored(ctx context.Context, class *classes.Class, from, to time.Time) (*sessions.CalendarWindow, error)
}

// Service owns the share-link rules: who manages a link, when it stops
// opening, and exactly what it shows.
type Service struct {
	repo     Repository
	classes  ClassReader
	calendar CalendarReader
	baseURL  string
	today    func() time.Time
}

// NewService builds the service. publicBaseURL is the web origin the shared
// URL points at. Expiry is judged on the center's calendar date
// (classes.Today).
func NewService(repo Repository, classReader ClassReader, calendar CalendarReader, publicBaseURL string) *Service {
	return &Service{
		repo:     repo,
		classes:  classReader,
		calendar: calendar,
		baseURL:  strings.TrimRight(publicBaseURL, "/"),
		today:    classes.Today,
	}
}

// Get returns the class's current link, or the all-null response when it has
// none (owner only).
func (s *Service) Get(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*LinkResponse, error) {
	class, err := s.ownedClass(ctx, sc, classID)
	if err != nil {
		return nil, err
	}
	link, err := s.repo.FindByClass(ctx, sc, classID)
	if errors.Is(err, ErrNoLink) {
		return &LinkResponse{}, nil
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return s.linkResponse(class, link), nil
}

// Issue gives the class a fresh link (owner only). A link the class already
// had stops opening in the same statement. An archived class, or one more
// than three days past its end date, cannot be shared.
func (s *Service) Issue(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*LinkResponse, error) {
	class, err := s.ownedClass(ctx, sc, classID)
	if err != nil {
		return nil, err
	}
	if class.Status == classes.StatusArchived {
		return nil, errClassArchived()
	}
	if Expired(class.EndDate, s.today()) {
		return nil, errClassEnded()
	}
	token, err := newToken()
	if err != nil {
		return nil, apperror.Internal(err)
	}
	link, err := s.repo.Upsert(ctx, sc, classID, token)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return s.linkResponse(class, link), nil
}

// Revoke removes the class's link (owner only); revoking a class that has
// none succeeds.
func (s *Service) Revoke(ctx context.Context, sc authctx.Scope, classID uuid.UUID) error {
	if _, err := s.ownedClass(ctx, sc, classID); err != nil {
		return err
	}
	if err := s.repo.Delete(ctx, sc, classID); err != nil {
		return apperror.Internal(err)
	}
	return nil
}

// View resolves a token to one calendar month of its class. Every token that
// opens nothing gets the same not-found answer, whatever month it asks for:
// the token is judged before the month is read. The caller picks the month
// only inside the bounds set here (the class's start month through its end
// month, or six months past the current one when it has no end); a missing
// or malformed month means the current one. Nothing is written.
func (s *Service) View(ctx context.Context, token, month string) (*PublicSchedule, error) {
	if !ValidShape(token) {
		return nil, errLinkGone()
	}
	shared, err := s.repo.FindLiveByToken(ctx, token)
	if errors.Is(err, ErrNoLink) {
		return nil, errLinkGone()
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	today := s.today()
	if Expired(shared.EndDate, today) {
		return nil, errLinkGone()
	}

	today = dateUTC(today)
	minMonth, maxMonth := monthBounds(shared.StartDate, shared.EndDate, today)
	shown := clampMonth(requestedMonth(month, today), minMonth, maxMonth)
	from, to := monthWindow(shown, shared.EndDate)
	calendar, err := s.calendar.CalendarWindowAnchored(ctx, &classes.Class{
		ID:        shared.ClassID,
		TeacherID: shared.TeacherID,
		CenterID:  shared.CenterID,
		StartDate: shared.StartDate,
		EndDate:   shared.EndDate,
	}, from, to)
	if err != nil {
		// Whatever the calendar could not find, the caller must not learn it:
		// a not-found from below would differ from the neutral dead-link one.
		return nil, apperror.Internal(err)
	}
	out := publicSchedule(shared, from, to, calendar)
	out.Month = shown.Format(monthLayout)
	out.MinMonth = minMonth.Format(monthLayout)
	out.MaxMonth = maxMonth.Format(monthLayout)
	out.Today = today.Format(dateLayout)
	return out, nil
}

// ownedClass gates the owner operations and loads the class through the
// caller's scope, so a class of another center reads as not found.
func (s *Service) ownedClass(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*classes.Class, error) {
	if !sc.IsOwner {
		return nil, apperror.Forbidden("chỉ chủ trung tâm được chia sẻ lịch học của lớp")
	}
	class, err := s.classes.Get(ctx, sc, classID)
	if err != nil {
		if errors.Is(err, classes.ErrNotFound) {
			return nil, apperror.NotFound("class")
		}
		return nil, err
	}
	return class, nil
}

func (s *Service) linkResponse(class *classes.Class, link *Link) *LinkResponse {
	url := s.baseURL + "/lich/" + link.Token
	createdAt := link.CreatedAt
	resp := &LinkResponse{
		URL:       &url,
		CreatedAt: &createdAt,
		Active:    Shareable(class.Status, class.EndDate, s.today()),
	}
	if last := ExpiresOn(class.EndDate); last != nil {
		formatted := last.Format(dateLayout)
		resp.ExpiresOn = &formatted
	}
	return resp
}

// monthBounds are the first and last months the public calendar pages to,
// each as the 1st of its month: the start date's month through the end
// date's month, or through six months past today's for a class with no end.
// An end date before the start date collapses both bounds onto the start.
func monthBounds(startDate time.Time, endDate *time.Time, today time.Time) (minMonth, maxMonth time.Time) {
	minMonth = firstOfMonth(startDate)
	if endDate != nil {
		maxMonth = firstOfMonth(*endDate)
	} else {
		maxMonth = firstOfMonth(today).AddDate(0, openEndedMonths, 0)
	}
	if maxMonth.Before(minMonth) {
		maxMonth = minMonth
	}
	return minMonth, maxMonth
}

// requestedMonth reads the caller's YYYY-MM, falling back to today's month
// for anything absent or malformed: a bad value is ignored, never an error.
func requestedMonth(month string, today time.Time) time.Time {
	if monthPattern.MatchString(month) {
		if parsed, err := time.Parse(monthLayout, month); err == nil {
			return parsed
		}
	}
	return firstOfMonth(today)
}

func clampMonth(month, minMonth, maxMonth time.Time) time.Time {
	if month.Before(minMonth) {
		return minMonth
	}
	if month.After(maxMonth) {
		return maxMonth
	}
	return month
}

// monthWindow is the span a month grid shows: from the Monday on or before
// the 1st through the Sunday on or after the last day, cut at the class's
// end date. Days before the start date stay in the span; the calendar holds
// nothing for them.
func monthWindow(month time.Time, endDate *time.Time) (from, to time.Time) {
	last := month.AddDate(0, 1, -1)
	from = month.AddDate(0, 0, -((int(month.Weekday()) + 6) % 7))
	to = last.AddDate(0, 0, (7-int(last.Weekday()))%7)
	if endDate != nil {
		if end := dateUTC(*endDate); end.Before(to) {
			to = end
		}
	}
	return from, to
}

func firstOfMonth(t time.Time) time.Time {
	y, m, _ := t.Date()
	return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
}

func dateUTC(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func publicSchedule(shared *SharedClass, from, to time.Time, calendar *sessions.CalendarWindow) *PublicSchedule {
	out := &PublicSchedule{
		CenterName: shared.CenterName,
		ClassName:  shared.ClassName,
		Room:       shared.Room,
		From:       from.Format(dateLayout),
		To:         to.Format(dateLayout),
		Timetable:  make([]PublicTimetableRow, 0, len(calendar.Timetable)),
		Sessions:   make([]PublicSession, 0, len(calendar.Entries)),
	}
	for _, row := range calendar.Timetable {
		out.Timetable = append(out.Timetable, PublicTimetableRow{
			Weekday:     int(row.Weekday),
			StartTime:   string(row.StartTime),
			DurationMin: int(row.DurationMin),
		})
	}
	for _, entry := range calendar.Entries {
		session := PublicSession{
			Date:   entry.Date.Format(dateLayout),
			Status: entry.Status,
			Makeup: entry.OffSchedule,
		}
		if entry.StartTime != nil {
			start := string(*entry.StartTime)
			session.StartTime = &start
		}
		if entry.DurationMin != nil {
			duration := int(*entry.DurationMin)
			session.DurationMin = &duration
		}
		out.Sessions = append(out.Sessions, session)
	}
	return out
}
