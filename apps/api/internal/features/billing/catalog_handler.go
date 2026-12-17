package billing

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/response"
	"teka/apps/api/internal/shared/validation"
)

// CatalogHandler exposes the center billing catalog endpoints.
type CatalogHandler struct {
	svc *CatalogService
}

// NewCatalogHandler builds the catalog handler.
func NewCatalogHandler(svc *CatalogService) *CatalogHandler {
	return &CatalogHandler{svc: svc}
}

func catalogScope(c *gin.Context) (authctx.Scope, bool) {
	sc, ok := authctx.ScopeFrom(c)
	if !ok {
		response.Err(c, apperror.Unauthorized("authentication required"))
		return authctx.Scope{}, false
	}
	return sc, true
}

// list returns the center billing catalog.
//
//	@Summary		List billing catalog items
//	@Description	Live items of the caller's center, ordered by kind then name. Without kind both lists are returned. other_charge items carry a default amount in đồng; refund_reason items have default_amount null.
//	@Tags			billing
//	@Produce		json
//	@Param			kind	query		string	false	"other_charge or refund_reason"	Enums(other_charge, refund_reason)
//	@Success		200		{object}	response.Envelope{data=[]CatalogItemResponse}
//	@Failure		401		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		422		{object}	response.Envelope{error=response.ErrorBody}	"unknown kind"
//	@Security		BearerAuth
//	@Router			/billing-catalog [get]
func (h *CatalogHandler) list(c *gin.Context) {
	sc, ok := catalogScope(c)
	if !ok {
		return
	}
	items, err := h.svc.List(c.Request.Context(), sc, c.Query("kind"))
	if err != nil {
		response.Err(c, err)
		return
	}
	out := make([]CatalogItemResponse, len(items))
	for i := range items {
		out[i] = CatalogItemFromModel(&items[i])
	}
	response.OK(c, http.StatusOK, out)
}

// create adds a billing catalog item.
//
//	@Summary		Create billing catalog item
//	@Description	Center owner only. The name is trimmed and inner spaces folded; it must be unique within its list, case aside (409 CATALOG_NAME_TAKEN). default_amount is required and above 0 for other_charge, and must be null for refund_reason.
//	@Tags			billing
//	@Accept			json
//	@Produce		json
//	@Param			request	body		CreateCatalogItemRequest	true	"item"
//	@Success		201		{object}	response.Envelope{data=CatalogItemResponse}
//	@Failure		401		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403		{object}	response.Envelope{error=response.ErrorBody}	"caller is not the center owner"
//	@Failure		409		{object}	response.Envelope{error=response.ErrorBody}	"CATALOG_NAME_TAKEN"
//	@Failure		422		{object}	response.Envelope{error=response.ErrorBody}	"validation failed"
//	@Security		BearerAuth
//	@Router			/billing-catalog [post]
func (h *CatalogHandler) create(c *gin.Context) {
	sc, ok := catalogScope(c)
	if !ok {
		return
	}
	var req CreateCatalogItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Err(c, validation.BindError(err))
		return
	}
	item, err := h.svc.Create(c.Request.Context(), sc, req)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusCreated, CatalogItemFromModel(item))
}

// update renames a billing catalog item and replaces its default amount.
//
//	@Summary		Update billing catalog item
//	@Description	Center owner only. The kind cannot change. Same name and amount rules as create. Invoices and refunds that used the item keep their own copy of its name.
//	@Tags			billing
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string						true	"catalog item id"
//	@Param			request	body		UpdateCatalogItemRequest	true	"new name and default amount"
//	@Success		200		{object}	response.Envelope{data=CatalogItemResponse}
//	@Failure		401		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403		{object}	response.Envelope{error=response.ErrorBody}	"caller is not the center owner"
//	@Failure		404		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		409		{object}	response.Envelope{error=response.ErrorBody}	"CATALOG_NAME_TAKEN"
//	@Failure		422		{object}	response.Envelope{error=response.ErrorBody}	"validation failed"
//	@Security		BearerAuth
//	@Router			/billing-catalog/{id} [put]
func (h *CatalogHandler) update(c *gin.Context) {
	sc, ok := catalogScope(c)
	if !ok {
		return
	}
	itemID, ok := pathID(c, "id", "billing catalog item")
	if !ok {
		return
	}
	var req UpdateCatalogItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Err(c, validation.BindError(err))
		return
	}
	item, err := h.svc.Update(c.Request.Context(), sc, itemID, req)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, CatalogItemFromModel(item))
}

// delete soft-deletes a billing catalog item.
//
//	@Summary		Delete billing catalog item
//	@Description	Center owner only. Soft delete: the item leaves the list and its name becomes free; invoices and refunds that used it keep their own copy of the name.
//	@Tags			billing
//	@Produce		json
//	@Param			id	path		string	true	"catalog item id"
//	@Success		200	{object}	response.Envelope{data=object}
//	@Failure		401	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403	{object}	response.Envelope{error=response.ErrorBody}	"caller is not the center owner"
//	@Failure		404	{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/billing-catalog/{id} [delete]
func (h *CatalogHandler) delete(c *gin.Context) {
	sc, ok := catalogScope(c)
	if !ok {
		return
	}
	itemID, ok := pathID(c, "id", "billing catalog item")
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), sc, itemID); err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, gin.H{"deleted": true})
}
