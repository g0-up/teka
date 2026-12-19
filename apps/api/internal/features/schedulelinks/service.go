package schedulelinks

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/sessions"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
)

// windowDays is how far past the start of the current week the public
// calendar reaches: nine weeks in all, this one included.
const windowDays = 62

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

// View resolves a token to the public calendar of its class. Every token
// that opens nothing gets the same not-found answer. The window is chosen
// here, never by the caller, and nothing is written.
func (s *Service) View(ctx context.Context, token string) (*PublicSchedule, error) {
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

	from, to := window(today, shared.EndDate)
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
	return publicSchedule(shared, from, to, calendar), nil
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

// window is the span the public calendar lists: from the Monday of today's
// week through windowDays later, cut at the class's end date. Once the class
// has ended, the window starts at the Monday of its last week instead, so a
// link in its grace days still shows the final sessions.
func window(today time.Time, endDate *time.Time) (from, to time.Time) {
	anchor := dateUTC(today)
	var end *time.Time
	if endDate != nil {
		e := dateUTC(*endDate)
		end = &e
		if e.Before(anchor) {
			anchor = e
		}
	}
	from = anchor.AddDate(0, 0, -((int(anchor.Weekday()) + 6) % 7))
	to = from.AddDate(0, 0, windowDays)
	if end != nil && end.Before(to) {
		to = *end
	}
	return from, to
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
