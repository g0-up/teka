package billing

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"teka/apps/api/internal/config"
	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/middleware"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/id"
)

func TestCycleMoneyReadableIsOwnerOrViewAll(t *testing.T) {
	cases := []struct {
		name string
		sc   authctx.Scope
		want bool
	}{
		{"owner", authctx.Scope{IsOwner: true}, true},
		{"view_all holder", authctx.Scope{Perms: authctx.BuildPermSet([]string{authctx.PermBillingViewAll}, nil, nil)}, true},
		{"billing reader", authctx.Scope{Perms: authctx.BuildPermSet([]string{authctx.PermBillingRead}, nil, nil)}, false},
		{"class viewer", authctx.Scope{Perms: authctx.BuildPermSet([]string{authctx.PermClassesViewAll}, nil, nil)}, false},
		{"member without keys", authctx.Scope{}, false},
	}
	for _, c := range cases {
		if got := CycleMoneyReadable(c.sc); got != c.want {
			t.Errorf("%s: CycleMoneyReadable = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestMapCycleErr(t *testing.T) {
	passthrough := errClosedMonth("closed", []time.Time{chainDay("2026-11-28")}, nil)
	cases := []struct {
		err        error
		wantStatus int
		wantCode   string
	}{
		{ErrClassNotFound, http.StatusNotFound, apperror.CodeNotFound},
		{ErrCycleNotFound, http.StatusNotFound, apperror.CodeNotFound},
		{ErrInvoiceNotFound, http.StatusNotFound, apperror.CodeNotFound},
		{errNotCycleInvoice, http.StatusConflict, CodeInvoiceNotCycle},
		{errDuplicateCycle, http.StatusConflict, CodeCycleAlreadyExists},
		{fmt.Errorf("delete: %w", gorm.ErrForeignKeyViolated), http.StatusConflict, apperror.CodeConflict},
		{errors.New("connection reset"), http.StatusInternalServerError, apperror.CodeInternal},
	}
	for _, c := range cases {
		got := apperror.From(mapCycleErr(c.err))
		if got.Status != c.wantStatus || got.Code != c.wantCode {
			t.Errorf("mapCycleErr(%v) = %d %s, want %d %s", c.err, got.Status, got.Code, c.wantStatus, c.wantCode)
		}
	}
	if mapCycleErr(nil) != nil {
		t.Error("mapCycleErr(nil) != nil")
	}
	if got := mapCycleErr(passthrough); got != passthrough {
		t.Errorf("an API error with details must pass through unchanged, got %v", got)
	}
}

func TestErrClosedMonthCarriesDatesAndFirstAllowed(t *testing.T) {
	first := chainDay("2026-12-02")
	err := errClosedMonth("closed", []time.Time{chainDay("2026-11-25"), chainDay("2026-11-27")}, &first)
	var detailed *DetailedError
	if !errors.As(err, &detailed) {
		t.Fatalf("not a DetailedError: %T", err)
	}
	app := apperror.From(err)
	if app.Status != http.StatusConflict || app.Code != CodeCycleClosedMonth {
		t.Errorf("status/code = %d %s", app.Status, app.Code)
	}
	d, ok := detailed.ErrorDetails().(ClosedMonthDetails)
	if !ok || len(d.Dates) != 2 || d.Dates[0] != "2026-11-25" || d.FirstAllowed == nil || *d.FirstAllowed != "2026-12-02" {
		t.Errorf("details = %+v", detailed.ErrorDetails())
	}
}

func TestDraftBlockedMapsOpenRefusalsToStatuses(t *testing.T) {
	first := chainDay("2026-12-02")
	cases := []struct {
		err  error
		want string
	}{
		{errClosedMonth("closed", []time.Time{chainDay("2026-11-27")}, &first), draftStatusClosedMonth},
		{errScheduleTooShort(), draftStatusScheduleTooShort},
		{mapCycleErr(errDuplicateCycle), draftStatusSuccessorExists},
	}
	for _, c := range cases {
		out, err := draftBlocked(&CycleDraftResponse{Status: draftStatusOK}, c.err)
		if err != nil || out.Status != c.want {
			t.Errorf("draftBlocked(%v) = %+v, %v; want status %s", c.err, out, err, c.want)
		}
	}
	out, _ := draftBlocked(&CycleDraftResponse{}, errClosedMonth("closed", []time.Time{chainDay("2026-11-27")}, &first))
	if len(out.BlockingDates) != 1 || out.FirstAllowed == nil || *out.FirstAllowed != "2026-12-02" {
		t.Errorf("closed-month draft lost its dates: %+v", out)
	}
	if _, err := draftBlocked(&CycleDraftResponse{}, errClassNotCycle()); apperror.From(err).Code != CodeClassNotCycle {
		t.Errorf("any other refusal must stay an error, got %v", err)
	}
}

// spanOf is a cycle span over the given counted dates.
func spanOf(n int, days ...string) cycleSpan {
	sp := cycleSpan{SessionCount: n}
	for _, d := range days {
		sp.Counted = append(sp.Counted, chainDay(d))
	}
	if len(sp.Counted) > 0 {
		f, l := sp.Counted[0], sp.Counted[len(sp.Counted)-1]
		sp.First, sp.Last = &f, &l
	}
	return sp
}

func TestChargeForBillsTheSessionsLeftFromTheStudentsStart(t *testing.T) {
	dueDays := 3
	class := &classes.Class{CycleDueDays: &dueDays}
	c := Cycle{SessionCount: 4, UnitPrice: 100_000, DueOn: chainDay("2026-12-05")}
	sp := spanOf(4, "2026-12-02", "2026-12-04", "2026-12-09", "2026-12-11")

	full, ok := chargeFor(c, sp, class, cycleEnrollee{StartedOn: chainDay("2026-11-01")})
	if !ok || full.Quantity != 4 || !full.DueOn.Equal(c.DueOn) {
		t.Errorf("enrolled before the cycle: %+v %v, want 4 due on the cycle's date", full, ok)
	}
	joiner, ok := chargeFor(c, sp, class, cycleEnrollee{StartedOn: chainDay("2026-12-05")})
	if !ok || joiner.Quantity != 2 || !joiner.DueOn.Equal(chainDay("2026-12-12")) {
		t.Errorf("mid-cycle joiner: %+v %v, want 2 due three days after their first session", joiner, ok)
	}
	if _, ok := chargeFor(c, sp, class, cycleEnrollee{StartedOn: chainDay("2026-12-12")}); ok {
		t.Error("a student starting after the last session must not be billed")
	}
	ended := chainDay("2026-11-30")
	if _, ok := chargeFor(c, sp, class, cycleEnrollee{StartedOn: chainDay("2026-10-01"), EndedOn: &ended}); ok {
		t.Error("an enrollment ended before the cycle's first session must not be billed")
	}
	endedMid := chainDay("2026-12-04")
	if got, ok := chargeFor(c, sp, class, cycleEnrollee{StartedOn: chainDay("2026-10-01"), EndedOn: &endedMid}); !ok || got.Quantity != 4 {
		t.Errorf("an enrollment ending inside the cycle is billed the whole cycle: %+v %v", got, ok)
	}
}

func TestRequireCycleClass(t *testing.T) {
	ok := classes.Class{TuitionModel: classes.TuitionCycle, Status: classes.StatusActive, DefaultUnitPrice: 100}
	if err := requireCycleClass(&ok, 8); err != nil {
		t.Fatalf("valid class refused: %v", err)
	}
	perSession := ok
	perSession.TuitionModel = classes.TuitionPerSession
	archived := ok
	archived.Status = classes.StatusArchived
	free := ok
	free.DefaultUnitPrice = 0
	huge := ok
	huge.DefaultUnitPrice = 1 << 62
	cases := []struct {
		class classes.Class
		code  string
	}{
		{perSession, CodeClassNotCycle},
		{archived, apperror.CodeConflict},
		{free, apperror.CodeValidation},
		{huge, apperror.CodeValidation},
	}
	for _, c := range cases {
		if got := apperror.From(requireCycleClass(&c.class, 8)); got.Code != c.code {
			t.Errorf("%+v: code %s, want %s", c.class, got.Code, c.code)
		}
	}
}

func TestParseEnrollmentIDs(t *testing.T) {
	a, b := id.New(), id.New()
	got, err := parseEnrollmentIDs([]string{a.String(), b.String()})
	if err != nil || len(got) != 2 || got[0] != a || got[1] != b {
		t.Fatalf("parse = %v, %v", got, err)
	}
	for _, bad := range [][]string{nil, {"nope"}, {a.String(), a.String()}} {
		if _, err := parseEnrollmentIDs(bad); apperror.From(err).Fields["enrollment_ids"] == "" {
			t.Errorf("%v: want an enrollment_ids field error, got %v", bad, err)
		}
	}
}

func TestParseDay(t *testing.T) {
	if d, err := parseDay("first_session", ""); d != nil || err != nil {
		t.Errorf("blank = %v, %v; want nil, nil", d, err)
	}
	if d, err := parseDay("first_session", "2026-12-02"); err != nil || !d.Equal(chainDay("2026-12-02")) {
		t.Errorf("valid = %v, %v", d, err)
	}
	if _, err := parseDay("first_session", "02/12/2026"); apperror.From(err).Fields["first_session"] == "" {
		t.Errorf("bad date: %v", err)
	}
}

func frozenCycle(no, n int, anchor, start, end, coverage string) Cycle {
	cov := chainDay(coverage)
	return Cycle{
		ID: id.New(), CycleNo: no, SessionCount: n, AnchorStart: chainDay(anchor),
		PeriodStart: chainDay(start), PeriodEnd: chainDay(end), CoverageUntil: &cov,
	}
}

func projected(day string, counted bool) classes.ProjectedSession {
	status := "planned"
	if !counted {
		status = "cancelled"
	}
	return classes.ProjectedSession{Date: chainDay(day), Status: status, Counted: counted}
}

func TestLayoutCyclesPlacesFrozenAndActiveChains(t *testing.T) {
	// A frozen chain of two 2-session cycles from 2026-09-02, a gap, then an
	// active chain of one 2-session cycle from 2026-10-07.
	cycles := []Cycle{
		frozenCycle(1, 2, "2026-09-02", "2026-09-02", "2026-09-04", "2026-09-11"),
		frozenCycle(2, 2, "2026-09-02", "2026-09-09", "2026-09-11", "2026-09-11"),
		{ID: id.New(), CycleNo: 3, SessionCount: 2, AnchorStart: chainDay("2026-10-07")},
	}
	entries := []classes.ProjectedSession{
		projected("2026-09-02", true),
		projected("2026-09-04", true),
		projected("2026-09-07", false), // cancelled between cycles: the later one
		projected("2026-09-09", true),
		projected("2026-09-11", true),
		projected("2026-09-16", true), // after the frozen chain, before the active one
		projected("2026-10-07", true),
		projected("2026-10-09", false),
		projected("2026-10-14", true),
	}
	slots := layoutCycles(entries, cycles, chainDay("2026-10-01"))
	want := []struct{ no, pos int }{{1, 1}, {1, 2}, {2, 0}, {2, 1}, {2, 2}, {0, 0}, {3, 1}, {3, 0}, {3, 2}}
	for i, w := range want {
		if slots[i].CycleNo != w.no || slots[i].Position != w.pos {
			t.Errorf("%s: cycle %d position %d, want cycle %d position %d",
				entries[i].Date.Format(dateLayout), slots[i].CycleNo, slots[i].Position, w.no, w.pos)
		}
	}
}

func TestAssignFrozenIgnoresDatesBeforeTheAnchor(t *testing.T) {
	chain := []Cycle{frozenCycle(1, 1, "2026-09-09", "2026-09-09", "2026-09-09", "2026-09-09")}
	slots := []chainSlot{{Date: chainDay("2026-09-02"), Counted: true}, {Date: chainDay("2026-09-09"), Counted: true}}
	assignFrozen(slots, chain)
	if slots[0].CycleNo != 0 || slots[1].CycleNo != 1 || slots[1].Position != 1 {
		t.Errorf("slots = %+v", slots)
	}
}

func viewWith(model string, remindAt *int, active []Cycle, spans []cycleSpan) *chainView {
	return &chainView{class: &classes.Class{TuitionModel: model, CycleRemindAt: remindAt}, active: active, spans: spans}
}

func TestChainViewStates(t *testing.T) {
	k := 2
	c := Cycle{ID: id.New(), CycleNo: 1, SessionCount: 4}
	cases := []struct {
		name                     string
		passed, remaining        int
		running, locked, endSoon bool
	}{
		{"not started", 0, 4, false, true, false},
		{"started", 1, 3, true, true, false},
		{"k left", 2, 2, true, true, true},
		{"done", 4, 0, false, false, true},
	}
	for _, tc := range cases {
		sp := cycleSpan{SessionCount: 4, Passed: tc.passed, Remaining: tc.remaining}
		v := viewWith(classes.TuitionCycle, &k, []Cycle{c}, []cycleSpan{sp})
		if running(sp) != tc.running || v.modelLocked() != tc.locked || v.endingSoon(c) != tc.endSoon {
			t.Errorf("%s: running %v locked %v endingSoon %v, want %v %v %v",
				tc.name, running(sp), v.modelLocked(), v.endingSoon(c), tc.running, tc.locked, tc.endSoon)
		}
	}
	if viewWith(classes.TuitionCycle, &k, nil, nil).modelLocked() {
		t.Error("a class without an active chain is never locked")
	}
	earlier := Cycle{ID: id.New(), CycleNo: 1, SessionCount: 4}
	latest := Cycle{ID: id.New(), CycleNo: 2, SessionCount: 4}
	v := viewWith(classes.TuitionCycle, &k, []Cycle{earlier, latest},
		[]cycleSpan{{SessionCount: 4, Passed: 4}, {SessionCount: 4, Passed: 3, Remaining: 1}})
	if v.endingSoon(earlier) || !v.endingSoon(latest) {
		t.Error("only the latest cycle can be ending soon")
	}
}

func TestFlowStep(t *testing.T) {
	k := 1
	c := Cycle{ID: id.New(), CycleNo: 1, SessionCount: 3}
	early := []cycleSpan{{SessionCount: 3, Passed: 1, Remaining: 2}}
	late := []cycleSpan{{SessionCount: 3, Passed: 2, Remaining: 1}}
	issued := map[uuid.UUID]CycleInvoiceStats{c.ID: {Count: 2, Issued: 2}}
	cases := []struct {
		name  string
		v     *chainView
		stats map[uuid.UUID]CycleInvoiceStats
		want  int
	}{
		{"per-session class", viewWith(classes.TuitionPerSession, &k, nil, nil), nil, 1},
		{"no active chain", viewWith(classes.TuitionCycle, &k, nil, nil), nil, 2},
		{"no invoices yet", viewWith(classes.TuitionCycle, &k, []Cycle{c}, early), nil, 3},
		{"drafts left", viewWith(classes.TuitionCycle, &k, []Cycle{c}, early),
			map[uuid.UUID]CycleInvoiceStats{c.ID: {Count: 2, Draft: 1, Issued: 1}}, 3},
		{"collecting", viewWith(classes.TuitionCycle, &k, []Cycle{c}, early), issued, 4},
		{"ending soon", viewWith(classes.TuitionCycle, &k, []Cycle{c}, late), issued, 5},
	}
	for _, tc := range cases {
		if got := flowStep(tc.v, tc.stats); got != tc.want {
			t.Errorf("%s: step %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestPreviousCycleStudentsStaysInTheChainAndSkipsVoid(t *testing.T) {
	anchor := chainDay("2026-09-02")
	prev := Cycle{ID: id.New(), CycleNo: 1, AnchorStart: anchor}
	cur := Cycle{ID: id.New(), CycleNo: 2, AnchorStart: anchor}
	otherChain := Cycle{ID: id.New(), CycleNo: 1, AnchorStart: chainDay("2026-06-03")}
	kept, voided, other := id.New(), id.New(), id.New()
	rows := []cycleInvoiceRow{
		{Invoice: Invoice{PeriodID: prev.ID, StudentID: kept, Status: InvoiceIssued}},
		{Invoice: Invoice{PeriodID: prev.ID, StudentID: voided, Status: InvoiceVoid}},
		{Invoice: Invoice{PeriodID: otherChain.ID, StudentID: other, Status: InvoicePaid}},
	}
	got := previousCycleStudents([]Cycle{otherChain, prev, cur}, rows, cur)
	if !got[kept] || got[voided] || got[other] || len(got) != 1 {
		t.Errorf("previous = %v", got)
	}
	if len(previousCycleStudents([]Cycle{prev, cur}, rows, prev)) != 0 {
		t.Error("the first cycle of a chain has no previous students")
	}
}

// Opening a cycle names the number the draft offered: without it a repeated
// submit would open the cycle after. The service refuses before reading.
func TestOpenCycleRequiresTheCycleNumber(t *testing.T) {
	owner := authctx.Scope{TeacherID: id.New(), CenterID: id.New(), IsOwner: true}
	svc := &CycleService{}
	zero := 0
	for name, req := range map[string]OpenCycleRequest{
		"missing": {EnrollmentIDs: []string{id.New().String()}},
		"zero":    {CycleNo: &zero, EnrollmentIDs: []string{id.New().String()}},
	} {
		_, err := svc.Open(context.Background(), owner, id.New(), req)
		appErr := apperror.From(err)
		if appErr == nil || appErr.Code != apperror.CodeValidation || appErr.Fields["cycle_no"] == "" {
			t.Errorf("%s: err = %v, want a cycle_no validation error", name, err)
		}
	}
}

func TestOpenCycleHTTPRejectsABodyWithoutCycleNo(t *testing.T) {
	gin.SetMode(gin.TestMode)
	owner := id.New()
	r := gin.New()
	RegisterCycleRoutes(r.Group("/api/v1"), NewCycleHandler(&CycleService{}),
		middleware.RequireAuth(config.JWTConfig{Secret: catalogTestSecret, AccessTTL: 15 * time.Minute}),
		middleware.ResolveScope(catalogScopeResolver{center: id.New(), owner: owner}))
	h := catalogHTTP{r: r, owner: owner}
	path := "/api/v1/classes/" + id.New().String() + "/cycles"
	enrollment := id.New().String()
	for name, body := range map[string]string{
		"missing": `{"enrollment_ids":["` + enrollment + `"]}`,
		"null":    `{"cycle_no":null,"enrollment_ids":["` + enrollment + `"]}`,
		"zero":    `{"cycle_no":0,"enrollment_ids":["` + enrollment + `"]}`,
	} {
		code, env := h.do(t, owner, http.MethodPost, path, body)
		if code != http.StatusUnprocessableEntity || env.Error == nil || env.Error.Fields["cycle_no"] == "" {
			t.Errorf("%s: %d %+v, want 422 naming cycle_no", name, code, env.Error)
		}
	}
}
