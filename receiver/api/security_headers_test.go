package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

var expectedSecurityHeaders = map[string]string{
	"Content-Security-Policy":    contentSecurityPolicy,
	"X-Content-Type-Options":     "nosniff",
	"X-Frame-Options":            "DENY",
	"Referrer-Policy":            "no-referrer",
	"Permissions-Policy":         "geolocation=(), microphone=(), camera=()",
	"Cross-Origin-Opener-Policy": "same-origin",
}

func TestSecurityHeadersAppliesToEveryResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(SecurityHeaders())
	router.GET("/ok", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	router.GET("/missing", func(c *gin.Context) { c.JSON(http.StatusNotFound, gin.H{"error": "not found"}) })

	for path, wantStatus := range map[string]int{"/ok": http.StatusOK, "/missing": http.StatusNotFound} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))

		if recorder.Code != wantStatus {
			t.Errorf("%s: status = %d, ingin %d", path, recorder.Code, wantStatus)
		}
		for header, want := range expectedSecurityHeaders {
			if got := recorder.Header().Get(header); got != want {
				t.Errorf("%s: %s = %q, ingin %q", path, header, got, want)
			}
		}
	}
}

// Stream SSE harus tetap utuh: middleware hanya menambah header, tidak menyentuh body
// maupun Content-Type yang sudah diset handler.
func TestSecurityHeadersKeepsSSEBodyIntact(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(SecurityHeaders())
	router.GET("/events", func(c *gin.Context) {
		c.Writer.Header().Set("Content-Type", "text/event-stream")
		c.Writer.WriteString("event: connected\ndata: {}\n\n")
		c.Writer.Flush()
	})

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/events", nil))

	if got := recorder.Header().Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("Content-Type = %q, ingin text/event-stream", got)
	}
	if got := recorder.Body.String(); got != "event: connected\ndata: {}\n\n" {
		t.Errorf("body = %q, ingin tidak berubah", got)
	}
	if !recorder.Flushed {
		t.Errorf("penulis SSE tidak di-flush")
	}
}
