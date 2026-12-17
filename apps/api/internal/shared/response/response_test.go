package response

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"teka/apps/api/internal/shared/apperror"
)

type detailedErr struct {
	app     *apperror.AppError
	details any
}

func (e *detailedErr) Error() string     { return e.app.Error() }
func (e *detailedErr) Unwrap() error     { return e.app }
func (e *detailedErr) ErrorDetails() any { return e.details }

func render(t *testing.T, err error) (int, map[string]any) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	Err(c, err)
	var body struct {
		Error map[string]any `json:"error"`
	}
	if jerr := json.Unmarshal(w.Body.Bytes(), &body); jerr != nil {
		t.Fatalf("decode %q: %v", w.Body.String(), jerr)
	}
	return w.Code, body.Error
}

func TestErrRendersDetailsOfAWrappedDetailer(t *testing.T) {
	err := fmt.Errorf("open cycle: %w", &detailedErr{
		app:     apperror.New("CYCLE_CLOSED_MONTH", http.StatusConflict, "closed"),
		details: map[string]any{"dates": []string{"2026-11-28"}},
	})
	status, body := render(t, err)
	if status != http.StatusConflict || body["code"] != "CYCLE_CLOSED_MONTH" {
		t.Fatalf("status %d body %v", status, body)
	}
	details, ok := body["details"].(map[string]any)
	if !ok {
		t.Fatalf("details missing: %v", body)
	}
	dates, _ := details["dates"].([]any)
	if len(dates) != 1 || dates[0] != "2026-11-28" {
		t.Errorf("details = %v", details)
	}
}

func TestErrKeepsFieldsBesideDetails(t *testing.T) {
	app := apperror.New("ENROLLMENT_PRICE_MODE_REQUIRED", http.StatusUnprocessableEntity, "choose")
	app.Fields = map[string]string{"enrollment_price_mode": "is required"}
	status, body := render(t, &detailedErr{app: app, details: []string{"a"}})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("status %d", status)
	}
	if fields, _ := body["fields"].(map[string]any); fields["enrollment_price_mode"] != "is required" {
		t.Errorf("fields = %v", body["fields"])
	}
	if body["details"] == nil {
		t.Errorf("details missing: %v", body)
	}
}

func TestErrHidesDetailsOfAnInternalError(t *testing.T) {
	status, body := render(t, &detailedErr{
		app:     apperror.Internal(errors.New("boom")),
		details: "secret",
	})
	if status != http.StatusInternalServerError {
		t.Fatalf("status %d", status)
	}
	if _, ok := body["details"]; ok {
		t.Errorf("internal error leaked details: %v", body)
	}
}

func TestErrWithoutDetailerHasNoDetails(t *testing.T) {
	_, body := render(t, apperror.Conflict("taken"))
	if _, ok := body["details"]; ok {
		t.Errorf("details present: %v", body)
	}
}
