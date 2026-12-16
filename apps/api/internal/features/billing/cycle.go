package billing

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/enrollments"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/events"
	"teka/apps/api/internal/shared/id"
)

// Wire error codes of the class-cycle endpoints.
const (
	// CodeCycleClosedMonth: a closed monthly period already holds sessions
	// the write would move into or out of a cycle chain. Details carry
	// ClosedMonthDetails.
	CodeCycleClosedMonth = "CYCLE_CLOSED_MONTH"
	// CodeCycleRunning: the class's latest cycle has sessions still to come,
	// so its tuition model cannot change.
	CodeCycleRunning = "CYCLE_RUNNING"
	// CodeCycleChainFrozen: the date or cycle belongs to a chain the class
	// left when it returned to per-session tuition.
	CodeCycleChainFrozen = "CYCLE_CHAIN_FROZEN"
	// CodeCycleAlreadyExists: the cycle number asked for is taken, or the
	// class already has a cycle waiting to start.
	CodeCycleAlreadyExists = "CYCLE_ALREADY_EXISTS"
	// CodeCycleScheduleTooShort: the timetable has no counted session left
	// for the cycle to start on.
	CodeCycleScheduleTooShort = "CYCLE_SCHEDULE_TOO_SHORT"
	// CodeCycleNotDeletable: only the latest cycle of the active chain,
	// with draft invoices only, can be deleted.
	CodeCycleNotDeletable = "CYCLE_NOT_DELETABLE"
	// CodeClassNotCycle: the class does not collect tuition by cycle.
	CodeClassNotCycle = "CLASS_NOT_CYCLE"
	// CodeInvoiceNotCycle: the invoice belongs to a monthly period.
	CodeInvoiceNotCycle = "INVOICE_NOT_CYCLE"
	// CodeEnrollmentPriceModeRequired: switching back to per-session tuition
	// needs enrollment_price_mode because open enrollments are priced other
	// than the class. Details carry PriceMismatchDetails.
	CodeEnrollmentPriceModeRequired = "ENROLLMENT_PRICE_MODE_REQUIRED"
)

// Values of UpdateTuitionRequest.EnrollmentPriceMode.
const (
	PriceModeApplyClassPrice = "apply_class_price"
	PriceModeKeep            = "keep"
)

// BoundaryCauseTimetable is the CycleBoundaryMoved cause of a timetable
// edit; a session write reports one of sessions' BoundaryCause values.
const BoundaryCauseTimetable = "timetable"

// errNotCycleInvoice is an invoice of a monthly period reached through a
// cycle-only endpoint.
var errNotCycleInvoice = errors.New("invoice does not belong to a class cycle")

// DetailedError is an API error carrying a structured error.details payload.
// It unwraps to its AppError, so status and code mapping stay unchanged,
// and response.Err renders Details next to them.
type DetailedError struct {
	App     *apperror.AppError
	Details any
}

// Error reports the wrapped AppError's message.
func (e *DetailedError) Error() string { return e.App.Error() }

// Unwrap exposes the AppError to errors.As and apperror.From.
func (e *DetailedError) Unwrap() error { return e.App }

// ErrorDetails is the payload response.Err renders under "details".
func (e *DetailedError) ErrorDetails() any { return e.Details }

// CycleBoundaryMoved records that a change to a class's sessions or
// timetable moved the dates of some of its cycles. CycleNos lists the
// cycles whose first or last session changed.
type CycleBoundaryMoved struct {
	OccurredAt time.Time
	CenterID   uuid.UUID
	ActorID    uuid.UUID
	ClassID    uuid.UUID
	Cause      string
	// Date is the session date that changed; nil for a timetable edit.
	Date     *time.Time
	CycleNos []int
}

// EventName implements events.Event.
func (CycleBoundaryMoved) EventName() string { return "billing.cycle_boundary_moved" }

// EnrollmentPricesRealigned records that a class returning to per-session
// tuition applied its price to Count open enrollments.
type EnrollmentPricesRealigned struct {
	OccurredAt time.Time
	CenterID   uuid.UUID
	ActorID    uuid.UUID
	ClassID    uuid.UUID
	UnitPrice  int64
	Count      int64
}

// EventName implements events.Event.
func (EnrollmentPricesRealigned) EventName() string { return "billing.enrollment_prices_realigned" }

// CycleCalendar is the class calendar the cycle maths reads.
// *sessions.Service satisfies it; declared here because sessions cannot be
// imported back by its hook's implementation without a cycle in wiring.
type CycleCalendar interface {
	// Today is the teacher's calendar day at UTC midnight.
	Today(ctx context.Context, teacherID uuid.UUID) (time.Time, error)
	// ProjectClassAnchored projects the class from `from` until its
	// count-th counted date, on the context's transaction.
	ProjectClassAnchored(ctx context.Context, class *classes.Class, from time.Time, count int) ([]classes.ProjectedSession, error)
}

// EnrollmentPricing is the enrollments port a switch back to per-session
// tuition uses. *enrollments.Service satisfies it.
type EnrollmentPricing interface {
	OpenOnClassPricedOtherThan(ctx context.Context, sc authctx.Scope, classID uuid.UUID, price int64) ([]enrollments.Enrollment, error)
	RealignOpenUnitPrice(ctx context.Context, sc authctx.Scope, classID uuid.UUID, price int64) (int64, error)
}

// CycleService owns the lifecycle of class cycles: opening, invoicing,
// undoing, keeping their dates in step with the class calendar, and the
// return to per-session tuition.
type CycleService struct {
	repo     *gormCycleRepository
	tx       database.TxManager
	calendar CycleCalendar
	pricing  EnrollmentPricing
	bus      events.Bus
}

// NewCycleService builds the cycle service. bus may be nil; nothing is
// published then.
func NewCycleService(db *gorm.DB, tx database.TxManager, calendar CycleCalendar, pricing EnrollmentPricing, bus events.Bus) *CycleService {
	return &CycleService{repo: newCycleRepository(db), tx: tx, calendar: calendar, pricing: pricing, bus: bus}
}

// CycleMoneyReadable is the one gate on cycle money: the center owner or a
// holder of billing.view_all. It has no teacher or class-stint arm — a
// cycle's teacher_id is a label, and teaching a class does not reveal what
// its families owe. Callers answer 404 when it is false.
func CycleMoneyReadable(sc authctx.Scope) bool {
	return sc.CenterWideFor(authctx.PermBillingViewAll)
}

func (s *CycleService) publish(e events.Event) {
	if s.bus != nil {
		s.bus.Publish(e)
	}
}

// --- errors -----------------------------------------------------------------

func errCycleOwnerOnly() *apperror.AppError {
	return apperror.Forbidden("only the center owner can change class cycles")
}

func errCycleNotFound() *apperror.AppError { return apperror.NotFound("billing cycle") }

func errClassNotCycle() *apperror.AppError {
	return apperror.New(CodeClassNotCycle, http.StatusConflict, "the class does not collect tuition by cycle")
}

func errChainFrozen(msg string) *apperror.AppError {
	return apperror.New(CodeCycleChainFrozen, http.StatusConflict, msg)
}

func errScheduleTooShort() *apperror.AppError {
	return apperror.New(CodeCycleScheduleTooShort, http.StatusConflict,
		"the timetable has no session left for the cycle; extend the schedule or add a session first")
}

func errNotDeletable(msg string) *apperror.AppError {
	return apperror.New(CodeCycleNotDeletable, http.StatusConflict, msg)
}

func errInvalidField(field, msg string) *apperror.AppError {
	return apperror.Invalid("validation failed", map[string]string{field: msg})
}

// errClosedMonth is the 409 naming the session dates closed monthly
// periods hold and, when known, the first date a chain may start on.
func errClosedMonth(msg string, dates []time.Time, firstAllowed *time.Time) error {
	return &DetailedError{
		App:     apperror.New(CodeCycleClosedMonth, http.StatusConflict, msg),
		Details: ClosedMonthDetails{Dates: formatDates(dates), FirstAllowed: formatDatePtr(firstAllowed)},
	}
}

// mapCycleErr turns repository sentinels into the API contract; API errors
// pass through with their details.
func mapCycleErr(err error) error {
	var appErr *apperror.AppError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &appErr):
		return err
	case errors.Is(err, ErrClassNotFound):
		return apperror.NotFound("class")
	case errors.Is(err, ErrCycleNotFound):
		return errCycleNotFound()
	case errors.Is(err, ErrInvoiceNotFound):
		return apperror.NotFound("invoice")
	case errors.Is(err, errNotCycleInvoice):
		return apperror.New(CodeInvoiceNotCycle, http.StatusConflict, "the invoice belongs to a monthly period")
	case errors.Is(err, ErrInvoiceNotDraft):
		return apperror.Conflict("the invoice is not a draft")
	case errors.Is(err, errDuplicateCycle):
		return apperror.New(CodeCycleAlreadyExists, http.StatusConflict, "this cycle of the class is already open")
	case errors.Is(err, gorm.ErrForeignKeyViolated):
		return apperror.Conflict("the invoice has payments allocated to it")
	}
	return apperror.Internal(err)
}

// --- chain view -------------------------------------------------------------

// chainView is a class's cycles laid over its calendar. The active chain
// (cycles without coverage_until) is projected live from its anchor;
// frozen cycles keep their stored snapshot.
type chainView struct {
	class   *classes.Class
	today   time.Time
	cycles  []Cycle
	active  []Cycle
	spans   []cycleSpan // aligned with active
	entries []classes.ProjectedSession
	slots   []chainSlot
}

func activeCycles(cycles []Cycle) []Cycle {
	var out []Cycle
	for _, c := range cycles {
		if c.CoverageUntil == nil {
			out = append(out, c)
		}
	}
	return out
}

func toChainCycles(cycles []Cycle) []chainCycle {
	out := make([]chainCycle, len(cycles))
	for i, c := range cycles {
		out[i] = chainCycle{No: c.CycleNo, SessionCount: c.SessionCount}
	}
	return out
}

func maxCycleNo(cycles []Cycle) int {
	n := 0
	for _, c := range cycles {
		if c.CycleNo > n {
			n = c.CycleNo
		}
	}
	return n
}

// frozenSpan is a frozen cycle as its snapshot recorded it. A chain is only
// frozen once its last cycle has passed every session, so every frozen
// cycle is complete.
func frozenSpan(c Cycle) cycleSpan {
	first, last := c.PeriodStart, c.PeriodEnd
	return cycleSpan{
		No: c.CycleNo, SessionCount: c.SessionCount,
		First: &first, Last: &last, Complete: true, Passed: c.SessionCount,
	}
}

// buildView projects the active chain from its anchor far enough for every
// cycle, plus extra counted sessions after it (where a next cycle falls).
func (s *CycleService) buildView(ctx context.Context, class *classes.Class, cycles []Cycle, extra int) (*chainView, error) {
	today, err := s.calendar.Today(ctx, class.TeacherID)
	if err != nil {
		return nil, err
	}
	return s.buildViewOn(ctx, class, cycles, extra, today)
}

// buildViewOn is buildView on a calendar day the caller already read.
func (s *CycleService) buildViewOn(ctx context.Context, class *classes.Class, cycles []Cycle, extra int, today time.Time) (*chainView, error) {
	v := &chainView{class: class, today: today, cycles: cycles, active: activeCycles(cycles)}
	if len(v.active) == 0 {
		return v, nil
	}
	chain := toChainCycles(v.active)
	var err error
	v.entries, err = s.calendar.ProjectClassAnchored(ctx, class, v.active[0].AnchorStart, chainTotal(chain)+extra)
	if err != nil {
		return nil, err
	}
	v.spans, v.slots = layoutChain(v.entries, chain, today)
	return v, nil
}

// span returns the cycle's span: live for the active chain, the snapshot
// otherwise.
func (v *chainView) span(c Cycle) cycleSpan {
	for i, a := range v.active {
		if a.ID == c.ID {
			return v.spans[i]
		}
	}
	return frozenSpan(c)
}

// latest is the last cycle of the active chain and its span.
func (v *chainView) latest() (Cycle, cycleSpan, bool) {
	if len(v.active) == 0 {
		return Cycle{}, cycleSpan{}, false
	}
	i := len(v.active) - 1
	return v.active[i], v.spans[i], true
}

// running is a cycle between its first and its last session.
func running(sp cycleSpan) bool { return sp.Passed > 0 && sp.Passed < sp.SessionCount }

// modelLocked reports whether the class's tuition model must stay cycle:
// its latest cycle has not passed all its sessions.
func (v *chainView) modelLocked() bool {
	_, sp, ok := v.latest()
	return ok && sp.Passed < sp.SessionCount
}

// endingSoon is the prompt to open the next cycle: the latest cycle has
// started and has at most k sessions left. k is the class's remind_at.
func (v *chainView) endingSoon(c Cycle) bool {
	last, sp, ok := v.latest()
	if !ok || last.ID != c.ID || v.class.CycleRemindAt == nil {
		return false
	}
	return sp.Passed > 0 && sp.Remaining <= *v.class.CycleRemindAt
}

// refreshSnapshots rewrites period_start/period_end of every active cycle
// whose live dates moved and returns their numbers. A cycle the timetable
// no longer reaches keeps its last known dates.
func (s *CycleService) refreshSnapshots(ctx context.Context, v *chainView) ([]int, error) {
	var changed []int
	for i := range v.active {
		c := &v.active[i]
		sp := v.spans[i]
		start, end := c.PeriodStart, c.PeriodEnd
		if sp.First != nil {
			start = *sp.First
		}
		if sp.Last != nil {
			end = *sp.Last
		} else if n := len(sp.Counted); n > 0 {
			end = sp.Counted[n-1]
		}
		if end.Before(start) {
			end = start
		}
		if start.Equal(c.PeriodStart) && end.Equal(c.PeriodEnd) {
			continue
		}
		if err := s.repo.saveSnapshot(ctx, c.CenterID, c.ID, start, end); err != nil {
			return nil, err
		}
		c.PeriodStart, c.PeriodEnd = start, end
		changed = append(changed, c.CycleNo)
	}
	return changed, nil
}

// requireCycleClass checks the class can open a cycle of n sessions now.
func requireCycleClass(class *classes.Class, n int) error {
	if class.TuitionModel != classes.TuitionCycle {
		return errClassNotCycle()
	}
	if class.Status != classes.StatusActive {
		return apperror.Conflict("the class is archived")
	}
	if class.DefaultUnitPrice <= 0 {
		return errInvalidField("default_unit_price", "must be greater than 0 for cycle tuition")
	}
	if class.DefaultUnitPrice > math.MaxInt64/int64(n) {
		return errInvalidField("session_count", "makes the cycle's tuition too large")
	}
	return nil
}

func dueDays(class *classes.Class) int {
	if class.CycleDueDays == nil {
		return 0
	}
	return *class.CycleDueDays
}

// firstCountedOnOrAfter is the student's own first session of the cycle.
func firstCountedOnOrAfter(dates []time.Time, day time.Time) (time.Time, bool) {
	for _, d := range dates {
		if !d.Before(day) {
			return d, true
		}
	}
	return time.Time{}, false
}

// charge is what a cycle bills one enrollment: the sessions not missed
// before it started, and when that falls due. ok is false when the
// enrollment cannot be billed by the cycle at all.
type charge struct {
	Quantity int
	DueOn    time.Time
}

func chargeFor(c Cycle, sp cycleSpan, class *classes.Class, e cycleEnrollee) (charge, bool) {
	if sp.First != nil && e.EndedOn != nil && e.EndedOn.Before(*sp.First) {
		return charge{}, false
	}
	qty := c.SessionCount - sp.countedBefore(e.StartedOn)
	if qty <= 0 {
		return charge{}, false
	}
	due := c.DueOn
	if qty < c.SessionCount {
		if own, ok := firstCountedOnOrAfter(sp.Counted, e.StartedOn); ok {
			due = own.AddDate(0, 0, dueDays(class))
		}
	}
	return charge{Quantity: qty, DueOn: due}, true
}

// insertInvoice writes the draft invoice of one enrollment for the cycle.
// created is false when the cycle already bills the student.
func (s *CycleService) insertInvoice(ctx context.Context, class *classes.Class, c Cycle, e cycleEnrollee, ch charge) (bool, error) {
	total := int64(ch.Quantity) * c.UnitPrice
	due := ch.DueOn
	inv := &Invoice{
		ID:            id.New(),
		TeacherID:     c.TeacherID,
		CenterID:      c.CenterID,
		PeriodID:      c.ID,
		StudentID:     e.StudentID,
		ContactID:     e.ContactID,
		StudentName:   e.StudentName,
		ContactName:   e.ContactName,
		CurrentCharge: total,
		TotalDue:      total,
		Status:        InvoiceDraft,
		DueOn:         &due,
	}
	line := &InvoiceLine{
		ID:            id.New(),
		TeacherID:     c.TeacherID,
		CenterID:      c.CenterID,
		EnrollmentID:  e.EnrollmentID,
		ClassName:     class.Name,
		BillableCount: ch.Quantity,
		UnitPrice:     c.UnitPrice,
		Amount:        total,
	}
	return s.repo.insertCycleInvoice(ctx, inv, line)
}

func parseDay(field, raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	d, err := time.Parse(dateLayout, raw)
	if err != nil {
		return nil, errInvalidField(field, "must be a date (YYYY-MM-DD)")
	}
	return &d, nil
}

func parseEnrollmentIDs(raw []string) ([]uuid.UUID, error) {
	if len(raw) == 0 {
		return nil, errInvalidField("enrollment_ids", "must name at least one enrollment")
	}
	seen := make(map[uuid.UUID]bool, len(raw))
	out := make([]uuid.UUID, 0, len(raw))
	for _, r := range raw {
		u, err := uuid.Parse(r)
		if err != nil {
			return nil, errInvalidField("enrollment_ids", "must be enrollment ids")
		}
		if seen[u] {
			return nil, errInvalidField("enrollment_ids", "must not repeat an enrollment")
		}
		seen[u] = true
		out = append(out, u)
	}
	return out, nil
}

// --- open -------------------------------------------------------------------

// openPlan is where a cycle about to open falls.
type openPlan struct {
	Kind         string // "first" or "next"
	CycleNo      int
	AnchorStart  time.Time
	SessionCount int
	Dates        []time.Time
	Span         cycleSpan
	DueOn        time.Time
	Previous     *Cycle
}

// lockForChainWrite takes, in the order every cycle write uses, the
// center's billing lock, the teacher months holding sessions of the class
// from the chain's anchor (or from `from` when the class has no active
// chain), the class row and its cycles. It returns the locked class and
// cycles.
func (s *CycleService) lockForChainWrite(ctx context.Context, centerID, classID uuid.UUID, from *time.Time) (*classes.Class, []Cycle, error) {
	if err := s.repo.lockCenter(ctx, centerID); err != nil {
		return nil, nil, err
	}
	// Read unlocked to learn the anchor: under the center lock no other
	// request opens, deletes or freezes a cycle of the center.
	prior, err := s.repo.liveCycles(ctx, centerID, classID, false)
	if err != nil {
		return nil, nil, err
	}
	if active := activeCycles(prior); len(active) > 0 {
		from = &active[0].AnchorStart
	}
	if from != nil {
		if err := s.repo.lockMonthsHoldingClass(ctx, centerID, classID, *from); err != nil {
			return nil, nil, err
		}
	}
	class, err := s.repo.loadClass(ctx, centerID, classID, clause.LockingStrengthUpdate)
	if err != nil {
		return nil, nil, err
	}
	cycles, err := s.repo.liveCycles(ctx, centerID, classID, true)
	if err != nil {
		return nil, nil, err
	}
	return class, cycles, nil
}

// firstAllowed is the first counted session of the class after the latest
// date a closed month holds.
func (s *CycleService) firstAllowed(ctx context.Context, class *classes.Class, blocked []time.Time) (*time.Time, error) {
	if len(blocked) == 0 {
		return nil, nil
	}
	after := blocked[len(blocked)-1].AddDate(0, 0, 1)
	entries, err := s.calendar.ProjectClassAnchored(ctx, class, after, 1)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.Counted {
			d := e.Date
			return &d, nil
		}
	}
	return nil, nil
}

// planOpen works out the cycle the class would open: the first cycle of a
// new chain starting on first, or the successor of the active chain's
// latest cycle. It refuses what Open refuses.
func (s *CycleService) planOpen(ctx context.Context, class *classes.Class, cycles []Cycle, first *time.Time, n int) (*openPlan, *chainView, error) {
	v, err := s.buildView(ctx, class, cycles, n)
	if err != nil {
		return nil, nil, err
	}
	plan := &openPlan{SessionCount: n, CycleNo: maxCycleNo(cycles) + 1}
	if len(v.active) == 0 {
		if first == nil {
			return nil, v, errInvalidField("first_session", "is required for the first cycle")
		}
		for _, c := range cycles {
			if c.CoverageUntil != nil && !first.After(*c.CoverageUntil) {
				return nil, v, errInvalidField("first_session",
					"must be after "+c.CoverageUntil.Format(dateLayout)+", the end of the class's previous cycles")
			}
		}
		entries, err := s.calendar.ProjectClassAnchored(ctx, class, *first, n)
		if err != nil {
			return nil, v, err
		}
		if len(entries) == 0 || !entries[0].Date.Equal(*first) || !entries[0].Counted {
			return nil, v, errInvalidField("first_session", "is not a scheduled, non-cancelled session of the class")
		}
		blocked, err := s.repo.closedMonthDates(ctx, class.CenterID, class.ID, *first, false)
		if err != nil {
			return nil, v, err
		}
		if len(blocked) > 0 {
			allowed, err := s.firstAllowed(ctx, class, blocked)
			if err != nil {
				return nil, v, err
			}
			return nil, v, errClosedMonth("closed monthly periods already billed sessions of the class on or after the first session",
				blocked, allowed)
		}
		plan.Kind = "first"
		plan.AnchorStart = *first
		plan.Dates = countedAfter(entries, first.AddDate(0, 0, -1), n)
		plan.DueOn = first.AddDate(0, 0, dueDays(class))
	} else {
		if first != nil {
			return nil, v, errInvalidField("first_session", "is set by the previous cycle; leave it empty")
		}
		latest, sp, _ := v.latest()
		if len(v.active) >= 2 && sp.Passed == 0 {
			return nil, v, apperror.New(CodeCycleAlreadyExists, http.StatusConflict,
				fmt.Sprintf("cycle %d has not started yet; open the next one once it has", latest.CycleNo))
		}
		if !sp.Complete {
			return nil, v, errScheduleTooShort()
		}
		dates := countedAfter(v.entries, *sp.Last, n)
		if len(dates) == 0 {
			return nil, v, errScheduleTooShort()
		}
		plan.Kind = "next"
		plan.AnchorStart = v.active[0].AnchorStart
		plan.Dates = dates
		plan.Previous = &latest
		due := dates[0].AddDate(0, 0, dueDays(class))
		if due.Before(v.today) {
			due = v.today
		}
		plan.DueOn = due
	}
	plan.Span = cycleSpan{No: plan.CycleNo, SessionCount: n, Counted: plan.Dates}
	finishSpan(&plan.Span, v.today)
	return plan, v, nil
}

// Open opens the class's next cycle — Đợt 1 of a new chain on
// req.FirstSession, or the successor of the active chain's latest cycle —
// with a draft invoice for each chosen enrollment, in one transaction.
func (s *CycleService) Open(ctx context.Context, sc authctx.Scope, classID uuid.UUID, req OpenCycleRequest) (*CycleDetailResponse, error) {
	if !sc.IsOwner {
		return nil, errCycleOwnerOnly()
	}
	if req.CycleNo == nil {
		return nil, errInvalidField("cycle_no", "is required")
	}
	if *req.CycleNo < 1 {
		return nil, errInvalidField("cycle_no", "must be at least 1")
	}
	ids, err := parseEnrollmentIDs(req.EnrollmentIDs)
	if err != nil {
		return nil, err
	}
	first, err := parseDay("first_session", req.FirstSession)
	if err != nil {
		return nil, err
	}
	dueOn, err := parseDay("due_on", req.DueOn)
	if err != nil {
		return nil, err
	}

	var cycleID uuid.UUID
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		class, cycles, err := s.lockForChainWrite(ctx, sc.CenterID, classID, first)
		if err != nil {
			return err
		}
		n := 0
		if req.SessionCount != nil {
			n = *req.SessionCount
		} else if class.CycleSessionCount != nil {
			n = *class.CycleSessionCount
		}
		if class.TuitionModel != classes.TuitionCycle {
			return errClassNotCycle()
		}
		if n < 1 {
			return errInvalidField("session_count", "is required")
		}
		if err := requireCycleClass(class, n); err != nil {
			return err
		}
		plan, v, err := s.planOpen(ctx, class, cycles, first, n)
		if err != nil {
			return err
		}
		if *req.CycleNo != plan.CycleNo {
			return apperror.New(CodeCycleAlreadyExists, http.StatusConflict,
				fmt.Sprintf("cycle %d of the class is already open; the next one is %d", *req.CycleNo, plan.CycleNo))
		}
		if dueOn != nil {
			if plan.Kind == "next" && dueOn.Before(v.today) {
				return errInvalidField("due_on", "must not be before today")
			}
			plan.DueOn = *dueOn
		}
		enrollees, err := s.repo.enrollees(ctx, sc.CenterID, classID, ids)
		if err != nil {
			return err
		}
		if len(enrollees) != len(ids) {
			return errInvalidField("enrollment_ids", "must all be enrollments of this class")
		}
		cycle := Cycle{
			ID:           id.New(),
			TeacherID:    class.TeacherID,
			CenterID:     class.CenterID,
			Kind:         PeriodKindClassCycle,
			ClassID:      class.ID,
			CycleNo:      plan.CycleNo,
			SessionCount: n,
			UnitPrice:    class.DefaultUnitPrice,
			DueOn:        plan.DueOn,
			AnchorStart:  plan.AnchorStart,
			PeriodStart:  plan.Dates[0],
			PeriodEnd:    plan.Dates[len(plan.Dates)-1],
			Status:       PeriodOpen,
		}
		students := make(map[uuid.UUID]bool, len(enrollees))
		charges := make([]charge, len(enrollees))
		for i, e := range enrollees {
			if students[e.StudentID] {
				return errInvalidField("enrollment_ids", "must not bill the same student twice")
			}
			students[e.StudentID] = true
			ch, ok := chargeFor(cycle, plan.Span, class, e)
			if !ok {
				return errInvalidField("enrollment_ids",
					e.StudentName+" is not enrolled during any session of the cycle")
			}
			charges[i] = ch
		}
		if err := s.repo.insertCycle(ctx, &cycle); err != nil {
			return err
		}
		for i, e := range enrollees {
			if _, err := s.insertInvoice(ctx, class, cycle, e, charges[i]); err != nil {
				return err
			}
		}
		cycleID = cycle.ID
		return nil
	})
	if err != nil {
		return nil, mapCycleErr(err)
	}
	return s.Detail(ctx, sc, cycleID)
}

// --- invoices ---------------------------------------------------------------

// AddInvoice drafts the cycle's invoice for one more enrollment of its
// class: a student who joined mid-cycle, or one left out at open. It is
// idempotent on (cycle, student): created is false and the existing
// invoice comes back when the cycle already bills the student.
func (s *CycleService) AddInvoice(ctx context.Context, sc authctx.Scope, cycleID uuid.UUID, req CreateCycleInvoiceRequest) (*CycleInvoiceResponse, bool, error) {
	if !sc.IsOwner {
		return nil, false, errCycleOwnerOnly()
	}
	enrollmentID, err := uuid.Parse(req.EnrollmentID)
	if err != nil {
		return nil, false, errInvalidField("enrollment_id", "must be an enrollment id")
	}
	var (
		created   bool
		studentID uuid.UUID
	)
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		probe, err := s.repo.getCycle(ctx, sc.CenterID, cycleID, "")
		if err != nil {
			return err
		}
		// Class before cycle: the order the session hook locks them in.
		class, err := s.repo.loadClass(ctx, sc.CenterID, probe.ClassID, clause.LockingStrengthShare)
		if err != nil {
			return err
		}
		cycle, err := s.repo.getCycle(ctx, sc.CenterID, cycleID, clause.LockingStrengthShare)
		if err != nil {
			return err
		}
		if cycle.CoverageUntil != nil {
			return errChainFrozen("the cycle belongs to a chain the class has left; it takes no new invoice")
		}
		rows, err := s.repo.enrollees(ctx, sc.CenterID, class.ID, []uuid.UUID{enrollmentID})
		if err != nil {
			return err
		}
		if len(rows) != 1 {
			return errInvalidField("enrollment_id", "must be an enrollment of the cycle's class")
		}
		cycles, err := s.repo.liveCycles(ctx, sc.CenterID, class.ID, false)
		if err != nil {
			return err
		}
		v, err := s.buildView(ctx, class, cycles, 0)
		if err != nil {
			return err
		}
		ch, ok := chargeFor(*cycle, v.span(*cycle), class, rows[0])
		if !ok {
			return errInvalidField("enrollment_id", "is not enrolled during any session of the cycle")
		}
		studentID = rows[0].StudentID
		created, err = s.insertInvoice(ctx, class, *cycle, rows[0], ch)
		return err
	})
	if err != nil {
		return nil, false, mapCycleErr(err)
	}
	inv, err := s.invoiceOfStudent(ctx, sc.CenterID, cycleID, studentID)
	if err != nil {
		return nil, false, err
	}
	return inv, created, nil
}

// Issue moves a draft cycle invoice to issued: from then on the family
// owes it. A due date is required.
func (s *CycleService) Issue(ctx context.Context, sc authctx.Scope, invoiceID uuid.UUID) (*CycleInvoiceResponse, error) {
	if !sc.IsOwner {
		return nil, errCycleOwnerOnly()
	}
	var cycleID uuid.UUID
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		inv, cycle, err := s.repo.cycleInvoice(ctx, sc.CenterID, invoiceID, true)
		if err != nil {
			return err
		}
		if inv.Status != InvoiceDraft {
			return ErrInvoiceNotDraft
		}
		if inv.DueOn == nil {
			return errInvalidField("due_on", "must be set before the invoice is issued")
		}
		cycleID = cycle.ID
		return s.repo.issueInvoice(ctx, inv)
	})
	if err != nil {
		return nil, mapCycleErr(err)
	}
	return s.invoiceByID(ctx, sc.CenterID, cycleID, invoiceID)
}

// SetDueDate moves the due date of a cycle invoice that is not paid or
// void.
func (s *CycleService) SetDueDate(ctx context.Context, sc authctx.Scope, invoiceID uuid.UUID, req UpdateDueDateRequest) (*CycleInvoiceResponse, error) {
	if !sc.IsOwner {
		return nil, errCycleOwnerOnly()
	}
	due, err := parseDay("due_on", req.DueOn)
	if err != nil {
		return nil, err
	}
	if due == nil {
		return nil, errInvalidField("due_on", "is required")
	}
	var cycleID uuid.UUID
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		inv, cycle, err := s.repo.cycleInvoice(ctx, sc.CenterID, invoiceID, true)
		if err != nil {
			return err
		}
		if inv.Status == InvoicePaid || inv.Status == InvoiceVoid {
			return apperror.Conflict("a paid or void invoice keeps its due date")
		}
		cycleID = cycle.ID
		return s.repo.setInvoiceDueOn(ctx, inv, *due)
	})
	if err != nil {
		return nil, mapCycleErr(err)
	}
	return s.invoiceByID(ctx, sc.CenterID, cycleID, invoiceID)
}

// DiscardInvoice deletes a draft cycle invoice with its line; the student
// shows again among the cycle's students without an invoice.
func (s *CycleService) DiscardInvoice(ctx context.Context, sc authctx.Scope, invoiceID uuid.UUID) error {
	if !sc.IsOwner {
		return errCycleOwnerOnly()
	}
	return mapCycleErr(s.tx.WithinTx(ctx, func(ctx context.Context) error {
		inv, _, err := s.repo.cycleInvoice(ctx, sc.CenterID, invoiceID, true)
		if err != nil {
			return err
		}
		if inv.Status != InvoiceDraft {
			return ErrInvoiceNotDraft
		}
		return s.repo.deleteDraftInvoices(ctx, sc.CenterID, []uuid.UUID{inv.ID})
	}))
}

// DeleteCycle deletes the latest cycle of the active chain while every
// invoice of it is a draft; the drafts go with it and the number is free
// again. Deleting Đợt 1 ends the chain, returning its sessions to monthly
// billing, so it is refused while a closed month holds any of them.
func (s *CycleService) DeleteCycle(ctx context.Context, sc authctx.Scope, cycleID uuid.UUID) error {
	if !sc.IsOwner {
		return errCycleOwnerOnly()
	}
	return mapCycleErr(s.tx.WithinTx(ctx, func(ctx context.Context) error {
		probe, err := s.repo.getCycle(ctx, sc.CenterID, cycleID, "")
		if err != nil {
			return err
		}
		_, cycles, err := s.lockForChainWrite(ctx, sc.CenterID, probe.ClassID, nil)
		if err != nil {
			return err
		}
		var target *Cycle
		for i := range cycles {
			if cycles[i].ID == cycleID {
				target = &cycles[i]
			}
		}
		if target == nil {
			return ErrCycleNotFound
		}
		if target.CoverageUntil != nil {
			return errChainFrozen("the cycle belongs to a chain the class has left; it cannot be deleted")
		}
		active := activeCycles(cycles)
		if active[len(active)-1].ID != cycleID {
			return errNotDeletable("only the latest cycle of the class can be deleted")
		}
		invoices, err := s.repo.cycleInvoices(ctx, sc.CenterID, []uuid.UUID{cycleID}, true)
		if err != nil {
			return err
		}
		ids := make([]uuid.UUID, 0, len(invoices))
		for _, inv := range invoices {
			if inv.Status != InvoiceDraft {
				return errNotDeletable("the cycle has issued invoices; void them or keep the cycle")
			}
			ids = append(ids, inv.ID)
		}
		if len(active) == 1 {
			blocked, err := s.repo.closedMonthDates(ctx, sc.CenterID, target.ClassID, target.AnchorStart, false)
			if err != nil {
				return err
			}
			if len(blocked) > 0 {
				return errClosedMonth("closed monthly periods hold sessions of this cycle chain; they would never be billed",
					blocked, nil)
			}
		}
		if err := s.repo.deleteDraftInvoices(ctx, sc.CenterID, ids); err != nil {
			return err
		}
		return s.repo.softDeleteCycle(ctx, sc.CenterID, cycleID)
	}))
}
