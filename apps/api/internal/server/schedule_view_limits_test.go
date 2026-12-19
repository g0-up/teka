package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"teka/apps/api/internal/config"
)

func TestScheduleViewLimitsBucketOnlyWellFormedTokens(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/view", append(scheduleViewLimits(&config.Config{}), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})...)
	post := func(token string) int {
		req := httptest.NewRequest(http.MethodPost, "/view", strings.NewReader(`{"token":"`+token+`"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code
	}

	// A malformed token never reaches the database, so it gets no bucket: a
	// caller cannot grow the limiter with keys of its own choosing.
	for i := range 200 {
		if code := post("not-a-token"); code != http.StatusNoContent {
			t.Fatalf("malformed token, request %d: want it passed through, got %d", i+1, code)
		}
	}

	wellFormed := strings.Repeat("a", 43)
	for i := range 120 {
		if code := post(wellFormed); code != http.StatusNoContent {
			t.Fatalf("well-formed token, request %d: want it allowed, got %d", i+1, code)
		}
	}
	if code := post(wellFormed); code != http.StatusTooManyRequests {
		t.Fatalf("well-formed token, request 121: want 429, got %d", code)
	}
}
