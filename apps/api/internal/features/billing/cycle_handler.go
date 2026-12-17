package billing

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/response"
	"teka/apps/api/internal/shared/validation"
)

// CycleHandler exposes the class-cycle endpoints.
type CycleHandler struct {
	svc *CycleService
}

// NewCycleHandler builds the class-cycle handler.
func NewCycleHandler(svc *CycleService) *CycleHandler {
	return &CycleHandler{svc: svc}
}

func cycleScope(c *gin.Context) (authctx.Scope, bool) {
	sc, ok := authctx.ScopeFrom(c)
	if !ok {
		response.Err(c, apperror.Unauthorized("authentication required"))
		return authctx.Scope{}, false
	}
	return sc, true
}

// listClassCycles returns the class's cycles.
//
//	@Summary		List a class's tuition cycles
//	@Description	Center owner or billing.view_all only; anyone else gets 404, teachers of the class included. Every cycle of every chain by number, with the class's tuition setting and its step in the cycle flow (1 setting, 2 open the first cycle, 3 drafts to issue, 4 running, 5 time to open the next). Dates of the active chain are projected live from the calendar; a frozen chain (frozen=true) shows its stored dates.
//	@Tags			billing
//	@Produce		json
//	@Param			id	path		string	true	"class id"
//	@Success		200	{object}	response.Envelope{data=ClassCyclesResponse}
//	@Failure		401	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404	{object}	response.Envelope{error=response.ErrorBody}	"class not found, or cycle money not readable"
//	@Security		BearerAuth
//	@Router			/classes/{id}/cycles [get]
func (h *CycleHandler) listClassCycles(c *gin.Context) {
	sc, ok := cycleScope(c)
	if !ok {
		return
	}
	classID, ok := pathID(c, "id", "class")
	if !ok {
		return
	}
	resp, err := h.svc.List(c.Request.Context(), sc, classID)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, resp)
}

// openCycle opens the class's first or next cycle.
//
//	@Summary		Open a tuition cycle
//	@Description	Center owner only. Without an active chain it opens cycle 1 on first_session, which must be a scheduled, non-cancelled session; otherwise it opens the successor of the latest cycle, starting on the first counted session after its last one (first_session must then be empty). The cycle freezes its session count and the class price, and gets one draft invoice per enrollment_ids entry. 409 CYCLE_CLOSED_MONTH (details: dates, first_allowed) when a closed monthly period already holds sessions on or after the first session; cycle_no is required and must be the draft's cycle_no (GET /classes/{id}/cycles/draft): 409 CYCLE_ALREADY_EXISTS when it is not the next number — a repeated submit — or the latest cycle has not started; 409 CYCLE_SCHEDULE_TOO_SHORT when the timetable has no session left; 409 CLASS_NOT_CYCLE.
//	@Tags			billing
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string				true	"class id"
//	@Param			request	body		OpenCycleRequest	true	"cycle to open"
//	@Success		201		{object}	response.Envelope{data=CycleDetailResponse}
//	@Failure		401		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403		{object}	response.Envelope{error=response.ErrorBody}	"caller is not the center owner"
//	@Failure		404		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		409		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		422		{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/classes/{id}/cycles [post]
func (h *CycleHandler) openCycle(c *gin.Context) {
	sc, ok := cycleScope(c)
	if !ok {
		return
	}
	classID, ok := pathID(c, "id", "class")
	if !ok {
		return
	}
	var req OpenCycleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Err(c, validation.BindError(err))
		return
	}
	resp, err := h.svc.Open(c.Request.Context(), sc, classID, req)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusCreated, resp)
}

// draftCycle previews the cycle the class would open.
//
//	@Summary		Preview the next tuition cycle
//	@Description	Center owner only; writes nothing. What POST /classes/{id}/cycles would open now: its number, first session, projected end, default due date and each enrollment it could bill with the quantity. first_session defaults to the next counted session from today for a first cycle and must be empty for a next one. status says when opening would be refused: schedule_too_short, closed_month (blocking_dates, first_allowed) or successor_exists.
//	@Tags			billing
//	@Produce		json
//	@Param			id				path		string	true	"class id"
//	@Param			first_session	query		string	false	"YYYY-MM-DD; first cycle of a chain only"
//	@Param			session_count	query		int		false	"1-60; defaults to the class setting"
//	@Success		200				{object}	response.Envelope{data=CycleDraftResponse}
//	@Failure		401				{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403				{object}	response.Envelope{error=response.ErrorBody}	"caller is not the center owner"
//	@Failure		404				{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		409				{object}	response.Envelope{error=response.ErrorBody}	"CLASS_NOT_CYCLE"
//	@Failure		422				{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/classes/{id}/cycles/draft [get]
func (h *CycleHandler) draftCycle(c *gin.Context) {
	sc, ok := cycleScope(c)
	if !ok {
		return
	}
	classID, ok := pathID(c, "id", "class")
	if !ok {
		return
	}
	var q CycleDraftQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		response.Err(c, validation.BindError(err))
		return
	}
	resp, err := h.svc.Draft(c.Request.Context(), sc, classID, q)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, resp)
}

// classCycleSessions lists the class's dates with their cycle positions.
//
//	@Summary		List a class's sessions by cycle
//	@Description	Readers of the class (classes.view_all or a stint on the class); 404 otherwise. Every projected date in [from, to] (at most 400 days) with its cycle number and position; cycle fields are null outside any cycle and session_id is null for a projected date with no stored session. Carries no money.
//	@Tags			billing
//	@Produce		json
//	@Param			id		path		string	true	"class id"
//	@Param			from	query		string	true	"YYYY-MM-DD"
//	@Param			to		query		string	true	"YYYY-MM-DD"
//	@Success		200		{object}	response.Envelope{data=[]CycleSessionResponse}
//	@Failure		401		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		422		{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/classes/{id}/cycle-sessions [get]
func (h *CycleHandler) classCycleSessions(c *gin.Context) {
	sc, ok := cycleScope(c)
	if !ok {
		return
	}
	classID, ok := pathID(c, "id", "class")
	if !ok {
		return
	}
	var q CycleSessionsQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		response.Err(c, validation.BindError(err))
		return
	}
	resp, err := h.svc.Sessions(c.Request.Context(), sc, classID, q)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, resp)
}

// switchPreview says whether the class can return to per-session tuition.
//
//	@Summary		Preview a return to per-session tuition
//	@Description	Center owner only; writes nothing. allowed is false while the latest cycle has sessions to come (running_cycle_no) or while closed monthly periods hold sessions after coverage_until (blocking_dates). price_mismatches lists open enrollments priced other than default_unit_price (the stored class price by default); when it is not empty, PUT /classes/{id}/tuition needs enrollment_price_mode.
//	@Tags			billing
//	@Produce		json
//	@Param			id					path		string	true	"class id"
//	@Param			default_unit_price	query		int		false	"class price the switch would save"
//	@Success		200					{object}	response.Envelope{data=SwitchPreviewResponse}
//	@Failure		401					{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403					{object}	response.Envelope{error=response.ErrorBody}	"caller is not the center owner"
//	@Failure		404					{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		409					{object}	response.Envelope{error=response.ErrorBody}	"CLASS_NOT_CYCLE"
//	@Failure		422					{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/classes/{id}/tuition/switch-preview [get]
func (h *CycleHandler) switchPreview(c *gin.Context) {
	sc, ok := cycleScope(c)
	if !ok {
		return
	}
	classID, ok := pathID(c, "id", "class")
	if !ok {
		return
	}
	var q SwitchPreviewQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		response.Err(c, validation.BindError(err))
		return
	}
	resp, err := h.svc.SwitchPreview(c.Request.Context(), sc, classID, q)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, resp)
}

// getCycle returns one cycle with its track and invoices.
//
//	@Summary		Get a tuition cycle
//	@Description	Center owner or billing.view_all only; 404 otherwise. The cycle, its session track, its invoices and, for the active chain, the class's enrollments it does not bill yet with the quantity each would get.
//	@Tags			billing
//	@Produce		json
//	@Param			id	path		string	true	"cycle id"
//	@Success		200	{object}	response.Envelope{data=CycleDetailResponse}
//	@Failure		401	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404	{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/billing-cycles/{id} [get]
func (h *CycleHandler) getCycle(c *gin.Context) {
	sc, ok := cycleScope(c)
	if !ok {
		return
	}
	cycleID, ok := pathID(c, "id", "billing cycle")
	if !ok {
		return
	}
	resp, err := h.svc.Detail(c.Request.Context(), sc, cycleID)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, resp)
}

// deleteCycle deletes the latest cycle while all its invoices are drafts.
//
//	@Summary		Delete a tuition cycle
//	@Description	Center owner only. Only the latest cycle of the active chain, and only while every invoice of it is a draft; the drafts are deleted with it and its number is free again. Deleting cycle 1 ends the chain, so it is refused with 409 CYCLE_CLOSED_MONTH (details: dates) while a closed monthly period holds a session of the class on or after the chain's anchor. 409 CYCLE_NOT_DELETABLE otherwise; 409 CYCLE_CHAIN_FROZEN for a frozen cycle.
//	@Tags			billing
//	@Produce		json
//	@Param			id	path		string	true	"cycle id"
//	@Success		200	{object}	response.Envelope{data=object}
//	@Failure		401	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403	{object}	response.Envelope{error=response.ErrorBody}	"caller is not the center owner"
//	@Failure		404	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		409	{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/billing-cycles/{id} [delete]
func (h *CycleHandler) deleteCycle(c *gin.Context) {
	sc, ok := cycleScope(c)
	if !ok {
		return
	}
	cycleID, ok := pathID(c, "id", "billing cycle")
	if !ok {
		return
	}
	if err := h.svc.DeleteCycle(c.Request.Context(), sc, cycleID); err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, gin.H{"deleted": true})
}

// addCycleInvoice drafts the cycle's invoice for one more enrollment.
//
//	@Summary		Add a student's invoice to a cycle
//	@Description	Center owner only. Drafts the invoice of one enrollment of the cycle's class: quantity = the cycle's session count minus its counted sessions before the enrollment started; due on the student's first session plus the class's due days (the cycle's due date for a full cycle). Idempotent per (cycle, student): 201 when created, 200 with the existing invoice otherwise. 409 CYCLE_CHAIN_FROZEN for a frozen cycle.
//	@Tags			billing
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string						true	"cycle id"
//	@Param			request	body		CreateCycleInvoiceRequest	true	"enrollment to bill"
//	@Success		200		{object}	response.Envelope{data=CycleInvoiceResponse}	"the cycle already bills the student"
//	@Success		201		{object}	response.Envelope{data=CycleInvoiceResponse}
//	@Failure		401		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403		{object}	response.Envelope{error=response.ErrorBody}	"caller is not the center owner"
//	@Failure		404		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		409		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		422		{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/billing-cycles/{id}/invoices [post]
func (h *CycleHandler) addCycleInvoice(c *gin.Context) {
	sc, ok := cycleScope(c)
	if !ok {
		return
	}
	cycleID, ok := pathID(c, "id", "billing cycle")
	if !ok {
		return
	}
	var req CreateCycleInvoiceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Err(c, validation.BindError(err))
		return
	}
	inv, created, err := h.svc.AddInvoice(c.Request.Context(), sc, cycleID, req)
	if err != nil {
		response.Err(c, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	response.OK(c, status, inv)
}

// issueInvoice issues a draft cycle invoice.
//
//	@Summary		Issue a cycle invoice
//	@Description	Center owner only. Moves a draft invoice of a class cycle to issued; payments can be recorded against it from then on. The due date must be set. 409 INVOICE_NOT_CYCLE for an invoice of a monthly period; 409 when it is not a draft.
//	@Tags			billing
//	@Produce		json
//	@Param			id	path		string	true	"invoice id"
//	@Success		200	{object}	response.Envelope{data=CycleInvoiceResponse}
//	@Failure		401	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403	{object}	response.Envelope{error=response.ErrorBody}	"caller is not the center owner"
//	@Failure		404	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		409	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		422	{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/invoices/{id}/issue [post]
func (h *CycleHandler) issueInvoice(c *gin.Context) {
	sc, ok := cycleScope(c)
	if !ok {
		return
	}
	invoiceID, ok := pathID(c, "id", "invoice")
	if !ok {
		return
	}
	inv, err := h.svc.Issue(c.Request.Context(), sc, invoiceID)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, inv)
}

// setInvoiceDueDate moves a cycle invoice's due date.
//
//	@Summary		Change a cycle invoice's due date
//	@Description	Center owner only, while the invoice is not paid or void. 409 INVOICE_NOT_CYCLE for an invoice of a monthly period.
//	@Tags			billing
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string					true	"invoice id"
//	@Param			request	body		UpdateDueDateRequest	true	"new due date"
//	@Success		200		{object}	response.Envelope{data=CycleInvoiceResponse}
//	@Failure		401		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403		{object}	response.Envelope{error=response.ErrorBody}	"caller is not the center owner"
//	@Failure		404		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		409		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		422		{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/invoices/{id}/due-date [patch]
func (h *CycleHandler) setInvoiceDueDate(c *gin.Context) {
	sc, ok := cycleScope(c)
	if !ok {
		return
	}
	invoiceID, ok := pathID(c, "id", "invoice")
	if !ok {
		return
	}
	var req UpdateDueDateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Err(c, validation.BindError(err))
		return
	}
	inv, err := h.svc.SetDueDate(c.Request.Context(), sc, invoiceID, req)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, inv)
}

// discardInvoice deletes a draft cycle invoice.
//
//	@Summary		Discard a draft cycle invoice
//	@Description	Center owner only. Deletes a draft invoice of a class cycle with its line and adjustments; the student shows again among the cycle's students without an invoice. 409 when the invoice is not a draft; 409 INVOICE_NOT_CYCLE for an invoice of a monthly period.
//	@Tags			billing
//	@Produce		json
//	@Param			id	path		string	true	"invoice id"
//	@Success		200	{object}	response.Envelope{data=object}
//	@Failure		401	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403	{object}	response.Envelope{error=response.ErrorBody}	"caller is not the center owner"
//	@Failure		404	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		409	{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/invoices/{id} [delete]
func (h *CycleHandler) discardInvoice(c *gin.Context) {
	sc, ok := cycleScope(c)
	if !ok {
		return
	}
	invoiceID, ok := pathID(c, "id", "invoice")
	if !ok {
		return
	}
	if err := h.svc.DiscardInvoice(c.Request.Context(), sc, invoiceID); err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, gin.H{"deleted": true})
}
