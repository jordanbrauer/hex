package telemetry

import (
	"context"
	"log/slog"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/jordanbrauer/hex/errors"
)

// Canonical structured attribute keys used by boundary error reports. Log
// records carry them verbatim; spans and span events carry the bounded subset
// (code, kind, retryable, operation, model, action, recovered).
const (
	// AttrErrorCode is the stable machine-readable error code.
	AttrErrorCode = "error.code"
	// AttrErrorKind is the bounded error kind.
	AttrErrorKind = "error.kind"
	// AttrErrorMessage is the wire-safe rendered error message.
	AttrErrorMessage = "error.message"
	// AttrErrorRetryable is the effective retryability hint.
	AttrErrorRetryable = "error.retryable"
	// AttrErrorFields carries structured validation field errors.
	AttrErrorFields = "error.fields"
	// AttrErrorAttrs carries public structured attributes.
	AttrErrorAttrs = "error.attrs"
	// AttrErrorDetails carries explicitly public extension details.
	AttrErrorDetails = "error.details"
	// AttrErrorOperation is the boundary operation that reported the error.
	AttrErrorOperation = "error.operation"
	// AttrErrorModel is the model name when the error is model-scoped.
	AttrErrorModel = "error.model"
	// AttrErrorAction is the action name when the error is model-scoped.
	AttrErrorAction = "error.action"
	// AttrErrorRecovered marks errors produced by recovered panics.
	AttrErrorRecovered = "error.recovered"
	// AttrErrorCause is a local-only causal diagnostic, never a public field.
	AttrErrorCause = "error.cause"
	// AttrErrorStack is a local-only stack or Lua traceback, never public.
	AttrErrorStack = "error.stack"
	// AttrRequestID is the request correlation identifier.
	AttrRequestID = "request_id"
	// AttrTraceID is the active trace identifier.
	AttrTraceID = "trace_id"
	// AttrSpanID is the active span identifier.
	AttrSpanID = "span_id"
	// AttrPrincipal is the authenticated actor identifier when available.
	AttrPrincipal = "principal"
)

// Metric attribute keys used by the default boundary error counter. They are
// intentionally bounded: never put messages, attributes, details, causes,
// stacks, request/trace/principal identifiers, or free-form errors on a metric.
const (
	// MetricLabelCode is the bounded error code label.
	MetricLabelCode = "code"
	// MetricLabelKind is the bounded error kind label.
	MetricLabelKind = "kind"
	// MetricLabelOperation is the boundary operation label.
	MetricLabelOperation = "operation"
	// MetricLabelModel is the model name label when model-scoped.
	MetricLabelModel = "model"
	// MetricLabelAction is the action name label when model-scoped.
	MetricLabelAction = "action"
)

// Severity selects the local log level for an error report. The zero value is
// SeverityError so unreported defaults are never silent.
type Severity int

const (
	// SeverityError logs at error level and marks a recording span as failed.
	SeverityError Severity = iota
	// SeverityWarn logs at warn level without failing the span.
	SeverityWarn
)

// Correlation carries the request, trace, and principal metadata attached to an
// error report. It is logged locally; identifiers never become metric labels
// or public response fields.
type Correlation struct {
	// RequestID identifies the originating request, when one exists.
	RequestID string
	// TraceID is the active OpenTelemetry trace identifier.
	TraceID string
	// SpanID is the active OpenTelemetry span identifier.
	SpanID string
	// Principal identifies the authenticated actor when one is available.
	Principal string
}

// ErrorReport is the transport-neutral record a boundary reports once through
// hex/log and hex/telemetry. Error and Envelope are the canonical/wire-safe
// projections; Operation, Model, Action, Correlation, and Recovered supply
// bounded context; Cause, Stack, and LocalAttrs are local diagnostics that are
// logged but never copied into public payloads, metric labels, or span
// attributes.
type ErrorReport struct {
	// LogMessage overrides the local log record message. Empty defaults to
	// "error reported".
	LogMessage string

	// Error is the canonical normalized error.
	Error *errors.Error
	// Envelope is the wire-safe projection of the error.
	Envelope errors.ErrorEnvelope

	// Operation names the reporting boundary, for example "http.request".
	Operation string
	// Model and Action carry optional model/action context.
	Model  string
	Action string

	// Correlation carries request/trace/principal metadata.
	Correlation Correlation
	// Severity selects error or warn logging; the zero value is error.
	Severity Severity
	// Recovered marks an error produced by a recovered panic.
	Recovered bool

	// Cause is the original local error, logged but never serialized.
	Cause error
	// Stack is a local stack or Lua traceback, logged but never serialized.
	Stack []byte
	// LocalAttrs are boundary-specific local log attributes such as status,
	// method, path, source, hook, or step. They never become metric labels.
	LocalAttrs []slog.Attr
}

// WithPrincipal returns a context carrying the authenticated principal for
// error-report correlation. Empty principals are ignored. The value is local
// observability metadata only; it is never rendered into a public payload.
func WithPrincipal(ctx context.Context, principal string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}

	if principal == "" {
		return ctx
	}

	return context.WithValue(ctx, principalContextKey{}, principal)
}

// PrincipalFromContext returns the principal attached with WithPrincipal, or
// the empty string when none is present.
func PrincipalFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}

	principal, _ := ctx.Value(principalContextKey{}).(string)

	return principal
}

type principalContextKey struct{}

// NewErrorReport builds a canonical error report from err and context ctx. It
// normalizes the error, projects its wire-safe envelope, extracts optional
// model/action context from the error chain, and captures trace, span, and
// principal correlation available on ctx. Boundaries add Operation, LogMessage,
// Severity, recovered/local diagnostics, and any transport-specific metadata.
func NewErrorReport(ctx context.Context, err error) ErrorReport {
	if err == nil {
		return ErrorReport{}
	}

	if ctx == nil {
		ctx = context.Background()
	}

	report := ErrorReport{
		Error:       errors.Normalize(err),
		Envelope:    errors.EnvelopeOf(err),
		Cause:       err,
		Correlation: correlationFromContext(ctx),
	}

	var modelContext interface {
		Model() string
		Action() string
	}
	if errors.As(err, &modelContext) {
		report.Model = modelContext.Model()
		report.Action = modelContext.Action()
	}

	return report
}

// Normalized returns a copy of report with missing error, envelope, and
// correlation fields filled from Cause/Error and ctx. It never extracts
// model/action context from Cause, so recovered panic values cannot leak model
// or action context into reports.
func (r ErrorReport) Normalized(ctx context.Context) ErrorReport {
	if ctx == nil {
		ctx = context.Background()
	}

	if r.Error == nil && r.Cause != nil {
		r.Error = errors.Normalize(r.Cause)
	}

	if r.Envelope.Code == "" && r.Envelope.Message == "" && r.Envelope.Kind == "" {
		switch {
		case r.Cause != nil:
			r.Envelope = errors.EnvelopeOf(r.Cause)
		case r.Error != nil:
			r.Envelope = r.Error.Envelope()
		}
	}

	if r.Correlation.TraceID == "" || r.Correlation.SpanID == "" {
		if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
			if r.Correlation.TraceID == "" {
				r.Correlation.TraceID = sc.TraceID().String()
			}

			if r.Correlation.SpanID == "" {
				r.Correlation.SpanID = sc.SpanID().String()
			}
		}
	}

	if r.Correlation.Principal == "" {
		r.Correlation.Principal = PrincipalFromContext(ctx)
	}

	return r
}

// RecordError records report on the active span, if any, and increments the
// bounded hex.errors counter. Spans receive only bounded attributes (code,
// kind, retryable, operation, model, action, recovered) plus an "error" event;
// metrics receive only the bounded labels code, kind, operation, model, and
// action. Messages, attributes, details, causes, stacks, and correlation IDs
// are never written to spans or metric labels.
func RecordError(ctx context.Context, report ErrorReport) {
	if ctx == nil {
		ctx = context.Background()
	}

	report = report.Normalized(ctx)

	if report.Envelope.Code == "" && report.Error == nil && report.Cause == nil {
		return
	}

	attrs := boundedErrorAttributes(report)

	if span := trace.SpanFromContext(ctx); span.SpanContext().IsValid() {
		span.SetAttributes(attrs...)
		span.AddEvent("error", trace.WithAttributes(attrs...))

		if report.Severity != SeverityWarn {
			span.SetStatus(codes.Error, string(report.Envelope.Kind))
		}
	}

	recordErrorMetric(ctx, report)
}

func correlationFromContext(ctx context.Context) Correlation {
	var correlation Correlation

	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		correlation.TraceID = sc.TraceID().String()
		correlation.SpanID = sc.SpanID().String()
	}

	correlation.Principal = PrincipalFromContext(ctx)

	return correlation
}

func boundedErrorAttributes(report ErrorReport) []attribute.KeyValue {
	attrs := make([]attribute.KeyValue, 0, 7)
	attrs = append(attrs,
		attribute.String(AttrErrorCode, string(report.Envelope.Code)),
		attribute.String(AttrErrorKind, string(report.Envelope.Kind)),
		attribute.Bool(AttrErrorRetryable, report.Envelope.Retryable),
	)

	if report.Operation != "" {
		attrs = append(attrs, attribute.String(AttrErrorOperation, report.Operation))
	}

	if report.Model != "" {
		attrs = append(attrs, attribute.String(AttrErrorModel, report.Model))
	}

	if report.Action != "" {
		attrs = append(attrs, attribute.String(AttrErrorAction, report.Action))
	}

	if report.Recovered {
		attrs = append(attrs, attribute.Bool(AttrErrorRecovered, true))
	}

	return attrs
}

func recordErrorMetric(ctx context.Context, report ErrorReport) {
	meter := Meter("hex/errors")

	counter, err := meter.Int64Counter(
		"hex.errors",
		metric.WithDescription("Errors reported at hex boundaries."),
		metric.WithUnit("{error}"),
	)
	if err != nil {
		return
	}

	counter.Add(ctx, 1, metric.WithAttributes(errorMetricLabels(report)...))
}

func errorMetricLabels(report ErrorReport) []attribute.KeyValue {
	labels := make([]attribute.KeyValue, 0, 5)
	labels = append(labels,
		attribute.String(MetricLabelCode, string(report.Envelope.Code)),
		attribute.String(MetricLabelKind, string(report.Envelope.Kind)),
	)

	if report.Operation != "" {
		labels = append(labels, attribute.String(MetricLabelOperation, report.Operation))
	}

	if report.Model != "" {
		labels = append(labels, attribute.String(MetricLabelModel, report.Model))
	}

	if report.Action != "" {
		labels = append(labels, attribute.String(MetricLabelAction, report.Action))
	}

	return labels
}
