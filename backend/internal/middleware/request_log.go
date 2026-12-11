package middleware

import (
	"context"
	"log/slog"
	"time"

	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"
)

const errorKey = "edms.error"

// RecordError attaches the underlying error to a request whose response
// hides it, so the request log shows what really went wrong.
func RecordError(c *echo.Context, err error) {
	if err != nil {
		c.Set(errorKey, err)
	}
}

// RequestLogger writes one structured line per request through logger. Server
// errors are logged at error level with the underlying error, and every line
// carries the request ID the client also receives.
func RequestLogger(logger *slog.Logger) echo.MiddlewareFunc {
	if logger == nil {
		logger = slog.Default()
	}
	return echomw.RequestLoggerWithConfig(echomw.RequestLoggerConfig{
		LogLatency:      true,
		LogRemoteIP:     true,
		LogMethod:       true,
		LogURI:          true,
		LogRoutePath:    true,
		LogRequestID:    true,
		LogUserAgent:    true,
		LogStatus:       true,
		LogResponseSize: true,
		HandleError:     true,
		LogValuesFunc: func(c *echo.Context, v echomw.RequestLoggerValues) error {
			err := v.Error
			if recorded, ok := c.Get(errorKey).(error); ok {
				err = recorded
			}
			level := slog.LevelInfo
			switch {
			case v.Status >= 500:
				level = slog.LevelError
			case v.Status >= 400 && err != nil:
				level = slog.LevelWarn
			}
			attrs := []slog.Attr{
				slog.String("request_id", v.RequestID),
				slog.String("method", v.Method),
				slog.String("uri", v.URI),
				slog.String("route", v.RoutePath),
				slog.Int("status", v.Status),
				slog.Int64("latency_ms", v.Latency.Round(time.Millisecond).Milliseconds()),
				slog.Int64("bytes_out", v.ResponseSize),
				slog.String("remote_ip", v.RemoteIP),
				slog.String("user_agent", v.UserAgent),
			}
			if user := CurrentUser(c); user != nil {
				attrs = append(attrs, slog.String("user_id", string(user.ID)))
			}
			if org := CurrentOrgID(c); org != "" {
				attrs = append(attrs, slog.String("org_id", org))
			}
			if err != nil {
				attrs = append(attrs, slog.String("error", err.Error()))
			}
			logger.LogAttrs(context.Background(), level, "request", attrs...)
			return nil
		},
	})
}
