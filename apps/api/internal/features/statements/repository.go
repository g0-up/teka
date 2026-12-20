package statements

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/classscope"
	"teka/apps/api/internal/shared/pagination"
)

// Row is a statement plus the contact display fields the teacher-facing
// endpoints need, produced in one query so listing a period's statements
// never becomes an N+1. The phone always rides along; the service masks it
// by Scope.PhoneVisible before it leaves.
type Row struct {
	Statement       `gorm:"embedded"`
	ContactFullName string
	ContactPhone    *string
}

// TargetContact is one contact eligible for a statement in a period: they
// have at least one non-void invoice there. Carries the display fields
// Generate's response needs so building it never requires a second,
// per-contact lookup.
type TargetContact struct {
	ContactID uuid.UUID
	FullName  string
	Phone     *string
}

// PriorDebt is one contact's live debt on the earlier periods of a period's
// own teacher: the sum of total_due - paid_amount over those periods'
// billed invoices. Amount is negative when the family overpaid (a credit).
// The display fields come from the contact itself, so a family with no
// invoice in the period being sent still has a name to greet.
type PriorDebt struct {
	TargetContact
	Amount int64
}

// PeriodInfo is one billing period's status plus its own owning teacher —
// GetPeriodStatus's result. TeacherID is what Generate/PeriodFigures anchor
// their periodAnchor on: the period's own teacher, never necessarily the
// caller's, so an owner acting on a member's period never reassigns the
// member's rows to itself. Year/Month (a teacher month) or CycleNo (a class
// cycle) label the period in a message; the other pair is NULL by the
// billing_periods shape check. Kind is the period's billing_periods.kind;
// ClassID is set on a class cycle only.
type PeriodInfo struct {
	Status    string
	TeacherID uuid.UUID
	Year      *int
	Month     *int
	CycleNo   *int
	Kind      string
	ClassID   *uuid.UUID
}

// IsCycle reports whether the period is a class cycle.
func (p PeriodInfo) IsCycle() bool {
	return p.Kind == periodKindCycle
}

// Repository is the persistence contract for statements; the service depends
// on this interface, tests supply a fake.
//
// Every method is scoped: by an authctx.Scope, or by an authctx.Anchor the
// service derived from one. No method resolves a statement without a tenant
// scope.
type Repository interface {
	// GetPeriodStatus reads one billing period's status and owning teacher,
	// center-scoped by sc with owner oversight — Generate's closed-period
	// precondition and authorization check.
	GetPeriodStatus(ctx context.Context, sc authctx.Scope, periodID uuid.UUID) (PeriodInfo, error)
	// GetPeriodStatusRead is GetPeriodStatus with statements.view_all reach
	// instead of owner-only: a statements.view_all holder (including a
	// reports.send holder, through the key it implies) resolves any center
	// period, like the owner. Backs read paths (List, PeriodFigures) and the
	// delegated send's GenerateForSend — never the standalone generate route.
	GetPeriodStatusRead(ctx context.Context, sc authctx.Scope, periodID uuid.UUID) (PeriodInfo, error)
	// GetPeriodStatusCenter resolves any period in sc's center regardless of
	// who owns it or what the caller may oversee. It backs ONLY the
	// class-scoped paths, which run behind their own class-staff send gate
	// (ClassSendAccess): the class assignment, not period ownership, is what
	// authorizes a hoc_vu there — a class's students can be billed under any
	// teacher's period after a handoff.
	GetPeriodStatusCenter(ctx context.Context, sc authctx.Scope, periodID uuid.UUID) (PeriodInfo, error)
	// ClassSendAccess reports how sc relates to one live class in its center:
	// sendable — an ACTIVE class_staff stint whose role_key is in roles
	// (resolved by the service from the capability map); readable — any stint
	// at all, ended included. ErrClassNotFound when the class does not exist
	// (or is soft-deleted) in sc's center — the caller turns
	// readable-but-not-sendable into an honest 403 and everything else into a
	// neutral 404, mirroring classes.Service.GetWritable.
	ClassSendAccess(ctx context.Context, sc authctx.Scope, classID uuid.UUID, roles []string) (sendable, readable bool, err error)
	// TargetContacts returns every contact with at least one non-void
	// invoice in periodID. Together with PriorOutstandingByContact's debtors
	// it makes Generate's candidate set. a must anchor the period's own
	// teacher/center (see Service.generate's periodAnchor).
	TargetContacts(ctx context.Context, a authctx.Anchor, periodID uuid.UUID) ([]TargetContact, error)
	// ContactOutstanding reads v_contact_balance's outstanding (total_due -
	// paid_amount over the period's non-void invoices) per contact for
	// periodID. a must anchor the period's own teacher/center, like
	// TargetContacts.
	ContactOutstanding(ctx context.Context, a authctx.Anchor, periodID uuid.UUID) (map[uuid.UUID]int64, error)
	// PriorOutstandingByContact sums, per contact, what is still owed on the
	// invoices of every earlier period of the same teacher in the same
	// center (period_start before periodID's). Only billed invoices count —
	// issued, partially_paid and paid; a draft is not billed yet and a void
	// is cancelled — and an overpaid invoice counts as a negative amount.
	// Contacts whose sum is zero are left out. A soft-deleted period,
	// current or earlier, contributes nothing. One query for the whole
	// period, never one per contact. a must anchor the period's own
	// teacher/center: that anchor is what keeps another teacher's periods
	// out of the sum.
	PriorOutstandingByContact(ctx context.Context, a authctx.Anchor, periodID uuid.UUID) (map[uuid.UUID]PriorDebt, error)
	// TargetContactsClass narrows TargetContacts to contacts holding at least
	// one non-void invoice in periodID with a line billed to a STILL-ACTIVE
	// enrollment in classID — the class copy's candidate set. The active
	// filter applies only to targeting (who receives a class statement);
	// the money on the copy still counts every class line of the period, so
	// a family whose child just left the class stops receiving new class
	// statements without any historical figure changing. a as in
	// TargetContacts.
	TargetContactsClass(ctx context.Context, a authctx.Anchor, periodID, classID uuid.UUID) ([]TargetContact, error)
	// ContactClassTotals sums, per contact, the invoice_lines amounts billed
	// to classID's enrollments on periodID's non-void invoices — the class
	// copy's total_due. Deliberately NOT filtered by enrollment liveness:
	// class money is the period's class charges as invoiced. a must anchor
	// the period's own teacher/center.
	ContactClassTotals(ctx context.Context, a authctx.Anchor, periodID, classID uuid.UUID) (map[uuid.UUID]int64, error)
	// UpsertStatement writes one row on the natural key uq_statements
	// (contact_id, period_id) among non-deleted rows: inserts stmt as given
	// when absent, or refreshes only total_due/updated_at when a
	// not-yet-revoked row already exists — token_hash is never touched by an
	// update. An existing, already-revoked row is left completely untouched
	// (skippedRevoked=true) rather than resurrected. On return, stmt is
	// refreshed (RETURNING) to the persisted row's real values; comparing
	// its id against the id it was called with is how the caller tells
	// created apart from refreshed. a stamps TeacherID/CenterID onto stmt —
	// it must anchor the period's own teacher/center, so an owner generating
	// a member's statements never reassigns them to itself.
	UpsertStatement(ctx context.Context, a authctx.Anchor, stmt *Statement) (created, skippedRevoked bool, err error)
	// ListByPeriod returns a page of one period's FAMILY statements
	// (class_id IS NULL) with contact display fields, center-scoped by sc
	// through statements.view_all (owner, explicit grant, or reports.send
	// via the key it implies). Class copies live under ListByPeriodClass so
	// the family list never doubles up after a class send.
	ListByPeriod(ctx context.Context, sc authctx.Scope, periodID uuid.UUID, p pagination.Params) ([]Row, int64, error)
	// ListByPeriodClass returns a page of one period's statements scoped to
	// one class copy (statements.class_id = classID). Visibility follows
	// scopedRead, whose class branch admits an active sending-role stint on
	// that class — the caller must still run ClassSendAccess first so a
	// non-staff caller gets a neutral 404 instead of an empty page.
	ListByPeriodClass(ctx context.Context, sc authctx.Scope, periodID, classID uuid.UUID, p pagination.Params) ([]Row, int64, error)
	// GetByID returns one statement with contact display fields,
	// center-scoped by sc through statements.view_all (see scopedRead).
	GetByID(ctx context.Context, sc authctx.Scope, statementID uuid.UUID) (*Row, error)
	// Revoke sets revoked_at on one statement, center-scoped by sc with
	// owner oversight. Idempotent: revoking an already-revoked statement
	// succeeds without changing revoked_at. Returns ErrNotFound only when
	// the statement is missing or outside sc's tenancy.
	Revoke(ctx context.Context, sc authctx.Scope, statementID uuid.UUID) error

	// PeriodInvoiceLines returns every non-void invoice's lines for periodID
	// across every contact, one row per invoice_lines row (or, for an invoice
	// with none, one null-line placeholder row). This is what lets
	// Service.PeriodFigures assemble every contact's message figures for a
	// bulk send in one round trip instead of one query per contact. a must anchor the period's own
	// teacher/center.
	PeriodInvoiceLines(ctx context.Context, a authctx.Anchor, periodID uuid.UUID) ([]InvoiceLineRow, error)
	// PeriodClassInvoiceLines is PeriodInvoiceLines narrowed to lines billed
	// to classID's enrollments (INNER JOIN — an invoice with no class line
	// contributes nothing). Like ContactClassTotals it carries no enrollment
	// liveness filter: these are the class copy's message figures, and money
	// stays as invoiced. a must anchor the period's own teacher/center.
	PeriodClassInvoiceLines(ctx context.Context, a authctx.Anchor, periodID, classID uuid.UUID) ([]InvoiceLineRow, error)

	// CycleTargets returns every contact holding at least one billed
	// (issued, partially paid or paid) invoice in the class cycle periodID,
	// with the sum of those invoices' total_due. Drafts and voids never
	// count, and no enrollment filter applies: a student who has left the
	// class but still owes stays a target. a must anchor the cycle's own
	// teacher/center.
	CycleTargets(ctx context.Context, a authctx.Anchor, periodID uuid.UUID) ([]CycleTarget, error)
	// CycleHeader reads what a cycle notice prints about the cycle itself:
	// its class, numbers and dates, the cycle before it, the cycle teacher's
	// timezone and the center's transfer line. ErrPeriodNotFound when
	// periodID is not a live class cycle of a's center.
	CycleHeader(ctx context.Context, a authctx.Anchor, periodID uuid.UUID) (CycleHeader, error)
	// CycleWeekdays returns the weekdays (0 = Sunday) of classID's schedules
	// in force at any point between from and to.
	CycleWeekdays(ctx context.Context, a authctx.Anchor, classID uuid.UUID, from, to time.Time) ([]int, error)
	// GroupNoticeCycleTerms reads a cycle's unit price and due date, and
	// whether it holds a billed invoice. ErrPeriodNotFound when periodID is
	// not a live class cycle of a's center.
	GroupNoticeCycleTerms(ctx context.Context, a authctx.Anchor, periodID uuid.UUID) (groupNoticeCycleTerms, error)
	// GroupNoticeMonth reads a teacher month as classID's group notice sees
	// it: the class code, the period teacher's timezone, the center's
	// transfer account, and whether a non-void invoice of the period has a
	// line billed to an enrollment of the class. ErrPeriodNotFound when
	// periodID is not a live teacher month of a's center or the class is not
	// live there.
	GroupNoticeMonth(ctx context.Context, a authctx.Anchor, periodID, classID uuid.UUID) (groupNoticeMonthRow, error)
	// LatestGroupNoticePeriod returns classID's latest live cycle (cycle) or
	// latest live month holding a non-void invoice line of the class, bound
	// to sc's center. found is false when there is none.
	LatestGroupNoticePeriod(ctx context.Context, sc authctx.Scope, classID uuid.UUID, cycle bool) (periodID uuid.UUID, found bool, err error)
	// CycleInvoices returns the cycle's billed invoices with their tuition
	// line, ordered by contact then student. filter narrows them to one
	// contact and can admit one extra invoice whatever its status (the draft
	// an owner previews before issuing it); a void invoice is never returned.
	CycleInvoices(ctx context.Context, a authctx.Anchor, periodID uuid.UUID, filter CycleInvoiceFilter) ([]CycleInvoiceRow, error)
	// CycleAdjustments returns the live adjustment rows of the invoices,
	// oldest first, reversals included.
	CycleAdjustments(ctx context.Context, a authctx.Anchor, invoiceIDs []uuid.UUID) ([]CycleAdjustmentRow, error)
	// InvoicePeriod resolves an invoice of sc's center to its period,
	// contact and status. ErrInvoiceNotFound when there is none.
	InvoicePeriod(ctx context.Context, sc authctx.Scope, invoiceID uuid.UUID) (InvoicePeriodRef, error)
}

// InvoiceLineRow is one invoice_lines row (or, for an invoice with none, one
// null-line placeholder row) joined with its parent invoice, that invoice's
// billing period label, and the student's display note. Line* fields are nil
// together: the LEFT JOIN either matched a real line or none at all.
type InvoiceLineRow struct {
	InvoiceID uuid.UUID
	// ContactID identifies which family this invoice belongs to:
	// PeriodInvoiceLines groups rows across every contact in one pass — see
	// Service.PeriodFigures.
	ContactID       uuid.UUID
	StudentID       uuid.UUID
	StudentName     string
	ContactName     string
	DisplayNote     *string
	CurrentCharge   int64
	AdjustmentTotal int64
	TotalDue        int64
	PaidAmount      int64
	PeriodYear      *int
	PeriodMonth     *int
	PeriodCycleNo   *int

	LineID        *uuid.UUID
	EnrollmentID  *uuid.UUID
	ClassName     *string
	BillableCount *int
	AbsentCount   *int
	UnitPrice     *int64
	LineAmount    *int64
	// LineClassID is the class the line's enrollment belongs to, resolved
	// live from enrollments (invoice_lines snapshots only the class NAME).
	// Nil on a placeholder row or when the enrollment row is gone.
	LineClassID *uuid.UUID
}

type gormRepository struct {
	db *gorm.DB
}

// NewRepository returns the GORM-backed Repository.
func NewRepository(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

// writeScoped returns a statements WRITE query bound to one center, further
// narrowed to one teacher's own rows unless the caller is the center's
// owner. statements.view_all is a visibility key and never widens it.
func (r *gormRepository) writeScoped(ctx context.Context, sc authctx.Scope) *gorm.DB {
	q := database.FromContext(ctx, r.db).Model(&Statement{}).Where("statements.center_id = ?", sc.CenterID)
	if !sc.WriteWide() {
		q = q.Where("statements.teacher_id = ?", sc.TeacherID)
	}
	return hideCycleStatements(q, sc)
}

// cycleReadWide is the class-cycle money gate: the owner or a
// billing.view_all holder. It is the same rule as billing's
// CycleMoneyReadable, restated here because statements does not import
// billing. A caller outside it sees no class cycle through statements at all.
func cycleReadWide(sc authctx.Scope) bool {
	return sc.CenterWideFor(authctx.PermBillingViewAll)
}

// hideCycleStatements drops the statements of class cycles from q for a
// caller outside the cycle money gate.
func hideCycleStatements(q *gorm.DB, sc authctx.Scope) *gorm.DB {
	if cycleReadWide(sc) {
		return q
	}
	return q.Where(`NOT EXISTS (SELECT 1 FROM billing_periods cyc
		WHERE cyc.id = statements.period_id AND cyc.center_id = statements.center_id AND cyc.kind = ?)`, periodKindCycle)
}

// scopedRead is writeScoped's read-only sibling: the teacher filter is lifted
// for anyone who sees statements center-wide (the owner, a statements.view_all
// holder, or a reports.send holder through the key it implies), not just the
// owner. A caller without that reach additionally sees a CLASS copy (class_id
// set) when they hold an active sending-role stint on that class — the copy
// exists exactly so class staff can work a period they don't own, and hiding
// it from them would orphan every row their own send created under the period
// owner's teacher_id. It backs ONLY read paths (ListByPeriod, ListByPeriodClass,
// GetByID) — writes like Revoke keep writeScoped, so neither the widened
// visibility nor a class stint gains write reach here.
//
// The sending-role slice (statementSendRoles, resolved once in the service
// layer) is bound here rather than threaded through every read call: this is
// a scope helper, and its class branch is defined BY that capability, not by
// a per-call decision.
func (r *gormRepository) scopedRead(ctx context.Context, sc authctx.Scope) *gorm.DB {
	q := database.FromContext(ctx, r.db).Model(&Statement{}).Where("statements.center_id = ?", sc.CenterID)
	if !sc.CenterWideFor(authctx.PermStatementsViewAll) {
		frag, _ := classscope.WriteExists("statements.class_id")
		q = q.Where("statements.teacher_id = ? OR (statements.class_id IS NOT NULL AND "+frag+")",
			sc.TeacherID, sc.TeacherID, sc.CenterID, statementSendRoles)
	}
	return hideCycleStatements(q, sc)
}

// withContact joins in the contact display fields ListByPeriod/GetByID
// return alongside each statement. The join switches to center_id, not
// teacher_id: an oversight caller's row set spans every teacher in the
// center, so matching on teacher_id here would silently drop a member's own
// contacts from such a read.
func (r *gormRepository) withContact(ctx context.Context, sc authctx.Scope) *gorm.DB {
	return r.scopedRead(ctx, sc).
		Select(`statements.*, contacts.full_name AS contact_full_name, contacts.phone AS contact_phone`).
		Joins("JOIN contacts ON contacts.id = statements.contact_id AND contacts.center_id = statements.center_id")
}

func (r *gormRepository) GetPeriodStatus(ctx context.Context, sc authctx.Scope, periodID uuid.UUID) (PeriodInfo, error) {
	// Backs the generate write: only the owner reaches another teacher's
	// period here; the oversight and center variants below serve reads.
	return r.periodStatus(ctx, sc, periodID, sc.WriteWide())
}

func (r *gormRepository) GetPeriodStatusRead(ctx context.Context, sc authctx.Scope, periodID uuid.UUID) (PeriodInfo, error) {
	return r.periodStatus(ctx, sc, periodID, sc.CenterWideFor(authctx.PermStatementsViewAll))
}

func (r *gormRepository) GetPeriodStatusCenter(ctx context.Context, sc authctx.Scope, periodID uuid.UUID) (PeriodInfo, error) {
	return r.periodStatus(ctx, sc, periodID, true)
}

func (r *gormRepository) ClassSendAccess(ctx context.Context, sc authctx.Scope, classID uuid.UUID, roles []string) (sendable, readable bool, err error) {
	writeFrag, _ := classscope.WriteExists("classes.id")
	readFrag, _ := classscope.ReadExists("classes.id")
	var rows []struct {
		Sendable bool
		Readable bool
	}
	err = database.FromContext(ctx, r.db).
		Table("classes").
		Select(writeFrag+" AS sendable, "+readFrag+" AS readable",
			sc.TeacherID, sc.CenterID, roles, sc.TeacherID, sc.CenterID).
		Where("classes.id = ? AND classes.center_id = ? AND classes.deleted_at IS NULL", classID, sc.CenterID).
		Find(&rows).Error
	if err != nil {
		return false, false, err
	}
	if len(rows) == 0 {
		return false, false, ErrClassNotFound
	}
	return rows[0].Sendable, rows[0].Readable, nil
}

func (r *gormRepository) periodStatus(ctx context.Context, sc authctx.Scope, periodID uuid.UUID, centerWide bool) (PeriodInfo, error) {
	var rows []PeriodInfo
	q := database.FromContext(ctx, r.db).
		Table("billing_periods").
		Select("status, teacher_id, year, month, cycle_no, kind, class_id").
		Where("id = ? AND center_id = ? AND deleted_at IS NULL", periodID, sc.CenterID)
	if !centerWide {
		q = q.Where("teacher_id = ?", sc.TeacherID)
	}
	if err := q.Find(&rows).Error; err != nil {
		return PeriodInfo{}, err
	}
	if len(rows) == 0 {
		return PeriodInfo{}, ErrPeriodNotFound
	}
	if rows[0].IsCycle() && !cycleReadWide(sc) {
		return PeriodInfo{}, errCycleHidden
	}
	return rows[0], nil
}

// TargetContacts, ContactOutstanding and PriorOutstandingByContact below
// tenant-filter by an anchor on the
// period's own teacher/center (resolved by GetPeriodStatus and derived by
// Service.generate) rather than a general center/owner scope: a period
// belongs to exactly one teacher, so every invoice under it already carries
// that same teacher_id — no owner short-circuit is needed here, only the
// plain center_id+teacher_id match.

func (r *gormRepository) TargetContacts(ctx context.Context, a authctx.Anchor, periodID uuid.UUID) ([]TargetContact, error) {
	var rows []TargetContact
	err := database.FromContext(ctx, r.db).
		Table("invoices").
		Select(`DISTINCT invoices.contact_id AS contact_id, contacts.full_name AS full_name, contacts.phone AS phone`).
		Joins("JOIN contacts ON contacts.id = invoices.contact_id AND contacts.center_id = invoices.center_id").
		Where("invoices.center_id = ? AND invoices.teacher_id = ? AND invoices.period_id = ? AND invoices.status <> ?",
			a.CenterID, a.TeacherID, periodID, invoiceStatusVoid).
		Find(&rows).Error
	return rows, err
}

func (r *gormRepository) TargetContactsClass(ctx context.Context, a authctx.Anchor, periodID, classID uuid.UUID) ([]TargetContact, error) {
	var rows []TargetContact
	// The EXISTS is the targeting rule: at least one of the invoice's lines
	// is billed to a STILL-ACTIVE enrollment in the class. Money queries
	// (ContactClassTotals, PeriodClassInvoiceLines) deliberately drop the
	// liveness filter — see the interface doc comments.
	err := database.FromContext(ctx, r.db).
		Table("invoices").
		Select(`DISTINCT invoices.contact_id AS contact_id, contacts.full_name AS full_name, contacts.phone AS phone`).
		Joins("JOIN contacts ON contacts.id = invoices.contact_id AND contacts.center_id = invoices.center_id").
		Where("invoices.center_id = ? AND invoices.teacher_id = ? AND invoices.period_id = ? AND invoices.status <> ?",
			a.CenterID, a.TeacherID, periodID, invoiceStatusVoid).
		Where(`EXISTS (
			SELECT 1 FROM invoice_lines il
			JOIN enrollments e ON e.id = il.enrollment_id AND e.center_id = il.center_id
			WHERE il.invoice_id = invoices.id AND il.center_id = invoices.center_id
			  AND e.class_id = ? AND e.deleted_at IS NULL AND e.ended_on IS NULL)`, classID).
		Find(&rows).Error
	return rows, err
}

func (r *gormRepository) ContactOutstanding(ctx context.Context, a authctx.Anchor, periodID uuid.UUID) (map[uuid.UUID]int64, error) {
	type row struct {
		ContactID   uuid.UUID
		Outstanding int64
	}
	var rows []row
	err := database.FromContext(ctx, r.db).
		Table("v_contact_balance").
		Select("contact_id, outstanding").
		Where("center_id = ? AND teacher_id = ? AND period_id = ?", a.CenterID, a.TeacherID, periodID).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]int64, len(rows))
	for _, rr := range rows {
		out[rr.ContactID] = rr.Outstanding
	}
	return out, nil
}

// priorOutstandingByContactQuery resolves the current period first (cur),
// anchored on center and teacher, then sums the billed invoices of every
// month of that same teacher starting before it. Earlier class cycles are
// not prior debt: a cycle invoice is collected on its own due date, never
// folded into a monthly statement — and for the same reason a class cycle
// as cur has no prior debt at all, so cur is pinned to a teacher month
// (a cycle's teacher_id is only a label). Binding the anchor on cur
// rather than on the invoices means a foreign periodID yields no rows at
// all. Payments are still allocated FIFO across every invoice of the
// contact in the center, so this figure only drops once FIFO reaches this
// teacher's invoices.
const priorOutstandingByContactQuery = `
	SELECT i.contact_id AS contact_id, c.full_name AS full_name, c.phone AS phone,
	       SUM(i.total_due - i.paid_amount) AS amount
	FROM billing_periods cur
	JOIN billing_periods bp ON bp.center_id = cur.center_id AND bp.teacher_id = cur.teacher_id
	                       AND bp.period_start < cur.period_start
	                       AND bp.kind = 'teacher_month'
	JOIN invoices i         ON i.period_id = bp.id AND i.center_id = bp.center_id
	JOIN contacts c         ON c.id = i.contact_id AND c.center_id = i.center_id
	WHERE cur.id = ? AND cur.center_id = ? AND cur.teacher_id = ?
	  AND cur.kind = 'teacher_month'
	  AND cur.deleted_at IS NULL AND bp.deleted_at IS NULL
	  AND i.status IN ('issued', 'partially_paid', 'paid')
	GROUP BY i.contact_id, c.full_name, c.phone
	HAVING SUM(i.total_due - i.paid_amount) <> 0
`

func (r *gormRepository) PriorOutstandingByContact(ctx context.Context, a authctx.Anchor, periodID uuid.UUID) (map[uuid.UUID]PriorDebt, error) {
	type row struct {
		ContactID uuid.UUID
		FullName  string
		Phone     *string
		Amount    int64
	}
	var rows []row
	err := database.FromContext(ctx, r.db).
		Raw(priorOutstandingByContactQuery, periodID, a.CenterID, a.TeacherID).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]PriorDebt, len(rows))
	for _, rr := range rows {
		out[rr.ContactID] = PriorDebt{
			TargetContact: TargetContact{ContactID: rr.ContactID, FullName: rr.FullName, Phone: rr.Phone},
			Amount:        rr.Amount,
		}
	}
	return out, nil
}

// contactClassTotalsQuery sums the class's own line amounts per contact —
// straight off invoice_lines, not v_contact_balance, because a class copy
// carries no adjustments: its total IS its class charges.
// No enrollment liveness filter — money stays as invoiced (see the
// ContactClassTotals interface doc comment).
const contactClassTotalsQuery = `
	SELECT i.contact_id AS contact_id, SUM(il.amount) AS total_due
	FROM invoices i
	JOIN invoice_lines il ON il.invoice_id = i.id AND il.center_id = i.center_id
	JOIN enrollments e    ON e.id = il.enrollment_id AND e.center_id = il.center_id
	WHERE i.center_id = ? AND i.teacher_id = ? AND i.period_id = ? AND i.status <> ?
	  AND e.class_id = ?
	GROUP BY i.contact_id
`

func (r *gormRepository) ContactClassTotals(ctx context.Context, a authctx.Anchor, periodID, classID uuid.UUID) (map[uuid.UUID]int64, error) {
	type row struct {
		ContactID uuid.UUID
		TotalDue  int64
	}
	var rows []row
	err := database.FromContext(ctx, r.db).
		Raw(contactClassTotalsQuery, a.CenterID, a.TeacherID, periodID, invoiceStatusVoid, classID).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]int64, len(rows))
	for _, rr := range rows {
		out[rr.ContactID] = rr.TotalDue
	}
	return out, nil
}

func (r *gormRepository) UpsertStatement(ctx context.Context, a authctx.Anchor, stmt *Statement) (created, skippedRevoked bool, err error) {
	stmt.TeacherID = a.TeacherID
	stmt.CenterID = a.CenterID
	candidateID := stmt.ID

	// The conflict target must name the exact partial unique index the row
	// lands under — Postgres only infers an index whose predicate the clause
	// matches. A family row (class_id nil) conflicts on uq_statements
	// (contact_id, period_id) WHERE class_id IS NULL; a class copy on
	// uq_statements_class (contact_id, period_id, class_id) WHERE class_id
	// IS NOT NULL. The two never collide with each other, so a class send
	// can never refresh (or resurrect) the family row and vice versa.
	conflictCols := []clause.Column{{Name: "contact_id"}, {Name: "period_id"}}
	conflictPredicate := "statements.class_id IS NULL AND statements.deleted_at IS NULL"
	if stmt.ClassID != nil {
		conflictCols = append(conflictCols, clause.Column{Name: "class_id"})
		conflictPredicate = "statements.class_id IS NOT NULL AND statements.deleted_at IS NULL"
	}

	res := database.FromContext(ctx, r.db).
		Clauses(
			clause.OnConflict{
				Columns: conflictCols,
				TargetWhere: clause.Where{Exprs: []clause.Expression{
					clause.Expr{SQL: conflictPredicate},
				}},
				DoUpdates: clause.Assignments(map[string]any{
					"total_due":  gorm.Expr("excluded.total_due"),
					"updated_at": gorm.Expr("now()"),
				}),
				// Only a not-yet-revoked row may be refreshed — a revoked
				// statement must stay revoked even after its contact
				// re-appears in a later Generate run for the same period.
				Where: clause.Where{Exprs: []clause.Expression{
					clause.Expr{SQL: "statements.revoked_at IS NULL"},
				}},
			},
			// Empty Returning requests RETURNING * so stmt is refreshed with
			// the row's real id/token_hash/timestamps after the statement —
			// required when the conflict resolves to a pre-existing row
			// whose id and token differ from the candidate this call was
			// invoked with.
			clause.Returning{},
		).
		Create(stmt)
	if res.Error != nil {
		return false, false, res.Error
	}
	if res.RowsAffected == 0 {
		return false, true, nil
	}
	return stmt.ID == candidateID, false, nil
}

func (r *gormRepository) ListByPeriod(ctx context.Context, sc authctx.Scope, periodID uuid.UUID, p pagination.Params) ([]Row, int64, error) {
	var total int64
	if err := r.scopedRead(ctx, sc).
		Where("statements.period_id = ? AND statements.class_id IS NULL", periodID).
		Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Row
	err := r.withContact(ctx, sc).
		Where("statements.period_id = ? AND statements.class_id IS NULL", periodID).
		Scopes(p.Scope).
		Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *gormRepository) ListByPeriodClass(ctx context.Context, sc authctx.Scope, periodID, classID uuid.UUID, p pagination.Params) ([]Row, int64, error) {
	var total int64
	if err := r.scopedRead(ctx, sc).
		Where("statements.period_id = ? AND statements.class_id = ?", periodID, classID).
		Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Row
	err := r.withContact(ctx, sc).
		Where("statements.period_id = ? AND statements.class_id = ?", periodID, classID).
		Scopes(p.Scope).
		Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *gormRepository) GetByID(ctx context.Context, sc authctx.Scope, statementID uuid.UUID) (*Row, error) {
	var row Row
	err := r.withContact(ctx, sc).Where("statements.id = ?", statementID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *gormRepository) Revoke(ctx context.Context, sc authctx.Scope, statementID uuid.UUID) error {
	res := r.writeScoped(ctx, sc).
		Where("statements.id = ? AND statements.revoked_at IS NULL", statementID).
		Update("revoked_at", gorm.Expr("now()"))
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 1 {
		return nil
	}
	// The guarded UPDATE affects no row both when the statement does not
	// exist (or is outside sc's tenancy) and when it is already revoked —
	// revoking an already-revoked statement must stay a no-op, not an error,
	// so retrying the same request is always safe. Only the missing case is
	// an actual failure.
	var count int64
	if err := r.writeScoped(ctx, sc).Where("statements.id = ?", statementID).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return ErrNotFound
	}
	return nil
}

// periodInvoiceLinesQuery is scoped by center_id AND teacher_id AND
// period_id, and ordered by contact_id first so PeriodInvoiceLines' caller
// can group every contact's rows in one linear pass — see
// Service.PeriodFigures. a is always a narrow, single-teacher anchor here
// (the period's own teacher), never a general owner-bypass scope, so a plain
// AND match is enough — no owner short-circuit needed.
const periodInvoiceLinesQuery = `
	SELECT i.id AS invoice_id, i.contact_id AS contact_id, i.student_id AS student_id, i.student_name AS student_name,
	       i.contact_name AS contact_name, s.display_note AS display_note,
	       i.current_charge AS current_charge,
	       i.adjustment_total AS adjustment_total, i.total_due AS total_due, i.paid_amount AS paid_amount,
	       bp.year AS period_year, bp.month AS period_month, bp.cycle_no AS period_cycle_no,
	       il.id AS line_id, il.enrollment_id AS enrollment_id, il.class_name AS class_name,
	       il.billable_count AS billable_count, il.absent_count AS absent_count,
	       il.unit_price AS unit_price, il.amount AS line_amount
	FROM invoices i
	JOIN billing_periods bp ON bp.id = i.period_id AND bp.center_id = i.center_id
	LEFT JOIN invoice_lines il ON il.invoice_id = i.id AND il.center_id = i.center_id
	LEFT JOIN students s       ON s.id = i.student_id AND s.center_id = i.center_id
	WHERE i.center_id = ? AND i.teacher_id = ? AND i.period_id = ? AND i.status <> ?
	ORDER BY i.contact_id, i.student_name, i.id, il.created_at
`

func (r *gormRepository) PeriodInvoiceLines(ctx context.Context, a authctx.Anchor, periodID uuid.UUID) ([]InvoiceLineRow, error) {
	var rows []InvoiceLineRow
	err := database.FromContext(ctx, r.db).
		Raw(periodInvoiceLinesQuery, a.CenterID, a.TeacherID, periodID, invoiceStatusVoid).
		Scan(&rows).Error
	return rows, err
}

// periodClassInvoiceLinesQuery narrows periodInvoiceLinesQuery to one class's
// lines with INNER JOINs: an invoice with no line in the class contributes no
// row at all — a class copy shows only its own charges, so there is no
// null-line placeholder here. No enrollment liveness filter, matching
// contactClassTotalsQuery.
const periodClassInvoiceLinesQuery = `
	SELECT i.id AS invoice_id, i.contact_id AS contact_id, i.student_id AS student_id, i.student_name AS student_name,
	       i.contact_name AS contact_name, s.display_note AS display_note,
	       i.current_charge AS current_charge,
	       i.adjustment_total AS adjustment_total, i.total_due AS total_due, i.paid_amount AS paid_amount,
	       bp.year AS period_year, bp.month AS period_month, bp.cycle_no AS period_cycle_no,
	       il.id AS line_id, il.enrollment_id AS enrollment_id, il.class_name AS class_name,
	       il.billable_count AS billable_count, il.absent_count AS absent_count,
	       il.unit_price AS unit_price, il.amount AS line_amount,
	       e.class_id AS line_class_id
	FROM invoices i
	JOIN billing_periods bp ON bp.id = i.period_id AND bp.center_id = i.center_id
	JOIN invoice_lines il   ON il.invoice_id = i.id AND il.center_id = i.center_id
	JOIN enrollments e      ON e.id = il.enrollment_id AND e.center_id = il.center_id
	LEFT JOIN students s    ON s.id = i.student_id AND s.center_id = i.center_id
	WHERE i.center_id = ? AND i.teacher_id = ? AND i.period_id = ? AND i.status <> ?
	  AND e.class_id = ?
	ORDER BY i.contact_id, i.student_name, i.id, il.created_at
`

func (r *gormRepository) PeriodClassInvoiceLines(ctx context.Context, a authctx.Anchor, periodID, classID uuid.UUID) ([]InvoiceLineRow, error) {
	var rows []InvoiceLineRow
	err := database.FromContext(ctx, r.db).
		Raw(periodClassInvoiceLinesQuery, a.CenterID, a.TeacherID, periodID, invoiceStatusVoid, classID).
		Scan(&rows).Error
	return rows, err
}
