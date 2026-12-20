package statements

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
)

// periodKindMonth is billing_periods.kind of a teacher month.
const periodKindMonth = "teacher_month"

// tuitionModelCycle is classes.tuition_model of a class billed by cycle.
const tuitionModelCycle = "cycle"

// GroupNoticeFacts is what a class group notice may print about one billing
// period of the class: the period itself and the center's transfer account,
// never a family, an invoice amount or a payment. Kind is the period's
// billing_periods.kind (class_cycle or teacher_month). A cycle fills the
// cycle fields; a month fills Year and Month, and Start and End span the
// month. Weekdays are the class's schedule weekdays in force over Start..End.
type GroupNoticeFacts struct {
	Kind         string
	ClassCode    string
	CycleNo      int
	SessionCount int
	Start        time.Time
	End          time.Time
	DueOn        *time.Time
	UnitPrice    int64
	Weekdays     []time.Weekday
	// Previous is the cycle before this one, with the figures of the DM
	// reminder line; nil for a first cycle and for a month.
	Previous *PreviousCycle
	// Transfer is the center's account, nil when none is set.
	Transfer *TransferAccount
	Year     int
	Month    int
	// Issued reports that a cycle has at least one billed invoice.
	Issued bool
	// Closed reports that a month period is closed.
	Closed   bool
	Timezone string
}

// IsCycle reports whether the facts describe a class cycle.
func (f GroupNoticeFacts) IsCycle() bool { return f.Kind == periodKindCycle }

// TuitionText words a cycle's tuition as the DM notice does,
// "20 buổi × 250.000 = 5.000.000 đ"; empty for a month or a cycle without a
// session count or price.
func (f GroupNoticeFacts) TuitionText() string {
	if !f.IsCycle() || f.SessionCount <= 0 || f.UnitPrice <= 0 {
		return ""
	}
	return fmt.Sprintf("%d buổi × %s = %s",
		f.SessionCount, groupDigits(f.UnitPrice), formatMoney(int64(f.SessionCount)*f.UnitPrice))
}

// TransferText words the center's account as the DM notice does; empty when
// none is set. It never carries a per-family transfer memo.
func (f GroupNoticeFacts) TransferText() string {
	if f.Transfer == nil {
		return ""
	}
	return formatTransferAccount(*f.Transfer)
}

// groupNoticeCycleTerms is what the cycle header does not carry.
type groupNoticeCycleTerms struct {
	UnitPrice int64
	DueOn     *time.Time
	Issued    bool
}

// groupNoticeMonthRow is one teacher month seen from one class.
type groupNoticeMonthRow struct {
	ClassCode             string
	Timezone              string
	TransferBankBIN       *string
	TransferAccountNumber *string
	TransferAccountHolder *string
	HasClassLines         bool
}

// GroupNoticeFacts loads periodID's facts for a group notice of classID.
// The period goes through the class send gate first. A cycle must be the
// class's own; a month must hold a non-void invoice line billed to one of
// the class's enrollments, whichever teacher the period belongs to, so a
// class whose teacher changed mid-month reaches both of that month's
// periods. Anything else is a 404.
func (s *Service) GroupNoticeFacts(ctx context.Context, sc authctx.Scope, classID, periodID uuid.UUID) (GroupNoticeFacts, error) {
	info, err := s.classPeriod(ctx, sc, periodID, classID)
	if err != nil {
		return GroupNoticeFacts{}, err
	}
	a := sc.AnchorTo(info.TeacherID)
	if info.IsCycle() {
		return s.groupNoticeCycle(ctx, a, periodID)
	}
	if info.Kind != periodKindMonth || info.Year == nil || info.Month == nil {
		return GroupNoticeFacts{}, apperror.NotFound("billing period")
	}
	return s.groupNoticeMonth(ctx, a, periodID, classID, info)
}

func (s *Service) groupNoticeCycle(ctx context.Context, a authctx.Anchor, periodID uuid.UUID) (GroupNoticeFacts, error) {
	header, err := s.repo.CycleHeader(ctx, a, periodID)
	if err != nil {
		return GroupNoticeFacts{}, s.translate(err)
	}
	terms, err := s.repo.GroupNoticeCycleTerms(ctx, a, periodID)
	if err != nil {
		return GroupNoticeFacts{}, s.translate(err)
	}
	weekdays, err := s.repo.CycleWeekdays(ctx, a, header.ClassID, header.PeriodStart, header.PeriodEnd)
	if err != nil {
		return GroupNoticeFacts{}, apperror.Internal(err)
	}
	facts := GroupNoticeFacts{
		Kind:         periodKindCycle,
		ClassCode:    header.ClassCode,
		CycleNo:      header.CycleNo,
		SessionCount: header.SessionCount,
		Start:        header.PeriodStart,
		End:          header.PeriodEnd,
		DueOn:        terms.DueOn,
		UnitPrice:    terms.UnitPrice,
		Weekdays:     toWeekdays(weekdays),
		Transfer:     header.transferAccount(),
		Issued:       terms.Issued,
		Timezone:     header.Timezone,
	}
	if header.PrevCycleNo != nil && header.PrevSessionCount != nil && header.PrevStart != nil && header.PrevEnd != nil {
		facts.Previous = &PreviousCycle{
			CycleNo:      *header.PrevCycleNo,
			SessionCount: *header.PrevSessionCount,
			First:        *header.PrevStart,
			Last:         *header.PrevEnd,
		}
	}
	return facts, nil
}

func (s *Service) groupNoticeMonth(ctx context.Context, a authctx.Anchor, periodID, classID uuid.UUID, info PeriodInfo) (GroupNoticeFacts, error) {
	row, err := s.repo.GroupNoticeMonth(ctx, a, periodID, classID)
	if err != nil {
		return GroupNoticeFacts{}, s.translate(err)
	}
	if !row.HasClassLines {
		return GroupNoticeFacts{}, apperror.NotFound("billing period")
	}
	start := time.Date(*info.Year, time.Month(*info.Month), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, -1)
	weekdays, err := s.repo.CycleWeekdays(ctx, a, classID, start, end)
	if err != nil {
		return GroupNoticeFacts{}, apperror.Internal(err)
	}
	transfer := CycleHeader{
		TransferBankBIN:       row.TransferBankBIN,
		TransferAccountNumber: row.TransferAccountNumber,
		TransferAccountHolder: row.TransferAccountHolder,
	}.transferAccount()
	return GroupNoticeFacts{
		Kind:      periodKindMonth,
		ClassCode: row.ClassCode,
		Start:     start,
		End:       end,
		Weekdays:  toWeekdays(weekdays),
		Transfer:  transfer,
		Year:      *info.Year,
		Month:     *info.Month,
		Closed:    info.Status == periodStatusClosed,
		Timezone:  row.Timezone,
	}, nil
}

// LatestGroupNoticePeriod finds the period a group notice of classID speaks
// about when none is named: for a class billed by cycle (model "cycle") its
// latest live cycle, otherwise the latest live month holding a non-void
// invoice line of the class. found is false when there is none yet.
func (s *Service) LatestGroupNoticePeriod(ctx context.Context, sc authctx.Scope, classID uuid.UUID, model string) (uuid.UUID, bool, error) {
	if err := s.AuthorizeClassSend(ctx, sc, classID); err != nil {
		return uuid.UUID{}, false, err
	}
	periodID, found, err := s.repo.LatestGroupNoticePeriod(ctx, sc, classID, model == tuitionModelCycle)
	if err != nil {
		return uuid.UUID{}, false, apperror.Internal(err)
	}
	return periodID, found, nil
}

func toWeekdays(days []int) []time.Weekday {
	out := make([]time.Weekday, 0, len(days))
	for _, d := range days {
		out = append(out, time.Weekday(d))
	}
	return out
}

const groupNoticeCycleTermsQuery = `
	SELECT bp.unit_price, bp.due_on,
	       EXISTS (SELECT 1 FROM invoices i
	                WHERE i.period_id = bp.id AND i.center_id = bp.center_id
	                  AND i.status IN ?) AS issued
	FROM billing_periods bp
	WHERE bp.id = ? AND bp.center_id = ? AND bp.kind = ? AND bp.deleted_at IS NULL
`

func (r *gormRepository) GroupNoticeCycleTerms(ctx context.Context, a authctx.Anchor, periodID uuid.UUID) (groupNoticeCycleTerms, error) {
	var rows []groupNoticeCycleTerms
	err := database.FromContext(ctx, r.db).
		Raw(groupNoticeCycleTermsQuery, billedInvoiceStatuses, periodID, a.CenterID, periodKindCycle).
		Scan(&rows).Error
	if err != nil {
		return groupNoticeCycleTerms{}, err
	}
	if len(rows) == 0 {
		return groupNoticeCycleTerms{}, ErrPeriodNotFound
	}
	return rows[0], nil
}

// The class must be live in the period's center; its lines are found through
// the enrollment, since an invoice carries no class.
const groupNoticeMonthQuery = `
	SELECT cl.code AS class_code, t.timezone,
	       ce.transfer_bank_bin, ce.transfer_account_number, ce.transfer_account_holder,
	       EXISTS (SELECT 1 FROM invoices i
	               JOIN invoice_lines il ON il.invoice_id = i.id AND il.center_id = i.center_id
	               JOIN enrollments e ON e.id = il.enrollment_id AND e.center_id = il.center_id
	               WHERE i.period_id = bp.id AND i.center_id = bp.center_id
	                 AND i.status <> ? AND e.class_id = cl.id) AS has_class_lines
	FROM billing_periods bp
	JOIN classes cl ON cl.id = ? AND cl.center_id = bp.center_id AND cl.deleted_at IS NULL
	JOIN centers ce ON ce.id = bp.center_id
	LEFT JOIN teachers t ON t.id = bp.teacher_id
	WHERE bp.id = ? AND bp.center_id = ? AND bp.kind = ? AND bp.deleted_at IS NULL
`

func (r *gormRepository) GroupNoticeMonth(ctx context.Context, a authctx.Anchor, periodID, classID uuid.UUID) (groupNoticeMonthRow, error) {
	var rows []groupNoticeMonthRow
	err := database.FromContext(ctx, r.db).
		Raw(groupNoticeMonthQuery, invoiceStatusVoid, classID, periodID, a.CenterID, periodKindMonth).
		Scan(&rows).Error
	if err != nil {
		return groupNoticeMonthRow{}, err
	}
	if len(rows) == 0 {
		return groupNoticeMonthRow{}, ErrPeriodNotFound
	}
	return rows[0], nil
}

const latestGroupNoticeCycleQuery = `
	SELECT bp.id FROM billing_periods bp
	WHERE bp.class_id = ? AND bp.center_id = ? AND bp.kind = ? AND bp.deleted_at IS NULL
	ORDER BY bp.cycle_no DESC
	LIMIT 1
`

// A month can hold two periods of the class after a teacher change; the
// later-created one is the one the class's current teacher closed.
const latestGroupNoticeMonthQuery = `
	SELECT bp.id FROM billing_periods bp
	WHERE bp.center_id = ? AND bp.kind = ? AND bp.deleted_at IS NULL
	  AND EXISTS (SELECT 1 FROM invoices i
	              JOIN invoice_lines il ON il.invoice_id = i.id AND il.center_id = i.center_id
	              JOIN enrollments e ON e.id = il.enrollment_id AND e.center_id = il.center_id
	              WHERE i.period_id = bp.id AND i.center_id = bp.center_id
	                AND i.status <> ? AND e.class_id = ?)
	ORDER BY bp.year DESC, bp.month DESC, bp.created_at DESC, bp.id
	LIMIT 1
`

func (r *gormRepository) LatestGroupNoticePeriod(ctx context.Context, sc authctx.Scope, classID uuid.UUID, cycle bool) (uuid.UUID, bool, error) {
	var rows []struct{ ID uuid.UUID }
	db := database.FromContext(ctx, r.db)
	var err error
	if cycle {
		err = db.Raw(latestGroupNoticeCycleQuery, classID, sc.CenterID, periodKindCycle).Scan(&rows).Error
	} else {
		err = db.Raw(latestGroupNoticeMonthQuery, sc.CenterID, periodKindMonth, invoiceStatusVoid, classID).Scan(&rows).Error
	}
	if err != nil {
		return uuid.UUID{}, false, err
	}
	if len(rows) == 0 {
		return uuid.UUID{}, false, nil
	}
	return rows[0].ID, true, nil
}
