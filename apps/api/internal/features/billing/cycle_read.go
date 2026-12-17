package billing

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
)

// maxCycleSessionsWindowDays bounds GET /classes/{id}/cycle-sessions.
const maxCycleSessionsWindowDays = 400

// Values of CycleDraftResponse.Status.
const (
	draftStatusOK               = "ok"
	draftStatusScheduleTooShort = "schedule_too_short"
	draftStatusClosedMonth      = "closed_month"
	draftStatusSuccessorExists  = "successor_exists"
)

// List is a class's cycles of every chain with the flow step the class is
// at. Cycle money: CycleMoneyReadable or 404.
func (s *CycleService) List(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*ClassCyclesResponse, error) {
	if !CycleMoneyReadable(sc) {
		return nil, apperror.NotFound("class")
	}
	class, err := s.repo.loadClass(ctx, sc.CenterID, classID, "")
	if err != nil {
		return nil, mapCycleErr(err)
	}
	cycles, err := s.repo.liveCycles(ctx, sc.CenterID, classID, false)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	v, err := s.buildView(ctx, class, cycles, 0)
	if err != nil {
		return nil, mapCycleErr(err)
	}
	stats, _, err := s.invoiceStats(ctx, sc.CenterID, cycles)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	out := &ClassCyclesResponse{
		ClassID:     class.ID,
		Tuition:     tuitionConfig(class),
		ModelLocked: v.modelLocked(),
		Cycles:      make([]CycleSummary, 0, len(cycles)),
	}
	for _, c := range cycles {
		sum, err := s.summary(ctx, v, c, stats[c.ID])
		if err != nil {
			return nil, apperror.Internal(err)
		}
		out.Cycles = append(out.Cycles, sum)
	}
	out.Step = flowStep(v, stats)
	return out, nil
}

// Detail is one cycle with its session track, its invoices and the
// students it could still bill. Cycle money: CycleMoneyReadable or 404.
func (s *CycleService) Detail(ctx context.Context, sc authctx.Scope, cycleID uuid.UUID) (*CycleDetailResponse, error) {
	if !CycleMoneyReadable(sc) {
		return nil, errCycleNotFound()
	}
	cycle, err := s.repo.getCycle(ctx, sc.CenterID, cycleID, "")
	if err != nil {
		return nil, mapCycleErr(err)
	}
	class, err := s.repo.loadClass(ctx, sc.CenterID, cycle.ClassID, "")
	if err != nil {
		return nil, mapCycleErr(err)
	}
	cycles, err := s.repo.liveCycles(ctx, sc.CenterID, class.ID, false)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	v, err := s.buildView(ctx, class, cycles, 0)
	if err != nil {
		return nil, mapCycleErr(err)
	}
	stats, rows, err := s.invoiceStats(ctx, sc.CenterID, cycles)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	sum, err := s.summary(ctx, v, *cycle, stats[cycle.ID])
	if err != nil {
		return nil, apperror.Internal(err)
	}
	track, err := s.track(ctx, v, *cycle)
	if err != nil {
		return nil, mapCycleErr(err)
	}
	out := &CycleDetailResponse{
		Cycle:          sum,
		ClassName:      class.Name,
		Track:          track,
		Invoices:       []CycleInvoiceResponse{},
		WithoutInvoice: []CycleCandidate{},
	}
	billed := map[uuid.UUID]bool{}
	for _, r := range rows {
		if r.PeriodID == cycle.ID {
			out.Invoices = append(out.Invoices, toCycleInvoice(r))
			billed[r.StudentID] = true
		}
	}
	if cycle.CoverageUntil != nil {
		return out, nil
	}
	enrollees, err := s.repo.enrollees(ctx, sc.CenterID, class.ID, nil)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	previous := previousCycleStudents(cycles, rows, *cycle)
	sp := v.span(*cycle)
	for _, e := range enrollees {
		if billed[e.StudentID] {
			continue
		}
		if cand, ok := candidateFor(*cycle, sp, class, e, previous); ok {
			out.WithoutInvoice = append(out.WithoutInvoice, cand)
		}
	}
	return out, nil
}

// Sessions lists every projected date of the class in [from, to] with its
// place in a cycle chain. It carries no money, so it follows the class read
// port: classes.view_all or a stint on the class, 404 otherwise.
func (s *CycleService) Sessions(ctx context.Context, sc authctx.Scope, classID uuid.UUID, q CycleSessionsQuery) ([]CycleSessionResponse, error) {
	from, err := parseDay("from", q.From)
	if err != nil {
		return nil, err
	}
	to, err := parseDay("to", q.To)
	if err != nil {
		return nil, err
	}
	if from == nil || to == nil {
		return nil, apperror.Invalid("validation failed", map[string]string{"from": "is required", "to": "is required"})
	}
	if to.Before(*from) {
		return nil, errInvalidField("to", "must not be before from")
	}
	if daysBetween(*from, *to) > maxCycleSessionsWindowDays {
		return nil, errInvalidField("to", "must be within 400 days of from")
	}
	if !sc.CenterWideFor(authctx.PermClassesViewAll) {
		ok, err := s.repo.classReadable(ctx, sc, classID)
		if err != nil {
			return nil, mapCycleErr(err)
		}
		if !ok {
			return nil, apperror.NotFound("class")
		}
	}
	class, err := s.repo.loadClass(ctx, sc.CenterID, classID, "")
	if err != nil {
		return nil, mapCycleErr(err)
	}
	cycles, err := s.repo.liveCycles(ctx, sc.CenterID, classID, false)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	today, err := s.calendar.Today(ctx, class.TeacherID)
	if err != nil {
		return nil, mapCycleErr(err)
	}
	start := *from
	for _, c := range cycles {
		if c.AnchorStart.Before(start) {
			start = c.AnchorStart
		}
	}
	entries, err := s.projectWindow(ctx, class, start, *to)
	if err != nil {
		return nil, mapCycleErr(err)
	}
	slots := layoutCycles(entries, cycles, today)
	out := []CycleSessionResponse{}
	for _, sl := range slots {
		if sl.Date.Before(*from) || sl.Date.After(*to) {
			continue
		}
		r := CycleSessionResponse{
			Date:         sl.Date.Format(dateLayout),
			Status:       sl.Status,
			OffSchedule:  sl.OffSchedule,
			CancelReason: sl.CancelReason,
			SessionID:    sl.SessionID,
		}
		if sl.CycleNo > 0 {
			no, pos, n := sl.CycleNo, sl.Position, sl.SessionCount
			r.CycleNo, r.Position, r.SessionCount = &no, &pos, &n
		}
		out = append(out, r)
	}
	return out, nil
}

// Draft is what POST /classes/{id}/cycles would create now. Without
// first_session the first cycle of a chain starts on the class's next
// counted session. A state that blocks opening comes back as Status, not as
// an error, so the form can explain it.
func (s *CycleService) Draft(ctx context.Context, sc authctx.Scope, classID uuid.UUID, q CycleDraftQuery) (*CycleDraftResponse, error) {
	if !sc.IsOwner {
		return nil, errCycleOwnerOnly()
	}
	first, err := parseDay("first_session", q.FirstSession)
	if err != nil {
		return nil, err
	}
	class, err := s.repo.loadClass(ctx, sc.CenterID, classID, "")
	if err != nil {
		return nil, mapCycleErr(err)
	}
	if class.TuitionModel != classes.TuitionCycle {
		return nil, errClassNotCycle()
	}
	n := 0
	if q.SessionCount != nil {
		n = *q.SessionCount
	} else if class.CycleSessionCount != nil {
		n = *class.CycleSessionCount
	}
	if n < 1 {
		return nil, errInvalidField("session_count", "is required")
	}
	if err := requireCycleClass(class, n); err != nil {
		return nil, err
	}
	cycles, err := s.repo.liveCycles(ctx, sc.CenterID, classID, false)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	out := &CycleDraftResponse{
		Kind:          "next",
		CycleNo:       maxCycleNo(cycles) + 1,
		Status:        draftStatusOK,
		SessionCount:  n,
		UnitPrice:     class.DefaultUnitPrice,
		BlockingDates: []string{},
		Students:      []CycleCandidate{},
	}
	if len(activeCycles(cycles)) == 0 {
		out.Kind = "first"
		if first == nil {
			if first, err = s.suggestFirst(ctx, class, cycles); err != nil {
				return nil, mapCycleErr(err)
			}
			if first == nil {
				out.Status = draftStatusScheduleTooShort
				return out, nil
			}
		}
	}
	out.FirstSession = formatDatePtr(first)
	plan, _, err := s.planOpen(ctx, class, cycles, first, n)
	if err != nil {
		return draftBlocked(out, err)
	}
	out.FirstSession = formatDatePtr(&plan.Dates[0])
	out.ProjectedEnd = formatDatePtr(plan.Span.Last)
	out.AvailableSessions = len(plan.Dates)
	out.DueOn = formatDatePtr(&plan.DueOn)
	if !plan.Span.Complete {
		out.Status = draftStatusScheduleTooShort
	}
	enrollees, err := s.repo.enrollees(ctx, sc.CenterID, classID, nil)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	previous := map[uuid.UUID]bool{}
	if plan.Previous != nil {
		rows, err := s.repo.cycleInvoices(ctx, sc.CenterID, []uuid.UUID{plan.Previous.ID}, false)
		if err != nil {
			return nil, apperror.Internal(err)
		}
		for _, r := range rows {
			if r.Status != InvoiceVoid {
				previous[r.StudentID] = true
			}
		}
	}
	stub := Cycle{CycleNo: plan.CycleNo, SessionCount: n, UnitPrice: class.DefaultUnitPrice, DueOn: plan.DueOn}
	for _, e := range enrollees {
		if cand, ok := candidateFor(stub, plan.Span, class, e, previous); ok {
			out.Students = append(out.Students, cand)
		}
	}
	return out, nil
}

// draftBlocked turns what Open would refuse into a draft status; any other
// error is returned as is.
func draftBlocked(out *CycleDraftResponse, err error) (*CycleDraftResponse, error) {
	var detailed *DetailedError
	var appErr *apperror.AppError
	switch {
	case errors.As(err, &detailed) && detailed.App.Code == CodeCycleClosedMonth:
		out.Status = draftStatusClosedMonth
		if d, ok := detailed.Details.(ClosedMonthDetails); ok {
			out.BlockingDates = d.Dates
			out.FirstAllowed = d.FirstAllowed
		}
		return out, nil
	case errors.As(err, &appErr) && appErr.Code == CodeCycleScheduleTooShort:
		out.Status = draftStatusScheduleTooShort
		return out, nil
	case errors.As(err, &appErr) && appErr.Code == CodeCycleAlreadyExists:
		out.Status = draftStatusSuccessorExists
		return out, nil
	}
	return nil, mapCycleErr(err)
}

// suggestFirst is the class's next counted session from today, after any
// frozen chain.
func (s *CycleService) suggestFirst(ctx context.Context, class *classes.Class, cycles []Cycle) (*time.Time, error) {
	from, err := s.calendar.Today(ctx, class.TeacherID)
	if err != nil {
		return nil, err
	}
	for _, c := range cycles {
		if c.CoverageUntil != nil && !from.After(*c.CoverageUntil) {
			from = c.CoverageUntil.AddDate(0, 0, 1)
		}
	}
	entries, err := s.calendar.ProjectClassAnchored(ctx, class, from, 1)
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

// --- helpers ----------------------------------------------------------------

func daysBetween(from, to time.Time) int {
	return int(to.Sub(from).Hours() / 24)
}

// projectWindow projects every date of the class from start through end:
// the class is bounded at end so the projection stops there.
func (s *CycleService) projectWindow(ctx context.Context, class *classes.Class, start, end time.Time) ([]classes.ProjectedSession, error) {
	bounded := *class
	if bounded.EndDate == nil || end.Before(*bounded.EndDate) {
		e := end
		bounded.EndDate = &e
	}
	return s.calendar.ProjectClassAnchored(ctx, &bounded, start, daysBetween(start, end)+1)
}

func slotOf(e classes.ProjectedSession) chainSlot {
	return chainSlot{
		Date:         e.Date,
		Status:       e.Status,
		Counted:      e.Counted,
		OffSchedule:  e.OffSchedule,
		CancelReason: e.CancelReason,
		SessionID:    e.SessionID,
	}
}

// layoutCycles places every projected date in its chain: the active chain
// live from its anchor, each frozen chain by its stored snapshots. A
// cancelled date between two cycles belongs to the later one, as in
// layoutChain.
func layoutCycles(entries []classes.ProjectedSession, cycles []Cycle, today time.Time) []chainSlot {
	slots := make([]chainSlot, len(entries))
	for i, e := range entries {
		slots[i] = slotOf(e)
	}
	frozen := map[time.Time][]Cycle{}
	for _, c := range cycles {
		if c.CoverageUntil != nil {
			frozen[c.AnchorStart] = append(frozen[c.AnchorStart], c)
		}
	}
	for _, chain := range frozen {
		assignFrozen(slots, chain)
	}
	if active := activeCycles(cycles); len(active) > 0 {
		for i, e := range entries {
			if !e.Date.Before(active[0].AnchorStart) {
				_, laid := layoutChain(entries[i:], toChainCycles(active), today)
				copy(slots[i:], laid)
				break
			}
		}
	}
	return slots
}

// assignFrozen places the dates of one frozen chain, cycles ordered by
// number, by their snapshots: a date belongs to the first cycle whose last
// session is on or after it.
func assignFrozen(slots []chainSlot, chain []Cycle) {
	positions := make([]int, len(chain))
	for i := range slots {
		d := slots[i].Date
		if d.Before(chain[0].AnchorStart) {
			continue
		}
		for k, c := range chain {
			if d.After(c.PeriodEnd) {
				continue
			}
			slots[i].CycleNo = c.CycleNo
			slots[i].SessionCount = c.SessionCount
			if slots[i].Counted {
				positions[k]++
				slots[i].Position = positions[k]
			}
			break
		}
	}
}

// track is the cycle's dates: live for the active chain, re-laid over the
// snapshots for a frozen one.
func (s *CycleService) track(ctx context.Context, v *chainView, c Cycle) ([]CycleTrackEntry, error) {
	slots := v.slots
	if c.CoverageUntil != nil {
		entries, err := s.projectWindow(ctx, v.class, c.AnchorStart, c.PeriodEnd)
		if err != nil {
			return nil, err
		}
		slots = layoutCycles(entries, v.cycles, v.today)
	}
	out := []CycleTrackEntry{}
	for _, sl := range slots {
		if sl.CycleNo != c.CycleNo {
			continue
		}
		out = append(out, CycleTrackEntry{
			Date:         sl.Date.Format(dateLayout),
			Position:     sl.Position,
			Status:       sl.Status,
			Counted:      sl.Counted,
			OffSchedule:  sl.OffSchedule,
			CancelReason: sl.CancelReason,
			SessionID:    sl.SessionID,
		})
	}
	return out, nil
}

// invoiceStats loads the invoices of the given cycles and counts them per
// cycle.
func (s *CycleService) invoiceStats(ctx context.Context, centerID uuid.UUID, cycles []Cycle) (map[uuid.UUID]CycleInvoiceStats, []cycleInvoiceRow, error) {
	ids := make([]uuid.UUID, len(cycles))
	for i, c := range cycles {
		ids[i] = c.ID
	}
	rows, err := s.repo.cycleInvoices(ctx, centerID, ids, false)
	if err != nil {
		return nil, nil, err
	}
	stats := make(map[uuid.UUID]CycleInvoiceStats, len(cycles))
	for _, r := range rows {
		st := stats[r.PeriodID]
		st.Count++
		switch r.Status {
		case InvoiceDraft:
			st.Draft++
			st.DraftTotal += r.TotalDue
		case InvoiceVoid:
			st.Void++
		default:
			switch r.Status {
			case InvoiceIssued:
				st.Issued++
			case InvoicePartiallyPaid:
				st.PartiallyPaid++
			case InvoicePaid:
				st.Paid++
			}
			st.TotalDue += r.TotalDue
			st.TotalPaid += r.PaidAmount
			st.TotalRemaining += r.TotalDue - r.PaidAmount
		}
		stats[r.PeriodID] = st
	}
	return stats, rows, nil
}

// summary is one cycle as the list and the detail show it.
func (s *CycleService) summary(ctx context.Context, v *chainView, c Cycle, st CycleInvoiceStats) (CycleSummary, error) {
	sp := v.span(c)
	frozen := c.CoverageUntil != nil
	canDelete, err := s.canDelete(ctx, v, c, st)
	if err != nil {
		return CycleSummary{}, err
	}
	return CycleSummary{
		ID:            c.ID,
		ClassID:       c.ClassID,
		No:            c.CycleNo,
		SessionCount:  c.SessionCount,
		UnitPrice:     c.UnitPrice,
		AnchorStart:   c.AnchorStart.Format(dateLayout),
		First:         formatDatePtr(sp.First),
		Last:          formatDatePtr(sp.Last),
		Passed:        sp.Passed,
		Remaining:     sp.Remaining,
		DueOn:         c.DueOn.Format(dateLayout),
		Running:       !frozen && running(sp),
		EndingSoon:    !frozen && v.endingSoon(c),
		CanDelete:     canDelete,
		Frozen:        frozen,
		CoverageUntil: formatDatePtr(c.CoverageUntil),
		Invoices:      st,
	}, nil
}

// canDelete mirrors DeleteCycle's rules.
func (s *CycleService) canDelete(ctx context.Context, v *chainView, c Cycle, st CycleInvoiceStats) (bool, error) {
	last, _, ok := v.latest()
	if !ok || last.ID != c.ID || st.Count != st.Draft {
		return false, nil
	}
	if len(v.active) > 1 {
		return true, nil
	}
	blocked, err := s.repo.closedMonthDates(ctx, c.CenterID, c.ClassID, c.AnchorStart, false)
	if err != nil {
		return false, err
	}
	return len(blocked) == 0, nil
}

// flowStep is the class's place in the five-step cycle flow.
func flowStep(v *chainView, stats map[uuid.UUID]CycleInvoiceStats) int {
	if v.class.TuitionModel != classes.TuitionCycle {
		return 1
	}
	latest, _, ok := v.latest()
	if !ok {
		return 2
	}
	if st := stats[latest.ID]; st.Count == 0 || st.Draft > 0 {
		return 3
	}
	if v.endingSoon(latest) {
		return 5
	}
	return 4
}

func tuitionConfig(class *classes.Class) CycleTuitionConfig {
	return CycleTuitionConfig{
		Model:        class.TuitionModel,
		SessionCount: class.CycleSessionCount,
		DueDays:      class.CycleDueDays,
		RemindAt:     class.CycleRemindAt,
		UnitPrice:    class.DefaultUnitPrice,
	}
}

// previousCycleStudents is the students the cycle before c, in the same
// chain, billed (void invoices aside).
func previousCycleStudents(cycles []Cycle, rows []cycleInvoiceRow, c Cycle) map[uuid.UUID]bool {
	out := map[uuid.UUID]bool{}
	var prevID uuid.UUID
	for _, p := range cycles {
		if p.CycleNo == c.CycleNo-1 && p.AnchorStart.Equal(c.AnchorStart) {
			prevID = p.ID
		}
	}
	if prevID == uuid.Nil {
		return out
	}
	for _, r := range rows {
		if r.PeriodID == prevID && r.Status != InvoiceVoid {
			out[r.StudentID] = true
		}
	}
	return out
}

func candidateFor(c Cycle, sp cycleSpan, class *classes.Class, e cycleEnrollee, previous map[uuid.UUID]bool) (CycleCandidate, bool) {
	ch, ok := chargeFor(c, sp, class, e)
	if !ok {
		return CycleCandidate{}, false
	}
	return CycleCandidate{
		EnrollmentID:    e.EnrollmentID,
		StudentID:       e.StudentID,
		StudentName:     e.StudentName,
		StartedOn:       e.StartedOn.Format(dateLayout),
		EndedOn:         formatDatePtr(e.EndedOn),
		Quantity:        ch.Quantity,
		Amount:          int64(ch.Quantity) * c.UnitPrice,
		DueOn:           ch.DueOn.Format(dateLayout),
		InPreviousCycle: previous[e.StudentID],
	}, true
}

func toCycleInvoice(r cycleInvoiceRow) CycleInvoiceResponse {
	out := CycleInvoiceResponse{
		ID:              r.ID,
		CycleID:         r.PeriodID,
		EnrollmentID:    r.EnrollmentID,
		StudentID:       r.StudentID,
		ContactID:       r.ContactID,
		StudentName:     r.StudentName,
		ContactName:     r.ContactName,
		Status:          r.Status,
		CurrentCharge:   r.CurrentCharge,
		AdjustmentTotal: r.AdjustmentTotal,
		TotalDue:        r.TotalDue,
		PaidAmount:      r.PaidAmount,
		DueOn:           formatDatePtr(r.DueOn),
		CreatedAt:       r.CreatedAt,
	}
	if r.BillableCount != nil {
		out.Quantity = *r.BillableCount
	}
	if r.LineUnitPrice != nil {
		out.UnitPrice = *r.LineUnitPrice
	}
	return out
}

func (s *CycleService) findInvoice(ctx context.Context, centerID, cycleID uuid.UUID, match func(cycleInvoiceRow) bool) (*CycleInvoiceResponse, error) {
	rows, err := s.repo.cycleInvoices(ctx, centerID, []uuid.UUID{cycleID}, false)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	for _, r := range rows {
		if match(r) {
			out := toCycleInvoice(r)
			return &out, nil
		}
	}
	return nil, apperror.NotFound("invoice")
}

func (s *CycleService) invoiceByID(ctx context.Context, centerID, cycleID, invoiceID uuid.UUID) (*CycleInvoiceResponse, error) {
	return s.findInvoice(ctx, centerID, cycleID, func(r cycleInvoiceRow) bool { return r.ID == invoiceID })
}

func (s *CycleService) invoiceOfStudent(ctx context.Context, centerID, cycleID, studentID uuid.UUID) (*CycleInvoiceResponse, error) {
	return s.findInvoice(ctx, centerID, cycleID, func(r cycleInvoiceRow) bool { return r.StudentID == studentID })
}
