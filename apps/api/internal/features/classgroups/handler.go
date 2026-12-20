package classgroups

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/logger"
	"teka/apps/api/internal/shared/response"
	"teka/apps/api/internal/shared/validation"
)

// Handler exposes a class's Zalo group: one read for the class's staff, and
// the owner's list, bind and unbind.
type Handler struct {
	svc *Service
}

// NewHandler builds the classgroups handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// classRequest resolves the caller's scope and the class id in the path; a
// malformed id reads as the class not existing.
func classRequest(c *gin.Context) (authctx.Scope, uuid.UUID, bool) {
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

// get returns the class's bound Zalo group.
//
//	@Summary		Get a class's Zalo group
//	@Description	Anyone who can read the class gets group_name and picked_at (both null when no group is bound). The owner also gets group_id and state: ok, account_changed (the owner's linked Zalo account differs from the one the group was picked with) or not_linked. Zalo is not contacted.
//	@Tags			class-zalo-group
//	@Produce		json
//	@Param			id	path		string	true	"class id"
//	@Success		200	{object}	response.Envelope{data=GroupResponse}
//	@Failure		401	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404	{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/api/v1/classes/{id}/zalo-group [get]
func (h *Handler) get(c *gin.Context) {
	sc, classID, ok := classRequest(c)
	if !ok {
		return
	}
	group, err := h.svc.Get(c.Request.Context(), sc, classID)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, group)
}

// candidates lists the owner's Zalo groups for the picker.
//
//	@Summary		List the owner's Zalo groups for a class
//	@Description	Owner only. Fetched live from the owner's linked Zalo account and never stored. bound_class names another class of this center holding the group; disabled_reason is e2ee for a group that cannot be bound. 409 ZALO_NOT_LINKED or ZALO_LINK_EXPIRED when the link is missing or dead; 503 ZALO_GROUP_LIST_TIMEOUT when Zalo is too slow; 502 ZALO_UNAVAILABLE on another Zalo error. Rate limited.
//	@Tags			class-zalo-group
//	@Produce		json
//	@Param			id	path		string	true	"class id"
//	@Success		200	{object}	response.Envelope{data=CandidatesResponse}
//	@Failure		401	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		409	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		429	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		502	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		503	{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/api/v1/classes/{id}/zalo-group/candidates [get]
func (h *Handler) candidates(c *gin.Context) {
	sc, classID, ok := classRequest(c)
	if !ok {
		return
	}
	list, err := h.svc.Candidates(c.Request.Context(), sc, classID)
	if err != nil {
		response.Err(c, err)
		return
	}
	bound, disabled := 0, 0
	for _, g := range list.Groups {
		if g.BoundClass != nil {
			bound++
		}
		if g.DisabledReason != nil {
			disabled++
		}
	}
	logger.FromContext(c.Request.Context()).Info("classgroups: listed candidate groups",
		"class_id", classID, "groups", len(list.Groups), "bound_elsewhere", bound, "disabled", disabled)
	response.OK(c, http.StatusOK, list)
}

// bind binds one of the owner's Zalo groups to the class.
//
//	@Summary		Bind a Zalo group to a class
//	@Description	Owner only. The owner's Zalo account must be in the group now; its name and the account's uid are read from Zalo, never from the request. 409 GROUP_BOUND (details.bound_class) when another class of this center holds the group: unbind it there first. 422 GROUP_NOT_FOUND when the account is not in the group, GROUP_E2EE for an end-to-end encrypted group. Binding the same group again refreshes its name. Rate limited.
//	@Tags			class-zalo-group
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string		true	"class id"
//	@Param			body	body		BindRequest	true	"group to bind"
//	@Success		200		{object}	response.Envelope{data=GroupResponse}
//	@Failure		401		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		409		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		422		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		429		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		502		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		503		{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/api/v1/classes/{id}/zalo-group [put]
func (h *Handler) bind(c *gin.Context) {
	sc, classID, ok := classRequest(c)
	if !ok {
		return
	}
	var req BindRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Err(c, validation.BindError(err))
		return
	}
	group, err := h.svc.Bind(c.Request.Context(), sc, classID, req.GroupID)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, group)
}

// unbind removes the class's Zalo group.
//
//	@Summary		Unbind a class's Zalo group
//	@Description	Owner only. Frees the group for another class. Succeeds when the class has no group.
//	@Tags			class-zalo-group
//	@Param			id	path	string	true	"class id"
//	@Success		204
//	@Failure		401	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404	{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/api/v1/classes/{id}/zalo-group [delete]
func (h *Handler) unbind(c *gin.Context) {
	sc, classID, ok := classRequest(c)
	if !ok {
		return
	}
	if err := h.svc.Unbind(c.Request.Context(), sc, classID); err != nil {
		response.Err(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
