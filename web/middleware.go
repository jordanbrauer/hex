package web

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/errors"
	hexlog "github.com/jordanbrauer/hex/log"
)

// Header-commit rule for response middleware.
//
// Middleware that rewrites or augments a response (compression, caching,
// security headers) must set the status line and headers before the response
// is committed — the first body write, an explicit Flush, or the return of a
// headers-only handler (on a bare http.ResponseWriter, WriteHeader commits
// too). Mutations after commitment are dropped. Compression middleware
// therefore decides Content-Encoding at that commit point, from the headers
// the handler has already set; it must never pre-set an encoding before the
// handler runs, or an error response can advertise an encoding its body does
// not use (ADR-0018 §2; see compress in compress.go).

// requestLogger returns middleware that emits a structured log line for each
// request via hex/log. Successful requests log at Info; 4xx at Warn; 5xx at
// Error.
//
// The line includes: method, path, status, latency, request_id (if the
// RequestID middleware is installed before this one), and remote_ip. Error
// details are reported once by the HTTP error boundary reporter, not duplicated
// here.
func requestLogger(mapping func() map[errors.Code]ErrorMapping) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) (err error) {
			start := time.Now()

			defer func() {
				recovered := recover()
				status := http.StatusInternalServerError

				if recovered == http.ErrAbortHandler {
					panic(recovered)
				}

				if recovered == nil {
					status = requestStatus(c, err, mapping())
				}

				req := c.Request()
				latency := time.Since(start)

				fields := []any{
					"method", req.Method,
					"path", req.URL.Path,
					"status", status,
					"latency", latency,
					"remote_ip", c.RealIP(),
				}

				if id := c.Response().Header().Get(echo.HeaderXRequestID); id != "" {
					fields = append(fields, "request_id", id)
				}

				switch {
				case status >= 500:
					hexlog.Error("http", fields...)
				case status >= 400:
					hexlog.Warn("http", fields...)
				default:
					hexlog.Info("http", fields...)
				}

				if recovered != nil {
					panic(recovered)
				}
			}()

			return next(c)
		}
	}
}

// requestStatus resolves the access-log status the same way the error boundary
// will render it: committed responses keep their committed status, returned
// errors use the shared normalization/mapping, and success uses the response
// status Echo resolves.
func requestStatus(c *echo.Context, err error, mapping map[errors.Code]ErrorMapping) int {
	if err == nil {
		_, status := echo.ResolveResponseStatus(c.Response(), nil)

		return status
	}

	if res, unwrapErr := echo.UnwrapResponse(c.Response()); unwrapErr == nil && res != nil && res.Committed {
		_, status := echo.ResolveResponseStatus(c.Response(), err)

		return status
	}

	return newErrorReport(c, err, mapping).Problem.Status
}
