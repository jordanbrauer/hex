package log_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/log"
)

func captureJSONLog(t *testing.T) *bytes.Buffer {
	t.Helper()

	var buf bytes.Buffer

	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))

	t.Cleanup(func() { slog.SetDefault(previous) })

	return &buf
}

func decodeLogRecord(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("log records = %d, want exactly 1:\n%s", len(lines), buf.String())
	}

	var record map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &record); err != nil {
		t.Fatalf("decode log record: %v\n%s", err, lines[0])
	}

	return record
}

func spanAttributeMap(attrs []attribute.KeyValue) map[string]string {
	out := make(map[string]string, len(attrs))
	for _, attr := range attrs {
		out[string(attr.Key)] = attr.Value.String()
	}

	return out
}

func assertSpanHasNoLeaks(t *testing.T, attrs map[string]string) {
	t.Helper()

	for key, value := range attrs {
		for _, leaked := range []string{"hunter2", "token-123", "A-1", "req-123", "user-42", "secret stack"} {
			if strings.Contains(key, leaked) || strings.Contains(value, leaked) {
				t.Errorf("span leaked %q in %s=%q", leaked, key, value)
			}
		}
	}

	for _, forbidden := range []string{
		"error.message", "error.attrs", "error.details", "error.fields",
		"error.cause", "error.stack", "request_id", "principal",
	} {
		if _, ok := attrs[forbidden]; ok {
			t.Errorf("span carries forbidden attribute %q", forbidden)
		}
	}
}

func conflictReport() log.ErrorReport {
	cause := fmt.Errorf("database password is hunter2")
	err := errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}").
		With("sku", "A-1").
		WithFields(errors.FieldError{Field: "sku", Code: "min", Message: "too few"}).
		WithDetail("warehouse", "west").
		WithInternal("secret_token", "token-123").
		Wrap(cause)

	report := log.NewErrorReport(context.Background(), err)
	report.LogMessage = "http error"
	report.Operation = "http.request"
	report.Model = "Widget"
	report.Action = "reserve"
	report.Correlation.RequestID = "req-123"
	report.Severity = log.SeverityWarn
	report.Cause = err
	report.Stack = []byte("goroutine 1 [running]:\nsecret stack")
	report.LocalAttrs = []log.Attr{log.Int("status", 409)}

	return report
}

func TestReportError_logsStableStructuredAttrs(t *testing.T) {
	buf := captureJSONLog(t)

	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder), sdktrace.WithSampler(sdktrace.AlwaysSample()))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })

	ctx, span := provider.Tracer("hex/log_test").Start(context.Background(), "reserve-widget")
	ctx = log.WithPrincipal(ctx, "user-42")

	if got := log.PrincipalFromContext(ctx); got != "user-42" {
		t.Errorf("PrincipalFromContext = %q, want user-42", got)
	}

	if got := log.PrincipalFromContext(context.Background()); got != "" {
		t.Errorf("PrincipalFromContext(background) = %q, want empty", got)
	}

	log.ReportError(ctx, conflictReport())
	span.End()

	record := decodeLogRecord(t, buf)
	if record["level"] != "WARN" || record["msg"] != "http error" {
		t.Errorf("level/msg = %v/%v, want WARN/http error", record["level"], record["msg"])
	}

	wantStrings := map[string]string{
		"error.code":      "widget.out_of_stock",
		"error.kind":      "conflict",
		"error.message":   "insufficient stock for A-1",
		"error.operation": "http.request",
		"error.model":     "Widget",
		"error.action":    "reserve",
		"request_id":      "req-123",
		"trace_id":        span.SpanContext().TraceID().String(),
		"span_id":         span.SpanContext().SpanID().String(),
		"principal":       "user-42",
	}
	for key, want := range wantStrings {
		if got := record[key]; got != want {
			t.Errorf("%s = %v, want %q", key, got, want)
		}
	}

	if got := record["error.retryable"]; got != false {
		t.Errorf("error.retryable = %v, want false", got)
	}

	if got := record["status"]; got != float64(409) {
		t.Errorf("status = %v, want 409", got)
	}

	attrs, ok := record["error.attrs"].(map[string]any)
	if !ok || attrs["sku"] != "A-1" {
		t.Errorf("error.attrs = %#v, want sku=A-1", record["error.attrs"])
	}

	if _, leaked := attrs["secret_token"]; leaked {
		t.Errorf("error.attrs leaked secret_token: %#v", attrs)
	}

	if !strings.Contains(fmt.Sprint(record["error.cause"]), "hunter2") {
		t.Errorf("error.cause = %v, want local cause detail", record["error.cause"])
	}

	if !strings.Contains(fmt.Sprint(record["error.stack"]), "secret stack") {
		t.Errorf("error.stack = %v, want local stack", record["error.stack"])
	}
}

func TestReportError_recordsBoundedSpan(t *testing.T) {
	_ = captureJSONLog(t)

	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder), sdktrace.WithSampler(sdktrace.AlwaysSample()))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })

	ctx, span := provider.Tracer("hex/log_test").Start(context.Background(), "reserve-widget")
	ctx = log.WithPrincipal(ctx, "user-42")

	log.ReportError(ctx, conflictReport())
	span.End()

	ended := recorder.Ended()
	if len(ended) != 1 {
		t.Fatalf("ended spans = %d, want 1", len(ended))
	}

	spanAttrs := spanAttributeMap(ended[0].Attributes())
	for key, want := range map[string]string{
		"error.code":      "widget.out_of_stock",
		"error.kind":      "conflict",
		"error.retryable": "false",
		"error.operation": "http.request",
		"error.model":     "Widget",
		"error.action":    "reserve",
	} {
		if got := spanAttrs[key]; got != want {
			t.Errorf("span %s = %q, want %q", key, got, want)
		}
	}

	assertSpanHasNoLeaks(t, spanAttrs)

	if ended[0].Status().Code == codes.Error {
		t.Errorf("warn report marked span as failed")
	}
}

func TestReportError_ignoresEmptyReport(t *testing.T) {
	buf := captureJSONLog(t)

	log.ReportError(context.Background(), log.ErrorReport{})

	if strings.TrimSpace(buf.String()) != "" {
		t.Errorf("empty report wrote log output: %s", buf.String())
	}
}

func TestReportError_internalErrorUsesGenericMessageAndKeepsLocalCause(t *testing.T) {
	buf := captureJSONLog(t)

	report := log.NewErrorReport(context.Background(), fmt.Errorf("database password is hunter2"))
	log.ReportError(context.Background(), report)

	record := decodeLogRecord(t, buf)

	if record["level"] != "ERROR" || record["msg"] != "error reported" {
		t.Errorf("level/msg = %v/%v, want ERROR/error reported", record["level"], record["msg"])
	}

	if record["error.code"] != "internal" || record["error.kind"] != "internal" {
		t.Errorf("error code/kind = %v/%v, want internal/internal", record["error.code"], record["error.kind"])
	}

	if record["error.message"] != errors.DefaultInternalMessage {
		t.Errorf("error.message = %v, want %q", record["error.message"], errors.DefaultInternalMessage)
	}

	if !strings.Contains(fmt.Sprint(record["error.cause"]), "hunter2") {
		t.Errorf("error.cause = %v, want local diagnostic", record["error.cause"])
	}

	if _, ok := record["error.attrs"]; ok {
		t.Errorf("internal report logged error.attrs: %v", record["error.attrs"])
	}
}
