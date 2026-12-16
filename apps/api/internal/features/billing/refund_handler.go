package billing

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"teka/apps/api/internal/shared/response"
	"teka/apps/api/internal/shared/validation"
)

// RefundHandler exposes the tuition refund endpoints.
type RefundHandler struct {
	svc *RefundService
}

// NewRefundHandler builds the refund handler.
func NewRefundHandler(svc *RefundService) *RefundHandler {
	return &RefundHandler{svc: svc}
}

// preview shows what a refund of the enrollment would write.
//
//	@Summary		Preview a tuition refund
//	@Description	Center owner only; writes nothing. The invoice a refund on ended_on would reduce — the enrollment's first non-void class-cycle invoice, by cycle number, whose cycle still has sessions after ended_on and carries no live refund of it, else its latest — with the counted sessions left after ended_on (a session on ended_on is the student's last), the frozen line price, the suggested amount (remaining × price, capped at max_amount), max_amount (the line amount, never above the invoice total), collected so far, and the total and payout the suggestion would leave. ended_on defaults to the enrollment's end date, or today while it is open; once ended, only its end date is accepted (422 otherwise). 409 REFUND_NO_INVOICE: no class-cycle invoice; 409 REFUND_DRAFT_INVOICE (details: invoice_id): the invoice is a draft, discard it with DELETE /invoices/{id} instead; 409 REFUND_EXISTS (details: invoice_id): already refunded; 409 REFUND_INVOICE_AMBIGUOUS: two invoices in one cycle.
//	@Tags			billing
//	@Produce		json
//	@Param			id			path		string	true	"enrollment id"
//	@Param			ended_on	query		string	false	"YYYY-MM-DD withdrawal date"
//	@Success		200			{object}	response.Envelope{data=RefundPreviewResponse}
//	@Failure		401			{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403			{object}	response.Envelope{error=response.ErrorBody}	"caller is not the center owner"
//	@Failure		404			{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		409			{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		422			{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/enrollments/{id}/refund-preview [get]
func (h *RefundHandler) preview(c *gin.Context) {
	sc, ok := cycleScope(c)
	if !ok {
		return
	}
	enrollmentID, ok := pathID(c, "id", "enrollment")
	if !ok {
		return
	}
	var q RefundPreviewQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		response.Err(c, validation.BindError(err))
		return
	}
	resp, err := h.svc.Preview(c.Request.Context(), sc, enrollmentID, q)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, resp)
}

// create refunds the enrollment's tuition.
//
//	@Summary		Refund tuition and end the enrollment
//	@Description	Center owner only. One transaction under the invoice's lock: ends the enrollment on ended_on (unless already ended on that date), adds a refund adjustment of −amount with the reason's name to the invoice the preview names, recomputes it, and when the invoice then holds more than its total records a refund payout of min(amount, paid − new total) allocated to it, dated today. amount is 0 to max_amount; 0 writes no adjustment. note is required when amount differs from the suggestion or ended_on is before today. reason_item_id must be a live refund_reason catalog item of the center (422 otherwise). Same 409s as the preview; REFUND_EXISTS also when another refund wins a race.
//	@Tags			billing
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string				true	"enrollment id"
//	@Param			request	body		CreateRefundRequest	true	"refund"
//	@Success		201		{object}	response.Envelope{data=RefundResultResponse}
//	@Failure		401		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403		{object}	response.Envelope{error=response.ErrorBody}	"caller is not the center owner"
//	@Failure		404		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		409		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		422		{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/enrollments/{id}/refund [post]
func (h *RefundHandler) create(c *gin.Context) {
	sc, ok := cycleScope(c)
	if !ok {
		return
	}
	enrollmentID, ok := pathID(c, "id", "enrollment")
	if !ok {
		return
	}
	var req CreateRefundRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Err(c, validation.BindError(err))
		return
	}
	resp, err := h.svc.Refund(c.Request.Context(), sc, enrollmentID, req)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusCreated, resp)
}

// recordPayout records a refund's payout again.
//
//	@Summary		Record a refund payout again
//	@Description	Center owner only. After the refund's payout was reversed (POST /payments/{id}/reverse), pays back min(amount, paid − total) of the still over-collected invoice as a new refund payout dated today, and points the refund at it. 409 REFUND_CANCELLED; 409 REFUND_PAYOUT_LIVE: the payout stands; 409 REFUND_NOT_OVER_COLLECTED: the invoice holds no more than it is due.
//	@Tags			billing
//	@Produce		json
//	@Param			id	path		string	true	"refund id"
//	@Success		200	{object}	response.Envelope{data=RefundResultResponse}
//	@Failure		401	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403	{object}	response.Envelope{error=response.ErrorBody}	"caller is not the center owner"
//	@Failure		404	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		409	{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/refunds/{id}/payout [post]
func (h *RefundHandler) recordPayout(c *gin.Context) {
	sc, ok := cycleScope(c)
	if !ok {
		return
	}
	refundID, ok := pathID(c, "id", "refund")
	if !ok {
		return
	}
	resp, err := h.svc.RecordPayout(c.Request.Context(), sc, refundID)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, resp)
}

// cancel undoes a refund that has no live payout.
//
//	@Summary		Cancel a refund
//	@Description	Center owner only. Allowed while the refund has no live payout (none recorded, or reversed): adds the opposite-sign adjustment, recomputes the invoice and marks the refund cancelled, so the enrollment can be refunded again with another amount. The enrollment stays ended. 409 REFUND_CANCELLED; 409 REFUND_PAYOUT_LIVE: reverse the payout first.
//	@Tags			billing
//	@Produce		json
//	@Param			id	path		string	true	"refund id"
//	@Success		200	{object}	response.Envelope{data=RefundResultResponse}
//	@Failure		401	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403	{object}	response.Envelope{error=response.ErrorBody}	"caller is not the center owner"
//	@Failure		404	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		409	{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/refunds/{id}/cancel [post]
func (h *RefundHandler) cancel(c *gin.Context) {
	sc, ok := cycleScope(c)
	if !ok {
		return
	}
	refundID, ok := pathID(c, "id", "refund")
	if !ok {
		return
	}
	resp, err := h.svc.Cancel(c.Request.Context(), sc, refundID)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, resp)
}
