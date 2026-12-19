package schedulelinks

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/sessions"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
)

func day(s string) time.Time {
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		panic(err)
	}
	return t
}

func dayPtr(s string) *time.Time {
	t := day(s)
	return &t
}

type testDeps struct {
	repo     *fakeRepo
	classes  *fakeClasses
	calendar *fakeCalendar
	center   uuid.UUID
	ownerID  uuid.UUID
	memberID uuid.UUID
	classID  uuid.UUID
	today    time.Time
}

// newTestService builds a service over fakes. Today is Saturday 2026-12-19
// until a test moves d.today.
func newTestService() (*Service, *testDeps) {
	d := &testDeps{
		center:   uuid.New(),
		ownerID:  uuid.New(),
		memberID: uuid.New(),
		classID:  uuid.New(),
		today:    day("2026-12-19"),
	}
	d.classes = &fakeClasses{deleted: map[uuid.UUID]bool{}, byID: map[uuid.UUID]*classes.Class{
		d.classID: {
			ID: d.classID, CenterID: d.center, TeacherID: d.ownerID, Name: "Toán 9A", Room: "P.201",
			StartDate: day("2026-12-01"), Status: classes.StatusActive,
		},
	}}
	d.repo = &fakeRepo{links: map[uuid.UUID]*Link{}, classes: d.classes, centerName: "Trung tâm Sao Mai"}
	d.calendar = &fakeCalendar{window: &sessions.CalendarWindow{}}
	svc := NewService(d.repo, d.classes, d.calendar, "https://teka.test/")
	svc.today = func() time.Time { return d.today }
	return svc, d
}

func (d *testDeps) owner() authctx.Scope {
	return authctx.Scope{TeacherID: d.ownerID, CenterID: d.center, IsOwner: true}
}

func (d *testDeps) class() *classes.Class { return d.classes.byID[d.classID] }

func tokenOf(t *testing.T, resp *LinkResponse) string {
	t.Helper()
	if resp.URL == nil {
		t.Fatal("response carries no url")
	}
	const prefix = "https://teka.test/lich/"
	if !strings.HasPrefix(*resp.URL, prefix) {
		t.Fatalf("url %q does not start with %q", *resp.URL, prefix)
	}
	return strings.TrimPrefix(*resp.URL, prefix)
}

func appError(t *testing.T, err error, status int) *apperror.AppError {
	t.Helper()
	var appErr *apperror.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("want AppError %d, got %v", status, err)
	}
	if appErr.Status != status {
		t.Fatalf("want status %d, got %d (%s)", status, appErr.Status, appErr.Message)
	}
	return appErr
}

func requireStatus(t *testing.T, err error, status int) {
	t.Helper()
	_ = appError(t, err, status)
}

func TestExpiryFollowsTheEndDate(t *testing.T) {
	end := dayPtr("2026-12-10")
	if got := ExpiresOn(end); got == nil || !got.Equal(day("2026-12-13")) {
		t.Fatalf("ExpiresOn: want 2026-12-13, got %v", got)
	}
	if ExpiresOn(nil) != nil {
		t.Fatal("a class with no end date has no expiry date")
	}
	cases := []struct {
		today   string
		expired bool
	}{
		{"2026-12-10", false},
		{"2026-12-13", false},
		{"2026-12-14", true},
	}
	for _, tc := range cases {
		if got := Expired(end, day(tc.today)); got != tc.expired {
			t.Errorf("Expired on %s: want %v, got %v", tc.today, tc.expired, got)
		}
	}
	if Expired(nil, day("2099-01-01")) {
		t.Error("a class with no end date never expires")
	}
	if Shareable(classes.StatusArchived, nil, day("2026-12-10")) {
		t.Error("an archived class is never shareable")
	}
	if !Shareable(classes.StatusActive, end, day("2026-12-13")) {
		t.Error("an active class is shareable through its last grace day")
	}
}

func TestIssueThenGetReturnsTheSameLink(t *testing.T) {
	svc, d := newTestService()
	d.class().EndDate = dayPtr("2027-03-31")

	issued, err := svc.Issue(context.Background(), d.owner(), d.classID)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if !ValidShape(tokenOf(t, issued)) {
		t.Fatalf("issued url carries a malformed token: %s", *issued.URL)
	}
	if issued.ExpiresOn == nil || *issued.ExpiresOn != "2027-04-03" || !issued.Active {
		t.Fatalf("want active, expiring 2027-04-03, got %+v", issued)
	}
	got, err := svc.Get(context.Background(), d.owner(), d.classID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if *got.URL != *issued.URL {
		t.Fatalf("get returned %s, issue returned %s", *got.URL, *issued.URL)
	}
}

func TestGetWithoutALinkIsAllNull(t *testing.T) {
	svc, d := newTestService()
	got, err := svc.Get(context.Background(), d.owner(), d.classID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.URL != nil || got.CreatedAt != nil || got.ExpiresOn != nil || got.Active {
		t.Fatalf("want an empty response, got %+v", got)
	}
}

func TestIssueAgainReplacesTheToken(t *testing.T) {
	svc, d := newTestService()
	first, _ := svc.Issue(context.Background(), d.owner(), d.classID)
	second, err := svc.Issue(context.Background(), d.owner(), d.classID)
	if err != nil {
		t.Fatalf("second issue: %v", err)
	}
	if tokenOf(t, first) == tokenOf(t, second) {
		t.Fatal("rotating must mint a different token")
	}
	_, err = svc.View(context.Background(), tokenOf(t, first))
	requireStatus(t, err, 404)
	if _, err := svc.View(context.Background(), tokenOf(t, second)); err != nil {
		t.Fatalf("the new link must open: %v", err)
	}
}

func TestRevokeIsIdempotent(t *testing.T) {
	svc, d := newTestService()
	issued, _ := svc.Issue(context.Background(), d.owner(), d.classID)
	for i := 0; i < 2; i++ {
		if err := svc.Revoke(context.Background(), d.owner(), d.classID); err != nil {
			t.Fatalf("revoke #%d: %v", i+1, err)
		}
	}
	_, err := svc.View(context.Background(), tokenOf(t, issued))
	requireStatus(t, err, 404)
}

func TestOwnerOperationsRefuseAMember(t *testing.T) {
	svc, d := newTestService()
	member := authctx.Scope{TeacherID: d.memberID, CenterID: d.center}
	_, err := svc.Get(context.Background(), member, d.classID)
	requireStatus(t, err, 403)
	_, err = svc.Issue(context.Background(), member, d.classID)
	requireStatus(t, err, 403)
	requireStatus(t, svc.Revoke(context.Background(), member, d.classID), 403)
	if len(d.repo.links) != 0 {
		t.Fatal("a refused member must not create a link")
	}
}

func TestOwnerOfAnotherCenterSeesNoClass(t *testing.T) {
	svc, d := newTestService()
	if _, err := svc.Issue(context.Background(), d.owner(), d.classID); err != nil {
		t.Fatalf("issue: %v", err)
	}
	outsider := authctx.Scope{TeacherID: uuid.New(), CenterID: uuid.New(), IsOwner: true}
	_, err := svc.Get(context.Background(), outsider, d.classID)
	requireStatus(t, err, 404)
	_, err = svc.Issue(context.Background(), outsider, d.classID)
	requireStatus(t, err, 404)
	requireStatus(t, svc.Revoke(context.Background(), outsider, d.classID), 404)
	if _, ok := d.repo.links[d.classID]; !ok {
		t.Fatal("another center's owner must not remove the link")
	}
}

func TestIssueRefusesAnArchivedOrLongEndedClass(t *testing.T) {
	svc, d := newTestService()
	d.class().Status = classes.StatusArchived
	_, err := svc.Issue(context.Background(), d.owner(), d.classID)
	requireStatus(t, err, 409)

	d.class().Status = classes.StatusActive
	d.class().EndDate = dayPtr("2026-12-15") // today is the 19th: four days past
	_, err = svc.Issue(context.Background(), d.owner(), d.classID)
	requireStatus(t, err, 409)

	d.class().EndDate = dayPtr("2026-12-16") // third and last grace day
	if _, err := svc.Issue(context.Background(), d.owner(), d.classID); err != nil {
		t.Fatalf("issue on the last grace day: %v", err)
	}
}

func TestGetReportsAStoredLinkThatNoLongerOpens(t *testing.T) {
	svc, d := newTestService()
	if _, err := svc.Issue(context.Background(), d.owner(), d.classID); err != nil {
		t.Fatalf("issue: %v", err)
	}
	d.class().Status = classes.StatusArchived
	got, err := svc.Get(context.Background(), d.owner(), d.classID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.URL == nil || got.Active {
		t.Fatalf("want the stored link flagged inactive, got %+v", got)
	}
}

func TestViewExpiresThreeDaysAfterTheEndDate(t *testing.T) {
	svc, d := newTestService()
	d.class().EndDate = dayPtr("2026-12-20")
	issued, _ := svc.Issue(context.Background(), d.owner(), d.classID)
	token := tokenOf(t, issued)

	d.today = day("2026-12-23")
	if _, err := svc.View(context.Background(), token); err != nil {
		t.Fatalf("end date + 3 days must still open: %v", err)
	}
	d.today = day("2026-12-24")
	_, err := svc.View(context.Background(), token)
	requireStatus(t, err, 404)

	// Moving the end date revives the same link: the expiry is never stored.
	d.class().EndDate = dayPtr("2027-01-31")
	if _, err := svc.View(context.Background(), token); err != nil {
		t.Fatalf("a later end date must reopen the link: %v", err)
	}
}

func TestViewAnswersEveryDeadTokenAlike(t *testing.T) {
	svc, d := newTestService()
	issued, _ := svc.Issue(context.Background(), d.owner(), d.classID)
	token := tokenOf(t, issued)
	unknown, _ := newToken()

	dead := map[string]func() string{
		"unknown":   func() string { return unknown },
		"malformed": func() string { return "not-a-token" },
		"empty":     func() string { return "" },
		"archived":  func() string { d.class().Status = classes.StatusArchived; return token },
		"deleted": func() string {
			d.class().Status = classes.StatusActive
			d.classes.deleted[d.classID] = true
			return token
		},
	}
	var first *apperror.AppError
	for _, name := range []string{"unknown", "malformed", "empty", "archived", "deleted"} {
		_, err := svc.View(context.Background(), dead[name]())
		appErr := appError(t, err, 404)
		if first == nil {
			first = appErr
			continue
		}
		if appErr.Code != first.Code || appErr.Message != first.Message {
			t.Fatalf("%s: want %q/%q, got %q/%q", name, first.Code, first.Message, appErr.Code, appErr.Message)
		}
	}
}

func TestViewRejectsAMalformedTokenBeforeAnyLookup(t *testing.T) {
	svc, d := newTestService()
	for _, token := range []string{"", "short", strings.Repeat("a", 44), strings.Repeat("a", 42) + "="} {
		_, err := svc.View(context.Background(), token)
		requireStatus(t, err, 404)
	}
	if d.repo.tokenLookup != 0 {
		t.Fatalf("a malformed token reached the repository %d times", d.repo.tokenLookup)
	}
}

func TestViewChoosesTheWindowItself(t *testing.T) {
	svc, d := newTestService()
	issued, _ := svc.Issue(context.Background(), d.owner(), d.classID)
	token := tokenOf(t, issued)

	// Saturday 2026-12-19 sits in the week of Monday the 14th.
	got, err := svc.View(context.Background(), token)
	if err != nil {
		t.Fatalf("view: %v", err)
	}
	if got.From != "2026-12-14" || got.To != "2027-02-14" {
		t.Fatalf("open-ended class: want 2026-12-14..2027-02-14, got %s..%s", got.From, got.To)
	}
	if !d.calendar.from.Equal(day("2026-12-14")) || !d.calendar.to.Equal(day("2027-02-14")) {
		t.Fatalf("calendar read %s..%s", d.calendar.from, d.calendar.to)
	}

	d.class().EndDate = dayPtr("2026-12-31")
	if got, _ = svc.View(context.Background(), token); got.To != "2026-12-31" {
		t.Fatalf("the window must stop at the end date, got %s", got.To)
	}

	// A Sunday belongs to the week that started six days earlier.
	d.class().EndDate = nil
	d.today = day("2026-12-20")
	if got, _ = svc.View(context.Background(), token); got.From != "2026-12-14" {
		t.Fatalf("Sunday: want the week of 2026-12-14, got %s", got.From)
	}
	d.today = day("2026-12-21")
	if got, _ = svc.View(context.Background(), token); got.From != "2026-12-21" {
		t.Fatalf("Monday: want 2026-12-21, got %s", got.From)
	}

	// Ended before this week but still inside the grace days: the window
	// moves back to the class's last week, so the final sessions are listed.
	d.today = day("2026-12-21")
	d.class().EndDate = dayPtr("2026-12-19")
	if got, _ = svc.View(context.Background(), token); got.From != "2026-12-14" || got.To != "2026-12-19" {
		t.Fatalf("ended class: want its last week 2026-12-14..2026-12-19, got %s..%s", got.From, got.To)
	}
}

func TestViewMapsTheCalendar(t *testing.T) {
	svc, d := newTestService()
	issued, _ := svc.Issue(context.Background(), d.owner(), d.classID)
	start := classes.TimeOfDay("18:00")
	duration := int16(90)
	d.calendar.window = &sessions.CalendarWindow{
		Timetable: []classes.Schedule{{Weekday: 3, StartTime: "18:00", DurationMin: 90}},
		Entries: []sessions.CalendarEntry{
			{Date: day("2026-12-16"), StartTime: &start, DurationMin: &duration, Status: sessions.StatusCancelled},
			{Date: day("2026-12-19"), Status: sessions.StatusPlanned, OffSchedule: true},
		},
	}
	got, err := svc.View(context.Background(), tokenOf(t, issued))
	if err != nil {
		t.Fatalf("view: %v", err)
	}
	if got.CenterName != "Trung tâm Sao Mai" || got.ClassName != "Toán 9A" || got.Room != "P.201" {
		t.Fatalf("header: %+v", got)
	}
	if len(got.Timetable) != 1 || got.Timetable[0] != (PublicTimetableRow{Weekday: 3, StartTime: "18:00", DurationMin: 90}) {
		t.Fatalf("timetable: %+v", got.Timetable)
	}
	if len(got.Sessions) != 2 {
		t.Fatalf("sessions: %+v", got.Sessions)
	}
	cancelled, makeup := got.Sessions[0], got.Sessions[1]
	if cancelled.Date != "2026-12-16" || cancelled.Status != "cancelled" || cancelled.Makeup ||
		cancelled.StartTime == nil || *cancelled.StartTime != "18:00" || cancelled.DurationMin == nil || *cancelled.DurationMin != 90 {
		t.Fatalf("cancelled session: %+v", cancelled)
	}
	if !makeup.Makeup || makeup.StartTime != nil || makeup.DurationMin != nil {
		t.Fatalf("makeup session: %+v", makeup)
	}
}
