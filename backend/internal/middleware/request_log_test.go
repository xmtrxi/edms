package middleware

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"
)

func TestRequestLoggerRecordsHiddenServerErrors(t *testing.T) {
	var out bytes.Buffer
	e := echo.New()
	e.Use(echomw.RequestID())
	e.Use(RequestLogger(slog.New(slog.NewJSONHandler(&out, nil))))
	e.GET("/boom", func(c *echo.Context) error {
		RecordError(c, errors.New("gotenberg convert failed (503 Service Unavailable): timeout"))
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "request failed"})
	})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/boom", nil))

	var line map[string]any
	if err := json.Unmarshal(out.Bytes(), &line); err != nil {
		t.Fatalf("log line is not JSON: %q", out.String())
	}
	if line["level"] != "ERROR" || line["status"] != float64(500) {
		t.Fatalf("want an ERROR line for a 500, got %v", line)
	}
	if line["error"] != "gotenberg convert failed (503 Service Unavailable): timeout" {
		t.Fatalf("underlying error not logged: %v", line["error"])
	}
	id := rec.Header().Get(echo.HeaderXRequestID)
	if id == "" || line["request_id"] != id {
		t.Fatalf("request id %q not logged (got %v)", id, line["request_id"])
	}
}
