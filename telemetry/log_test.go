package telemetry_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"github.com/jordanbrauer/hex/telemetry"
)

// captureSpanLogger returns a logger whose output the test can decode,
// plus the buffer and the tracer provider it draws spans from.
func captureSpanLogger(t *testing.T, sampler sdktrace.Sampler) (*slog.Logger, *bytes.Buffer, *sdktrace.TracerProvider) {
	t.Helper()

	var buf bytes.Buffer

	tp := sdktrace.NewTracerProvider(sdktrace.WithSampler(sampler))

	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })

	handler := telemetry.LogHandler(slog.NewJSONHandler(&buf, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	return slog.New(handler), &buf, tp
}

// decodeRecord parses the single JSON record in buf into a map.
func decodeRecord(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()

	var record map[string]any
	if err := json.Unmarshal(buf.Bytes(), &record); err != nil {
		t.Fatalf("decode record %q: %v", buf.String(), err)
	}

	return record
}

func TestLogHandler_addsIDsFromSpanContext(t *testing.T) {
	sl, buf, tp := captureSpanLogger(t, sdktrace.AlwaysSample())

	ctx, span := tp.Tracer("hex/telemetry_test").Start(context.Background(), "handle-request")
	sl.InfoContext(ctx, "handling request", slog.String("route", "/users"))

	sc := span.SpanContext()
	span.End()

	record := decodeRecord(t, buf)

	if got, want := record["trace_id"], sc.TraceID().String(); got != want {
		t.Errorf("trace_id = %v, want %v", got, want)
	}

	if got, want := record["span_id"], sc.SpanID().String(); got != want {
		t.Errorf("span_id = %v, want %v", got, want)
	}

	if got, want := record["trace_flags"], "01"; got != want {
		t.Errorf("trace_flags = %v, want %v (sampled)", got, want)
	}

	// The record's own attributes survive the decoration.
	if got := record["route"]; got != "/users" {
		t.Errorf("route = %v, want /users", got)
	}
}

func TestLogHandler_outsideSpanAddsNoTraceAttributes(t *testing.T) {
	sl, buf, _ := captureSpanLogger(t, sdktrace.AlwaysSample())

	sl.InfoContext(context.Background(), "no span here", slog.String("route", "/health"))

	record := decodeRecord(t, buf)

	for _, key := range []string{"trace_id", "span_id", "trace_flags"} {
		if _, ok := record[key]; ok {
			t.Errorf("record outside a span carries %q: %v", key, record)
		}
	}

	if got := record["route"]; got != "/health" {
		t.Errorf("route = %v, want /health", got)
	}
}

func TestLogHandler_unsampledSpanOmitsTraceFlags(t *testing.T) {
	sl, buf, tp := captureSpanLogger(t, sdktrace.NeverSample())

	ctx, span := tp.Tracer("hex/telemetry_test").Start(context.Background(), "dropped")

	// Non-recording, but the span context still carries IDs to correlate
	// against; only the sampled bit is absent.
	if !span.SpanContext().IsValid() {
		t.Fatalf("unsampled span context invalid: %v", span.SpanContext())
	}

	sl.InfoContext(ctx, "dropped span")
	span.End()

	record := decodeRecord(t, buf)

	if got, want := record["trace_id"], span.SpanContext().TraceID().String(); got != want {
		t.Errorf("trace_id = %v, want %v", got, want)
	}

	if _, ok := record["trace_flags"]; ok {
		t.Errorf("unsampled record carries trace_flags: %v", record)
	}
}

func TestLogHandler_withAttrsAndGroupCompose(t *testing.T) {
	sl, buf, tp := captureSpanLogger(t, sdktrace.AlwaysSample())
	sl = sl.With(slog.String("service", "api"))

	ctx, span := tp.Tracer("hex/telemetry_test").Start(context.Background(), "handle-request")
	sl.InfoContext(ctx, "handled", slog.Int("status", 200))
	span.End()

	record := decodeRecord(t, buf)

	if got := record["service"]; got != "api" {
		t.Errorf("service = %v, want api", got)
	}

	if got := record["status"]; got != float64(200) {
		t.Errorf("status = %v, want 200", got)
	}

	if got := record["trace_id"]; got != span.SpanContext().TraceID().String() {
		t.Errorf("trace_id = %v, want %v", got, span.SpanContext().TraceID().String())
	}
}

// A group open on the wrapped handler nests every record attribute —
// including the correlation ones — because slog applies handler group
// state uniformly. The point of the test is that decoration survives
// groups at all: the IDs are still emitted, under the group.
func TestLogHandler_withGroupCompose(t *testing.T) {
	sl, buf, tp := captureSpanLogger(t, sdktrace.AlwaysSample())
	sl = sl.WithGroup("http")

	ctx, span := tp.Tracer("hex/telemetry_test").Start(context.Background(), "handle-request")
	sl.InfoContext(ctx, "handled", slog.Int("status", 200))
	span.End()

	record := decodeRecord(t, buf)

	group, ok := record["http"].(map[string]any)
	if !ok {
		t.Fatalf("http group = %v, want object", record["http"])
	}

	if got := group["status"]; got != float64(200) {
		t.Errorf("http.status = %v, want 200", got)
	}

	if got := group["trace_id"]; got != span.SpanContext().TraceID().String() {
		t.Errorf("http.trace_id = %v, want %v", got, span.SpanContext().TraceID().String())
	}
}

func TestLogHandler_remoteSpanContextCorrelates(t *testing.T) {
	sl, buf, _ := captureSpanLogger(t, sdktrace.AlwaysSample())

	// A propagated span context: the IDs come from another process, so no
	// local span exists, but the record must still correlate.
	sc := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10},
		SpanID:     trace.SpanID{0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17, 0x18},
		TraceFlags: trace.FlagsSampled,
		Remote:     true,
	})

	sl.InfoContext(trace.ContextWithSpanContext(context.Background(), sc), "remote")

	record := decodeRecord(t, buf)

	if got, want := record["trace_id"], sc.TraceID().String(); got != want {
		t.Errorf("trace_id = %v, want %v", got, want)
	}

	if got, want := record["span_id"], sc.SpanID().String(); got != want {
		t.Errorf("span_id = %v, want %v", got, want)
	}
}

func TestLogHandler_preservesEnabledFiltering(t *testing.T) {
	var buf bytes.Buffer

	handler := telemetry.LogHandler(slog.NewJSONHandler(&buf, &slog.HandlerOptions{
		Level: slog.LevelWarn,
	}))

	if handler.Enabled(context.Background(), slog.LevelInfo) {
		t.Errorf("Enabled(Info) = true, want false for warn-level handler")
	}

	slog.New(handler).InfoContext(context.Background(), "dropped")

	if buf.Len() != 0 {
		t.Errorf("below-threshold record written: %q", buf.String())
	}
}

func TestLogHandler_doesNotDuplicateExplicitCorrelationAttrs(t *testing.T) {
	var buf bytes.Buffer

	handler := telemetry.LogHandler(slog.NewTextHandler(&buf, nil))

	tp := sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.AlwaysSample()))
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })

	ctx, span := tp.Tracer("hex/telemetry_test").Start(context.Background(), "request")
	span.End()

	slog.New(handler).InfoContext(ctx, "reported",
		slog.String("trace_id", span.SpanContext().TraceID().String()),
		slog.String("span_id", span.SpanContext().SpanID().String()),
		slog.String("trace_flags", span.SpanContext().TraceFlags().String()),
	)

	out := buf.String()
	for _, key := range []string{"trace_id=", "span_id=", "trace_flags="} {
		if got := strings.Count(out, key); got != 1 {
			t.Errorf("%s appears %d times in %q, want 1", key, got, out)
		}
	}
}
