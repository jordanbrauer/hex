package web_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"go.opentelemetry.io/otel/trace"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/web"
)

func errorRequest(srv *web.Server, method, target string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	rec := httptest.NewRecorder()
	srv.Echo().ServeHTTP(rec, req)

	return rec
}

func decodeWebProblem(t *testing.T, rec *httptest.ResponseRecorder) web.Problem {
	t.Helper()

	var problem web.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem+json: %v\n%s", err, rec.Body.String())
	}

	return problem
}

func assertProblemContentType(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()

	if ct := rec.Header().Get(echo.HeaderContentType); !strings.HasPrefix(ct, echo.MIMEApplicationProblemJSON) {
		t.Errorf("Content-Type = %q, want application/problem+json", ct)
	}
}

func TestServer_builtInKindsRenderProblemJSON(t *testing.T) {
	cases := []struct {
		name      string
		err       error
		status    int
		title     string
		code      errors.Code
		kind      errors.Kind
		retryable bool
		detail    string
	}{
		{"invalid", errors.Invalid("app.invalid", "bad input"), http.StatusBadRequest, "Bad Request", "app.invalid", errors.KindInvalidArgument, false, "bad input"},
		{"unauthorized", errors.Unauthorized("app.unauthorized", "login required"), http.StatusUnauthorized, "Unauthorized", "app.unauthorized", errors.KindUnauthorized, false, "login required"},
		{"forbidden", errors.Forbidden("app.forbidden", "denied"), http.StatusForbidden, "Forbidden", "app.forbidden", errors.KindForbidden, false, "denied"},
		{"not found", errors.NotFound("app.not_found", "missing"), http.StatusNotFound, "Not Found", "app.not_found", errors.KindNotFound, false, "missing"},
		{"conflict", errors.Conflict("app.conflict", "already exists"), http.StatusConflict, "Conflict", "app.conflict", errors.KindConflict, false, "already exists"},
		{"rate limited", errors.RateLimited("app.rate_limited", "slow down"), http.StatusTooManyRequests, "Too Many Requests", "app.rate_limited", errors.KindRateLimited, true, "slow down"},
		{"timeout", errors.Timeout("app.timeout", "timed out"), http.StatusGatewayTimeout, "Gateway Timeout", "app.timeout", errors.KindTimeout, true, "timed out"},
		{"unavailable", errors.Unavailable("app.unavailable", "offline"), http.StatusServiceUnavailable, "Service Unavailable", "app.unavailable", errors.KindUnavailable, true, "offline"},
		{"internal", errors.Internal("app.internal", "secret detail"), http.StatusInternalServerError, "Internal Server Error", "app.internal", errors.KindInternal, false, "internal error"},
	}

	srv := web.New(web.Options{DisableLogger: true, DisableRequestID: true})
	e := srv.Echo()

	for _, tc := range cases {
		tc := tc
		path := "/" + strings.ReplaceAll(tc.name, " ", "-")
		e.GET(path, func(*echo.Context) error { return tc.err })
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := "/" + strings.ReplaceAll(tc.name, " ", "-")
			rec := errorRequest(srv, http.MethodGet, path, nil)

			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.status, rec.Body.String())
			}

			assertProblemContentType(t, rec)

			problem := decodeWebProblem(t, rec)
			if problem.Type != "about:blank" || problem.Title != tc.title || problem.Status != tc.status {
				t.Errorf("problem header = %+v, want title %q status %d", problem, tc.title, tc.status)
			}

			if problem.Instance != path {
				t.Errorf("instance = %q, want %q", problem.Instance, path)
			}

			if problem.Code != tc.code || problem.Kind != tc.kind {
				t.Errorf("code/kind = %q/%q, want %q/%q", problem.Code, problem.Kind, tc.code, tc.kind)
			}

			if problem.Retryable != tc.retryable {
				t.Errorf("retryable = %v, want %v", problem.Retryable, tc.retryable)
			}

			if problem.Detail != tc.detail {
				t.Errorf("detail = %q, want %q", problem.Detail, tc.detail)
			}
		})
	}
}

func TestServer_projectsPublicFieldsAttrsDetailsAndHidesInternalData(t *testing.T) {
	when := time.Date(2026, 12, 17, 12, 30, 0, 0, time.UTC)
	conflict := errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}").
		With("sku", "A-1", "requested", 3).
		WithInternal("secret_token", "token-123").
		WithFields(errors.FieldError{
			Field:   "sku",
			Path:    []string{"items", "sku"},
			Code:    "min",
			Message: "must order at least one",
		}).
		WithDetails(map[string]any{"hint": "retry later", "when": when}).
		Wrap(fmt.Errorf("database password is hunter2"))

	srv := web.New(web.Options{DisableLogger: true, DisableRequestID: true})
	srv.Echo().GET("/conflict", func(*echo.Context) error { return conflict })

	rec := errorRequest(srv, http.MethodGet, "/conflict", nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("conflict status = %d, want 409", rec.Code)
	}

	assertProblemContentType(t, rec)

	problem := decodeWebProblem(t, rec)
	if problem.Detail != "insufficient stock for A-1" {
		t.Errorf("conflict detail = %q", problem.Detail)
	}

	if problem.Fields == nil || len(problem.Fields) != 1 || problem.Fields[0].Field != "sku" {
		t.Errorf("conflict fields = %+v", problem.Fields)
	}

	if problem.Attrs["sku"] != "A-1" || problem.Attrs["requested"] != float64(3) {
		t.Errorf("conflict attrs = %#v", problem.Attrs)
	}

	if problem.Details["hint"] != "retry later" || problem.Details["when"] != "2026-12-17T12:30:00Z" {
		t.Errorf("conflict details = %#v", problem.Details)
	}

	body := rec.Body.String()
	for _, leak := range []string{"hunter2", "token-123", "secret_token", "database password", "cause"} {
		if strings.Contains(body, leak) {
			t.Errorf("problem body leaked %q: %s", leak, body)
		}
	}
}

func TestServer_validationFieldsRender422Problem(t *testing.T) {
	validation := errors.Invalid(errors.CodeInvalidArgument, "validation failed").
		WithFields(errors.FieldError{Field: "name", Path: []string{"name"}, Code: "required", Message: "name is required"})

	srv := web.New(web.Options{DisableLogger: true, DisableRequestID: true})
	srv.Echo().GET("/validation", func(*echo.Context) error { return validation })

	rec := errorRequest(srv, http.MethodGet, "/validation", nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("validation status = %d, want 422", rec.Code)
	}

	problem := decodeWebProblem(t, rec)
	if problem.Title != "Validation Failed" || problem.Kind != errors.KindInvalidArgument {
		t.Errorf("validation problem = %+v", problem)
	}

	if len(problem.Fields) != 1 || problem.Fields[0].Message != "name is required" {
		t.Errorf("validation fields = %+v", problem.Fields)
	}
}

func TestServer_internalAndPlainErrorsHideMetadata(t *testing.T) {
	internal := errors.Internal("db.down", "password is hunter2").
		With("dsn", "postgres://user:pass@secret-host/db").
		WithInternal("secret", "token-123").
		WithDetail("host", "secret-host").
		WithFields(errors.FieldError{Field: "dsn", Code: "invalid", Message: "secret field"}).
		Wrap(fmt.Errorf("connect refused to secret-host"))

	plain := fmt.Errorf("database password is hunter2")

	srv := web.New(web.Options{DisableLogger: true, DisableRequestID: true})
	srv.Echo().GET("/internal", func(*echo.Context) error { return internal })
	srv.Echo().GET("/plain", func(*echo.Context) error { return plain })

	for _, path := range []string{"/internal", "/plain"} {
		rec := errorRequest(srv, http.MethodGet, path, nil)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("%s status = %d, want 500", path, rec.Code)
		}

		problem := decodeWebProblem(t, rec)
		if problem.Title != "Internal Server Error" || problem.Detail != errors.DefaultInternalMessage {
			t.Errorf("%s problem = %+v", path, problem)
		}

		if path == "/plain" && (problem.Kind != errors.KindInternal || problem.Code != errors.CodeInternal) {
			t.Errorf("%s code/kind = %q/%q, want internal/internal", path, problem.Code, problem.Kind)
		}

		if len(problem.Fields) != 0 || len(problem.Attrs) != 0 || len(problem.Details) != 0 {
			t.Errorf("%s leaked internal metadata: %+v", path, problem)
		}

		body := rec.Body.String()
		for _, leak := range []string{"hunter2", "secret-host", "secret field", "connect refused", "postgres://", "token-123"} {
			if strings.Contains(body, leak) {
				t.Errorf("%s problem body leaked %q: %s", path, leak, body)
			}
		}
	}
}

func TestServer_wrappedCanonicalErrorPreservesMetadata(t *testing.T) {
	srv := web.New(web.Options{DisableLogger: true, DisableRequestID: true})
	srv.Echo().GET("/wrapped", func(*echo.Context) error {
		return fmt.Errorf("outer: %w", errors.NotFound("widget.missing", "widget not found"))
	})

	rec := errorRequest(srv, http.MethodGet, "/wrapped", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("wrapped status = %d, want 404", rec.Code)
	}

	problem := decodeWebProblem(t, rec)
	if problem.Code != "widget.missing" || problem.Kind != errors.KindNotFound || problem.Detail != "widget not found" {
		t.Errorf("wrapped problem = %+v", problem)
	}

	if strings.Contains(rec.Body.String(), "outer:") {
		t.Errorf("wrapped problem leaked outer error text: %s", rec.Body.String())
	}
}

func TestServer_plainInternalProblemMatchesWireFixture(t *testing.T) {
	fixture, err := staticFS.ReadFile("testdata/problem_internal.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	srv := web.New(web.Options{DisableLogger: true, DisableRequestID: true})
	srv.Echo().GET("/boom", func(*echo.Context) error {
		return fmt.Errorf("database password is hunter2")
	})

	rec := errorRequest(srv, http.MethodGet, "/boom", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}

	if got, want := strings.TrimSpace(rec.Body.String()), strings.TrimSpace(string(fixture)); got != want {
		t.Errorf("problem body = %s\nwant %s", got, want)
	}
}

type customCodedError struct {
	code   errors.Code
	kind   errors.Kind
	fields []errors.FieldError
}

func (e *customCodedError) Error() string                 { return "custom stock error" }
func (e *customCodedError) Code() errors.Code             { return e.code }
func (e *customCodedError) Kind() errors.Kind             { return e.kind }
func (e *customCodedError) Fields() []errors.FieldError   { return e.fields }
func (e *customCodedError) Visibility() errors.Visibility { return errors.VisibilityPublic }

func TestServer_normalizesCustomCodedAndFieldedErrors(t *testing.T) {
	err := &customCodedError{
		code:   "widget.locked",
		kind:   errors.KindConflict,
		fields: []errors.FieldError{{Field: "state", Code: "locked", Message: "widget is locked"}},
	}

	srv := web.New(web.Options{DisableLogger: true, DisableRequestID: true})
	srv.Echo().GET("/locked", func(*echo.Context) error { return err })

	rec := errorRequest(srv, http.MethodGet, "/locked", nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", rec.Code, rec.Body.String())
	}

	problem := decodeWebProblem(t, rec)
	if problem.Title != "Conflict" || problem.Code != "widget.locked" || problem.Kind != errors.KindConflict {
		t.Errorf("custom problem = %+v", problem)
	}

	if problem.Detail != "custom stock error" || len(problem.Fields) != 1 || problem.Fields[0].Field != "state" {
		t.Errorf("custom fields/detail = %+v", problem)
	}
}

func TestServer_customCodeMappingOverridesStatusAndTitle(t *testing.T) {
	mapping := map[errors.Code]web.ErrorMapping{
		"widget.out_of_stock": {Status: http.StatusGone, Title: "Out of Stock"},
		"widget.teapot":       {Status: http.StatusTeapot},
		"widget.titled":       {Title: "Custom Title"},
	}

	srv := web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		ErrorMapping:     mapping,
	})
	e := srv.Echo()
	e.GET("/stock", func(*echo.Context) error {
		return errors.Conflict("widget.out_of_stock", "insufficient stock")
	})
	e.GET("/teapot", func(*echo.Context) error {
		return errors.Conflict("widget.teapot", "short and stout")
	})
	e.GET("/titled", func(*echo.Context) error {
		return errors.Conflict("widget.titled", "custom title detail")
	})
	e.GET("/unmapped", func(*echo.Context) error {
		return errors.Conflict("widget.mapped_later", "mapped later")
	})

	// Mutating the caller's map after construction must not alter the server.
	mapping["widget.out_of_stock"] = web.ErrorMapping{Status: http.StatusTeapot}

	cases := map[string]struct {
		status int
		title  string
	}{
		"/stock":    {http.StatusGone, "Out of Stock"},
		"/teapot":   {http.StatusTeapot, "I'm a teapot"},
		"/titled":   {http.StatusConflict, "Custom Title"},
		"/unmapped": {http.StatusConflict, "Conflict"},
	}

	for path, want := range cases {
		rec := errorRequest(srv, http.MethodGet, path, nil)
		if rec.Code != want.status {
			t.Errorf("%s status = %d, want %d", path, rec.Code, want.status)
		}

		problem := decodeWebProblem(t, rec)
		if problem.Title != want.title {
			t.Errorf("%s title = %q, want %q", path, problem.Title, want.title)
		}
	}

	srv.SetErrorMapping(map[errors.Code]web.ErrorMapping{
		"widget.mapped_later": {Status: http.StatusLocked, Title: "Locked"},
	})

	rec := errorRequest(srv, http.MethodGet, "/unmapped", nil)
	if rec.Code != http.StatusLocked {
		t.Fatalf("SetErrorMapping status = %d, want %d", rec.Code, http.StatusLocked)
	}

	problem := decodeWebProblem(t, rec)
	if problem.Title != "Locked" {
		t.Errorf("SetErrorMapping title = %q, want Locked", problem.Title)
	}
}

func TestServer_echoHTTPErrorsKeepStatusFallback(t *testing.T) {
	srv := web.New(web.Options{DisableLogger: true, DisableRequestID: true})
	e := srv.Echo()
	e.GET("/http-not-found", func(*echo.Context) error {
		return echo.NewHTTPError(http.StatusNotFound, "gone")
	})
	e.GET("/sentinel", func(*echo.Context) error {
		return echo.ErrNotFound
	})
	e.GET("/method", func(*echo.Context) error {
		return echo.ErrMethodNotAllowed
	})
	e.GET("/unavailable", func(*echo.Context) error {
		return echo.NewHTTPError(http.StatusServiceUnavailable, "down")
	})
	e.GET("/wrapped-500", func(*echo.Context) error {
		return echo.NewHTTPError(http.StatusInternalServerError, "down").Wrap(fmt.Errorf("secret hunter2 cause"))
	})

	cases := map[string]struct {
		status int
		title  string
		code   errors.Code
		kind   errors.Kind
		detail string
	}{
		"/http-not-found": {http.StatusNotFound, "Not Found", errors.CodeNotFound, errors.KindNotFound, "gone"},
		"/sentinel":       {http.StatusNotFound, "Not Found", errors.CodeNotFound, errors.KindNotFound, "Not Found"},
		"/method":         {http.StatusMethodNotAllowed, "Method Not Allowed", "http.405", errors.KindInternal, "Method Not Allowed"},
		"/unavailable":    {http.StatusServiceUnavailable, "Service Unavailable", errors.CodeUnavailable, errors.KindUnavailable, "down"},
		"/wrapped-500":    {http.StatusInternalServerError, "Internal Server Error", errors.CodeInternal, errors.KindInternal, "down"},
	}

	for path, want := range cases {
		rec := errorRequest(srv, http.MethodGet, path, nil)
		if rec.Code != want.status {
			t.Errorf("%s status = %d, want %d", path, rec.Code, want.status)
		}

		assertProblemContentType(t, rec)

		problem := decodeWebProblem(t, rec)
		if problem.Title != want.title || problem.Code != want.code || problem.Kind != want.kind || problem.Detail != want.detail {
			t.Errorf("%s problem = %+v", path, problem)
		}
	}

	if body := errorRequest(srv, http.MethodGet, "/wrapped-500", nil).Body.String(); strings.Contains(body, "hunter2") {
		t.Errorf("HTTPError fallback leaked wrapped cause: %s", body)
	}
}

func TestServer_recoversPanicsThroughProblemBoundary(t *testing.T) {
	var (
		mu      sync.Mutex
		reports []web.ErrorReport
	)

	srv := web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		ErrorReporter: func(report web.ErrorReport) {
			mu.Lock()
			defer mu.Unlock()
			reports = append(reports, report)
		},
	})
	srv.Echo().GET("/panic", func(*echo.Context) error {
		panic("secret kaboom")
	})
	srv.Echo().GET("/health", func(c *echo.Context) error { return c.String(http.StatusOK, "ok") })

	rec := errorRequest(srv, http.MethodGet, "/panic", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("panic status = %d, want 500", rec.Code)
	}

	assertProblemContentType(t, rec)

	problem := decodeWebProblem(t, rec)
	if problem.Title != "Internal Server Error" || problem.Detail != errors.DefaultInternalMessage {
		t.Errorf("panic problem = %+v", problem)
	}

	if problem.Code != errors.CodeInternal || problem.Kind != errors.KindInternal {
		t.Errorf("panic code/kind = %q/%q, want internal/internal", problem.Code, problem.Kind)
	}

	body := rec.Body.String()
	for _, leak := range []string{"secret kaboom", "goroutine", "panic recovered", "stack"} {
		if strings.Contains(body, leak) {
			t.Errorf("panic problem leaked %q: %s", leak, body)
		}
	}

	mu.Lock()
	defer mu.Unlock()

	if len(reports) != 1 {
		t.Fatalf("reporter calls = %d, want 1", len(reports))
	}

	report := reports[0]
	if !report.Context.Recovered || len(report.Context.Stack) == 0 {
		t.Errorf("panic report context = %+v, want recovered with stack", report.Context)
	}

	if report.Problem.Status != http.StatusInternalServerError || report.Envelope.Kind != errors.KindInternal {
		t.Errorf("panic report = %+v", report)
	}

	if report.Cause == nil || !strings.Contains(report.Cause.Error(), "secret kaboom") {
		t.Errorf("panic report cause = %v, want local panic detail", report.Cause)
	}

	if health := errorRequest(srv, http.MethodGet, "/health", nil); health.Code != http.StatusOK {
		t.Errorf("health after panic = %d, want 200", health.Code)
	}
}

func TestServer_disableRecoverKeepsErrorHandlerAndSkipsRecovery(t *testing.T) {
	srv := web.New(web.Options{DisableLogger: true, DisableRequestID: true, DisableRecover: true})
	srv.Echo().GET("/err", func(*echo.Context) error {
		return errors.Unavailable("app.down", "offline")
	})
	srv.Echo().GET("/panic", func(*echo.Context) error {
		panic("unrecovered")
	})

	rec := errorRequest(srv, http.MethodGet, "/err", nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("returned error with DisableRecover = %d, want 503", rec.Code)
	}

	problem := decodeWebProblem(t, rec)
	if problem.Kind != errors.KindUnavailable || problem.Title != "Service Unavailable" {
		t.Errorf("problem = %+v", problem)
	}

	defer func() {
		if recover() == nil {
			t.Error("panic with DisableRecover true did not escape")
		}
	}()

	_ = errorRequest(srv, http.MethodGet, "/panic", nil)
}

func TestServer_headAndNoContentErrorBehavior(t *testing.T) {
	srv := web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		ErrorMapping: map[errors.Code]web.ErrorMapping{
			"widget.removed": {Status: http.StatusNoContent, Title: "No Content"},
		},
	})
	e := srv.Echo()
	handler := func(c *echo.Context) error {
		return errors.Conflict("widget.out_of_stock", "insufficient stock")
	}
	e.GET("/stock", handler)
	e.HEAD("/stock", handler)
	e.GET("/removed", func(*echo.Context) error {
		return errors.Conflict("widget.removed", "removed")
	})

	head := errorRequest(srv, http.MethodHead, "/stock", nil)
	if head.Code != http.StatusConflict {
		t.Fatalf("HEAD status = %d, want 409", head.Code)
	}

	assertProblemContentType(t, head)

	if head.Body.Len() != 0 {
		t.Errorf("HEAD body = %q, want empty", head.Body.String())
	}

	noContent := errorRequest(srv, http.MethodGet, "/removed", nil)
	if noContent.Code != http.StatusNoContent {
		t.Fatalf("mapped no-content status = %d, want 204", noContent.Code)
	}

	if noContent.Body.Len() != 0 {
		t.Errorf("mapped 204 body = %q, want empty", noContent.Body.String())
	}
}

func TestServer_reportsOnceWithRequestAndTraceCorrelation(t *testing.T) {
	var (
		mu      sync.Mutex
		reports []web.ErrorReport
	)

	srv := web.New(web.Options{
		DisableLogger: true,
		ErrorReporter: func(report web.ErrorReport) {
			mu.Lock()
			defer mu.Unlock()
			reports = append(reports, report)
		},
	})

	traceID := trace.TraceID{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10}
	spanID := trace.SpanID{0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17, 0x18}
	spanContext := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    traceID,
		SpanID:     spanID,
		TraceFlags: trace.FlagsSampled,
	})

	stockErr := errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}").With("sku", "A-1")

	srv.Echo().GET("/stock", func(c *echo.Context) error {
		req := c.Request()
		c.SetRequest(req.WithContext(trace.ContextWithSpanContext(req.Context(), spanContext)))

		return stockErr
	})
	srv.Echo().GET("/missing", func(*echo.Context) error {
		return echo.ErrNotFound
	})

	rec := errorRequest(srv, http.MethodGet, "/stock", map[string]string{echo.HeaderXRequestID: "req-123"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", rec.Code)
	}

	if got := rec.Header().Get(echo.HeaderXRequestID); got != "req-123" {
		t.Errorf("response request id = %q, want req-123", got)
	}

	problem := decodeWebProblem(t, rec)
	if problem.RequestID != "req-123" || problem.TraceID != traceID.String() {
		t.Errorf("problem correlation = %+v, want request_id and trace_id", problem)
	}

	missing := errorRequest(srv, http.MethodGet, "/missing", map[string]string{echo.HeaderXRequestID: "req-404"})
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing status = %d, want 404", missing.Code)
	}

	mu.Lock()
	defer mu.Unlock()

	if len(reports) != 2 {
		t.Fatalf("reporter calls = %d, want 2 (once per error)", len(reports))
	}

	first := reports[0]
	if first.Envelope.Code != "widget.out_of_stock" || first.Envelope.Kind != errors.KindConflict || first.Envelope.Message != "insufficient stock for A-1" {
		t.Errorf("first envelope = %+v", first.Envelope)
	}

	if first.Problem.Status != http.StatusConflict || first.Problem.Instance != "/stock" {
		t.Errorf("first problem = %+v", first.Problem)
	}

	if first.Context.Method != http.MethodGet || first.Context.Path != "/stock" || first.Context.RequestID != "req-123" {
		t.Errorf("first context = %+v", first.Context)
	}

	if first.Context.TraceID != traceID.String() || first.Context.SpanID != spanID.String() {
		t.Errorf("first trace correlation = %+v", first.Context)
	}

	if first.Context.Recovered {
		t.Error("returned error report marked recovered")
	}

	if first.Error == nil || first.Error.Code() != "widget.out_of_stock" {
		t.Errorf("first canonical error = %v", first.Error)
	}

	if !errors.Is(first.Cause, stockErr) {
		t.Errorf("first cause = %v, want original stock error", first.Cause)
	}

	second := reports[1]
	if second.Problem.Status != http.StatusNotFound || second.Problem.Detail != "Not Found" {
		t.Errorf("second problem = %+v", second.Problem)
	}

	if second.Context.RequestID != "req-404" || second.Context.Recovered {
		t.Errorf("second context = %+v", second.Context)
	}
}

func TestServer_errorRendererOverrideFallsBackToProblemJSON(t *testing.T) {
	var reports int

	srv := web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		ErrorReporter: func(web.ErrorReport) {
			reports++
		},
		ErrorRenderer: func(c *echo.Context, problem web.Problem, report web.ErrorReport) bool {
			if problem.Status < http.StatusInternalServerError {
				return false
			}

			if report.Context.Recovered {
				t.Error("unexpected recovered marker on returned error")
			}

			c.Response().Header().Set(echo.HeaderContentType, echo.MIMETextHTMLCharsetUTF8)
			_ = c.String(problem.Status, "<h1>custom error</h1>")

			return true
		},
	})
	srv.Echo().GET("/boom", func(*echo.Context) error { return fmt.Errorf("secret") })
	srv.Echo().GET("/missing", func(*echo.Context) error { return echo.ErrNotFound })

	boom := errorRequest(srv, http.MethodGet, "/boom", nil)
	if boom.Code != http.StatusInternalServerError {
		t.Fatalf("boom status = %d, want 500", boom.Code)
	}

	if ct := boom.Header().Get(echo.HeaderContentType); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("boom content type = %q, want text/html", ct)
	}

	if !strings.Contains(boom.Body.String(), "custom error") {
		t.Errorf("boom body = %q, want custom renderer output", boom.Body.String())
	}

	missing := errorRequest(srv, http.MethodGet, "/missing", nil)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing status = %d, want 404", missing.Code)
	}

	assertProblemContentType(t, missing)

	if reports != 2 {
		t.Errorf("reporter calls = %d, want 2", reports)
	}
}

func TestServer_requestLogUsesBoundaryStatusMapping(t *testing.T) {
	original := slog.Default()
	defer slog.SetDefault(original)

	var logs bytes.Buffer
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))

	srv := web.New(web.Options{
		DisableRequestID: true,
		ErrorReporter:    func(web.ErrorReport) {},
		ErrorMapping: map[errors.Code]web.ErrorMapping{
			"widget.out_of_stock": {Status: http.StatusGone, Title: "Out of Stock"},
		},
	})
	srv.Echo().GET("/stock", func(*echo.Context) error {
		return errors.Conflict("widget.out_of_stock", "insufficient stock")
	})

	rec := errorRequest(srv, http.MethodGet, "/stock", nil)
	if rec.Code != http.StatusGone {
		t.Fatalf("status = %d, want mapped 410", rec.Code)
	}

	output := logs.String()
	if !strings.Contains(output, "msg=http") || !strings.Contains(output, "status=410") || !strings.Contains(output, "level=WARN") {
		t.Errorf("access log = %q, want WARN status=410 mapped by boundary", output)
	}

	if strings.Contains(output, "status=500") {
		t.Errorf("access log misclassified mapped error as 500: %q", output)
	}
}

type panicModelError struct{}

func (*panicModelError) Error() string  { return "secret panic model error" }
func (*panicModelError) Model() string  { return "SecretModel" }
func (*panicModelError) Action() string { return "secret_action" }

func TestServer_recoveredPanicDoesNotLeakModelContext(t *testing.T) {
	reports := 0
	srv := web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		ErrorReporter:    func(web.ErrorReport) { reports++ },
	})
	srv.Echo().GET("/panic-model", func(*echo.Context) error {
		panic(&panicModelError{})
	})

	rec := errorRequest(srv, http.MethodGet, "/panic-model", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}

	problem := decodeWebProblem(t, rec)
	if problem.Model != "" || problem.Action != "" {
		t.Errorf("panic problem leaked model context: %+v", problem)
	}

	body := rec.Body.String()
	for _, leak := range []string{"SecretModel", "secret_action", "secret panic model error"} {
		if strings.Contains(body, leak) {
			t.Errorf("panic problem leaked %q: %s", leak, body)
		}
	}

	if reports != 1 {
		t.Errorf("reporter calls = %d, want 1", reports)
	}
}
