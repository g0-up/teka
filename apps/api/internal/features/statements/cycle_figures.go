package statements

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/banks"
)

// Adjustment kinds a cycle notice prints, mirroring
// invoice_adjustments.kind.
const (
	adjustmentOtherCharge = "other_charge"
	adjustmentDiscount    = "discount"
)

// CycleHeader is the cycle-level part of a cycle notice.
type CycleHeader struct {
	ClassID               uuid.UUID
	ClassCode             string
	CycleNo               int
	SessionCount          int
	PeriodStart           time.Time
	PeriodEnd             time.Time
	Timezone              string
	TransferBankBIN       *string
	TransferAccountNumber *string
	TransferAccountHolder *string
	TransferInfoUpdatedAt *time.Time
	PrevCycleNo           *int
	PrevSessionCount      *int
	PrevStart             *time.Time
	PrevEnd               *time.Time
}

// CycleInvoiceFilter narrows CycleInvoices. ContactID keeps one contact's
// invoices; IncludeInvoiceID admits that invoice whatever its status, void
// aside.
type CycleInvoiceFilter struct {
	ContactID        *uuid.UUID
	IncludeInvoiceID *uuid.UUID
}

// CycleInvoiceRow is one invoice of a cycle with its tuition line summed.
type CycleInvoiceRow struct {
	InvoiceID     uuid.UUID
	ContactID     uuid.UUID
	ContactName   string
	StudentName   string
	Status        string
	CurrentCharge int64
	TotalDue      int64
	PaidAmount    int64
	DueOn         *time.Time
	Sessions      int
	UnitPrice     *int64
}

// CycleAdjustmentRow is one live invoice_adjustments row.
type CycleAdjustmentRow struct {
	ID                   uuid.UUID
	InvoiceID            uuid.UUID
	Kind                 string
	Reason               string
	Quantity             *int
	UnitAmount           *int64
	Amount               int64
	ReversesAdjustmentID *uuid.UUID
}

// CycleFigures is one contact's cycle notice input, plus what rendering it
// needs beyond the text: the cycle teacher's timezone for the overdue count
// and when the transfer line last changed.
type CycleFigures struct {
	Input                 CycleNoticeInput
	Location              *time.Location
	TransferInfoUpdatedAt *time.Time
}

// Render renders the notice, or the overdue reminder when reminder is set;
// now is converted to the cycle teacher's calendar date for the day count.
func (f CycleFigures) Render(reminder bool, now time.Time, maxLen int) CycleMessage {
	if reminder {
		loc := f.Location
		if loc == nil {
			loc = time.UTC
		}
		return BuildCycleReminder(f.Input, now.In(loc), maxLen)
	}
	return BuildCycle(f.Input, maxLen)
}

const cycleHeaderQuery = `
	SELECT bp.class_id, cl.code AS class_code, bp.cycle_no, bp.session_count,
	       bp.period_start, bp.period_end,
	       t.timezone, ce.transfer_bank_bin, ce.transfer_account_number,
	       ce.transfer_account_holder, ce.transfer_info_updated_at,
	       prev.cycle_no AS prev_cycle_no, prev.session_count AS prev_session_count,
	       prev.period_start AS prev_start, prev.period_end AS prev_end
	FROM billing_periods bp
	JOIN classes cl  ON cl.id = bp.class_id AND cl.center_id = bp.center_id
	JOIN centers ce  ON ce.id = bp.center_id
	LEFT JOIN teachers t ON t.id = bp.teacher_id
	LEFT JOIN billing_periods prev
	       ON prev.class_id = bp.class_id AND prev.center_id = bp.center_id
	      AND prev.kind = bp.kind AND prev.cycle_no = bp.cycle_no - 1 AND prev.deleted_at IS NULL
	WHERE bp.id = ? AND bp.center_id = ? AND bp.kind = ? AND bp.deleted_at IS NULL
`

func (r *gormRepository) CycleHeader(ctx context.Context, a authctx.Anchor, periodID uuid.UUID) (CycleHeader, error) {
	var rows []CycleHeader
	err := database.FromContext(ctx, r.db).
		Raw(cycleHeaderQuery, periodID, a.CenterID, periodKindCycle).
		Scan(&rows).Error
	if err != nil {
		return CycleHeader{}, err
	}
	if len(rows) == 0 {
		return CycleHeader{}, ErrPeriodNotFound
	}
	return rows[0], nil
}

func (r *gormRepository) CycleWeekdays(ctx context.Context, a authctx.Anchor, classID uuid.UUID, from, to time.Time) ([]int, error) {
	var days []int
	err := database.FromContext(ctx, r.db).
		Table("class_schedules").
		Joins("JOIN classes ON classes.id = class_schedules.class_id").
		Where("class_schedules.class_id = ? AND classes.center_id = ? AND class_schedules.deleted_at IS NULL", classID, a.CenterID).
		Where("class_schedules.effective_from <= ? AND (class_schedules.effective_to IS NULL OR class_schedules.effective_to >= ?)", to, from).
		Distinct().
		Pluck("class_schedules.weekday", &days).Error
	return days, err
}

func (r *gormRepository) CycleInvoices(ctx context.Context, a authctx.Anchor, periodID uuid.UUID, filter CycleInvoiceFilter) ([]CycleInvoiceRow, error) {
	q := database.FromContext(ctx, r.db).
		Table("invoices i").
		Select(`i.id AS invoice_id, i.contact_id, i.contact_name, i.student_name, i.status,
			i.current_charge, i.total_due, i.paid_amount, i.due_on,
			COALESCE(SUM(il.billable_count), 0) AS sessions, MAX(il.unit_price) AS unit_price`).
		Joins("LEFT JOIN invoice_lines il ON il.invoice_id = i.id AND il.center_id = i.center_id").
		Where("i.center_id = ? AND i.teacher_id = ? AND i.period_id = ?", a.CenterID, a.TeacherID, periodID)
	if filter.IncludeInvoiceID != nil {
		q = q.Where("(i.status IN ? OR (i.id = ? AND i.status <> ?))", billedInvoiceStatuses, *filter.IncludeInvoiceID, invoiceStatusVoid)
	} else {
		q = q.Where("i.status IN ?", billedInvoiceStatuses)
	}
	if filter.ContactID != nil {
		q = q.Where("i.contact_id = ?", *filter.ContactID)
	}
	var rows []CycleInvoiceRow
	err := q.Group("i.id").Order("i.contact_id, i.student_name, i.id").Find(&rows).Error
	return rows, err
}

func (r *gormRepository) CycleAdjustments(ctx context.Context, a authctx.Anchor, invoiceIDs []uuid.UUID) ([]CycleAdjustmentRow, error) {
	if len(invoiceIDs) == 0 {
		return nil, nil
	}
	var rows []CycleAdjustmentRow
	err := database.FromContext(ctx, r.db).
		Table("invoice_adjustments").
		Select("id, invoice_id, kind, reason, quantity, unit_amount, amount, reverses_adjustment_id").
		Where("center_id = ? AND invoice_id IN ? AND deleted_at IS NULL", a.CenterID, invoiceIDs).
		Order("created_at, id").
		Find(&rows).Error
	return rows, err
}

// cycleFigures reads and assembles the cycle notice of every contact the
// filter admits, keyed by contact. info must be a class cycle the caller
// already passed the gates for.
func (s *Service) cycleFigures(ctx context.Context, sc authctx.Scope, periodID uuid.UUID, info PeriodInfo, filter CycleInvoiceFilter) (map[uuid.UUID]ContactFigures, *CycleHeader, error) {
	a := sc.AnchorTo(info.TeacherID)
	header, err := s.repo.CycleHeader(ctx, a, periodID)
	if err != nil {
		return nil, nil, err
	}
	weekdays, err := s.repo.CycleWeekdays(ctx, a, header.ClassID, header.PeriodStart, header.PeriodEnd)
	if err != nil {
		return nil, nil, err
	}
	invoices, err := s.repo.CycleInvoices(ctx, a, periodID, filter)
	if err != nil {
		return nil, nil, err
	}
	ids := make([]uuid.UUID, 0, len(invoices))
	for _, inv := range invoices {
		ids = append(ids, inv.InvoiceID)
	}
	adjustments, err := s.repo.CycleAdjustments(ctx, a, ids)
	if err != nil {
		return nil, nil, err
	}
	return assembleCycleFigures(header, weekdays, invoices, adjustments), &header, nil
}

// assembleCycleFigures groups the cycle's invoices by contact into one
// notice input each. A reversed line and the reversal that cancels it are
// both left out: together they change nothing and a parent should not read
// either. Pure: no I/O.
func assembleCycleFigures(h CycleHeader, weekdays []int, invoices []CycleInvoiceRow, adjustments []CycleAdjustmentRow) map[uuid.UUID]ContactFigures {
	base := CycleNoticeInput{
		ClassCode:    h.ClassCode,
		CycleNo:      h.CycleNo,
		SessionCount: h.SessionCount,
		Start:        h.PeriodStart,
		End:          h.PeriodEnd,
	}
	for _, d := range weekdays {
		base.Weekdays = append(base.Weekdays, time.Weekday(d))
	}
	if h.PrevCycleNo != nil && h.PrevSessionCount != nil && h.PrevStart != nil && h.PrevEnd != nil {
		base.Previous = &PreviousCycle{
			CycleNo:      *h.PrevCycleNo,
			SessionCount: *h.PrevSessionCount,
			First:        *h.PrevStart,
			Last:         *h.PrevEnd,
		}
	}
	base.Transfer = h.transferAccount()
	loc := time.UTC
	if h.Timezone != "" {
		if l, err := time.LoadLocation(h.Timezone); err == nil {
			loc = l
		}
	}

	reversed := make(map[uuid.UUID]bool)
	for _, adj := range adjustments {
		if adj.ReversesAdjustmentID != nil {
			reversed[*adj.ReversesAdjustmentID] = true
		}
	}
	byInvoice := make(map[uuid.UUID][]CycleAdjustmentRow)
	for _, adj := range adjustments {
		if adj.ReversesAdjustmentID != nil || reversed[adj.ID] {
			continue
		}
		byInvoice[adj.InvoiceID] = append(byInvoice[adj.InvoiceID], adj)
	}

	label := formatPeriodLabel(nil, nil, &h.CycleNo)
	out := make(map[uuid.UUID]ContactFigures)
	for _, inv := range invoices {
		child := cycleChild(inv, byInvoice[inv.InvoiceID])
		cf, ok := out[inv.ContactID]
		if !ok {
			in := base
			in.Weekdays = append([]time.Weekday(nil), base.Weekdays...)
			cf = ContactFigures{
				ContactID:   inv.ContactID,
				ContactName: inv.ContactName,
				PeriodLabel: label,
				Cycle:       &CycleFigures{Input: in, Location: loc, TransferInfoUpdatedAt: h.TransferInfoUpdatedAt},
			}
		}
		cf.Cycle.Input.Children = append(cf.Cycle.Input.Children, child)
		cf.Children = append(cf.Children, ChildFigures{
			StudentName:   inv.StudentName,
			BillableCount: inv.Sessions,
			Amount:        inv.CurrentCharge,
		})
		cf.AdjustmentTotal += inv.TotalDue - inv.CurrentCharge
		cf.TotalDue += inv.TotalDue
		cf.Outstanding += child.Outstanding()
		out[inv.ContactID] = cf
	}
	return out
}

func cycleChild(inv CycleInvoiceRow, adjustments []CycleAdjustmentRow) CycleChild {
	unit := int64(0)
	if inv.UnitPrice != nil {
		unit = *inv.UnitPrice
	}
	child := CycleChild{
		StudentName: inv.StudentName,
		Sessions:    inv.Sessions,
		UnitPrice:   unit,
		Tuition:     inv.CurrentCharge,
		Total:       inv.TotalDue,
		Paid:        inv.PaidAmount,
	}
	if inv.DueOn != nil {
		child.DueOn = *inv.DueOn
	}
	for _, adj := range adjustments {
		switch adj.Kind {
		case adjustmentOtherCharge:
			qty, unitAmount := 1, adj.Amount
			if adj.Quantity != nil {
				qty = *adj.Quantity
			}
			if adj.UnitAmount != nil {
				unitAmount = *adj.UnitAmount
			}
			child.Charges = append(child.Charges, CycleCharge{Name: adj.Reason, Quantity: qty, UnitAmount: unitAmount, Amount: adj.Amount})
		case adjustmentDiscount:
			child.Discounts = append(child.Discounts, CycleLine{Name: adj.Reason, Amount: adj.Amount})
		default:
			child.Others = append(child.Others, CycleLine{Name: adj.Reason, Amount: adj.Amount})
		}
	}
	return child
}

// errCycleNeedsClass answers a family-scoped path asked for a class cycle:
// a cycle's statements are class copies only.
func errCycleNeedsClass() error {
	return apperror.Conflict("class_id is required for a class cycle")
}

// InvoiceNotice is the cycle notice one invoice belongs to, as its contact
// would receive it: that invoice whatever its status (void aside) plus the
// contact's other billed invoices of the cycle.
type InvoiceNotice struct {
	PeriodID uuid.UUID
	ClassID  uuid.UUID
	Status   string
	Figures  ContactFigures
}

// InvoiceNotice previews the cycle notice of invoiceID. It takes the cycle
// money gate first: a caller outside it gets the 404 of an invoice that does
// not exist for every id, so no answer tells a month invoice from a missing
// one. Then the class send gate on the cycle's class. A teacher-month
// invoice has no notice of its own (409), nor has a void one.
func (s *Service) InvoiceNotice(ctx context.Context, sc authctx.Scope, invoiceID uuid.UUID) (*InvoiceNotice, error) {
	if !cycleReadWide(sc) {
		return nil, apperror.NotFound("invoice")
	}
	ref, err := s.repo.InvoicePeriod(ctx, sc, invoiceID)
	if err != nil {
		return nil, s.translate(err)
	}
	info, err := s.repo.GetPeriodStatusCenter(ctx, sc, ref.PeriodID)
	if errors.Is(err, ErrPeriodNotFound) {
		return nil, apperror.NotFound("invoice")
	}
	if err != nil {
		return nil, apperror.From(err)
	}
	if !info.IsCycle() || info.ClassID == nil {
		return nil, apperror.Conflict("only a class cycle invoice has a notice preview")
	}
	if err := s.AuthorizeClassSend(ctx, sc, *info.ClassID); err != nil {
		return nil, err
	}
	if ref.Status == invoiceStatusVoid {
		return nil, apperror.Conflict("a void invoice has no notice")
	}
	contactID := ref.ContactID
	figures, _, err := s.cycleFigures(ctx, sc, ref.PeriodID, info, CycleInvoiceFilter{
		ContactID:        &contactID,
		IncludeInvoiceID: &invoiceID,
	})
	if err != nil {
		return nil, s.translate(err)
	}
	cf, ok := figures[contactID]
	if !ok {
		return nil, apperror.NotFound("invoice")
	}
	return &InvoiceNotice{PeriodID: ref.PeriodID, ClassID: *info.ClassID, Status: ref.Status, Figures: cf}, nil
}

// transferAccount is the center's account as a notice prints it, or nil when
// the center has none. A BIN missing from the bank list prints as itself, so
// a later list change never drops the line.
func (h CycleHeader) transferAccount() *TransferAccount {
	if h.TransferBankBIN == nil || h.TransferAccountNumber == nil || h.TransferAccountHolder == nil {
		return nil
	}
	name := *h.TransferBankBIN
	if b, ok := banks.ByBIN(name); ok {
		name = b.ShortName
	}
	return &TransferAccount{BankName: name, AccountNumber: *h.TransferAccountNumber, AccountHolder: *h.TransferAccountHolder}
}
