package billing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
)

// InvoicePeriodInfo names what an invoice bills. Year and Month are set on
// a teacher month; CycleNo, ClassID and ClassName on a class cycle. Label is
// the Vietnamese display name: "Tháng M/YYYY" or "Đợt N".
type InvoicePeriodInfo struct {
	ID          uuid.UUID  `json:"id"`
	Kind        string     `json:"kind" enums:"teacher_month,class_cycle"`
	Label       string     `json:"label"`
	Year        *int       `json:"year"`
	Month       *int       `json:"month"`
	CycleNo     *int       `json:"cycle_no"`
	ClassID     *uuid.UUID `json:"class_id"`
	ClassName   *string    `json:"class_name"`
	PeriodStart string     `json:"period_start" format:"date"`
	PeriodEnd   string     `json:"period_end" format:"date"`
}

// InvoiceDetailLine is one tuition line: Amount = BillableCount × UnitPrice.
type InvoiceDetailLine struct {
	ID            uuid.UUID `json:"id"`
	EnrollmentID  uuid.UUID `json:"enrollment_id"`
	ClassName     string    `json:"class_name"`
	BillableCount int       `json:"billable_count"`
	AbsentCount   int       `json:"absent_count"`
	UnitPrice     int64     `json:"unit_price"`
	Amount        int64     `json:"amount"`
}

// InvoiceDetailAdjustment is one adjustment row with its state on the
// invoice: Reversed when a later row cancels it, Removable when the caller
// may take it off now through DELETE /invoices/:id/adjustments/:adjustmentId.
type InvoiceDetailAdjustment struct {
	AdjustmentResponse
	Reversed  bool `json:"reversed"`
	Removable bool `json:"removable"`
}

// InvoiceAdjustmentGroups lists an invoice's live adjustment rows by kind,
// oldest first. A reversal sits in its original's group.
type InvoiceAdjustmentGroups struct {
	OtherCharges []InvoiceDetailAdjustment `json:"other_charge"`
	Discounts    []InvoiceDetailAdjustment `json:"discount"`
	Adjustments  []InvoiceDetailAdjustment `json:"adjustment"`
	Refunds      []InvoiceDetailAdjustment `json:"refund"`
}

// InvoiceDetailTotals breaks the bill down. Tuition is current_charge; each
// kind total is the signed sum of its group (a discount total is negative);
// AdjustmentTotal is their sum and TotalDue = Tuition + AdjustmentTotal.
// Outstanding is TotalDue − Paid, never below zero, and zero on a void
// invoice.
type InvoiceDetailTotals struct {
	Tuition         int64 `json:"tuition"`
	OtherCharges    int64 `json:"other_charges"`
	Discounts       int64 `json:"discounts"`
	Adjustments     int64 `json:"adjustments"`
	Refunds         int64 `json:"refunds"`
	AdjustmentTotal int64 `json:"adjustment_total"`
	TotalDue        int64 `json:"total_due"`
	Paid            int64 `json:"paid"`
	Outstanding     int64 `json:"outstanding"`
}

// InvoiceDetailResponse is GET /invoices/:id. CanEdit: the caller may add or
// remove adjustments now. CanIssue and CanDiscard concern a class cycle's
// draft only, and are the owner's: issuing also needs DueOn.
type InvoiceDetailResponse struct {
	ID          uuid.UUID               `json:"id"`
	TeacherID   uuid.UUID               `json:"teacher_id"`
	StudentID   uuid.UUID               `json:"student_id"`
	StudentName string                  `json:"student_name"`
	ContactID   uuid.UUID               `json:"contact_id"`
	ContactName string                  `json:"contact_name"`
	Period      InvoicePeriodInfo       `json:"period"`
	Status      string                  `json:"status" enums:"draft,issued,partially_paid,paid,void"`
	DueOn       *string                 `json:"due_on" format:"date"`
	VoidReason  *string                 `json:"void_reason"`
	VoidedAt    *time.Time              `json:"voided_at"`
	Lines       []InvoiceDetailLine     `json:"lines"`
	Adjustments InvoiceAdjustmentGroups `json:"adjustments"`
	Totals      InvoiceDetailTotals     `json:"totals"`
	CanEdit     bool                    `json:"can_edit"`
	CanIssue    bool                    `json:"can_issue"`
	CanDiscard  bool                    `json:"can_discard"`
	// NoticeState tells whether the parent was told this cycle's current
	// figures; null on a teacher month. See NoticeState* for the values.
	NoticeState *string `json:"notice_state" enums:"not_sent,sent,changed_after_send"`
	// Refunds are the refunds of a class cycle's invoice, cancelled ones
	// included, oldest first; always empty on a teacher month.
	Refunds   []RefundResponse `json:"refunds"`
	CreatedAt time.Time        `json:"created_at"`
	UpdatedAt time.Time        `json:"updated_at"`
}

// InvoiceDetail returns one invoice with everything its page shows. A class
// cycle's invoice is readable by the owner and billing.view_all holders; a
// teacher month's through the usual invoice read scope. Anything else is
// 404, indistinguishable from a missing invoice.
func (s *Service) InvoiceDetail(ctx context.Context, sc authctx.Scope, invoiceID uuid.UUID) (*InvoiceDetailResponse, error) {
	target, err := s.readableInvoice(ctx, sc, invoiceID)
	if err != nil {
		return nil, err
	}
	_, lines, err := s.repo.GetInvoiceWithLines(ctx, sc.AnchorTo(target.TeacherID), invoiceID)
	if err != nil {
		return nil, mapAdjustmentErr(err)
	}
	adjs, err := s.repo.ListAdjustments(ctx, sc, invoiceID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	out := buildInvoiceDetail(target, lines, adjs, invoiceEditable(sc, target))
	if target.IsCycle() {
		state, err := s.cycleNoticeState(ctx, sc, target)
		if err != nil {
			return nil, err
		}
		out.NoticeState = &state
		refunds, err := s.repo.InvoiceRefunds(ctx, sc.CenterID, invoiceID)
		if err != nil {
			return nil, apperror.Internal(err)
		}
		for _, r := range refunds {
			out.Refunds = append(out.Refunds, refundResponse(r, &target.Invoice, sc.IsOwner))
		}
	}
	return out, nil
}

// Notice states of a cycle invoice.
const (
	// NoticeStateNotSent: no cycle notice reached the parent yet, or the
	// invoice is still a draft.
	NoticeStateNotSent = "not_sent"
	// NoticeStateSent: the latest delivered notice printed the contact's
	// current total and due date.
	NoticeStateSent = "sent"
	// NoticeStateChangedAfterSend: the total or due date moved after the
	// latest delivered notice; an updated notice is due.
	NoticeStateChangedAfterSend = "changed_after_send"
)

// CycleNoticeFigures is the latest delivered cycle notice's printed figures
// next to the contact's current ones. A notice prints one grand total per
// contact (siblings included) and the earliest due date, so the current side
// sums the contact's billed invoices of the cycle the same way.
type CycleNoticeFigures struct {
	Sent             bool
	RenderedTotalDue int64
	RenderedDueOn    *time.Time
	CurrentTotalDue  int64
	CurrentDueOn     *time.Time
}

// State compares by value, not by timestamp: adding and then removing the
// same charge leaves a delivered notice current.
func (f CycleNoticeFigures) State() string {
	if !f.Sent {
		return NoticeStateNotSent
	}
	if f.RenderedTotalDue == f.CurrentTotalDue && sameDate(f.RenderedDueOn, f.CurrentDueOn) {
		return NoticeStateSent
	}
	return NoticeStateChangedAfterSend
}

func sameDate(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Format(time.DateOnly) == b.Format(time.DateOnly)
}

func (s *Service) cycleNoticeState(ctx context.Context, sc authctx.Scope, t *InvoiceTarget) (string, error) {
	if t.Status == InvoiceDraft {
		return NoticeStateNotSent, nil
	}
	figures, err := s.repo.CycleNoticeFigures(ctx, sc, t.PeriodID, t.ContactID)
	if err != nil {
		return "", apperror.Internal(err)
	}
	return figures.State(), nil
}

// billedCycleStatuses are the invoice statuses a cycle notice prints.
var billedCycleStatuses = []string{InvoiceIssued, InvoicePartiallyPaid, InvoicePaid}

func (r *gormRepository) CycleNoticeFigures(ctx context.Context, sc authctx.Scope, periodID, contactID uuid.UUID) (*CycleNoticeFigures, error) {
	key := NoticeKey{PeriodID: periodID, ContactID: contactID}
	figures, err := LoadCycleNoticeFigures(database.FromContext(ctx, r.db), sc.CenterID, []NoticeKey{key})
	if err != nil {
		return nil, err
	}
	out := figures[key]
	return &out, nil
}

// NoticeKey is one contact's notice of one cycle: a cycle notice is sent per
// contact, siblings included.
type NoticeKey struct {
	PeriodID  uuid.UUID
	ContactID uuid.UUID
}

// LoadCycleNoticeFigures reads the figures behind the notice state of each
// (cycle, contact) of the center in keys. A key with no billed invoice and
// no delivered notice reads as the zero figures (not sent).
func LoadCycleNoticeFigures(db *gorm.DB, centerID uuid.UUID, keys []NoticeKey) (map[NoticeKey]CycleNoticeFigures, error) {
	out := make(map[NoticeKey]CycleNoticeFigures, len(keys))
	if len(keys) == 0 {
		return out, nil
	}
	periodIDs := make([]uuid.UUID, 0, len(keys))
	contactIDs := make([]uuid.UUID, 0, len(keys))
	for _, k := range keys {
		periodIDs = append(periodIDs, k.PeriodID)
		contactIDs = append(contactIDs, k.ContactID)
	}
	// Only a row the sender reported as sent or delivered counts: a queued
	// or failed notice never reached the parent. Rows rendered before the
	// figures were stored carry none and cannot be compared. The IN pair
	// reads a superset of keys; rows outside keys are dropped below.
	var last []struct {
		PeriodID         uuid.UUID
		ContactID        uuid.UUID
		RenderedTotalDue int64
		RenderedDueOn    *time.Time
	}
	err := db.Raw(`SELECT DISTINCT ON (s.period_id, s.contact_id)
		       s.period_id, s.contact_id, n.rendered_total_due, n.rendered_due_on
		FROM notifications n
		JOIN statements s ON s.id = n.statement_id AND s.center_id = n.center_id
		WHERE n.center_id = ? AND s.period_id IN ? AND s.contact_id IN ?
		  AND s.class_id IS NOT NULL
		  AND n.status IN ('sent', 'delivered')
		  AND n.rendered_total_due IS NOT NULL
		ORDER BY s.period_id, s.contact_id, n.sent_at DESC NULLS LAST, n.created_at DESC, n.id DESC`,
		centerID, periodIDs, contactIDs).Scan(&last).Error
	if err != nil {
		return nil, err
	}
	var current []struct {
		PeriodID  uuid.UUID
		ContactID uuid.UUID
		TotalDue  int64
		DueOn     *time.Time
	}
	err = db.Raw(`SELECT period_id, contact_id, COALESCE(SUM(total_due), 0) AS total_due, MIN(due_on) AS due_on
		FROM invoices
		WHERE center_id = ? AND period_id IN ? AND contact_id IN ? AND status IN ?
		GROUP BY period_id, contact_id`,
		centerID, periodIDs, contactIDs, billedCycleStatuses).Scan(&current).Error
	if err != nil {
		return nil, err
	}
	wanted := make(map[NoticeKey]bool, len(keys))
	for _, k := range keys {
		wanted[k] = true
		out[k] = CycleNoticeFigures{}
	}
	for _, c := range current {
		k := NoticeKey{PeriodID: c.PeriodID, ContactID: c.ContactID}
		if !wanted[k] {
			continue
		}
		f := out[k]
		f.CurrentTotalDue, f.CurrentDueOn = c.TotalDue, c.DueOn
		out[k] = f
	}
	for _, l := range last {
		k := NoticeKey{PeriodID: l.PeriodID, ContactID: l.ContactID}
		if !wanted[k] {
			continue
		}
		f := out[k]
		f.Sent, f.RenderedTotalDue, f.RenderedDueOn = true, l.RenderedTotalDue, l.RenderedDueOn
		out[k] = f
	}
	return out, nil
}

// InvoicePaymentsReadable reports whether sc may read the payments of
// invoiceID — the same gate as InvoiceDetail. nil when readable, a 404
// AppError otherwise. Satisfies payments.InvoiceAccess.
func (s *Service) InvoicePaymentsReadable(ctx context.Context, sc authctx.Scope, invoiceID uuid.UUID) error {
	_, err := s.readableInvoice(ctx, sc, invoiceID)
	return err
}

// readableInvoice loads the invoice with its period if sc may read its
// money, else 404.
func (s *Service) readableInvoice(ctx context.Context, sc authctx.Scope, invoiceID uuid.UUID) (*InvoiceTarget, error) {
	target, err := s.repo.InvoiceTarget(ctx, sc, invoiceID)
	if errors.Is(err, ErrInvoiceNotFound) {
		return nil, apperror.NotFound("invoice")
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	if target.IsCycle() {
		if !CycleMoneyReadable(sc) {
			return nil, apperror.NotFound("invoice")
		}
		return target, nil
	}
	if _, err := s.repo.GetInvoice(ctx, sc, invoiceID); err != nil {
		if errors.Is(err, ErrInvoiceNotFound) {
			return nil, apperror.NotFound("invoice")
		}
		return nil, apperror.Internal(err)
	}
	return target, nil
}

// invoiceEditable mirrors the adjustment gates: a cycle invoice is the
// owner's, a teacher-month invoice its teacher's or a center-wide writer's,
// given billing.adjust_invoice — and neither takes changes once void or
// fully paid.
func invoiceEditable(sc authctx.Scope, t *InvoiceTarget) bool {
	if t.Status == InvoiceVoid || t.Status == InvoicePaid {
		return false
	}
	if t.IsCycle() {
		return sc.IsOwner
	}
	return sc.Has(authctx.PermBillingAdjustInvoice) && (sc.WriteWide() || t.TeacherID == sc.TeacherID)
}

func buildInvoiceDetail(t *InvoiceTarget, lines []InvoiceLine, adjs []InvoiceAdjustment, canEdit bool) *InvoiceDetailResponse {
	cycleDraftOwner := t.IsCycle() && canEdit && t.Status == InvoiceDraft
	out := &InvoiceDetailResponse{
		ID:          t.ID,
		TeacherID:   t.TeacherID,
		StudentID:   t.StudentID,
		StudentName: t.StudentName,
		ContactID:   t.ContactID,
		ContactName: t.ContactName,
		Period:      periodInfo(t),
		Status:      t.Status,
		DueOn:       formatDatePtr(t.DueOn),
		VoidReason:  t.VoidReason,
		VoidedAt:    t.VoidedAt,
		Lines:       make([]InvoiceDetailLine, 0, len(lines)),
		Adjustments: InvoiceAdjustmentGroups{
			OtherCharges: []InvoiceDetailAdjustment{},
			Discounts:    []InvoiceDetailAdjustment{},
			Adjustments:  []InvoiceDetailAdjustment{},
			Refunds:      []InvoiceDetailAdjustment{},
		},
		CanEdit:    canEdit,
		CanIssue:   cycleDraftOwner && t.DueOn != nil,
		CanDiscard: cycleDraftOwner,
		Refunds:    []RefundResponse{},
		CreatedAt:  t.CreatedAt,
		UpdatedAt:  t.UpdatedAt,
	}
	for _, l := range lines {
		out.Lines = append(out.Lines, InvoiceDetailLine{
			ID:            l.ID,
			EnrollmentID:  l.EnrollmentID,
			ClassName:     l.ClassName,
			BillableCount: l.BillableCount,
			AbsentCount:   l.AbsentCount,
			UnitPrice:     l.UnitPrice,
			Amount:        l.Amount,
		})
	}

	reversed := make(map[uuid.UUID]bool)
	for _, a := range adjs {
		if a.ReversesAdjustmentID != nil {
			reversed[*a.ReversesAdjustmentID] = true
		}
	}
	totals := InvoiceDetailTotals{Tuition: t.CurrentCharge}
	for i := range adjs {
		a := &adjs[i]
		row := InvoiceDetailAdjustment{
			AdjustmentResponse: FromAdjustmentModel(a),
			Reversed:           reversed[a.ID],
			Removable:          canEdit && !reversed[a.ID] && notRemovableReason(a) == "",
		}
		switch row.Kind {
		case AdjustmentOtherCharge:
			out.Adjustments.OtherCharges = append(out.Adjustments.OtherCharges, row)
			totals.OtherCharges += a.Amount
		case AdjustmentDiscount:
			out.Adjustments.Discounts = append(out.Adjustments.Discounts, row)
			totals.Discounts += a.Amount
		case AdjustmentRefund:
			out.Adjustments.Refunds = append(out.Adjustments.Refunds, row)
			totals.Refunds += a.Amount
		default:
			out.Adjustments.Adjustments = append(out.Adjustments.Adjustments, row)
			totals.Adjustments += a.Amount
		}
	}
	// The stored figures are what payments and statements read; the kind
	// totals above break them down.
	totals.AdjustmentTotal = t.AdjustmentTotal
	totals.TotalDue = t.TotalDue
	totals.Paid = t.PaidAmount
	if t.Status != InvoiceVoid {
		totals.Outstanding = max(t.TotalDue-t.PaidAmount, 0)
	}
	out.Totals = totals
	return out
}

func periodInfo(t *InvoiceTarget) InvoicePeriodInfo {
	info := InvoicePeriodInfo{
		ID:          t.PeriodID,
		Kind:        t.PeriodKind,
		Year:        t.PeriodYear,
		Month:       t.PeriodMonth,
		CycleNo:     t.CycleNo,
		ClassID:     t.ClassID,
		ClassName:   t.ClassName,
		PeriodStart: t.PeriodStart.Format(time.DateOnly),
		PeriodEnd:   t.PeriodEnd.Format(time.DateOnly),
	}
	info.Label = PeriodLabel(t.PeriodKind, t.CycleNo, t.PeriodYear, t.PeriodMonth)
	return info
}

// PeriodLabel is a period's Vietnamese display name: "Đợt N" for a class
// cycle, "Tháng M/YYYY" for a teacher month; empty when the numbers are
// missing.
func PeriodLabel(kind string, cycleNo, year, month *int) string {
	switch {
	case kind == PeriodKindClassCycle && cycleNo != nil:
		return fmt.Sprintf("Đợt %d", *cycleNo)
	case year != nil && month != nil:
		return fmt.Sprintf("Tháng %d/%d", *month, *year)
	}
	return ""
}
