// Package response owns the API response envelope:
//
//	{"success": true,  "data": ..., "meta": {...}}
//	{"success": false, "error": {"code": "...", "message": "...", "fields": {...}}}
package response

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/logger"
)

// Meta carries pagination info alongside list responses.
type Meta struct {
	Page       int   `json:"page"`
	PerPage    int   `json:"per_page"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"total_pages"`
}

// ErrorBody is the error half of the envelope; exported (with Envelope) so
// the OpenAPI annotations can reference the real wire shape.
type ErrorBody struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
	// Details carries structured error context Fields' map[string]string
	// cannot express — e.g. billing's list of unconfirmed sessions blocking a
	// period close. ErrWithDetails sets it directly; Err sets it from a
	// Detailer in the error chain.
	Details any `json:"details,omitempty"`
}

// Envelope is the wire format of every /api/v1 response.
type Envelope struct {
	Success bool       `json:"success"`
	Data    any        `json:"data,omitempty"`
	Meta    *Meta      `json:"meta,omitempty"`
	Error   *ErrorBody `json:"error,omitempty"`
}

// OK writes a success envelope with the given status and data.
func OK(c *gin.Context, status int, data any) {
	c.JSON(status, Envelope{Success: true, Data: data})
}

// List writes a success envelope with data plus pagination meta.
func List(c *gin.Context, data any, meta Meta) {
	c.JSON(http.StatusOK, Envelope{Success: true, Data: data, Meta: &meta})
}

// Detailer is an error that carries a structured payload for the envelope's
// error.details, for a refusal whose explanation is a list (the dates that
// block an action, say) rather than a flat field map.
type Detailer interface {
	ErrorDetails() any
}

// Err maps any error onto the envelope via apperror.From. Internal errors are
// logged with their cause; the client only sees a generic message. An error
// chain holding a Detailer also fills error.details, unless the status is a
// 5xx: internal details never reach the client.
func Err(c *gin.Context, err error) {
	appErr := apperror.From(err)
	var details any
	var detailer Detailer
	if appErr.Status < http.StatusInternalServerError && errors.As(err, &detailer) {
		details = detailer.ErrorDetails()
	}
	ErrWithDetails(c, appErr, details)
}

// ErrWithDetails writes an error envelope like Err, plus a structured
// Details payload the caller has already resolved (e.g. a typed error's
// attached list). Use it when Fields' flat map[string]string cannot express
// the response the API contract requires.
func ErrWithDetails(c *gin.Context, appErr *apperror.AppError, details any) {
	if appErr.Status >= http.StatusInternalServerError {
		logger.FromContext(c.Request.Context()).Error("request failed",
			"code", appErr.Code, "error", appErr.Error())
	}
	c.AbortWithStatusJSON(appErr.Status, Envelope{
		Success: false,
		Error: &ErrorBody{
			Code:    appErr.Code,
			Message: appErr.Message,
			Fields:  appErr.Fields,
			Details: details,
		},
	})
}
