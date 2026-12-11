package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
)

func TestServerErrorAnswers500WithSafeMessage(t *testing.T) {
	e := echo.New()
	rec := httptest.NewRecorder()
	c := e.NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)
	if err := serverError(c, errors.New("db exploded"), "request failed"); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusInternalServerError || rec.Body.String() != "{\"error\":\"request failed\"}\n" {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}
