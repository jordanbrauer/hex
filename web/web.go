// Package web is a hex-opinionated wrapper around labstack/echo/v5.
//
// A Server owns an *echo.Echo instance pre-wired with the hex-standard
// middleware stack (panic recovery, request ID, structured logging through
// hex/log, baseline security headers, opt-in explicit-origin CORS with
// wildcard+credentials rejection, optional compression) and health/readiness
// endpoints. It also installs one default HTTP error boundary for all routes: returned
// errors and recovered panics normalize through hex/errors and render as RFC
// 9457 application/problem+json with kind/custom status and title mapping,
// safe details, fields, public attrs/details, and request correlation.
// Applications customize mapping, reporting, and rendering (for example a
// themed HTML 500 page) through Options or Server hooks without global state.
// Consumers register routes on the underlying echo instance via Echo().
//
// See ADR-0006 for scope decisions: hex/web is medium-scope. It owns the
// server, middleware, health endpoints, and graceful shutdown. It does
// not prescribe controller/router directory conventions.
//
// Middleware that mutates status or headers must do so before the response
// is committed — on the first body write, an explicit Flush, or a
// headers-only handler returning; after that, mutations are dropped.
// The compression middleware decides Content-Encoding at that commit point
// (ADR-0018 §2; see the note in middleware.go).
//
// Example:
//
//	srv := web.New(web.Options{Address: ":8080"})
//	srv.Echo().GET("/hello", func(c *echo.Context) error {
//	    return c.String(200, "hi")
//	})
//	if err := srv.Start(); err != nil { return err }
//	defer srv.Shutdown(ctx)
//
// The Server satisfies hex/provider.Shutdowner so a consumer provider can
// register the server and have shutdown wired automatically.
package web

import (
	"context"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	"github.com/jordanbrauer/hex/errors"
)

// Options configures a new Server. All fields are optional; the zero value
// yields a Server listening on :8080 with the default middleware stack
// (CORS and compression are opt-in; no Disable* switch is set).
type Options struct {
	// Address is the listen address (e.g. ":8080", "127.0.0.1:3000").
	// Defaults to ":8080", or to Listener's bound address when Listener is set.
	Address string

	// Listener, when non-nil, is a pre-bound listener the server serves on
	// instead of binding Address. Server.Start serves on it and closes it when
	// the server stops. It removes the close-then-rebind race for callers that
	// must know the bound address before boot.
	Listener net.Listener

	// ReadTimeout, WriteTimeout, IdleTimeout configure the underlying
	// net/http server. Zero uses net/http's default (no timeout).
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration

	// HealthPath is the route that reports application liveness. Empty
	// means the default, "/healthz"; set it to "-" to disable the route.
	HealthPath string

	// ReadyPath is the route that reports application readiness. Empty
	// means the default, "/readyz"; set it to "-" to disable the route.
	ReadyPath string

	// ReadyFn is invoked on ReadyPath. Return nil for 200 OK, or an error
	// to render 503 with the error text. If nil, ReadyPath always returns
	// 200.
	ReadyFn func(context.Context) error

	// CORS toggles the default CORS middleware. Opt-in: the zero value
	// disables it. Set CORS true for the stock config (all origins and
	// methods), or pass CORSConfig to customise — a non-nil CORSConfig
	// also enables the middleware. An empty AllowOrigins with no
	// UnsafeAllowOriginFunc falls back to the stock "*" origin.
	CORS       bool
	CORSConfig *echomw.CORSConfig

	// DisableRequestID skips the RequestID middleware.
	DisableRequestID bool

	// DisableRecover skips the panic-recovery middleware. Do not disable
	// in production.
	DisableRecover bool

	// Compression enables streaming-safe gzip response compression
	// (ADR-0018): late header commitment (error responses are never
	// corrupt), Flush/Hijack passthrough for SSE and streaming
	// endpoints, and skips for small, excluded-type, or already-encoded
	// responses. Opt-in.
	Compression bool

	// DisableLogger skips the hex-log request logger middleware.
	DisableLogger bool

	// SecurityHeaders configures the baseline HTTP security headers
	// middleware. Nil uses DefaultSecurityHeaders: nosniff,
	// strict-origin-when-cross-origin, X-Frame-Options DENY, and HSTS on
	// HTTPS/trusted-proxy HTTPS requests with a one-year max age.
	SecurityHeaders *SecurityHeaders

	// DisableSecurityHeaders skips the baseline security headers middleware.
	DisableSecurityHeaders bool

	// ErrorMapping overrides the default HTTP status and/or title for
	// canonical error codes. It is applied before rendering returned
	// errors and recovered panics; nil uses only the kind defaults.
	ErrorMapping map[errors.Code]ErrorMapping

	// ErrorReporter receives one canonical report for every handled error.
	// Nil keeps the default canonical reporter (DefaultErrorReporter), which
	// logs once through hex/log and records bounded telemetry once through
	// hex/telemetry.
	ErrorReporter ErrorReporter

	// ErrorRenderer may override how errors are written (for example a
	// themed HTML 500 page). Nil renders RFC 9457 problem+json for every
	// error.
	ErrorRenderer ErrorRenderer
}

// Server is a hex HTTP server. Zero value is not usable; call New.
type Server struct {
	e          *echo.Echo
	httpServer *http.Server
	opts       Options

	errorMu  sync.RWMutex
	errorCfg errorConfig
}

// New constructs a Server with the hex-standard middleware stack applied.
// The server is not yet listening; call Start.
//
// Default middleware, in order: panic recovery, RequestID, request logger
// (hex/log), security headers, [CORS], [compression]. CORS is opt-in via
// Options.CORS or Options.CORSConfig — many hex services are internal-only and
// do not need it. An invalid CORS config (for example wildcard origins with
// credentials) panics; hex/web/provider validates it and fails Register
// instead. The HTTP error boundary (application/problem+json) is always
// installed; DisableRecover only skips the panic-recovery middleware.
func New(opts Options) *Server {
	opts.Address = listenAddress(opts)

	e := echo.New()
	s := &Server{
		e: e,
		errorCfg: errorConfig{
			mapping:  cloneErrorMapping(opts.ErrorMapping),
			reporter: opts.ErrorReporter,
			renderer: opts.ErrorRenderer,
		},
		httpServer: &http.Server{
			Addr:         opts.Address,
			Handler:      e,
			ReadTimeout:  opts.ReadTimeout,
			WriteTimeout: opts.WriteTimeout,
			IdleTimeout:  opts.IdleTimeout,
		},
		opts: opts,
	}

	e.HTTPErrorHandler = s.handleError

	if !opts.DisableRecover {
		e.Use(recoverPanic())
	}

	if !opts.DisableRequestID {
		e.Use(echomw.RequestID())
	}

	if !opts.DisableLogger {
		e.Use(requestLogger(func() map[errors.Code]ErrorMapping {
			return s.errorSnapshot().mapping
		}))
	}

	if !opts.DisableSecurityHeaders {
		e.Use(securityHeaders(opts.SecurityHeaders))
	}

	if opts.CORS || opts.CORSConfig != nil {
		var cfg echomw.CORSConfig
		if opts.CORSConfig != nil {
			cfg = *opts.CORSConfig
		} else {
			cfg = echomw.CORSConfig{AllowOrigins: []string{"*"}}
		}

		cfg = normalizeCORSConfig(cfg)
		if err := ValidateCORSConfig(cfg); err != nil {
			panic("web: " + err.Error())
		}

		mw, err := cfg.ToMiddleware()
		if err != nil {
			panic("web: invalid CORS configuration: " + err.Error())
		}

		e.Use(mw)
	}

	if opts.Compression {
		e.Use(compress())
	}

	// Health / readiness routes. Convention: empty string means default (
	// /healthz, /readyz). "-" is a sentinel to disable the route entirely.
	health := resolveHealthPath(opts.HealthPath, "/healthz")
	ready := resolveHealthPath(opts.ReadyPath, "/readyz")

	if health != "" {
		e.GET(health, func(c *echo.Context) error {
			return c.String(http.StatusOK, "ok")
		})
	}

	if ready != "" {
		e.GET(ready, func(c *echo.Context) error {
			if opts.ReadyFn == nil {
				return c.String(http.StatusOK, "ready")
			}

			if err := opts.ReadyFn(c.Request().Context()); err != nil {
				return c.String(http.StatusServiceUnavailable, err.Error())
			}

			return c.String(http.StatusOK, "ready")
		})
	}

	return s
}

// SetErrorMapping replaces the Server's code-to-status/title mapping. It is
// safe to call before serving; later requests use the new mapping. Passing nil
// clears custom mappings.
func (s *Server) SetErrorMapping(mapping map[errors.Code]ErrorMapping) {
	s.errorMu.Lock()
	defer s.errorMu.Unlock()

	s.errorCfg.mapping = cloneErrorMapping(mapping)
}

// SetErrorReporter replaces the Server's error reporter. Passing nil restores
// the default canonical reporter (DefaultErrorReporter).
func (s *Server) SetErrorReporter(reporter ErrorReporter) {
	s.errorMu.Lock()
	defer s.errorMu.Unlock()

	s.errorCfg.reporter = reporter
}

// SetErrorRenderer replaces the Server's error renderer. Passing nil restores
// the default RFC 9457 application/problem+json renderer.
func (s *Server) SetErrorRenderer(renderer ErrorRenderer) {
	s.errorMu.Lock()
	defer s.errorMu.Unlock()

	s.errorCfg.renderer = renderer
}

// ErrorRenderer returns the Server's configured error renderer, or nil when
// the default RFC 9457 application/problem+json renderer is used. It lets a
// provider wrap the existing renderer (for example site/provider keeping an
// application renderer as the fallback for non-themed errors).
func (s *Server) ErrorRenderer() ErrorRenderer {
	s.errorMu.RLock()
	defer s.errorMu.RUnlock()

	return s.errorCfg.renderer
}

func (s *Server) errorSnapshot() errorConfig {
	s.errorMu.RLock()
	defer s.errorMu.RUnlock()

	return s.errorCfg
}

// listenAddress resolves the server's effective address: a pre-bound
// listener's address wins, then configured Address, then :8080.
func listenAddress(opts Options) string {
	if opts.Listener != nil {
		return opts.Listener.Addr().String()
	}

	if opts.Address != "" {
		return opts.Address
	}

	return ":8080"
}

// resolveHealthPath applies our two conventions: "" means default, "-" means
// disabled, anything else is the exact path.
func resolveHealthPath(input, fallback string) string {
	switch input {
	case "":
		return fallback
	case "-":
		return ""
	default:
		return input
	}
}

// Echo returns the underlying *echo.Echo instance. Use this to register
// routes, groups, and additional middleware.
func (s *Server) Echo() *echo.Echo { return s.e }

// Address returns the listen address the server is configured for.
func (s *Server) Address() string { return s.opts.Address }

// Start begins listening on the configured address. Start blocks until the
// server stops. Use it in a goroutine and pair with Shutdown.
//
// Start returns http.ErrServerClosed when Shutdown is invoked normally.
// Callers should treat that as success:
//
//	if err := srv.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
//	    return err
//	}
func (s *Server) Start() error {
	if s.opts.Listener != nil {
		return s.httpServer.Serve(s.opts.Listener)
	}

	return s.httpServer.ListenAndServe()
}

// Shutdown gracefully stops the server, waiting up to ctx's deadline for
// in-flight requests to complete.
func (s *Server) Shutdown(ctx context.Context) error {
	if s.httpServer == nil {
		return nil
	}

	return s.httpServer.Shutdown(ctx)
}
