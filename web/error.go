package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"strconv"

	"github.com/labstack/echo/v5"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/log"
)

// problemTypeAboutBlank is the default RFC 9457 problem type. It means the
// problem has no further semantics beyond its HTTP status code.
const problemTypeAboutBlank = "about:blank"

// ErrorMapping overrides the default HTTP status and/or title rendered for one
// canonical error code. A zero Status keeps the kind-derived status, and an
// empty Title keeps the status-derived title. Mappings are application policy,
// configured on Options or through Server.SetErrorMapping, never global state.
type ErrorMapping struct {
	// Status is the HTTP status code for the matched error code. Values
	// outside 100-999 are ignored.
	Status int
	// Title is the RFC 9457 problem title for the matched error code.
	Title string
}

// Problem is the RFC 9457 application/problem+json body hex renders for HTTP
// errors. It carries only the wire-safe canonical ErrorEnvelope projection plus
// request context and optional model/action extension members; causes, stacks,
// and internal-only attributes are never included.
type Problem struct {
	Type      string              `json:"type"`
	Title     string              `json:"title"`
	Status    int                 `json:"status"`
	Detail    string              `json:"detail,omitempty"`
	Instance  string              `json:"instance,omitempty"`
	Code      errors.Code         `json:"code,omitempty"`
	Kind      errors.Kind         `json:"kind,omitempty"`
	Retryable bool                `json:"retryable"`
	Fields    []errors.FieldError `json:"fields,omitempty"`
	Attrs     map[string]any      `json:"attrs,omitempty"`
	Details   map[string]any      `json:"details,omitempty"`
	Model     string              `json:"model,omitempty"`
	Action    string              `json:"action,omitempty"`
	RequestID string              `json:"request_id,omitempty"`
	TraceID   string              `json:"trace_id,omitempty"`
}

// ErrorContext is the request and correlation metadata captured for one
// handled error. Recovered is true for panics; Stack then carries the local
// goroutine stack for reporting only and is never serialized to clients.
type ErrorContext struct {
	Method    string
	Path      string
	RequestID string
	TraceID   string
	SpanID    string
	Principal string
	Recovered bool
	Stack     []byte
}

// ErrorReport is the single reporting record passed to an ErrorReporter for
// every error handled by the HTTP boundary. Error is the canonical normalized
// error, Envelope is its wire-safe projection (authoritative for contextualized
// projections such as model/action context), Problem is the response body that
// will be rendered, Context carries request/trace/principal correlation, and
// Cause is the original returned error (or recovered panic wrapper) for local
// diagnostics only. RequestContext is the request's context for trace-correlated
// logging and telemetry recording; it is nil for a report built outside a
// request and defaults to context.Background().
type ErrorReport struct {
	Error          *errors.Error
	Envelope       errors.ErrorEnvelope
	Problem        Problem
	Context        ErrorContext
	Cause          error
	RequestContext context.Context
}

// ErrorReporter is called exactly once per handled error (returned errors and
// recovered panics alike) with canonical error/envelope metadata and request
// correlation. A nil reporter uses DefaultErrorReporter, which logs once
// through hex/log and records bounded telemetry once through hex/telemetry.
type ErrorReporter func(ErrorReport)

// ErrorRenderer may override how a handled error response is written, for
// example to render a themed HTML 500 page. It receives the normalized problem
// and report after the reporter has run. Returning true means the renderer
// wrote the response; returning false falls back to the shared RFC 9457
// application/problem+json writer.
type ErrorRenderer func(c *echo.Context, problem Problem, report ErrorReport) bool

type errorConfig struct {
	mapping  map[errors.Code]ErrorMapping
	reporter ErrorReporter
	renderer ErrorRenderer
}

// panicRecoveryError carries a recovered panic's canonical internal error and
// local stack to the HTTP error boundary. Its public envelope is generic; the
// panic value stays in the local cause chain and stack for reporting only.
type panicRecoveryError struct {
	canonical *errors.Error
	stack     []byte
}

func (e *panicRecoveryError) Error() string {
	if e == nil || e.canonical == nil {
		return ""
	}

	return e.canonical.Error()
}

func (e *panicRecoveryError) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.canonical
}

// recoverPanic replaces Echo's stock Recover middleware. Recovered panics
// become canonical internal errors with a generic public message and a local
// stack, then flow through the same HTTP error handler, normalization,
// reporting, and rendering path as returned errors. http.ErrAbortHandler is
// re-panicked per net/http semantics.
func recoverPanic() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) (err error) {
			defer func() {
				recovered := recover()
				if recovered == nil {
					return
				}

				if recovered == http.ErrAbortHandler {
					panic(recovered)
				}

				stack := make([]byte, 64<<10)
				length := runtime.Stack(stack, false)

				cause := fmt.Errorf("panic: %v", recovered)
				if recoveredErr, ok := recovered.(error); ok {
					cause = fmt.Errorf("panic: %w", recoveredErr)
				}

				err = &panicRecoveryError{
					canonical: errors.Internal(errors.CodeInternal, "panic recovered").Wrap(cause),
					stack:     stack[:length],
				}
			}()

			return next(c)
		}
	}
}

// handleError is the Server's HTTPErrorHandler. It normalizes err, reports it
// once, and renders either the configured ErrorRenderer or the shared RFC 9457
// problem+json response.
func (s *Server) handleError(c *echo.Context, err error) {
	if err == nil {
		return
	}

	cfg := s.errorSnapshot()
	report := newErrorReport(c, err, cfg.mapping)

	reporter := cfg.reporter
	if reporter == nil {
		reporter = DefaultErrorReporter
	}

	reporter(report)

	if responseCommitted(c) {
		return
	}

	if cfg.renderer != nil && cfg.renderer(c, report.Problem, report) {
		return
	}

	if writeErr := WriteProblem(c, report.Problem); writeErr != nil {
		log.Error("web: write error problem", "error", writeErr)
	}
}

// WriteError normalizes err using the default kind mapping and writes the
// shared RFC 9457 application/problem+json response, reporting it once through
// the default reporter. It is the fallback boundary for HTTP projections
// mounted on a bare *echo.Echo; on a hex/web Server, returning err through
// Echo's error handler applies the Server's configured mapping, reporter, and
// renderer instead.
func WriteError(c *echo.Context, err error) error {
	if err == nil {
		return nil
	}

	report := newErrorReport(c, err, nil)
	DefaultErrorReporter(report)

	if responseCommitted(c) {
		return nil
	}

	return WriteProblem(c, report.Problem)
}

// WriteProblem writes problem as an RFC 9457 application/problem+json
// response. It is the shared writer used by the web error boundary and by HTTP
// projections that render the same problem shape. HEAD requests and no-content
// statuses carry the status and headers without a body.
func WriteProblem(c *echo.Context, problem Problem) error {
	if c == nil {
		return nil
	}

	if responseCommitted(c) {
		return nil
	}

	normalizeProblemDefaults(&problem)

	header := c.Response().Header()
	clearRepresentationHeaders(header)
	header.Set(echo.HeaderContentType, echo.MIMEApplicationProblemJSON)

	if problemBodyOmitted(c, problem.Status) {
		c.Response().WriteHeader(problem.Status)

		return nil
	}

	data, err := json.Marshal(problem)
	if err != nil {
		fallback := Problem{
			Type:   problemTypeAboutBlank,
			Title:  defaultProblemTitle(problem.Status),
			Status: problem.Status,
			Detail: errors.DefaultInternalMessage,
			Code:   errors.CodeInternal,
			Kind:   errors.KindInternal,
		}

		data, err = json.Marshal(fallback)
		if err != nil {
			return err
		}
	}

	return c.Blob(problem.Status, echo.MIMEApplicationProblemJSON, data)
}

func normalizeProblemDefaults(problem *Problem) {
	if problem.Type == "" {
		problem.Type = problemTypeAboutBlank
	}

	if !validHTTPStatus(problem.Status) {
		problem.Status = http.StatusInternalServerError
	}

	if problem.Title == "" {
		problem.Title = defaultProblemTitle(problem.Status)
	}
}

func problemBodyOmitted(c *echo.Context, status int) bool {
	if status == http.StatusNoContent || status == http.StatusNotModified {
		return true
	}

	req := c.Request()

	return req != nil && req.Method == http.MethodHead
}

func clearRepresentationHeaders(header http.Header) {
	header.Del(echo.HeaderContentEncoding)
	header.Del(echo.HeaderContentLength)
	header.Del(echo.HeaderContentDisposition)
}

func responseCommitted(c *echo.Context) bool {
	res, err := echo.UnwrapResponse(c.Response())

	return err == nil && res != nil && res.Committed
}

func newErrorReport(c *echo.Context, err error, mapping map[errors.Code]ErrorMapping) ErrorReport {
	var (
		method    string
		path      string
		reqCtx    = context.Background()
		principal string
	)

	if req := c.Request(); req != nil {
		method = req.Method
		if req.URL != nil {
			path = req.URL.Path
		}

		if req.Context() != nil {
			reqCtx = req.Context()
		}

		principal = log.PrincipalFromContext(reqCtx)
	}

	requestID, traceID, spanID := requestCorrelation(c)

	var panicErr *panicRecoveryError

	recovered := errors.As(err, &panicErr)

	var stack []byte
	if recovered && panicErr != nil {
		stack = append([]byte(nil), panicErr.stack...)
	}

	canonical, envelope, statusOverride := normalizeError(err)
	problem := buildProblem(path, requestID, traceID, envelope, err, mapping, statusOverride, recovered)

	ctx := ErrorContext{
		Method:    method,
		Path:      path,
		RequestID: requestID,
		TraceID:   traceID,
		SpanID:    spanID,
		Principal: principal,
		Recovered: recovered,
		Stack:     stack,
	}

	return ErrorReport{
		Error:          canonical,
		Envelope:       envelope,
		Problem:        problem,
		Context:        ctx,
		Cause:          err,
		RequestContext: reqCtx,
	}
}

func normalizeError(err error) (*errors.Error, errors.ErrorEnvelope, int) {
	status := echo.StatusCode(err)

	if hasCanonicalMetadata(err) {
		return errors.Normalize(err), errors.EnvelopeOf(err), status
	}

	if status != 0 {
		detail := transportDetail(err, status)
		converted := canonicalHTTPError(status, detail)

		return converted, errors.EnvelopeOf(converted), status
	}

	canonical := errors.Normalize(err)

	return canonical, errors.EnvelopeOf(canonical), 0
}

func hasCanonicalMetadata(err error) bool {
	if err == nil {
		return false
	}

	var canonical *errors.Error
	if errors.As(err, &canonical) {
		return true
	}

	var coded errors.Coded
	if errors.As(err, &coded) {
		return true
	}

	var kinded errors.Kinded
	if errors.As(err, &kinded) {
		return true
	}

	var fielded errors.Fielded
	if errors.As(err, &fielded) {
		return true
	}

	var projected interface {
		Visibility() errors.Visibility
	}

	if errors.As(err, &projected) {
		return true
	}

	var public interface {
		PublicMessage() string
	}

	return errors.As(err, &public)
}

func transportDetail(err error, status int) string {
	var httpErr *echo.HTTPError
	if errors.As(err, &httpErr) && httpErr != nil {
		if httpErr.Message != "" {
			return httpErr.Message
		}

		return statusText(status)
	}

	return statusText(status)
}

func canonicalHTTPError(status int, message string) *errors.Error {
	switch status {
	case http.StatusBadRequest:
		return errors.Invalid(errors.CodeInvalidArgument, message)
	case http.StatusUnauthorized:
		return errors.Unauthorized(errors.CodeUnauthorized, message)
	case http.StatusForbidden:
		return errors.Forbidden(errors.CodeForbidden, message)
	case http.StatusNotFound:
		return errors.NotFound(errors.CodeNotFound, message)
	case http.StatusConflict:
		return errors.Conflict(errors.CodeConflict, message)
	case http.StatusUnprocessableEntity:
		return errors.Invalid(errors.CodeInvalidArgument, message)
	case http.StatusTooManyRequests:
		return errors.RateLimited(errors.CodeRateLimited, message)
	case http.StatusInternalServerError:
		return errors.Internal(errors.CodeInternal, message).Public()
	case http.StatusServiceUnavailable:
		return errors.Unavailable(errors.CodeUnavailable, message)
	case http.StatusGatewayTimeout:
		return errors.Timeout(errors.CodeTimeout, message)
	}

	code := errors.Code("http." + strconv.Itoa(status))
	if status >= http.StatusInternalServerError {
		return errors.Internal(code, message).Public()
	}

	return errors.New(code, message).Public()
}

func buildProblem(
	path, requestID, traceID string,
	envelope errors.ErrorEnvelope,
	err error,
	mapping map[errors.Code]ErrorMapping,
	statusOverride int,
	recovered bool,
) Problem {
	status, title := defaultStatusTitle(envelope)

	if statusOverride != 0 {
		status = statusOverride
		title = defaultProblemTitle(status)
	}

	if mapped, ok := mapping[envelope.Code]; ok {
		if validHTTPStatus(mapped.Status) {
			status = mapped.Status
			title = defaultProblemTitle(status)
		}

		if mapped.Title != "" {
			title = mapped.Title
		}
	}

	if !validHTTPStatus(status) {
		status = http.StatusInternalServerError
		title = defaultProblemTitle(status)
	}

	if title == "" {
		title = defaultProblemTitle(status)
	}

	problem := Problem{
		Type:      problemTypeAboutBlank,
		Title:     title,
		Status:    status,
		Detail:    envelope.Message,
		Instance:  path,
		Code:      envelope.Code,
		Kind:      envelope.Kind,
		Retryable: envelope.Retryable,
		Fields:    envelope.Fields,
		Attrs:     envelope.Attrs,
		Details:   envelope.Details,
		RequestID: requestID,
		TraceID:   traceID,
	}

	var modelContext interface {
		Model() string
		Action() string
	}

	if !recovered && errors.As(err, &modelContext) {
		problem.Model = modelContext.Model()
		problem.Action = modelContext.Action()
	}

	return problem
}

func defaultStatusTitle(envelope errors.ErrorEnvelope) (int, string) {
	if envelope.Kind == errors.KindInvalidArgument && len(envelope.Fields) > 0 {
		return http.StatusUnprocessableEntity, "Validation Failed"
	}

	switch envelope.Kind {
	case errors.KindInvalidArgument:
		return http.StatusBadRequest, "Bad Request"
	case errors.KindUnauthorized:
		return http.StatusUnauthorized, "Unauthorized"
	case errors.KindForbidden:
		return http.StatusForbidden, "Forbidden"
	case errors.KindNotFound:
		return http.StatusNotFound, "Not Found"
	case errors.KindConflict:
		return http.StatusConflict, "Conflict"
	case errors.KindRateLimited:
		return http.StatusTooManyRequests, "Too Many Requests"
	case errors.KindTimeout:
		return http.StatusGatewayTimeout, "Gateway Timeout"
	case errors.KindUnavailable:
		return http.StatusServiceUnavailable, "Service Unavailable"
	default:
		return http.StatusInternalServerError, "Internal Server Error"
	}
}

func defaultProblemTitle(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "Bad Request"
	case http.StatusUnauthorized:
		return "Unauthorized"
	case http.StatusForbidden:
		return "Forbidden"
	case http.StatusNotFound:
		return "Not Found"
	case http.StatusConflict:
		return "Conflict"
	case http.StatusUnprocessableEntity:
		return "Validation Failed"
	case http.StatusTooManyRequests:
		return "Too Many Requests"
	case http.StatusServiceUnavailable:
		return "Service Unavailable"
	case http.StatusGatewayTimeout:
		return "Gateway Timeout"
	default:
		return statusText(status)
	}
}

func statusText(status int) string {
	if text := http.StatusText(status); text != "" {
		return text
	}

	return "Internal Server Error"
}

func validHTTPStatus(status int) bool {
	return status >= 100 && status <= 999
}

func requestCorrelation(c *echo.Context) (string, string, string) {
	req := c.Request()
	if req == nil {
		return "", "", ""
	}

	var requestID string

	if res, err := echo.UnwrapResponse(c.Response()); err == nil && res != nil {
		requestID = res.Header().Get(echo.HeaderXRequestID)
	}

	if requestID == "" && req.Header != nil {
		requestID = req.Header.Get(echo.HeaderXRequestID)
	}

	spanContext := trace.SpanContextFromContext(req.Context())
	if !spanContext.IsValid() && req.Header != nil {
		ctx := propagation.TraceContext{}.Extract(req.Context(), propagation.HeaderCarrier(req.Header))
		spanContext = trace.SpanContextFromContext(ctx)
	}

	if !spanContext.IsValid() {
		return requestID, "", ""
	}

	return requestID, spanContext.TraceID().String(), spanContext.SpanID().String()
}

// DefaultErrorReporter is the canonical HTTP boundary reporter used when
// Options.ErrorReporter is nil. It reports each handled error exactly once:
// one structured hex/log record (stable error.code/error.kind/error.message/
// error.retryable/fields/attrs/details, operation http.request, model/action,
// request/trace/principal correlation, and local cause/stack diagnostics) plus
// one bounded hex/telemetry span event/attribute update and hex.errors metric.
//
// A custom ErrorReporter replaces this reporter, so to augment reporting call
// DefaultErrorReporter once from the custom hook rather than layering a second
// independent logger or telemetry record on top of it.
func DefaultErrorReporter(report ErrorReport) {
	ctx := report.RequestContext
	if ctx == nil {
		ctx = context.Background()
	}

	severity := log.SeverityError
	if report.Problem.Status < http.StatusInternalServerError {
		severity = log.SeverityWarn
	}

	log.ReportError(ctx, log.ErrorReport{
		LogMessage: "http error",
		Error:      report.Error,
		Envelope:   report.Envelope,
		Operation:  "http.request",
		Model:      report.Problem.Model,
		Action:     report.Problem.Action,
		Correlation: log.Correlation{
			RequestID: report.Context.RequestID,
			TraceID:   report.Context.TraceID,
			SpanID:    report.Context.SpanID,
			Principal: report.Context.Principal,
		},
		Severity:  severity,
		Recovered: report.Context.Recovered,
		Cause:     report.Cause,
		Stack:     report.Context.Stack,
		LocalAttrs: []log.Attr{
			log.Int("status", report.Problem.Status),
			log.String("method", report.Context.Method),
			log.String("path", report.Context.Path),
		},
	})
}

func cloneErrorMapping(mapping map[errors.Code]ErrorMapping) map[errors.Code]ErrorMapping {
	if len(mapping) == 0 {
		return nil
	}

	out := make(map[errors.Code]ErrorMapping, len(mapping))
	for code, mapped := range mapping {
		out[code] = mapped
	}

	return out
}
