package statements

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/id"
	"teka/apps/api/internal/shared/pagination"
)

// These mirror the billing_periods.status and invoices.status values this
// package reads. Sharing the table's own vocabulary, rather than importing
// the billing package's Go types, keeps statements decoupled from billing's
// internals — the same choice collections makes for the same reason.
const (
	periodStatusClosed = "closed"
	invoiceStatusVoid  = "void"
)

// statementTTL fills the NOT NULL statements.expires_at column. Nothing
// reads it back any more — parents no longer receive a link that could
// expire — so it is bookkeeping only.
const statementTTL = 90 * 24 * time.Hour

// statementSendRoles is the capability map's answer to which class-staff
// roles may send statements, resolved once here — the service layer is the
// capability map's home. Repository SQL only ever binds this slice; it never
// consults the map itself.
var statementSendRoles = authctx.StaffRolesFor(authctx.CapStatementSend)

// Service owns statement generation and the teacher-facing reads/writes
// around it. Every path is authenticated; there is no public view of a
// statement.
type Service struct {
	repo Repository
	tx   database.TxManager
	now  func() time.Time
}

// NewService builds the statements service.
func NewService(repo Repository, tx database.TxManager) *Service {
	return &Service{repo: repo, tx: tx, now: time.Now}
}

// GenerateResult summarises one Generate call: how many statements were
// newly created, how many pre-existing ones had their total_due refreshed,
// and how many were left untouched because they were already revoked.
// Statements holds only the created and refreshed rows — a skipped, revoked
// statement was not touched, and surfacing it here would read as "generated"
// when nothing about it changed.
type GenerateResult struct {
	Created        int
	Refreshed      int
	SkippedRevoked int
	Statements     []Row
}

// Generate creates or refreshes one statement per contact with at least one
// non-void invoice in periodID, plus one per contact who still owes on an
// earlier period of the same teacher (a child who left keeps the family on
// the list until the debt is paid). Each statement's total_due is what the
// family still has to pay: the prior debt plus this period's outstanding,
// the same figure the message prints as "Còn phải nộp". The period must be
// closed: statements are a closed period's output, not a preview of one
// still being billed. Existing, not-yet-revoked statements have only their
// total_due refreshed. An
// existing, revoked statement is left alone rather than resurrected:
// revoking a statement is meant to be final.
//
// sc authorizes the call (owner may act on any teacher's period in the
// center; a member only on their own), but every write is anchored on
// periodAnchor — the period's own owning teacher, not necessarily sc's —
// so an owner generating a member's statements never reassigns them to
// itself.
func (s *Service) Generate(ctx context.Context, sc authctx.Scope, periodID uuid.UUID) (*GenerateResult, error) {
	return s.generate(ctx, sc, periodID, false)
}

// GenerateForSend is Generate for the delegated send path only: the period is
// resolved with reports oversight, so a reports.send holder can (re)issue
// statements as part of a bulk send on another teacher's period. The
// standalone generate endpoint keeps calling Generate — delegation includes
// no standalone generate right (plan decision D4).
func (s *Service) GenerateForSend(ctx context.Context, sc authctx.Scope, periodID uuid.UUID) (*GenerateResult, error) {
	return s.generate(ctx, sc, periodID, true)
}

// AuthorizeClassSend is the one authorization gate every class-scoped
// statement path (and notifications' class-scoped send) runs: reports
// oversight (owner or reports.send holder) passes outright, as does an
// active sending-role stint on the class. A caller who can read the class
// (any stint, ended included) but may not send gets an honest 403; anyone
// else — including a caller probing a class that exists but was never theirs
// — gets the same neutral 404 a nonexistent class produces.
func (s *Service) AuthorizeClassSend(ctx context.Context, sc authctx.Scope, classID uuid.UUID) error {
	sendable, readable, err := s.repo.ClassSendAccess(ctx, sc, classID, statementSendRoles)
	if err != nil {
		return s.translate(err)
	}
	if sc.ReportsOversight() || sendable {
		return nil
	}
	if readable {
		return apperror.Forbidden("your role on this class does not allow this action")
	}
	return apperror.NotFound("class")
}

// GenerateForSendClass mints/refreshes CLASS-scoped statement copies for one
// class in one period — the class staff's counterpart of GenerateForSend.
// Authorization is the class-send gate, never period ownership: the period is
// resolved center-wide because a class's students can be billed under any
// teacher's period after a handoff, and it is the caller's active stint on
// the class (or oversight) that entitles them to act. Upserts land on the
// class partial unique — a class send never touches the family row.
//
// A teacher month must be closed; targeting requires a still-active class
// enrollment and the money written is the period's class charges as
// invoiced (see the repository's class query doc comments). A class cycle is
// never closed: it needs classID to be the cycle's own class and at least
// one issued invoice, targets every contact with a billed invoice of the
// cycle (drafts never, and a student who has left still owes), and writes
// the sum of those invoices' total_due.
func (s *Service) GenerateForSendClass(ctx context.Context, sc authctx.Scope, periodID, classID uuid.UUID) (*GenerateResult, error) {
	var result GenerateResult
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		info, err := s.classPeriod(ctx, sc, periodID, classID)
		if err != nil {
			return err
		}
		periodAnchor := sc.AnchorTo(info.TeacherID)

		var targets []CycleTarget
		if info.IsCycle() {
			targets, err = s.repo.CycleTargets(ctx, periodAnchor, periodID)
			if err != nil {
				return apperror.From(err)
			}
			if len(targets) == 0 {
				return apperror.Conflict("the cycle has no issued invoice to send")
			}
		} else {
			if info.Status != periodStatusClosed {
				return apperror.Conflict("period is not closed")
			}
			targets, err = s.monthClassTargets(ctx, periodAnchor, periodID, classID)
			if err != nil {
				return err
			}
		}

		now := s.now()
		rows := make([]Row, 0, len(targets))
		for _, target := range targets {
			tokenHash, err := newTokenHash()
			if err != nil {
				return apperror.Internal(err)
			}
			classRef := classID
			candidate := &Statement{
				ID:        id.New(),
				ContactID: target.ContactID,
				PeriodID:  periodID,
				ClassID:   &classRef,
				TokenHash: tokenHash,
				ExpiresAt: now.Add(statementTTL),
				TotalDue:  target.TotalDue,
			}

			created, skippedRevoked, err := s.repo.UpsertStatement(ctx, periodAnchor, candidate)
			if err != nil {
				return apperror.From(err)
			}
			if skippedRevoked {
				result.SkippedRevoked++
				continue
			}
			if created {
				result.Created++
			} else {
				result.Refreshed++
			}
			rows = append(rows, Row{
				Statement:       *candidate,
				ContactFullName: target.FullName,
				ContactPhone:    target.Phone,
			})
		}
		result.Statements = rows
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// monthClassTargets is a teacher month's class-copy candidate set, each with
// its class total.
func (s *Service) monthClassTargets(ctx context.Context, a authctx.Anchor, periodID, classID uuid.UUID) ([]CycleTarget, error) {
	contacts, err := s.repo.TargetContactsClass(ctx, a, periodID, classID)
	if err != nil {
		return nil, apperror.From(err)
	}
	totals, err := s.repo.ContactClassTotals(ctx, a, periodID, classID)
	if err != nil {
		return nil, apperror.From(err)
	}
	out := make([]CycleTarget, 0, len(contacts))
	for _, c := range contacts {
		out = append(out, CycleTarget{TargetContact: c, TotalDue: totals[c.ContactID]})
	}
	return out, nil
}

// classPeriod resolves periodID for a class-scoped path behind the class
// send gate. A class cycle outside the caller's money reach is a 404 before
// the class gate runs, so its own class staff get the same answer as anyone
// else; a cycle asked for under another class is a 404 too.
func (s *Service) classPeriod(ctx context.Context, sc authctx.Scope, periodID, classID uuid.UUID) (PeriodInfo, error) {
	info, lookupErr := s.repo.GetPeriodStatusCenter(ctx, sc, periodID)
	if errors.Is(lookupErr, errCycleHidden) {
		return PeriodInfo{}, s.translate(lookupErr)
	}
	if err := s.AuthorizeClassSend(ctx, sc, classID); err != nil {
		return PeriodInfo{}, err
	}
	if lookupErr != nil {
		return PeriodInfo{}, s.translate(lookupErr)
	}
	if info.IsCycle() && (info.ClassID == nil || *info.ClassID != classID) {
		return PeriodInfo{}, apperror.NotFound("billing period")
	}
	return info, nil
}

func (s *Service) generate(ctx context.Context, sc authctx.Scope, periodID uuid.UUID, oversight bool) (*GenerateResult, error) {
	var result GenerateResult
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		lookup := s.repo.GetPeriodStatus
		if oversight {
			lookup = s.repo.GetPeriodStatusRead
		}
		info, err := lookup(ctx, sc, periodID)
		if err != nil {
			return s.translate(err)
		}
		if info.IsCycle() {
			return errCycleNeedsClass()
		}
		if info.Status != periodStatusClosed {
			return apperror.Conflict("period is not closed")
		}
		periodAnchor := sc.AnchorTo(info.TeacherID)

		billed, err := s.repo.TargetContacts(ctx, periodAnchor, periodID)
		if err != nil {
			return apperror.From(err)
		}
		prior, err := s.repo.PriorOutstandingByContact(ctx, periodAnchor, periodID)
		if err != nil {
			return apperror.From(err)
		}
		outstanding, err := s.repo.ContactOutstanding(ctx, periodAnchor, periodID)
		if err != nil {
			return apperror.From(err)
		}
		targets := withPriorDebtors(billed, prior)

		now := s.now()
		rows := make([]Row, 0, len(targets))
		for _, target := range targets {
			tokenHash, err := newTokenHash()
			if err != nil {
				return apperror.Internal(err)
			}
			// This path mints family statements only (ClassID nil).
			candidate := &Statement{
				ID:        id.New(),
				ContactID: target.ContactID,
				PeriodID:  periodID,
				TokenHash: tokenHash,
				ExpiresAt: now.Add(statementTTL),
				TotalDue:  amountToPay(prior[target.ContactID].Amount, outstanding[target.ContactID]),
			}

			created, skippedRevoked, err := s.repo.UpsertStatement(ctx, periodAnchor, candidate)
			if err != nil {
				return apperror.From(err)
			}
			if skippedRevoked {
				result.SkippedRevoked++
				continue
			}
			if created {
				result.Created++
			} else {
				result.Refreshed++
			}
			rows = append(rows, Row{
				Statement:       *candidate,
				ContactFullName: target.FullName,
				ContactPhone:    target.Phone,
			})
		}
		result.Statements = rows
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// withPriorDebtors returns billed plus every contact in prior who still owes
// (Amount > 0) and has no invoice in the period: the family-level send
// targets. A family whose only balance is a credit is not added, since there
// is nothing to ask them for. The added contacts are sorted by name so the
// order is stable across calls.
func withPriorDebtors(billed []TargetContact, prior map[uuid.UUID]PriorDebt) []TargetContact {
	seen := make(map[uuid.UUID]struct{}, len(billed))
	for _, t := range billed {
		seen[t.ContactID] = struct{}{}
	}
	var extra []TargetContact
	for contactID, debt := range prior {
		if _, ok := seen[contactID]; ok || debt.Amount <= 0 {
			continue
		}
		extra = append(extra, debt.TargetContact)
	}
	sort.Slice(extra, func(i, j int) bool {
		if extra[i].FullName != extra[j].FullName {
			return extra[i].FullName < extra[j].FullName
		}
		return extra[i].ContactID.String() < extra[j].ContactID.String()
	})
	out := make([]TargetContact, 0, len(billed)+len(extra))
	out = append(out, billed...)
	return append(out, extra...)
}

// periodLabel renders a period as the label messages print: MM/YYYY for a
// teacher month, "Đợt n" for a class cycle.
func periodLabel(info PeriodInfo) string {
	return formatPeriodLabel(info.Year, info.Month, info.CycleNo)
}

// formatPeriodLabel is periodLabel over the raw billing_periods columns. A
// row carries either year and month or a cycle number (the table's shape
// check); a row with neither renders empty rather than a fake "00/0".
func formatPeriodLabel(year, month, cycleNo *int) string {
	switch {
	case cycleNo != nil:
		return fmt.Sprintf("Đợt %d", *cycleNo)
	case year != nil && month != nil:
		return fmt.Sprintf("%02d/%d", *month, *year)
	default:
		return ""
	}
}

// List returns a page of one period's statements, center-scoped by sc with
// reports oversight (owner or reports.send holder). periodID must be
// visible to sc; an unknown or out-of-tenancy id is reported as if the
// period does not exist.
func (s *Service) List(ctx context.Context, sc authctx.Scope, periodID uuid.UUID, p pagination.Params) ([]Row, int64, error) {
	if _, err := s.repo.GetPeriodStatusRead(ctx, sc, periodID); err != nil {
		return nil, 0, s.translate(err)
	}
	rows, total, err := s.repo.ListByPeriod(ctx, sc, periodID, p)
	if err != nil {
		return nil, 0, apperror.From(err)
	}
	return rows, total, nil
}

// ListClass returns a page of one period's CLASS-scoped statement copies for
// one class. Gated by AuthorizeClassSend (so it 404s/403s exactly like the
// class send itself), then resolved center-wide like every class-scoped path
// — see GenerateForSendClass.
func (s *Service) ListClass(ctx context.Context, sc authctx.Scope, periodID, classID uuid.UUID, p pagination.Params) ([]Row, int64, error) {
	if _, err := s.classPeriod(ctx, sc, periodID, classID); err != nil {
		return nil, 0, err
	}
	rows, total, err := s.repo.ListByPeriodClass(ctx, sc, periodID, classID, p)
	if err != nil {
		return nil, 0, apperror.From(err)
	}
	return rows, total, nil
}

// Get returns one statement, center-scoped by sc with owner oversight. A
// statement outside sc's tenancy is reported identically to a missing one.
func (s *Service) Get(ctx context.Context, sc authctx.Scope, statementID uuid.UUID) (*Row, error) {
	row, err := s.repo.GetByID(ctx, sc, statementID)
	if err != nil {
		return nil, s.translate(err)
	}
	return row, nil
}

// Revoke marks one statement revoked, center-scoped by sc with owner
// oversight. Idempotent: revoking an already-revoked statement is a no-op
// success, not a conflict.
func (s *Service) Revoke(ctx context.Context, sc authctx.Scope, statementID uuid.UUID) error {
	if err := s.repo.Revoke(ctx, sc, statementID); err != nil {
		return s.translate(err)
	}
	return nil
}

// ToResponse builds the teacher-facing DTO for one statement row. sc masks
// the phone by the one phone rule (Scope.PhoneVisible). URL is always empty:
// see StatementResponse.URL.
func (s *Service) ToResponse(sc authctx.Scope, row Row) StatementResponse {
	resp := StatementResponse{
		ID:            row.ID,
		ContactID:     row.ContactID,
		ContactName:   row.ContactFullName,
		ClassID:       row.ClassID,
		TotalDue:      row.TotalDue,
		RevokedAt:     row.RevokedAt,
		ViewCount:     row.ViewCount,
		FirstViewedAt: row.FirstViewedAt,
		LastViewedAt:  row.LastViewedAt,
	}
	if sc.PhoneVisible() {
		resp.Phone = row.ContactPhone
	}
	return resp
}

// ChildFigures is one child's session/amount summary for one period — the
// exact numbers a MessageInput.ChildSummary needs, read straight off the
// invoice_lines snapshot: BillableCount/AbsentCount/Amount summed across
// every class line on that child's own invoice.
type ChildFigures struct {
	StudentName   string
	BillableCount int
	AbsentCount   int
	Amount        int64
}

// ContactFigures is one contact's per-period message inputs: every child
// billed to them this period, plus the family-level money totals. Built once
// per period by PeriodFigures so a bulk notification send never re-derives
// these sums once per contact.
//
// TotalDue and Outstanding cover this period's invoices only.
// PriorOutstanding is the family's live debt on the same teacher's earlier
// periods (negative for a credit); the family still has to pay
// PriorOutstanding + Outstanding. A family that only owes on earlier periods
// has no Children and zero period figures. The class copies leave
// PriorOutstanding at zero: they show one class's charges, never the
// family's balance.
type ContactFigures struct {
	ContactID        uuid.UUID
	ContactName      string
	PeriodLabel      string
	Children         []ChildFigures
	AdjustmentTotal  int64
	TotalDue         int64
	Outstanding      int64
	PriorOutstanding int64
	// Cycle is set on a class cycle's figures only: the notice input and
	// what rendering it needs. Its TotalDue and Outstanding cover the
	// contact's billed invoices of the cycle, with no prior debt.
	Cycle *CycleFigures
}

// AmountToPay is what the family still has to pay: the prior debt plus this
// period's outstanding, floored at zero, the "Còn phải nộp" figure of the
// message. Zero means nothing is owed, so a reminder has nothing to ask for.
func (cf ContactFigures) AmountToPay() int64 {
	return amountToPay(cf.PriorOutstanding, cf.Outstanding)
}

// amountToPay is the one rule behind every "Còn phải nộp" figure: the
// message, the reminder filter and the statement snapshot. A credit larger
// than what is still owed leaves nothing to pay rather than a negative
// amount.
func amountToPay(prior, outstanding int64) int64 {
	return max(prior+outstanding, 0)
}

// PeriodFigures reads every non-void invoice (with lines) for periodID, for
// every contact at once, in a single round trip, and aggregates it into one
// ContactFigures per contact. Independent of how many contacts the period
// has: this is always exactly one query, never one per contact — the
// property notifications.Service.BulkSend's scale requirement depends on.
// The sums it produces (adjustments, total due, outstanding) come straight
// off this period's own invoices/invoice_lines snapshot — each invoice
// carries only its own period's debt. A second, equally bulk query adds each
// family's live debt on the same teacher's earlier periods
// (PriorOutstanding), and brings in the families who owe only on those, so
// the recipients here are exactly Generate's targets.
//
// sc authorizes the call with reports oversight (owner or reports.send
// holder may act on any teacher's period in the center; a plain member only
// on their own), then the read is derived from periodAnchor — the period's
// own owning teacher — so an oversight caller's bulk send over a member's
// period reads exactly that member's figures.
func (s *Service) PeriodFigures(ctx context.Context, sc authctx.Scope, periodID uuid.UUID) (map[uuid.UUID]ContactFigures, error) {
	info, err := s.repo.GetPeriodStatusRead(ctx, sc, periodID)
	if err != nil {
		return nil, s.translate(err)
	}
	periodAnchor := sc.AnchorTo(info.TeacherID)

	rows, err := s.repo.PeriodInvoiceLines(ctx, periodAnchor, periodID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	prior, err := s.repo.PriorOutstandingByContact(ctx, periodAnchor, periodID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return assemblePeriodFigures(rows, prior, periodLabel(info)), nil
}

// assemblePeriodFigures groups periodInvoiceLinesQuery's rows — ordered by
// contact_id, student_name, invoice id, line — into one ContactFigures per
// contact and one ChildFigures per invoice (one invoice per student per
// period), in one flush-on-boundary-change pass, then attaches each family's
// prior debt and adds a childless entry for every family that owes only on
// earlier periods (the same rule as withPriorDebtors). Pure: no I/O, so it
// is unit-testable over fixture rows without a database.
func assemblePeriodFigures(rows []InvoiceLineRow, prior map[uuid.UUID]PriorDebt, label string) map[uuid.UUID]ContactFigures {
	byContact := make(map[uuid.UUID]*ContactFigures)

	var currentContact *ContactFigures
	var currentChild *ChildFigures
	var currentInvoiceID uuid.UUID

	flushChild := func() {
		if currentChild != nil && currentContact != nil {
			currentContact.Children = append(currentContact.Children, *currentChild)
		}
		currentChild = nil
	}

	for _, row := range rows {
		if currentContact == nil || row.ContactID != currentContact.ContactID {
			flushChild()
			cf, ok := byContact[row.ContactID]
			if !ok {
				cf = &ContactFigures{
					ContactID:        row.ContactID,
					ContactName:      row.ContactName,
					PeriodLabel:      label,
					PriorOutstanding: prior[row.ContactID].Amount,
				}
				byContact[row.ContactID] = cf
			}
			currentContact = cf
		}
		if currentChild == nil || row.InvoiceID != currentInvoiceID {
			flushChild()
			currentInvoiceID = row.InvoiceID
			currentChild = &ChildFigures{StudentName: row.StudentName, Amount: row.CurrentCharge}
			currentContact.AdjustmentTotal += row.AdjustmentTotal
			currentContact.TotalDue += row.TotalDue
			currentContact.Outstanding += row.TotalDue - row.PaidAmount
		}
		if row.LineID != nil {
			currentChild.BillableCount += *row.BillableCount
			currentChild.AbsentCount += *row.AbsentCount
		}
	}
	flushChild()

	out := make(map[uuid.UUID]ContactFigures, len(byContact))
	for contactID, cf := range byContact {
		out[contactID] = *cf
	}
	for contactID, debt := range prior {
		if _, billed := out[contactID]; billed || debt.Amount <= 0 {
			continue
		}
		out[contactID] = ContactFigures{
			ContactID:        contactID,
			ContactName:      debt.FullName,
			PeriodLabel:      label,
			PriorOutstanding: debt.Amount,
		}
	}
	return out
}

// PeriodFiguresClass is PeriodFigures for one class's copies: the same
// single-round-trip guarantee, but figures assembled from the class's own
// lines only. Gated by AuthorizeClassSend and resolved center-wide, like
// every class-scoped path.
//
// On a class cycle the figures are the cycle notice's: every billed invoice
// of the cycle per contact, set in ContactFigures.Cycle.
func (s *Service) PeriodFiguresClass(ctx context.Context, sc authctx.Scope, periodID, classID uuid.UUID) (map[uuid.UUID]ContactFigures, error) {
	info, err := s.classPeriod(ctx, sc, periodID, classID)
	if err != nil {
		return nil, err
	}
	if info.IsCycle() {
		figures, _, err := s.cycleFigures(ctx, sc, periodID, info, CycleInvoiceFilter{})
		if err != nil {
			return nil, s.translate(err)
		}
		return figures, nil
	}
	periodAnchor := sc.AnchorTo(info.TeacherID)

	rows, err := s.repo.PeriodClassInvoiceLines(ctx, periodAnchor, periodID, classID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return assembleClassFigures(rows), nil
}

// assembleClassFigures groups periodClassInvoiceLinesQuery's rows into one
// ContactFigures per contact, mirroring assemblePeriodFigures' linear pass
// but with class-copy money semantics: a child's Amount and the contact's
// TotalDue are the CLASS lines' sum (never the invoice totals), adjustments
// stay zero (family-level money), and Outstanding is
// all-or-nothing — the full class total while the family still owes anything
// across the class's invoices (payments are recorded per family invoice,
// never per class, so a partial figure would be an invention), zero once
// they've paid up. Pure: no I/O. Every row is a real class line (the
// query INNER JOINs), so the Line* pointers are never nil here.
func assembleClassFigures(rows []InvoiceLineRow) map[uuid.UUID]ContactFigures {
	byContact := make(map[uuid.UUID]*ContactFigures)
	familyOutstanding := make(map[uuid.UUID]int64)

	var currentContact *ContactFigures
	var currentChild *ChildFigures
	var currentInvoiceID uuid.UUID

	flushChild := func() {
		if currentChild != nil && currentContact != nil {
			currentContact.Children = append(currentContact.Children, *currentChild)
		}
		currentChild = nil
	}

	for _, row := range rows {
		if currentContact == nil || row.ContactID != currentContact.ContactID {
			flushChild()
			cf, ok := byContact[row.ContactID]
			if !ok {
				cf = &ContactFigures{
					ContactID:   row.ContactID,
					ContactName: row.ContactName,
					PeriodLabel: formatPeriodLabel(row.PeriodYear, row.PeriodMonth, row.PeriodCycleNo),
				}
				byContact[row.ContactID] = cf
			}
			currentContact = cf
		}
		if currentChild == nil || row.InvoiceID != currentInvoiceID {
			flushChild()
			currentInvoiceID = row.InvoiceID
			currentChild = &ChildFigures{StudentName: row.StudentName}
			familyOutstanding[row.ContactID] += row.TotalDue - row.PaidAmount
		}
		currentChild.BillableCount += *row.BillableCount
		currentChild.AbsentCount += *row.AbsentCount
		currentChild.Amount += *row.LineAmount
		currentContact.TotalDue += *row.LineAmount
	}
	flushChild()

	out := make(map[uuid.UUID]ContactFigures, len(byContact))
	for contactID, cf := range byContact {
		if familyOutstanding[contactID] > 0 {
			cf.Outstanding = cf.TotalDue
		}
		out[contactID] = *cf
	}
	return out
}

// translate maps domain errors onto the API error contract, keeping the
// domain error as the cause so errors.Is still works on the result.
func (s *Service) translate(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNotFound):
		return apperror.NotFound("statement")
	case errors.Is(err, ErrPeriodNotFound):
		return apperror.NotFound("billing period")
	case errors.Is(err, ErrClassNotFound):
		return apperror.NotFound("class")
	case errors.Is(err, ErrInvoiceNotFound):
		return apperror.NotFound("invoice")
	default:
		return apperror.From(err)
	}
}
