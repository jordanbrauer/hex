package web_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/errors"
	hexlog "github.com/jordanbrauer/hex/log"
	"github.com/jordanbrauer/hex/web"
)

func captureWebJSONLog(t *testing.T) *bytes.Buffer {
	t.Helper()

	var buf bytes.Buffer

	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))

	t.Cleanup(func() { slog.SetDefault(previous) })

	return &buf
}

func setupWebMeterReader(t *testing.T) *sdkmetric.ManualReader {
	t.Helper()

	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	previous := otel.GetMeterProvider()

	otel.SetMeterProvider(provider)

	t.Cleanup(func() {
		otel.SetMeterProvider(previous)
		_ = provider.Shutdown(context.Background())
	})

	return reader
}

func webErrorMetricPoints(t *testing.T, reader *sdkmetric.ManualReader) []metricdata.DataPoint[int64] {
	t.Helper()

	var resourceMetrics metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &resourceMetrics); err != nil {
		t.Fatalf("collect metrics: %v", err)
	}

	for _, scope := range resourceMetrics.ScopeMetrics {
		for _, metric := range scope.Metrics {
			if metric.Name != "hex.errors" {
				continue
			}

			sum, ok := metric.Data.(metricdata.Sum[int64])
			if !ok {
				t.Fatalf("hex.errors data = %T, want Sum[int64]", metric.Data)
			}

			return sum.DataPoints
		}
	}

	return nil
}

func webLogRecord(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("log records = %d, want 1:\n%s", len(lines), buf.String())
	}

	var record map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &record); err != nil {
		t.Fatalf("decode log record: %v\n%s", err, lines[0])
	}

	return record
}

func webAttrMap(attrs []attribute.KeyValue) map[string]string {
	out := make(map[string]string, len(attrs))
	for _, attr := range attrs {
		out[string(attr.Key)] = attr.Value.String()
	}

	return out
}

func assertWebNoLeak(t *testing.T, where string, attrs map[string]string) {
	t.Helper()

	for key, value := range attrs {
		for _, leaked := range []string{"hunter2", "token-123", "secret_token", "A-1", "req-123", "user-42", "warehouse"} {
			if strings.Contains(key, leaked) || strings.Contains(value, leaked) {
				t.Errorf("%s leaked %q in %s=%q", where, leaked, key, value)
			}
		}
	}
}

func assertWebFailureLog(t *testing.T, record map[string]any, traceID, spanID string) {
	t.Helper()

	if record["level"] != "WARN" || record["msg"] != "http error" {
		t.Errorf("level/msg = %v/%v, want WARN/http error", record["level"], record["msg"])
	}

	want := map[string]string{
		"error.code":      "widget.out_of_stock",
		"error.kind":      "conflict",
		"error.message":   "insufficient stock for A-1",
		"error.operation": "http.request",
		"request_id":      "req-123",
		"trace_id":        traceID,
		"span_id":         spanID,
		"principal":       "user-42",
		"method":          http.MethodGet,
		"path":            "/stock",
	}
	for key, value := range want {
		if got := record[key]; got != value {
			t.Errorf("%s = %v, want %q", key, got, value)
		}
	}

	if record["status"] != float64(http.StatusConflict) || record["error.retryable"] != false {
		t.Errorf("status/retryable = %v/%v", record["status"], record["error.retryable"])
	}

	attrs, ok := record["error.attrs"].(map[string]any)
	if !ok || attrs["sku"] != "A-1" {
		t.Errorf("error.attrs = %#v, want sku=A-1", record["error.attrs"])
	}

	if !strings.Contains(fmt.Sprint(record["error.cause"]), "hunter2") {
		t.Errorf("error.cause = %v, want local cause", record["error.cause"])
	}

	if _, ok := record["error.stack"]; ok {
		t.Errorf("returned error unexpectedly logged error.stack: %v", record["error.stack"])
	}
}

func assertWebSpanAndMetric(t *testing.T, recorder *tracetest.SpanRecorder, reader *sdkmetric.ManualReader) {
	t.Helper()

	ended := recorder.Ended()
	if len(ended) != 1 {
		t.Fatalf("ended spans = %d, want 1", len(ended))
	}

	spanAttrs := webAttrMap(ended[0].Attributes())
	if spanAttrs["error.code"] != "widget.out_of_stock" || spanAttrs["error.kind"] != "conflict" ||
		spanAttrs["error.operation"] != "http.request" || spanAttrs["error.retryable"] != "false" {
		t.Errorf("span attrs = %v", spanAttrs)
	}

	assertWebNoLeak(t, "span attributes", spanAttrs)

	if ended[0].Status().Code == codes.Error {
		t.Errorf("4xx warn report marked span as failed")
	}

	points := webErrorMetricPoints(t, reader)
	if len(points) != 1 || points[0].Value != 1 {
		t.Fatalf("metric points = %+v, want one point value 1", points)
	}

	labels := webAttrMap(points[0].Attributes.ToSlice())
	if labels["code"] != "widget.out_of_stock" || labels["kind"] != "conflict" ||
		labels["operation"] != "http.request" || len(labels) != 3 {
		t.Errorf("metric labels = %v", labels)
	}

	assertWebNoLeak(t, "metric labels", labels)
}

func TestServer_defaultReporterReportsOnceToLogTelemetryAndSpan(t *testing.T) {
	logs := captureWebJSONLog(t)
	reader := setupWebMeterReader(t)

	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder), sdktrace.WithSampler(sdktrace.AlwaysSample()))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })

	spanCtx, span := provider.Tracer("hex/web_test").Start(context.Background(), "GET /stock")
	spanCtx = hexlog.WithPrincipal(spanCtx, "user-42")

	err := errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}").
		With("sku", "A-1").
		WithFields(errors.FieldError{Field: "sku", Code: "min", Message: "too few"}).
		WithDetail("warehouse", "west").
		WithInternal("secret_token", "token-123").
		Wrap(fmt.Errorf("database password is hunter2"))

	srv := web.New(web.Options{DisableLogger: true})
	srv.Echo().GET("/stock", func(c *echo.Context) error {
		req := c.Request()
		c.SetRequest(req.WithContext(spanCtx))

		return err
	})

	rec := errorRequest(srv, http.MethodGet, "/stock", map[string]string{echo.HeaderXRequestID: "req-123"})
	span.End()

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", rec.Code, rec.Body.String())
	}

	body := rec.Body.String()
	for _, leak := range []string{"hunter2", "token-123", "secret_token", "database password", "goroutine", "stack"} {
		if strings.Contains(body, leak) {
			t.Errorf("problem body leaked %q: %s", leak, body)
		}
	}

	record := webLogRecord(t, logs)
	assertWebFailureLog(t, record, span.SpanContext().TraceID().String(), span.SpanContext().SpanID().String())
	assertWebSpanAndMetric(t, recorder, reader)
}

func TestServer_defaultReporterReportsPanicOnceWithLocalDiagnostics(t *testing.T) {
	logs := captureWebJSONLog(t)
	reader := setupWebMeterReader(t)

	srv := web.New(web.Options{DisableLogger: true, DisableRequestID: true})
	srv.Echo().GET("/panic", func(*echo.Context) error {
		panic("secret kaboom")
	})

	rec := errorRequest(srv, http.MethodGet, "/panic", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}

	body := rec.Body.String()
	for _, leak := range []string{"secret kaboom", "goroutine", "panic recovered", "stack"} {
		if strings.Contains(body, leak) {
			t.Errorf("panic body leaked %q: %s", leak, body)
		}
	}

	record := webLogRecord(t, logs)
	if record["level"] != "ERROR" || record["msg"] != "http error" {
		t.Errorf("level/msg = %v/%v, want ERROR/http error", record["level"], record["msg"])
	}

	if record["error.code"] != "internal" || record["error.kind"] != "internal" ||
		record["error.message"] != errors.DefaultInternalMessage || record["error.retryable"] != false {
		t.Errorf("panic error fields = %v/%v/%v/%v", record["error.code"], record["error.kind"], record["error.message"], record["error.retryable"])
	}

	if record["error.recovered"] != true {
		t.Errorf("error.recovered = %v, want true", record["error.recovered"])
	}

	if !strings.Contains(fmt.Sprint(record["error.cause"]), "secret kaboom") ||
		!strings.Contains(fmt.Sprint(record["error.stack"]), "goroutine") {
		t.Errorf("panic local diagnostics missing: cause=%v stack=%v", record["error.cause"], record["error.stack"])
	}

	points := webErrorMetricPoints(t, reader)
	if len(points) != 1 || points[0].Value != 1 {
		t.Fatalf("metric points = %+v, want one point value 1", points)
	}
}

func TestServer_customReporterDelegatingToDefaultDoesNotDuplicate(t *testing.T) {
	logs := captureWebJSONLog(t)
	reader := setupWebMeterReader(t)

	var customCalls int

	srv := web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		ErrorReporter: func(report web.ErrorReport) {
			customCalls++

			web.DefaultErrorReporter(report)
		},
	})
	srv.Echo().GET("/stock", func(*echo.Context) error {
		return errors.Conflict("widget.out_of_stock", "insufficient stock")
	})

	rec := errorRequest(srv, http.MethodGet, "/stock", nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", rec.Code)
	}

	if customCalls != 1 {
		t.Errorf("custom reporter calls = %d, want 1", customCalls)
	}

	record := webLogRecord(t, logs)
	if record["error.code"] != "widget.out_of_stock" {
		t.Errorf("log record = %v, want one canonical error record", record)
	}

	points := webErrorMetricPoints(t, reader)
	if len(points) != 1 || points[0].Value != 1 {
		t.Fatalf("metric points = %+v, want one point value 1 (no duplicate reporting)", points)
	}
}
