package billing

import (
	"time"

	"github.com/google/uuid"
)

// OpenCycleRequest is the body of POST /classes/{id}/cycles. FirstSession is
// required for the first cycle of a chain and refused for a next cycle,
// whose start is derived. SessionCount defaults to the class's config;
// DueOn defaults to the first session plus the class's due days. CycleNo
// is required: the number the caller expects to open, read from the draft's
// cycle_no. A mismatch is 409, so a repeated submit never opens a second
// cycle.
type OpenCycleRequest struct {
	FirstSession  string   `json:"first_session" binding:"omitempty,datetime=2006-01-02"`
	EnrollmentIDs []string `json:"enrollment_ids" binding:"required,min=1,max=500"`
	SessionCount  *int     `json:"session_count" binding:"omitempty,min=1,max=60"`
	DueOn         string   `json:"due_on" binding:"omitempty,datetime=2006-01-02"`
	CycleNo       *int     `json:"cycle_no" binding:"required,min=1"`
}

// CycleDraftQuery holds GET /classes/{id}/cycles/draft's inputs.
type CycleDraftQuery struct {
	FirstSession string `form:"first_session" binding:"omitempty,datetime=2006-01-02"`
	SessionCount *int   `form:"session_count" binding:"omitempty,min=1,max=60"`
}

// CycleSessionsQuery bounds GET /classes/{id}/cycle-sessions.
type CycleSessionsQuery struct {
	From string `form:"from" binding:"required,datetime=2006-01-02"`
	To   string `form:"to" binding:"required,datetime=2006-01-02"`
}

// CreateCycleInvoiceRequest is the body of POST /billing-cycles/{id}/invoices.
type CreateCycleInvoiceRequest struct {
	EnrollmentID string `json:"enrollment_id" binding:"required,uuid"`
}

// UpdateDueDateRequest is the body of PATCH /invoices/{id}/due-date.
type UpdateDueDateRequest struct {
	DueOn string `json:"due_on" binding:"required,datetime=2006-01-02"`
}

// SwitchPreviewQuery holds GET /classes/{id}/tuition/switch-preview's
// optional price: the class price the switch would save, defaulting to the
// stored one.
type SwitchPreviewQuery struct {
	DefaultUnitPrice *int64 `form:"default_unit_price" binding:"omitempty,min=0"`
}

// CycleTuitionConfig is the class's tuition setting as the cycle reads show
// it.
type CycleTuitionConfig struct {
	Model        string `json:"model" enums:"per_session,cycle"`
	SessionCount *int   `json:"session_count"`
	DueDays      *int   `json:"due_days"`
	RemindAt     *int   `json:"remind_at"`
	UnitPrice    int64  `json:"unit_price"`
}

// CycleInvoiceStats counts a cycle's invoices by status and sums the money
// of the issued ones (issued, partially paid, paid): drafts owe nothing yet
// and void ones nothing at all. DraftTotal is what the drafts would bill.
type CycleInvoiceStats struct {
	Count          int   `json:"count"`
	Draft          int   `json:"draft"`
	Issued         int   `json:"issued"`
	PartiallyPaid  int   `json:"partially_paid"`
	Paid           int   `json:"paid"`
	Void           int   `json:"void"`
	TotalDue       int64 `json:"total_due"`
	TotalPaid      int64 `json:"total_paid"`
	TotalRemaining int64 `json:"total_remaining"`
	DraftTotal     int64 `json:"draft_total"`
}

// CycleSummary is one cycle of a class. First and Last are the live
// projection for the active chain (Last is null while the timetable has
// fewer counted sessions than the cycle needs) and the stored snapshot once
// the chain is frozen. Running is true from the first session until the
// last has passed; EndingSoon offers the next cycle; CanDelete tells
// whether DELETE /billing-cycles/{id} would succeed.
type CycleSummary struct {
	ID            uuid.UUID         `json:"id"`
	ClassID       uuid.UUID         `json:"class_id"`
	No            int               `json:"no"`
	SessionCount  int               `json:"session_count"`
	UnitPrice     int64             `json:"unit_price"`
	AnchorStart   string            `json:"anchor_start"`
	First         *string           `json:"first"`
	Last          *string           `json:"last"`
	Passed        int               `json:"passed"`
	Remaining     int               `json:"remaining"`
	DueOn         string            `json:"due_on"`
	Running       bool              `json:"running"`
	EndingSoon    bool              `json:"ending_soon"`
	CanDelete     bool              `json:"can_delete"`
	Frozen        bool              `json:"frozen"`
	CoverageUntil *string           `json:"coverage_until"`
	Invoices      CycleInvoiceStats `json:"invoices"`
}

// ClassCyclesResponse is GET /classes/{id}/cycles. Step is the class's
// place in the five-step flow: 1 configure (per-session class), 2 open
// Đợt 1 (no active chain), 3 compose and issue (latest cycle has a draft or
// no invoice), 4 collect, 5 open the next cycle (latest cycle ending soon).
// ModelLocked is true while the latest cycle has not passed all its
// sessions: PUT /classes/{id}/tuition refuses a model change then.
type ClassCyclesResponse struct {
	ClassID     uuid.UUID          `json:"class_id"`
	Tuition     CycleTuitionConfig `json:"tuition"`
	Step        int                `json:"step" enums:"1,2,3,4,5"`
	ModelLocked bool               `json:"model_locked"`
	Cycles      []CycleSummary     `json:"cycles"`
}

// CycleTrackEntry is one date of a cycle's session track. Position is the
// rank of a counted session in the cycle, 0 for a cancelled date;
// SessionID is null for a projected date with no stored session.
type CycleTrackEntry struct {
	Date         string     `json:"date"`
	Position     int        `json:"position"`
	Status       string     `json:"status" enums:"planned,held,cancelled"`
	Counted      bool       `json:"counted"`
	OffSchedule  bool       `json:"off_schedule"`
	CancelReason *string    `json:"cancel_reason"`
	SessionID    *uuid.UUID `json:"session_id"`
}

// CycleInvoiceResponse is one invoice of a cycle with its single line.
// Quantity is the line's frozen session count.
type CycleInvoiceResponse struct {
	ID              uuid.UUID  `json:"id"`
	CycleID         uuid.UUID  `json:"cycle_id"`
	EnrollmentID    *uuid.UUID `json:"enrollment_id"`
	StudentID       uuid.UUID  `json:"student_id"`
	ContactID       uuid.UUID  `json:"contact_id"`
	StudentName     string     `json:"student_name"`
	ContactName     string     `json:"contact_name"`
	Status          string     `json:"status" enums:"draft,issued,partially_paid,paid,void"`
	Quantity        int        `json:"quantity"`
	UnitPrice       int64      `json:"unit_price"`
	CurrentCharge   int64      `json:"current_charge"`
	AdjustmentTotal int64      `json:"adjustment_total"`
	TotalDue        int64      `json:"total_due"`
	PaidAmount      int64      `json:"paid_amount"`
	DueOn           *string    `json:"due_on"`
	CreatedAt       time.Time  `json:"created_at"`
}

// CycleCandidate is an enrollment of the class that a cycle could bill:
// Quantity is N minus the cycle's counted sessions before the student's
// start, and DueOn the date its invoice would fall due.
// InPreviousCycle marks a student invoiced by the cycle before, the next
// cycle's default selection.
type CycleCandidate struct {
	EnrollmentID    uuid.UUID `json:"enrollment_id"`
	StudentID       uuid.UUID `json:"student_id"`
	StudentName     string    `json:"student_name"`
	StartedOn       string    `json:"started_on"`
	EndedOn         *string   `json:"ended_on"`
	Quantity        int       `json:"quantity"`
	Amount          int64     `json:"amount"`
	DueOn           string    `json:"due_on"`
	InPreviousCycle bool      `json:"in_previous_cycle"`
}

// CycleDetailResponse is GET /billing-cycles/{id}. Totals follow
// CycleSummary.Invoices; WithoutInvoice lists the class's enrollments that
// the cycle could still bill.
type CycleDetailResponse struct {
	Cycle          CycleSummary           `json:"cycle"`
	ClassName      string                 `json:"class_name"`
	Track          []CycleTrackEntry      `json:"track"`
	Invoices       []CycleInvoiceResponse `json:"invoices"`
	WithoutInvoice []CycleCandidate       `json:"without_invoice"`
}

// CycleSessionResponse is one projected date of a class with its place in
// a cycle chain, if any. The cycle fields are null for a date outside every
// chain. It carries no money.
type CycleSessionResponse struct {
	Date         string     `json:"date"`
	CycleNo      *int       `json:"cycle_no"`
	Position     *int       `json:"position"`
	SessionCount *int       `json:"session_count"`
	Status       string     `json:"status" enums:"planned,held,cancelled"`
	OffSchedule  bool       `json:"off_schedule"`
	CancelReason *string    `json:"cancel_reason"`
	SessionID    *uuid.UUID `json:"session_id"`
}

// CycleDraftResponse is what POST /classes/{id}/cycles would create now.
// Kind is "first" for the first cycle of a chain and "next" otherwise.
// Status is "schedule_too_short" when the timetable has fewer counted
// sessions than the cycle needs (ProjectedEnd is then null) and
// "closed_month" when a closed monthly period blocks the first session
// (BlockingDates and FirstAllowed explain it), and "successor_exists" when
// the latest cycle has not started yet, so no further cycle may open.
type CycleDraftResponse struct {
	Kind              string           `json:"kind" enums:"first,next"`
	CycleNo           int              `json:"cycle_no"`
	Status            string           `json:"status" enums:"ok,schedule_too_short,closed_month,successor_exists"`
	FirstSession      *string          `json:"first_session"`
	ProjectedEnd      *string          `json:"projected_end"`
	SessionCount      int              `json:"session_count"`
	AvailableSessions int              `json:"available_sessions"`
	UnitPrice         int64            `json:"unit_price"`
	DueOn             *string          `json:"due_on"`
	BlockingDates     []string         `json:"blocking_dates"`
	FirstAllowed      *string          `json:"first_allowed"`
	Students          []CycleCandidate `json:"students"`
}

// PriceMismatch is an active enrollment whose unit price differs from the
// class price.
type PriceMismatch struct {
	EnrollmentID uuid.UUID `json:"enrollment_id"`
	StudentID    uuid.UUID `json:"student_id"`
	StudentName  string    `json:"student_name"`
	UnitPrice    int64     `json:"unit_price"`
}

// SwitchPreviewResponse is GET /classes/{id}/tuition/switch-preview.
// Allowed is false while a cycle runs (RunningCycleNo) or while closed
// monthly periods hold sessions after CoverageUntil (BlockingDates).
// CoverageUntil is the last session of the chain's last cycle, after which
// sessions are billed monthly again; null when the class has no active
// chain. PriceMismatches, when not empty, makes enrollment_price_mode
// required on the switch.
type SwitchPreviewResponse struct {
	Allowed          bool            `json:"allowed"`
	CoverageUntil    *string         `json:"coverage_until"`
	RunningCycleNo   *int            `json:"running_cycle_no"`
	BlockingDates    []string        `json:"blocking_dates"`
	ClassUnitPrice   int64           `json:"class_unit_price"`
	PriceMismatches  []PriceMismatch `json:"price_mismatches"`
	PriceModeOptions []string        `json:"price_mode_options" enums:"apply_class_price,keep"`
}

// ClosedMonthDetails is the error.details of a 409 CYCLE_CLOSED_MONTH: the
// session dates closed monthly periods already hold and, when opening, the
// first session a chain may start on.
type ClosedMonthDetails struct {
	Dates        []string `json:"dates"`
	FirstAllowed *string  `json:"first_allowed,omitempty"`
}

// PriceMismatchDetails is the error.details of a 422 asking for
// enrollment_price_mode.
type PriceMismatchDetails struct {
	Enrollments []PriceMismatch `json:"enrollments"`
}

func formatDates(dates []time.Time) []string {
	out := make([]string, len(dates))
	for i, d := range dates {
		out[i] = d.Format(dateLayout)
	}
	return out
}

func formatDatePtr(d *time.Time) *string {
	if d == nil {
		return nil
	}
	s := d.Format(dateLayout)
	return &s
}
