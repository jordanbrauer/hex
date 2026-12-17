package log

import (
	"context"

	"github.com/jordanbrauer/hex/telemetry"
)

// ErrorReport is the canonical boundary error record. It is an alias for
// telemetry.ErrorReport so callers can log and instrument an error through
// hex/log without importing hex/telemetry directly.
type ErrorReport = telemetry.ErrorReport

// Correlation is the request/trace/principal correlation attached to an error
// report. It is an alias for telemetry.Correlation.
type Correlation = telemetry.Correlation

// Severity selects the local log level for an error report. It is an alias for
// telemetry.Severity.
type Severity = telemetry.Severity

// Error severity aliases matching telemetry.Severity.
const (
	// SeverityError logs at error level and marks a recording span as failed.
	SeverityError = telemetry.SeverityError
	// SeverityWarn logs at warn level without failing the span.
	SeverityWarn = telemetry.SeverityWarn
)

// ErrorReporter reports one boundary error. The default implementation is
// ReportError, which logs once through hex/log and records once through
// hex/telemetry. Boundaries with an injectable hook (web.Options.ErrorReporter,
// model/mcp.Options.ErrorReporter, bdd/lua.WithErrorReporter) call the supplied
// reporter instead of the default so each error is reported exactly once.
type ErrorReporter func(ctx context.Context, report ErrorReport)

var _ ErrorReporter = ReportError

// NewErrorReport builds a canonical boundary error report from err and ctx. It
// is a convenience wrapper over telemetry.NewErrorReport.
func NewErrorReport(ctx context.Context, err error) ErrorReport {
	return telemetry.NewErrorReport(ctx, err)
}

// WithPrincipal returns a context carrying the authenticated principal for
// error-report correlation. It is a convenience wrapper over
// telemetry.WithPrincipal.
func WithPrincipal(ctx context.Context, principal string) context.Context {
	return telemetry.WithPrincipal(ctx, principal)
}

// PrincipalFromContext returns the principal attached with WithPrincipal, or
// the empty string when none is present.
func PrincipalFromContext(ctx context.Context) string {
	return telemetry.PrincipalFromContext(ctx)
}

// ReportError reports one boundary error: it emits a structured hex/log record
// with stable error.code, error.kind, error.message, error.retryable,
// fields/attrs/details, operation/model/action, and request/trace/principal
// correlation attributes, then records bounded span attributes/events and a
// bounded metric through hex/telemetry. Cause and stack are local diagnostic
// log fields only; they never appear in public payloads, span attributes, or
// metric labels.
//
// Call ReportError once at a boundary. Adapters that render or project errors
// do not log separately, and a custom ErrorReporter replaces the default rather
// than layering another report on top of it.
func ReportError(ctx context.Context, report ErrorReport) {
	if ctx == nil {
		ctx = context.Background()
	}

	report = report.Normalized(ctx)
	if report.Error == nil && report.Cause == nil && report.Envelope.Code == "" {
		return
	}

	attrs := errorLogAttrs(report)
	message := report.LogMessage
	if message == "" {
		message = "error reported"
	}

	level := ErrorLevel
	if report.Severity == SeverityWarn {
		level = WarnLevel
	}

	Logger().LogAttrs(ctx, level, message, attrs...)
	telemetry.RecordError(ctx, report)
}

func errorLogAttrs(report ErrorReport) []Attr {
	envelope := report.Envelope
	attrs := make([]Attr, 0, 22)

	attrs = append(attrs,
		String(telemetry.AttrErrorCode, string(envelope.Code)),
		String(telemetry.AttrErrorKind, string(envelope.Kind)),
		String(telemetry.AttrErrorMessage, envelope.Message),
		Bool(telemetry.AttrErrorRetryable, envelope.Retryable),
	)

	if report.Operation != "" {
		attrs = append(attrs, String(telemetry.AttrErrorOperation, report.Operation))
	}

	if report.Model != "" {
		attrs = append(attrs, String(telemetry.AttrErrorModel, report.Model))
	}

	if report.Action != "" {
		attrs = append(attrs, String(telemetry.AttrErrorAction, report.Action))
	}

	if report.Recovered {
		attrs = append(attrs, Bool(telemetry.AttrErrorRecovered, true))
	}

	if len(envelope.Fields) > 0 {
		attrs = append(attrs, Any(telemetry.AttrErrorFields, envelope.Fields))
	}

	if len(envelope.Attrs) > 0 {
		attrs = append(attrs, Any(telemetry.AttrErrorAttrs, envelope.Attrs))
	}

	if len(envelope.Details) > 0 {
		attrs = append(attrs, Any(telemetry.AttrErrorDetails, envelope.Details))
	}

	correlation := report.Correlation
	if correlation.RequestID != "" {
		attrs = append(attrs, String(telemetry.AttrRequestID, correlation.RequestID))
	}

	if correlation.TraceID != "" {
		attrs = append(attrs, String(telemetry.AttrTraceID, correlation.TraceID))
	}

	if correlation.SpanID != "" {
		attrs = append(attrs, String(telemetry.AttrSpanID, correlation.SpanID))
	}

	if correlation.Principal != "" {
		attrs = append(attrs, String(telemetry.AttrPrincipal, correlation.Principal))
	}

	if report.Cause != nil {
		attrs = append(attrs, String(telemetry.AttrErrorCause, report.Cause.Error()))
	}

	if len(report.Stack) > 0 {
		attrs = append(attrs, String(telemetry.AttrErrorStack, string(report.Stack)))
	}

	attrs = append(attrs, report.LocalAttrs...)

	return attrs
}
