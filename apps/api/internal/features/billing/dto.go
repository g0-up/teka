package billing

import (
	"sort"
	"time"

	"github.com/google/uuid"
)

// dateLayout is the wire form of every DATE field in this package.
const dateLayout = "2006-01-02"

// EnsurePeriodRequest opens (or fetches, if it already exists) a billing
// period for one calendar month. TeacherID is omitted to open the caller's
// own period; the center owner sets it to open one for a teacher awaiting
// activation, whose classes would otherwise stay unbilled until the invite
// is accepted.
type EnsurePeriodRequest struct {
	Year      int        `json:"year" binding:"required,min=2020,max=2100"`
	Month     int        `json:"month" binding:"required,min=1,max=12"`
	TeacherID *uuid.UUID `json:"teacher_id,omitempty"`
}

// PeriodResponse is the public billing_periods shape. TeacherID/TeacherName
// identify the period's owning teacher so a center-wide (oversight) listing
// can group by teacher; TeacherName is only populated by the read endpoints'
// joined rows and omitted elsewhere (e.g. the ensure-period response).
type PeriodResponse struct {
	ID          uuid.UUID  `json:"id"`
	TeacherID   uuid.UUID  `json:"teacher_id"`
	TeacherName string     `json:"teacher_name,omitempty"`
	Year        int16      `json:"year"`
	Month       int16      `json:"month"`
	PeriodStart string     `json:"period_start"`
	PeriodEnd   string     `json:"period_end"`
	Status      string     `json:"status"`
	ClosedAt    *time.Time `json:"closed_at"`
}

// FromPeriodModel maps one billing period onto its wire response.
func FromPeriodModel(p *Period) PeriodResponse {
	return PeriodResponse{
		ID:          p.ID,
		TeacherID:   p.TeacherID,
		Year:        p.Year,
		Month:       p.Month,
		PeriodStart: p.PeriodStart.Format(dateLayout),
		PeriodEnd:   p.PeriodEnd.Format(dateLayout),
		Status:      p.Status,
		ClosedAt:    p.ClosedAt,
	}
}

// FromPeriodRow maps one joined period-with-teacher row onto the wire
// response, teacher name included.
func FromPeriodRow(row *PeriodWithTeacher) PeriodResponse {
	out := FromPeriodModel(&row.Period)
	out.TeacherName = row.TeacherName
	return out
}

// FromPeriodRows maps a page of joined period-with-teacher rows onto their
// wire responses.
func FromPeriodRows(rows []PeriodWithTeacher) []PeriodResponse {
	out := make([]PeriodResponse, 0, len(rows))
	for i := range rows {
		out = append(out, FromPeriodRow(&rows[i]))
	}
	return out
}

// PreviewLine is one enrollment's charge line inside a PreviewInvoice.
// class_id and present_count come from the compute step's attendance tally,
// not the persisted invoice_lines row, which carries neither column.
type PreviewLine struct {
	EnrollmentID  uuid.UUID `json:"enrollment_id"`
	ClassID       uuid.UUID `json:"class_id"`
	ClassName     string    `json:"class_name"`
	BillableCount int       `json:"billable_count"`
	AbsentCount   int       `json:"absent_count"`
	PresentCount  int       `json:"present_count"`
	UnitPrice     int64     `json:"unit_price"`
	Amount        int64     `json:"amount"`
}

// PreviewInvoice is one student's computed fee for the period. InvoiceID is
// null until Draft has persisted it.
type PreviewInvoice struct {
	InvoiceID   *uuid.UUID    `json:"invoice_id"`
	StudentID   uuid.UUID     `json:"student_id"`
	ContactID   uuid.UUID     `json:"contact_id"`
	StudentName string        `json:"student_name"`
	ContactName string        `json:"contact_name"`
	Lines       []PreviewLine `json:"lines"`
	// OpeningBalance is deprecated and always 0: an earlier period's debt is
	// no longer copied into this one. Kept for one release so a browser tab
	// still running the previous web build keeps parsing the response.
	OpeningBalance  int64 `json:"opening_balance"`
	CurrentCharge   int64 `json:"current_charge"`
	AdjustmentTotal int64 `json:"adjustment_total"`
	TotalDue        int64 `json:"total_due"`
	// PriorOutstanding is what the student still owes on the same teacher's
	// earlier periods, computed live from those invoices (negative for a
	// credit). Display only: it is not part of TotalDue.
	PriorOutstanding int64 `json:"prior_outstanding"`
}

// PreviewTotals summarises a PreviewResponse across every student in it.
type PreviewTotals struct {
	StudentCount int `json:"student_count"`
	// TotalOpening is deprecated and always 0, like
	// PreviewInvoice.OpeningBalance.
	TotalOpening    int64 `json:"total_opening"`
	TotalCharge     int64 `json:"total_charge"`
	TotalAdjustment int64 `json:"total_adjustment"`
	TotalDue        int64 `json:"total_due"`
	// TotalPriorOutstanding is the earlier debt the period's statements and
	// reminders print, summed per family: every contact billed this period
	// (its debt or credit), plus every other contact whose earlier debt is
	// above zero. A family with no invoice this period and only a credit
	// gets no reminder, so its credit is listed in PriorOnly but not
	// counted here. Not part of TotalDue.
	TotalPriorOutstanding int64 `json:"total_prior_outstanding"`
}

// PriorOnlyStudent is earlier debt (or credit) on the same teacher's
// periods that no invoice row of this period shows: a student with no fee
// in this period — typically one who has left — or a student whose earlier
// invoices went to a contact other than this period's. ContactID and
// ContactName are that earlier contact, the one the period's reminder for
// this debt goes to. Listed beside the invoices so the review shows every
// debt the period's reminders will ask for; it is not an invoice and has
// nothing to adjust or close.
type PriorOnlyStudent struct {
	StudentID        uuid.UUID `json:"student_id"`
	ContactID        uuid.UUID `json:"contact_id"`
	StudentName      string    `json:"student_name"`
	ContactName      string    `json:"contact_name"`
	PriorOutstanding int64     `json:"prior_outstanding"`
}

// PreviewResponse is the chốt sổ review screen payload (R4): every student in
// the period with their per-class session counts, amounts, adjustments, and
// a grand total. GET /preview returns it unpersisted; POST /draft returns
// the same shape after writing it, with invoice_id populated. PriorOnly
// lists the earlier debt no invoice row shows; it is never null.
type PreviewResponse struct {
	Invoices  []PreviewInvoice   `json:"invoices"`
	PriorOnly []PriorOnlyStudent `json:"prior_only"`
	Totals    PreviewTotals      `json:"totals"`
}

// studentContact keys earlier debt by student and the contact it is
// addressed to.
type studentContact struct {
	student, contact uuid.UUID
}

// buildPreviewResponse renders one PeriodCompute as the wire response both
// Preview and Draft return, so the two endpoints never diverge on shape or
// rounding. invoiceIDByStudent is nil for Preview (invoice_id always null)
// and populated per student for Draft. Lines with zero billable_count and
// zero absent_count are omitted from the rendered list — they stay in the
// database (a zeroed line, never a deleted one) but add nothing a teacher
// needs to review.
func buildPreviewResponse(compute *PeriodCompute, invoiceIDByStudent map[uuid.UUID]uuid.UUID) *PreviewResponse {
	priorByPair := make(map[studentContact]PriorDebt, len(compute.PriorDebts))
	for _, debt := range compute.PriorDebts {
		priorByPair[studentContact{debt.StudentID, debt.ContactID}] = debt
	}
	invoices := make([]PreviewInvoice, 0, len(compute.Invoices))
	var totals PreviewTotals
	for _, ci := range compute.Invoices {
		lines := make([]PreviewLine, 0, len(ci.Lines))
		for _, l := range ci.Lines {
			if l.BillableCount == 0 && l.AbsentCount == 0 {
				continue
			}
			tally := compute.TalliesByEnrollment[l.EnrollmentID]
			lines = append(lines, PreviewLine{
				EnrollmentID:  l.EnrollmentID,
				ClassID:       tally.ClassID,
				ClassName:     l.ClassName,
				BillableCount: l.BillableCount,
				AbsentCount:   l.AbsentCount,
				PresentCount:  tally.PresentCount,
				UnitPrice:     l.UnitPrice,
				Amount:        l.Amount,
			})
		}

		prior := priorByPair[studentContact{ci.StudentID, ci.ContactID}].Amount
		var invoiceID *uuid.UUID
		if resolvedID, ok := invoiceIDByStudent[ci.StudentID]; ok {
			idCopy := resolvedID
			invoiceID = &idCopy
		}

		invoices = append(invoices, PreviewInvoice{
			InvoiceID:        invoiceID,
			StudentID:        ci.StudentID,
			ContactID:        ci.ContactID,
			StudentName:      ci.StudentName,
			ContactName:      ci.ContactName,
			Lines:            lines,
			CurrentCharge:    ci.CurrentCharge,
			AdjustmentTotal:  ci.AdjustmentTotal,
			TotalDue:         ci.TotalDue,
			PriorOutstanding: prior,
		})
		totals.StudentCount++
		totals.TotalCharge += ci.CurrentCharge
		totals.TotalAdjustment += ci.AdjustmentTotal
		totals.TotalDue += ci.TotalDue
	}

	sort.Slice(invoices, func(i, j int) bool {
		if invoices[i].StudentName != invoices[j].StudentName {
			return invoices[i].StudentName < invoices[j].StudentName
		}
		return invoices[i].StudentID.String() < invoices[j].StudentID.String()
	})

	billed := make(map[studentContact]struct{}, len(compute.Invoices))
	for _, ci := range compute.Invoices {
		billed[studentContact{ci.StudentID, ci.ContactID}] = struct{}{}
	}
	priorOnly := make([]PriorOnlyStudent, 0)
	for _, debt := range compute.PriorDebts {
		if _, ok := billed[studentContact{debt.StudentID, debt.ContactID}]; ok {
			continue
		}
		priorOnly = append(priorOnly, PriorOnlyStudent{
			StudentID:        debt.StudentID,
			ContactID:        debt.ContactID,
			StudentName:      debt.StudentName,
			ContactName:      debt.ContactName,
			PriorOutstanding: debt.Amount,
		})
	}
	sort.Slice(priorOnly, func(i, j int) bool {
		if priorOnly[i].StudentName != priorOnly[j].StudentName {
			return priorOnly[i].StudentName < priorOnly[j].StudentName
		}
		if priorOnly[i].StudentID != priorOnly[j].StudentID {
			return priorOnly[i].StudentID.String() < priorOnly[j].StudentID.String()
		}
		return priorOnly[i].ContactID.String() < priorOnly[j].ContactID.String()
	})

	totals.TotalPriorOutstanding = remindedPriorTotal(compute)
	return &PreviewResponse{Invoices: invoices, PriorOnly: priorOnly, Totals: totals}
}

// BlockingSessionsResponse is GET /billing-periods/{id}/blocking-sessions:
// the sessions that would refuse the period's close right now, the very
// list Close checks. Items is empty, never null, when nothing blocks.
type BlockingSessionsResponse struct {
	Items []UnconfirmedSession `json:"items"`
}

// UnconfirmedSession is one past-or-future session without confirmed
// attendance, as reported both in a 409 close-blocked response and in a
// successful close's future_unconfirmed_sessions warning.
type UnconfirmedSession struct {
	SessionID   uuid.UUID `json:"session_id"`
	ClassID     uuid.UUID `json:"class_id"`
	ClassName   string    `json:"class_name"`
	SessionDate string    `json:"session_date"`
	Status      string    `json:"status"`
}

// CloseWarnings holds non-blocking information a successful close still
// wants the teacher to see.
type CloseWarnings struct {
	// FutureUnconfirmedSessions are sessions dated after today but still
	// inside the period without confirmed attendance — closing early is
	// legal (Architecture), so these do not block, but attendance confirmed
	// on them later must flow through a phase 4 adjustment on the next
	// period rather than this one.
	FutureUnconfirmedSessions []UnconfirmedSession `json:"future_unconfirmed_sessions"`
}

// CloseResponse is POST /billing-periods/:id/close's success payload:
// closed period plus how many invoices landed in each terminal state and
// what they add up to.
type CloseResponse struct {
	Period      PeriodResponse `json:"period"`
	IssuedCount int64          `json:"issued_count"`
	VoidedCount int64          `json:"voided_count"`
	// TotalDue sums total_due across every non-void invoice this close
	// produced — the money now owed for the period.
	TotalDue int64         `json:"total_due"`
	Warnings CloseWarnings `json:"warnings"`
}

// VoidInvoiceRequest is POST /invoices/:id/void's body. Reason mirrors the
// non-blank discipline invoice_adjustments' CHECK enforces
// (docs/schema_design.sql:351) — not itself DB-enforced on invoices, but
// applied here by the same convention.
type VoidInvoiceRequest struct {
	Reason string `json:"reason" binding:"required,min=3,max=500"`
}

// InvoiceResponse is the public invoices shape returned by void. A fuller
// detail endpoint (with lines) is a later phase's concern; this is
// deliberately the bare row.
type InvoiceResponse struct {
	ID          uuid.UUID `json:"id"`
	PeriodID    uuid.UUID `json:"period_id"`
	StudentID   uuid.UUID `json:"student_id"`
	ContactID   uuid.UUID `json:"contact_id"`
	StudentName string    `json:"student_name"`
	ContactName string    `json:"contact_name"`
	// OpeningBalance is deprecated and always 0, like
	// PreviewInvoice.OpeningBalance.
	OpeningBalance  int64      `json:"opening_balance"`
	CurrentCharge   int64      `json:"current_charge"`
	AdjustmentTotal int64      `json:"adjustment_total"`
	TotalDue        int64      `json:"total_due"`
	PaidAmount      int64      `json:"paid_amount"`
	Status          string     `json:"status"`
	VoidReason      *string    `json:"void_reason"`
	VoidedAt        *time.Time `json:"voided_at"`
}

// FromInvoiceModel maps one invoice onto its wire response.
func FromInvoiceModel(inv *Invoice) InvoiceResponse {
	return InvoiceResponse{
		ID:              inv.ID,
		PeriodID:        inv.PeriodID,
		StudentID:       inv.StudentID,
		ContactID:       inv.ContactID,
		StudentName:     inv.StudentName,
		ContactName:     inv.ContactName,
		CurrentCharge:   inv.CurrentCharge,
		AdjustmentTotal: inv.AdjustmentTotal,
		TotalDue:        inv.TotalDue,
		PaidAmount:      inv.PaidAmount,
		Status:          inv.Status,
		VoidReason:      inv.VoidReason,
		VoidedAt:        inv.VoidedAt,
	}
}

// AdjustmentRequest is POST /invoices/:id/adjustments's body. The handler
// only decodes it; AddTypedAdjustment validates it once the invoice's
// period kind has settled who may post at all.
//
//   - kind omitted or "adjustment": a signed correction — amount (non-zero)
//     and reason (3–500 characters), exactly as before kinds existed.
//   - "other_charge": either catalog_item_id (the item's name is copied into
//     the row; unit_amount defaults to the item's price) or a free-form
//     reason as the charge's name (1–100 characters). quantity defaults to
//     1 (1–99), unit_amount must be positive, and amount, when sent, must
//     equal quantity × unit_amount.
//   - "discount": a positive amount taken off the bill, with a reason
//     (3–500 characters).
type AdjustmentRequest struct {
	Kind          string     `json:"kind,omitempty" enums:"adjustment,other_charge,discount"`
	Amount        int64      `json:"amount"`
	Reason        string     `json:"reason"`
	CatalogItemID *uuid.UUID `json:"catalog_item_id,omitempty"`
	Quantity      *int       `json:"quantity,omitempty"`
	UnitAmount    *int64     `json:"unit_amount,omitempty"`
}

// plainAdjustmentInput is the untyped adjustment's contract, validated with
// the same binding rules — and so the same field messages — the endpoint
// answered with before adjustment kinds existed.
type plainAdjustmentInput struct {
	Amount int64  `json:"amount" binding:"required"`
	Reason string `json:"reason" binding:"required,min=3,max=500"`
}

// AdjustmentResponse is one invoice_adjustments row. Amount is signed as it
// counts toward the invoice: a discount or a reversal of a charge is
// negative. ReversesAdjustmentID is set on the row that cancels another on
// an issued invoice.
type AdjustmentResponse struct {
	ID                   uuid.UUID  `json:"id"`
	InvoiceID            uuid.UUID  `json:"invoice_id"`
	Kind                 string     `json:"kind" enums:"adjustment,other_charge,discount,refund"`
	Amount               int64      `json:"amount"`
	Reason               string     `json:"reason"`
	CatalogItemID        *uuid.UUID `json:"catalog_item_id"`
	Quantity             *int       `json:"quantity"`
	UnitAmount           *int64     `json:"unit_amount"`
	SourceSessionID      *uuid.UUID `json:"source_session_id"`
	ReversesAdjustmentID *uuid.UUID `json:"reverses_adjustment_id"`
	CreatedAt            time.Time  `json:"created_at"`
}

// FromAdjustmentModel maps one invoice_adjustments row onto its wire
// response.
func FromAdjustmentModel(adj *InvoiceAdjustment) AdjustmentResponse {
	kind := adj.Kind
	if kind == "" {
		kind = AdjustmentPlain
	}
	return AdjustmentResponse{
		ID:                   adj.ID,
		InvoiceID:            adj.InvoiceID,
		Kind:                 kind,
		Amount:               adj.Amount,
		Reason:               adj.Reason,
		CatalogItemID:        adj.CatalogItemID,
		Quantity:             adj.Quantity,
		UnitAmount:           adj.UnitAmount,
		SourceSessionID:      adj.SourceSessionID,
		ReversesAdjustmentID: adj.ReversesAdjustmentID,
		CreatedAt:            adj.CreatedAt,
	}
}

// Values of RemoveAdjustmentResponse.Mode.
const (
	RemoveModeDeleted  = "deleted"
	RemoveModeReversed = "reversed"
)

// RemoveAdjustmentResponse answers DELETE /invoices/:id/adjustments/:adjustmentId.
// Mode "deleted": the invoice was a draft and the row is gone. Mode
// "reversed": the invoice was issued, so Reversal is the opposite-sign row
// now cancelling it. Invoice carries the recomputed totals either way.
type RemoveAdjustmentResponse struct {
	Mode     string              `json:"mode" enums:"deleted,reversed"`
	Reversal *AdjustmentResponse `json:"reversal,omitempty"`
	Invoice  InvoiceResponse     `json:"invoice"`
}

// AdjustmentLimitDetails is the 409 ADJUSTMENT_EXCEEDS_TOTAL payload: the
// largest decrease the invoice can still take — down to zero on a draft,
// down to what has been paid once issued.
type AdjustmentLimitDetails struct {
	MaxDecrease int64 `json:"max_decrease"`
}

// AdjustmentNotRemovableDetails is the 409 ADJUSTMENT_NOT_REMOVABLE
// payload. Reason is "refund" (the refund flow owns it), "reversal" (the
// row already cancels another), "attendance" (attendance reconciliation
// owns it) or "already_reversed".
type AdjustmentNotRemovableDetails struct {
	Reason string `json:"reason" enums:"refund,reversal,attendance,already_reversed"`
}

// FromAdjustmentModels maps an invoice's adjustment audit trail onto its
// wire response.
func FromAdjustmentModels(rows []InvoiceAdjustment) []AdjustmentResponse {
	out := make([]AdjustmentResponse, 0, len(rows))
	for i := range rows {
		out = append(out, FromAdjustmentModel(&rows[i]))
	}
	return out
}

// ReconciliationEntry is one student's carried adjustment inside a
// ReconciliationResponse.
type ReconciliationEntry struct {
	StudentID uuid.UUID `json:"student_id"`
	PeriodID  uuid.UUID `json:"period_id"`
	InvoiceID uuid.UUID `json:"invoice_id"`
	Amount    int64     `json:"amount"`
}

// ReconciliationResponse is what a post-close reconciliation produced: zero
// or more carried adjustments. Reserved for a future endpoint that exposes a
// reconciliation result directly; today it is surfaced only indirectly, via
// attendance.Response's warning field when the automatic reconciliation
// attempt inside Confirm fails.
type ReconciliationResponse struct {
	Adjustments []ReconciliationEntry `json:"adjustments"`
}

// remindedPriorTotal sums the earlier debt the period's reminders print:
// per contact, then over the contacts a reminder goes to — every contact
// billed this period, plus any other contact whose earlier debt is above
// zero. It mirrors how statements pick their send targets, so the review's
// figure equals the sum of "Nợ kỳ trước" (less "Đang dư") across the
// messages. An invoice with no charge and no adjustment does not bill its
// contact: closing the period voids it (VoidInvoices), and statements skip
// void invoices.
func remindedPriorTotal(compute *PeriodCompute) int64 {
	byContact := make(map[uuid.UUID]int64, len(compute.PriorDebts))
	for _, debt := range compute.PriorDebts {
		byContact[debt.ContactID] += debt.Amount
	}
	billed := make(map[uuid.UUID]struct{}, len(compute.Invoices))
	for _, ci := range compute.Invoices {
		if ci.CurrentCharge != 0 || ci.AdjustmentTotal != 0 {
			billed[ci.ContactID] = struct{}{}
		}
	}
	var total int64
	for contactID, amount := range byContact {
		if _, ok := billed[contactID]; ok || amount > 0 {
			total += amount
		}
	}
	return total
}
