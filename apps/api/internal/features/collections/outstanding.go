package collections

import (
	"context"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"teka/apps/api/internal/features/billing"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/pagination"
)

// Period kinds the outstanding list filters on.
const (
	KindTeacherMonth = billing.PeriodKindTeacherMonth
	KindClassCycle   = billing.PeriodKindClassCycle
)

// OutstandingRow is one billed invoice on the center's collections page.
// ClassID and ClassName name the cycle's class, or a month's only class
// (ClassName lists every class of a month billing several, ClassID is then
// null). DueOn is null on a teacher month, which is therefore never
// overdue. DaysOverdue counts from DueOn to the center's today. Status is
// the invoice status, PaymentStatus the unpaid/partial/paid reading the
// status filter uses. NoticeState is null on a teacher month.
type OutstandingRow struct {
	InvoiceID     uuid.UUID  `json:"invoice_id"`
	StudentID     uuid.UUID  `json:"student_id"`
	StudentName   string     `json:"student_name"`
	ContactID     uuid.UUID  `json:"contact_id"`
	ContactName   string     `json:"contact_name"`
	Phone         *string    `json:"phone"`
	ClassID       *uuid.UUID `json:"class_id"`
	ClassName     *string    `json:"class_name"`
	PeriodID      uuid.UUID  `json:"period_id"`
	PeriodKind    string     `json:"period_kind" enums:"teacher_month,class_cycle"`
	PeriodLabel   string     `json:"period_label"`
	CycleNo       *int       `json:"cycle_no"`
	PeriodYear    *int       `json:"period_year"`
	PeriodMonth   *int       `json:"period_month"`
	TotalDue      int64      `json:"total_due"`
	PaidAmount    int64      `json:"paid_amount"`
	Outstanding   int64      `json:"outstanding"`
	DueOn         *string    `json:"due_on" format:"date"`
	Overdue       bool       `json:"overdue"`
	DaysOverdue   int        `json:"days_overdue"`
	Status        string     `json:"status" enums:"issued,partially_paid,paid"`
	PaymentStatus string     `json:"payment_status" enums:"unpaid,partial,paid"`
	NoticeState   *string    `json:"notice_state" enums:"not_sent,sent,changed_after_send"`
}

// OutstandingFilter narrows the outstanding list. Status "" lists only
// invoices with money left to collect; StatusPaid lists the settled ones.
// Overdue nil does not filter. Query matches the student's and contact's
// names, and the contact's phone for a caller who may see phones.
type OutstandingFilter struct {
	ClassID  *uuid.UUID
	PeriodID *uuid.UUID
	Kind     string
	Status   string
	Overdue  *bool
	Query    string
}

var validKinds = map[string]bool{KindTeacherMonth: true, KindClassCycle: true}

// parseOutstandingFilter reads the outstanding list's query string. A
// malformed id is a 400, like the period board's class_id; an unknown
// status, kind or overdue value is a 422.
func parseOutstandingFilter(c *gin.Context) (OutstandingFilter, error) {
	f := OutstandingFilter{
		Kind:   c.Query("kind"),
		Status: c.Query("status"),
		Query:  c.Query("q"),
	}
	fields := map[string]string{}
	if f.Status != "" && !validStatuses[f.Status] {
		fields["status"] = "must be unpaid, partial, or paid"
	}
	if f.Kind != "" && !validKinds[f.Kind] {
		fields["kind"] = "must be teacher_month or class_cycle"
	}
	if raw := c.Query("overdue"); raw != "" {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			fields["overdue"] = "must be true or false"
		} else {
			f.Overdue = &v
		}
	}
	if len(fields) > 0 {
		return f, apperror.Invalid("validation failed", fields)
	}
	for _, id := range []struct {
		param string
		dst   **uuid.UUID
	}{{"class_id", &f.ClassID}, {"period_id", &f.PeriodID}} {
		raw := c.Query(id.param)
		if raw == "" {
			continue
		}
		parsed, err := uuid.Parse(raw)
		if err != nil {
			return f, apperror.BadRequest(id.param + " is not a valid id")
		}
		*id.dst = &parsed
	}
	return f, nil
}

// CycleCollections is the cycle list of the collections page, owned by
// billing's cycle service.
type CycleCollections interface {
	CollectionCycles(ctx context.Context, sc authctx.Scope) ([]billing.CollectionCycle, error)
}

// Outstanding lists the center's billed invoices the caller may read. The
// cycle money gate sits in the repository's WHERE clause, so the total and
// the pages never count an invoice the caller cannot see.
func (s *Service) Outstanding(ctx context.Context, sc authctx.Scope, f OutstandingFilter, p pagination.Params) ([]OutstandingRow, int64, error) {
	today := s.today()
	rows, total, err := s.repo.OutstandingInvoices(ctx, sc, f, today, p)
	if err != nil {
		return nil, 0, apperror.Internal(err)
	}
	if !sc.PhoneVisible() {
		for i := range rows {
			rows[i].Phone = nil
		}
	}
	return rows, total, nil
}

// Cycles lists the center's cycles with money to collect plus each class's
// running cycle. 404 outside the cycle money gate.
func (s *Service) Cycles(ctx context.Context, sc authctx.Scope) ([]billing.CollectionCycle, error) {
	return s.cycles.CollectionCycles(ctx, sc)
}

// daysBetween counts whole calendar days from a to b, both dates.
func daysBetween(a, b time.Time) int {
	return int(b.Sub(a).Hours() / 24)
}
