package handler

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"
	"github.com/surrealdb/surrealdb.go"

	"github.com/xmtrxi/edms/internal/cache"
	"github.com/xmtrxi/edms/internal/config"
	"github.com/xmtrxi/edms/internal/database"
	"github.com/xmtrxi/edms/internal/gotenberg"
	"github.com/xmtrxi/edms/internal/middleware"
	"github.com/xmtrxi/edms/internal/queue"
	"github.com/xmtrxi/edms/internal/realtime"
	"github.com/xmtrxi/edms/internal/scan"
	"github.com/xmtrxi/edms/internal/search"
	"github.com/xmtrxi/edms/internal/service"
	"github.com/xmtrxi/edms/internal/storage"
)

type Deps struct {
	Cfg     config.Config
	Logger  *slog.Logger
	DB      *database.DB
	Cache   *cache.Cache
	Storage storage.Provider
	Queue   *queue.Client
	Search  *search.Client
	// Office converts Office files to PDF for previews; nil when not configured.
	Office *gotenberg.Client
	// Realtime pushes live events to browsers; nil disables live updates.
	Realtime *realtime.Hub
	// Scanner checks uploads for malware; nil when scanning is off.
	Scanner scan.Scanner
}

func (d Deps) Client() *surrealdb.DB {
	if d.DB == nil {
		return nil
	}
	return d.DB.Client()
}

func respondJSON[T any](c *echo.Context, code int, data T) error {
	return c.JSON(code, data)
}

func respondError(c *echo.Context, code int, message string) error {
	return c.JSON(code, map[string]string{"error": message})
}

// serverError answers 500 with a safe message and hands the real error to
// the request log.
func serverError(c *echo.Context, err error, message string) error {
	middleware.RecordError(c, err)
	return respondError(c, http.StatusInternalServerError, message)
}

// scanRefusal answers an upload the malware scanner refused. It reports false
// for any other error.
func scanRefusal(c *echo.Context, err error) (error, bool) {
	switch {
	case errors.Is(err, service.ErrMalwareDetected):
		return respondError(c, http.StatusUnprocessableEntity, err.Error()), true
	case errors.Is(err, service.ErrScanUnavailable):
		return respondError(c, http.StatusServiceUnavailable, err.Error()), true
	}
	return nil, false
}

func bind(c *echo.Context, dst any) error {
	if err := c.Bind(dst); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	return nil
}

func parsePageParams(c *echo.Context) (page, pageSize int) {
	page, pageSize = 1, 50
	if raw := c.QueryParam("page"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			page = n
		}
	}
	if raw := c.QueryParam("page_size"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			pageSize = n
		}
	}
	return page, pageSize
}
