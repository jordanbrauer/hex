package telemetry

import (
	"context"
	"log/slog"

	"go.opentelemetry.io/otel/trace"
)

// Attribute keys the handler adds to a record. The names follow
// OpenTelemetry's log data model so collectors correlate logs to traces
// without a field mapping.
const (
	traceIDKey    = "trace_id"
	spanIDKey     = "span_id"
	traceFlagsKey = "trace_flags"
)

// LogHandler returns an slog.Handler that appends trace correlation
// attributes to every record whose context carries a valid span: the
// trace ID and span ID as hex strings, plus the W3C trace flags byte
// when the span is sampled. Records logged outside a span pass through
// unchanged.
//
// Wrap the handler the application already uses. hex/log.Init does that
// for the charmbracelet handler when log.WithTraceCorrelation() is
// passed:
//
//	log.Init(log.WithTraceCorrelation())
//
// The wrapper only annotates records; it emits no OTel log records and
// requires no exporter. See ADR-0024.
//
// Correlation attributes are ordinary record attributes, so a handler
// with an open group nests them inside that group like any other
// attribute a caller logs — use WithAttrs (or no group) when the
// collector expects trace_id/span_id at the top level.
func LogHandler(next slog.Handler) slog.Handler { return &logHandler{next: next} }

// logHandler decorates another slog.Handler with span-context
// attributes.
type logHandler struct {
	next slog.Handler
}

// Enabled reports whether the wrapped handler is enabled for level.
func (h *logHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

// Handle adds the span-context attributes, then delegates to the
// wrapped handler. Keys the record already carries (for example from
// log.ReportError's explicit correlation fields) are left unchanged so a
// record never repeats trace_id, span_id, or trace_flags.
func (h *logHandler) Handle(ctx context.Context, record slog.Record) error {
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		existing := map[string]bool{}
		record.Attrs(func(attr slog.Attr) bool {
			existing[attr.Key] = true

			return true
		})

		if !existing[traceIDKey] || !existing[spanIDKey] {
			attrs := make([]slog.Attr, 0, 2)
			if !existing[traceIDKey] {
				attrs = append(attrs, slog.String(traceIDKey, sc.TraceID().String()))
			}

			if !existing[spanIDKey] {
				attrs = append(attrs, slog.String(spanIDKey, sc.SpanID().String()))
			}

			record.AddAttrs(attrs...)
		}

		if sc.IsSampled() && !existing[traceFlagsKey] {
			record.AddAttrs(slog.String(traceFlagsKey, sc.TraceFlags().String()))
		}
	}

	return h.next.Handle(ctx, record)
}

// WithAttrs returns a handler whose wrapped handler carries attrs.
func (h *logHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &logHandler{next: h.next.WithAttrs(attrs)}
}

// WithGroup returns a handler whose wrapped handler opens group.
func (h *logHandler) WithGroup(name string) slog.Handler {
	return &logHandler{next: h.next.WithGroup(name)}
}

// Compile-time check that the wrapper satisfies slog.Handler.
var _ slog.Handler = (*logHandler)(nil)
