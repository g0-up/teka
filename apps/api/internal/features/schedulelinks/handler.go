package schedulelinks

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/response"
)

// Handler exposes the share-link endpoints: three for the owner, one public.
type Handler struct {
	svc *Service
}

// NewHandler builds the schedulelinks handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// ownerRequest resolves the caller's scope and the class id in the path; a
// malformed id reads as the class not existing.
func (h *Handler) ownerRequest(c *gin.Context) (authctx.Scope, uuid.UUID, bool) {
	sc, ok := authctx.ScopeFrom(c)
	if !ok {
		response.Err(c, apperror.Unauthorized("authentication required"))
		return authctx.Scope{}, uuid.UUID{}, false
	}
	classID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Err(c, apperror.NotFound("class"))
		return authctx.Scope{}, uuid.UUID{}, false
	}
	return sc, classID, true
}

// get returns the class's share link.
//
//	@Summary		Get a class's public schedule link
//	@Description	Owner only. Returns the link families open without logging in. url, created_at and expires_on are null when the class has no link; expires_on is also null when the class has no end date. active is false when the class is archived or more than three days past its end date, so the link opens nothing.
//	@Tags			schedule-links
//	@Produce		json
//	@Param			id	path		string	true	"class id"
//	@Success		200	{object}	response.Envelope{data=LinkResponse}
//	@Failure		401	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404	{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/api/v1/classes/{id}/schedule-link [get]
func (h *Handler) get(c *gin.Context) {
	sc, classID, ok := h.ownerRequest(c)
	if !ok {
		return
	}
	link, err := h.svc.Get(c.Request.Context(), sc, classID)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, link)
}

// issue creates the class's share link, replacing any earlier one.
//
//	@Summary		Create or rotate a class's public schedule link
//	@Description	Owner only. Issues a fresh link; a link the class already had stops working immediately. 409 when the class is archived or more than three days past its end date.
//	@Tags			schedule-links
//	@Produce		json
//	@Param			id	path		string	true	"class id"
//	@Success		200	{object}	response.Envelope{data=LinkResponse}
//	@Failure		401	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		409	{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/api/v1/classes/{id}/schedule-link [post]
func (h *Handler) issue(c *gin.Context) {
	sc, classID, ok := h.ownerRequest(c)
	if !ok {
		return
	}
	link, err := h.svc.Issue(c.Request.Context(), sc, classID)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, link)
}

// revoke removes the class's share link.
//
//	@Summary		Revoke a class's public schedule link
//	@Description	Owner only. The link stops working immediately. Succeeds when the class has no link.
//	@Tags			schedule-links
//	@Param			id	path	string	true	"class id"
//	@Success		204
//	@Failure		401	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404	{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/api/v1/classes/{id}/schedule-link [delete]
func (h *Handler) revoke(c *gin.Context) {
	sc, classID, ok := h.ownerRequest(c)
	if !ok {
		return
	}
	if err := h.svc.Revoke(c.Request.Context(), sc, classID); err != nil {
		response.Err(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// view returns the public calendar a token opens.
//
//	@Summary		View a class schedule through its public link
//	@Description	No authentication: the token from the shared URL is the only credential. Returns the class's weekly timetable and its sessions for one calendar month (the Monday-to-Sunday weeks covering it), chosen with `month` (YYYY-MM) inside the class's start and end months, or six months past the current one for a class with no end date; a missing or malformed month means the current one and an out-of-range month moves to the nearest bound. No teacher, student, attendance or tuition data. Every token that opens nothing (unknown, revoked, replaced, expired, archived class) gets the same 404.
//	@Tags			schedule-links
//	@Accept			json
//	@Produce		json
//	@Param			body	body		ViewRequest	true	"token from the shared URL and an optional month"
//	@Success		200		{object}	response.Envelope{data=PublicSchedule}
//	@Failure		404		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		429		{object}	response.Envelope{error=response.ErrorBody}
//	@Router			/api/v1/schedule-links/view [post]
func (h *Handler) view(c *gin.Context) {
	var req ViewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		// An unreadable body is one more token that opens nothing.
		response.Err(c, errLinkGone())
		return
	}
	schedule, err := h.svc.View(c.Request.Context(), req.Token, req.Month)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, schedule)
}
