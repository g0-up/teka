package groupnotice

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/response"
	"teka/apps/api/internal/shared/validation"
)

// Handler exposes the owner's group notice templates and preview. Nothing
// here logs a template body or a rendered notice.
type Handler struct {
	svc *Service
}

// NewHandler builds the group notice handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func scope(c *gin.Context) (authctx.Scope, bool) {
	sc, ok := authctx.ScopeFrom(c)
	if !ok {
		response.Err(c, apperror.Unauthorized("authentication required"))
	}
	return sc, ok
}

// classRequest resolves the caller's scope and the class id in the path; a
// malformed id reads as the class not existing.
func classRequest(c *gin.Context) (authctx.Scope, uuid.UUID, bool) {
	sc, ok := scope(c)
	if !ok {
		return authctx.Scope{}, uuid.UUID{}, false
	}
	classID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Err(c, apperror.NotFound("class"))
		return authctx.Scope{}, uuid.UUID{}, false
	}
	return sc, classID, true
}

// centerTemplates returns the center's group notice settings.
//
//	@Summary		Get the center's group notice templates (owner-only)
//	@Description	Both billing models: the center's template (null when the system default applies), the default and the variables the editor offers. max_units is the length limit in UTF-16 code units ("ký tự"); monthly_due_day is the day of the following month a month's tuition is due, null when unset.
//	@Tags			group-notice
//	@Produce		json
//	@Success		200	{object}	response.Envelope{data=CenterTemplatesResponse}
//	@Failure		401	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403	{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/api/v1/centers/me/group-notice-templates [get]
func (h *Handler) centerTemplates(c *gin.Context) {
	sc, ok := scope(c)
	if !ok {
		return
	}
	resp, err := h.svc.CenterTemplates(c.Request.Context(), sc)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, resp)
}

// saveCenterTemplate stores the center's template for one billing model.
//
//	@Summary		Save the center's group notice template (owner-only)
//	@Description	Applies to every class of that billing model without its own template. The body is stored NFC-normalised. 422 TEMPLATE_INVALID lists every problem in details.problems (line, code, variable): blank, too_long, unknown_variable, other_model_variable, unclosed_brace, invalid_character.
//	@Tags			group-notice
//	@Accept			json
//	@Produce		json
//	@Param			model	path		string			true	"billing model"	Enums(cycle, per_session)
//	@Param			request	body		TemplateRequest	true	"template"
//	@Success		200		{object}	response.Envelope{data=ModelTemplates}
//	@Failure		401		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		422		{object}	response.Envelope{error=response.ErrorBody{details=TemplateProblems}}
//	@Security		BearerAuth
//	@Router			/api/v1/centers/me/group-notice-templates/{model} [put]
func (h *Handler) saveCenterTemplate(c *gin.Context) {
	sc, ok := scope(c)
	if !ok {
		return
	}
	var req TemplateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Err(c, validation.BindError(err))
		return
	}
	resp, err := h.svc.SaveCenterTemplate(c.Request.Context(), sc, c.Param("model"), req)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, resp)
}

// resetCenterTemplate resets the center's template for one billing model.
//
//	@Summary		Reset the center's group notice template (owner-only)
//	@Description	Removes the center's template so the system default applies again. Succeeds when there is none.
//	@Tags			group-notice
//	@Produce		json
//	@Param			model	path		string	true	"billing model"	Enums(cycle, per_session)
//	@Success		200		{object}	response.Envelope{data=ModelTemplates}
//	@Failure		401		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		422		{object}	response.Envelope{error=response.ErrorBody}	"unknown model"
//	@Security		BearerAuth
//	@Router			/api/v1/centers/me/group-notice-templates/{model} [delete]
func (h *Handler) resetCenterTemplate(c *gin.Context) {
	sc, ok := scope(c)
	if !ok {
		return
	}
	resp, err := h.svc.ResetCenterTemplate(c.Request.Context(), sc, c.Param("model"))
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, resp)
}

// classTemplate returns the template that applies to a class.
//
//	@Summary		Get a class's group notice template (owner-only)
//	@Description	The template for the class's current billing model: its own (level class), else the center's (center), else the system default (system). stored is the class's own template, null when it has none.
//	@Tags			group-notice
//	@Produce		json
//	@Param			id	path		string	true	"class id"
//	@Success		200	{object}	response.Envelope{data=ClassTemplateResponse}
//	@Failure		401	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404	{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/api/v1/classes/{id}/group-notice-template [get]
func (h *Handler) classTemplate(c *gin.Context) {
	sc, classID, ok := classRequest(c)
	if !ok {
		return
	}
	resp, err := h.svc.ClassTemplate(c.Request.Context(), sc, classID)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, resp)
}

// saveClassTemplate stores the class's own template.
//
//	@Summary		Save a class's group notice template (owner-only)
//	@Description	Stored for the class's current billing model; a template kept for the other model applies again if the class switches back. 422 TEMPLATE_INVALID lists every problem in details.problems.
//	@Tags			group-notice
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string			true	"class id"
//	@Param			request	body		TemplateRequest	true	"template"
//	@Success		200		{object}	response.Envelope{data=ClassTemplateResponse}
//	@Failure		401		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		422		{object}	response.Envelope{error=response.ErrorBody{details=TemplateProblems}}
//	@Security		BearerAuth
//	@Router			/api/v1/classes/{id}/group-notice-template [put]
func (h *Handler) saveClassTemplate(c *gin.Context) {
	sc, classID, ok := classRequest(c)
	if !ok {
		return
	}
	var req TemplateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Err(c, validation.BindError(err))
		return
	}
	resp, err := h.svc.SaveClassTemplate(c.Request.Context(), sc, classID, req)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, resp)
}

// resetClassTemplate removes the class's own template.
//
//	@Summary		Reset a class's group notice template (owner-only)
//	@Description	Removes the class's own template for its current billing model, so the center's template (or the system default) applies. Succeeds when there is none.
//	@Tags			group-notice
//	@Produce		json
//	@Param			id	path		string	true	"class id"
//	@Success		200	{object}	response.Envelope{data=ClassTemplateResponse}
//	@Failure		401	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404	{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/api/v1/classes/{id}/group-notice-template [delete]
func (h *Handler) resetClassTemplate(c *gin.Context) {
	sc, classID, ok := classRequest(c)
	if !ok {
		return
	}
	resp, err := h.svc.ResetClassTemplate(c.Request.Context(), sc, classID)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, resp)
}

// preview renders a group notice for a class.
//
//	@Summary		Preview a class's group notice (owner-only)
//	@Description	Renders body, or the class's template when body is absent, for period_id, or the class's latest cycle or month when absent. period is null when the class has no period yet: the period variables are then empty and their lines dropped. Template problems come back in problems (text is empty when one stops the render); a notice over max_units adds a too_long problem. 404 when period_id is not a period of the class; 422 PERIOD_MODEL_MISMATCH when it does not match the class's billing model. Writes nothing.
//	@Tags			group-notice
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string			true	"class id"
//	@Param			request	body		PreviewRequest	true	"draft and period"
//	@Success		200		{object}	response.Envelope{data=PreviewResponse}
//	@Failure		401		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		422		{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/api/v1/classes/{id}/group-notice/preview [post]
func (h *Handler) preview(c *gin.Context) {
	sc, classID, ok := classRequest(c)
	if !ok {
		return
	}
	var req PreviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Err(c, validation.BindError(err))
		return
	}
	resp, err := h.svc.Preview(c.Request.Context(), sc, classID, req)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, resp)
}

// SendHandler exposes sending a class's notice into its Zalo group, the
// owner's record of a manual send, and the history of both. Nothing here
// logs the text or the group name.
type SendHandler struct {
	sender *Sender
}

// NewSendHandler builds the send handler.
func NewSendHandler(sender *Sender) *SendHandler {
	return &SendHandler{sender: sender}
}

// send sends the class's notice into its bound Zalo group.
//
//	@Summary		Send a class's notice into its Zalo group (owner-only)
//	@Description	Renders the class's notice for period_id and sends it, @All mention included, through the owner's linked Zalo account into the class's bound group. Checks in order: GROUP_NOT_BOUND (409); ZALO_NOT_LINKED / ZALO_LINK_EXPIRED (409); ZALO_SLOW_TRY_AGAIN (503) when restoring the Zalo session was slow, nothing recorded; 404 for a period not of the class, 422 PERIOD_MODEL_MISMATCH; NOTHING_ISSUED / MONTH_NOT_CLOSED (409); SEND_IN_PROGRESS (409); ALREADY_SENT / OUTCOME_UNKNOWN (409, details.previous_at) unless resend is true; NOTICE_TOO_LONG (422, details.units and max_units); ZALO_BUSY_DM_RUN / ZALO_BUSY_GROUP (409). A send that did not go out answers 409 with ZALO_ACCOUNT_CHANGED, GROUP_UNAVAILABLE, GROUP_E2EE, GROUP_LOCKED, MENTION_NOT_ALLOWED, ZALO_LINK_EXPIRED, ZALO_NOT_LINKED or ZALO_NOT_DELIVERED (recorded failed), or OUTCOME_UNKNOWN when Zalo may have delivered it (recorded unknown); these carry details.record_id. Every error from SEND_IN_PROGRESS on carries details.rendered_text for copying.
//	@Tags			group-notice
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string		true	"class id"
//	@Param			request	body		SendRequest	true	"period and resend confirmation"
//	@Success		201		{object}	response.Envelope{data=NoticeRecord}
//	@Failure		400		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		401		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		409		{object}	response.Envelope{error=response.ErrorBody{details=SendErrorDetails}}
//	@Failure		422		{object}	response.Envelope{error=response.ErrorBody{details=SendErrorDetails}}
//	@Failure		429		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		503		{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/api/v1/classes/{id}/group-notices [post]
func (h *SendHandler) send(c *gin.Context) {
	sc, classID, ok := classRequest(c)
	if !ok {
		return
	}
	var req SendRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Err(c, validation.BindError(err))
		return
	}
	rec, err := h.sender.Send(c.Request.Context(), sc, classID, req)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusCreated, rec)
}

// recordManual records that the owner pasted the class's notice by hand.
//
//	@Summary		Record a manual send of a class's notice (owner-only)
//	@Description	Renders the class's notice for period_id now and records it as sent by hand (channel zalo_manual), which also answers a send left OUTCOME_UNKNOWN. Sends nothing. GROUP_NOT_BOUND, NOTHING_ISSUED, MONTH_NOT_CLOSED (409), 404 and PERIOD_MODEL_MISMATCH (422) as for a send; SEND_IN_PROGRESS (409, details.rendered_text) while a send of the notice runs. A notice over the length limit may still be recorded.
//	@Tags			group-notice
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string				true	"class id"
//	@Param			request	body		ManualSendRequest	true	"period"
//	@Success		201		{object}	response.Envelope{data=NoticeRecord}
//	@Failure		400		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		401		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		409		{object}	response.Envelope{error=response.ErrorBody{details=SendErrorDetails}}
//	@Failure		422		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		429		{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/api/v1/classes/{id}/group-notices/manual [post]
func (h *SendHandler) recordManual(c *gin.Context) {
	sc, classID, ok := classRequest(c)
	if !ok {
		return
	}
	var req ManualSendRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Err(c, validation.BindError(err))
		return
	}
	rec, err := h.sender.RecordManual(c.Request.Context(), sc, classID, req)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusCreated, rec)
}

// history lists the sends of a class's notice about one period.
//
//	@Summary		List the sends of a class's notice (owner-only)
//	@Description	Every send and manual record of the class's notice about period_id, newest first, with the rendered text and the sender's name. Two teacher periods of one month share a notice, so their sends are listed together. 404 when period_id is missing, malformed, or not a period of the class.
//	@Tags			group-notice
//	@Produce		json
//	@Param			id			path		string	true	"class id"
//	@Param			period_id	query		string	true	"billing period id"
//	@Success		200			{object}	response.Envelope{data=NoticeHistory}
//	@Failure		401			{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403			{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404			{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/api/v1/classes/{id}/group-notices [get]
func (h *SendHandler) history(c *gin.Context) {
	sc, classID, ok := classRequest(c)
	if !ok {
		return
	}
	periodID, err := uuid.Parse(c.Query("period_id"))
	if err != nil {
		// A missing or malformed id reads as a period the class does not
		// have, matching how a malformed path id is answered.
		response.Err(c, apperror.NotFound("billing period"))
		return
	}
	resp, err := h.sender.History(c.Request.Context(), sc, classID, periodID)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, resp)
}
