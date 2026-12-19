package schedulelinks

import (
	"context"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/sessions"
	"teka/apps/api/internal/shared/authctx"
)

// fakeClasses holds the classes of every center and scopes Get by center the
// way the real service does.
type fakeClasses struct {
	byID    map[uuid.UUID]*classes.Class
	deleted map[uuid.UUID]bool
}

func (f *fakeClasses) Get(_ context.Context, sc authctx.Scope, classID uuid.UUID) (*classes.Class, error) {
	c, ok := f.byID[classID]
	if !ok || c.CenterID != sc.CenterID || f.deleted[classID] {
		return nil, classes.ErrNotFound
	}
	copied := *c
	return &copied, nil
}

// fakeRepo is an in-memory Repository: one link per class, filtered by center
// like the SQL, and a token lookup that hides deleted and archived classes.
type fakeRepo struct {
	links       map[uuid.UUID]*Link
	classes     *fakeClasses
	centerName  string
	tokenLookup int
}

func (f *fakeRepo) FindByClass(_ context.Context, sc authctx.Scope, classID uuid.UUID) (*Link, error) {
	link, ok := f.links[classID]
	if !ok || link.CenterID != sc.CenterID {
		return nil, ErrNoLink
	}
	copied := *link
	return &copied, nil
}

func (f *fakeRepo) Upsert(_ context.Context, sc authctx.Scope, classID uuid.UUID, token string) (*Link, error) {
	by := sc.TeacherID
	link := &Link{ClassID: classID, CenterID: sc.CenterID, Token: token, CreatedBy: &by, CreatedAt: time.Now()}
	f.links[classID] = link
	copied := *link
	return &copied, nil
}

func (f *fakeRepo) Delete(_ context.Context, sc authctx.Scope, classID uuid.UUID) error {
	if link, ok := f.links[classID]; ok && link.CenterID == sc.CenterID {
		delete(f.links, classID)
	}
	return nil
}

func (f *fakeRepo) FindLiveByToken(_ context.Context, token string) (*SharedClass, error) {
	f.tokenLookup++
	for _, link := range f.links {
		if link.Token != token {
			continue
		}
		c := f.classes.byID[link.ClassID]
		if c == nil || f.classes.deleted[c.ID] || c.Status == classes.StatusArchived {
			return nil, ErrNoLink
		}
		return &SharedClass{
			ClassID: c.ID, TeacherID: c.TeacherID, CenterID: c.CenterID, ClassName: c.Name, Room: c.Room,
			StartDate: c.StartDate, EndDate: c.EndDate, CenterName: f.centerName,
		}, nil
	}
	return nil, ErrNoLink
}

// fakeCalendar returns a fixed calendar and records the window it was asked for.
type fakeCalendar struct {
	window   *sessions.CalendarWindow
	from, to time.Time
	calls    int
}

func (f *fakeCalendar) CalendarWindowAnchored(_ context.Context, _ *classes.Class, from, to time.Time) (*sessions.CalendarWindow, error) {
	f.calls++
	f.from, f.to = from, to
	return f.window, nil
}
