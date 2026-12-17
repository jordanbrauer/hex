package modelmcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mcpclient "github.com/mark3labs/mcp-go/client"
	mcplib "github.com/mark3labs/mcp-go/mcp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/jordanbrauer/hex/errors"
	hexlog "github.com/jordanbrauer/hex/log"
	hexmcp "github.com/jordanbrauer/hex/mcp"
	modelmcp "github.com/jordanbrauer/hex/model/mcp"
)

func captureMCPJSONLog(t *testing.T) *bytes.Buffer {
	t.Helper()

	var buf bytes.Buffer

	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))

	t.Cleanup(func() { slog.SetDefault(previous) })

	return &buf
}

func setupMCPMeterReader(t *testing.T) *sdkmetric.ManualReader {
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

func mcpMetricPoints(t *testing.T, reader *sdkmetric.ManualReader) []metricdata.DataPoint[int64] {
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

func decodeMCPLogRecord(t *testing.T, buf *bytes.Buffer) map[string]any {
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

func mcpAttrMap(attrs []attribute.KeyValue) map[string]string {
	out := make(map[string]string, len(attrs))
	for _, attr := range attrs {
		out[string(attr.Key)] = attr.Value.String()
	}

	return out
}

func assertMCPNoLeak(t *testing.T, where string, attrs map[string]string) {
	t.Helper()

	for key, value := range attrs {
		for _, leaked := range []string{"hunter2", "secret_token", "reservation failed", "A-1", "user-42"} {
			if strings.Contains(key, leaked) || strings.Contains(value, leaked) {
				t.Errorf("%s leaked %q in %s=%q", where, leaked, key, value)
			}
		}
	}
}

func connectObserved(t *testing.T, srv *hexmcp.Server, provider *sdktrace.TracerProvider) *mcpclient.Client {
	t.Helper()

	handler := srv.Handler()
	httpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, span := provider.Tracer("hex/model/mcp_test").Start(
			hexlog.WithPrincipal(r.Context(), "user-42"),
			"mcp-request",
		)
		defer span.End()

		handler.ServeHTTP(w, r.WithContext(ctx))
	}))
	t.Cleanup(httpSrv.Close)

	c, err := mcpclient.NewStreamableHttpClient(httpSrv.URL)
	if err != nil {
		t.Fatalf("client: %v", err)
	}

	t.Cleanup(func() { _ = c.Close() })

	initReq := mcplib.InitializeRequest{}
	initReq.Params.ProtocolVersion = mcplib.LATEST_PROTOCOL_VERSION
	initReq.Params.ClientInfo = mcplib.Implementation{Name: "test", Version: "0"}

	if _, err := c.Initialize(context.Background(), initReq); err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	return c
}

func assertMCPResultClean(t *testing.T, raw string) {
	t.Helper()

	for _, leak := range []string{"hunter2", "secret_token", "reservation failed", "cause", "stack"} {
		if strings.Contains(raw, leak) {
			t.Errorf("tool error leaked %q: %s", leak, raw)
		}
	}
}

func findMCPErrorSpan(recorder *tracetest.SpanRecorder, code string) sdktrace.ReadOnlySpan {
	for _, span := range recorder.Ended() {
		for _, attr := range span.Attributes() {
			if string(attr.Key) == "error.code" && attr.Value.String() == code {
				return span
			}
		}
	}

	return nil
}

func assertMCPLogRecord(t *testing.T, record map[string]any, errorSpan sdktrace.ReadOnlySpan) {
	t.Helper()

	if record["level"] != "ERROR" || record["msg"] != "model/mcp: tool error" {
		t.Errorf("level/msg = %v/%v, want ERROR/model/mcp: tool error", record["level"], record["msg"])
	}

	want := map[string]string{
		"error.code":      "widget.out_of_stock",
		"error.kind":      "conflict",
		"error.message":   "model Widget action reserve: insufficient stock for A-1",
		"error.operation": "mcp.tool",
		"error.model":     "Widget",
		"error.action":    "reserve",
		"mcp.tool":        "widget_reserve",
		"principal":       "user-42",
	}
	for key, value := range want {
		if got := record[key]; got != value {
			t.Errorf("%s = %v, want %q", key, got, value)
		}
	}

	if record["error.retryable"] != true {
		t.Errorf("error.retryable = %v, want true", record["error.retryable"])
	}

	attrs, ok := record["error.attrs"].(map[string]any)
	if !ok || attrs["sku"] != "A-1" {
		t.Errorf("error.attrs = %#v, want sku=A-1", record["error.attrs"])
	}

	if !strings.Contains(fmt.Sprint(record["error.cause"]), "reservation failed") {
		t.Errorf("local diagnostics missing cause: cause=%v stack=%v", record["error.cause"], record["error.stack"])
	}

	if record["trace_id"] != errorSpan.SpanContext().TraceID().String() ||
		record["span_id"] != errorSpan.SpanContext().SpanID().String() {
		t.Errorf("log correlation = %v/%v, want span trace/span", record["trace_id"], record["span_id"])
	}
}

func assertMCPSpan(t *testing.T, errorSpan sdktrace.ReadOnlySpan) {
	t.Helper()

	spanAttrs := mcpAttrMap(errorSpan.Attributes())
	for key, value := range map[string]string{
		"error.code":      "widget.out_of_stock",
		"error.kind":      "conflict",
		"error.retryable": "true",
		"error.operation": "mcp.tool",
		"error.model":     "Widget",
		"error.action":    "reserve",
	} {
		if got := spanAttrs[key]; got != value {
			t.Errorf("span %s = %q, want %q", key, got, value)
		}
	}

	assertMCPNoLeak(t, "span attributes", spanAttrs)

	if len(errorSpan.Events()) != 1 || errorSpan.Events()[0].Name != "error" {
		t.Errorf("span events = %+v, want one error event", errorSpan.Events())
	}

	assertMCPNoLeak(t, "span event attributes", mcpAttrMap(errorSpan.Events()[0].Attributes))

	if errorSpan.Status().Code != codes.Error {
		t.Errorf("span status = %v, want Error", errorSpan.Status().Code)
	}
}

func assertMCPMetric(t *testing.T, reader *sdkmetric.ManualReader) {
	t.Helper()

	points := mcpMetricPoints(t, reader)
	if len(points) != 1 || points[0].Value != 1 {
		t.Fatalf("metric points = %+v, want one point value 1", points)
	}

	labels := mcpAttrMap(points[0].Attributes.ToSlice())
	for key, value := range map[string]string{
		"code":      "widget.out_of_stock",
		"kind":      "conflict",
		"operation": "mcp.tool",
		"model":     "Widget",
		"action":    "reserve",
	} {
		if got := labels[key]; got != value {
			t.Errorf("metric %s = %q, want %q", key, got, value)
		}
	}

	if len(labels) != 5 {
		t.Errorf("metric labels = %v, want exactly five bounded labels", labels)
	}

	assertMCPNoLeak(t, "metric labels", labels)
}

func TestAdapter_failureReportsOnceToLogTelemetryAndSpan(t *testing.T) {
	logs := captureMCPJSONLog(t)
	reader := setupMCPMeterReader(t)

	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder), sdktrace.WithSampler(sdktrace.AlwaysSample()))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })

	catalog := newWidgetCatalog(t, newWidgetRepo(), structuredErrorOption())
	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{})
	client := connectObserved(t, srv, provider)

	res := callTool(t, client, "widget_reserve", fixtureArgs(t, "publish_arguments.json"))
	assertMCPResultClean(t, resultText(t, res))

	errorSpan := findMCPErrorSpan(recorder, "widget.out_of_stock")
	if errorSpan == nil {
		t.Fatalf("no error span recorded; ended spans = %d", len(recorder.Ended()))
	}

	record := decodeMCPLogRecord(t, logs)
	assertMCPLogRecord(t, record, errorSpan)
	assertMCPSpan(t, errorSpan)
	assertMCPMetric(t, reader)
}

func TestAdapter_panicReportsOnceWithLocalStack(t *testing.T) {
	logs := captureMCPJSONLog(t)
	reader := setupMCPMeterReader(t)

	catalog := newWidgetCatalog(t, newWidgetRepo(), panicOption())
	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{})
	client := connect(t, srv)

	res := callTool(t, client, "widget_panic", nil)
	raw := resultText(t, res)
	for _, leak := range []string{"boom with secret hunter2", "goroutine", "stack"} {
		if strings.Contains(raw, leak) {
			t.Errorf("panic tool result leaked %q: %s", leak, raw)
		}
	}

	record := decodeMCPLogRecord(t, logs)
	if record["msg"] != "model/mcp: tool panic" || record["error.recovered"] != true {
		t.Errorf("panic log = %v/%v, want tool panic with recovered marker", record["msg"], record["error.recovered"])
	}

	if record["error.code"] != "internal" || record["error.message"] != errors.DefaultInternalMessage {
		t.Errorf("panic error fields = %v/%v", record["error.code"], record["error.message"])
	}

	if !strings.Contains(fmt.Sprint(record["error.cause"]), "boom with secret hunter2") ||
		!strings.Contains(fmt.Sprint(record["error.stack"]), "goroutine") {
		t.Errorf("panic local diagnostics missing: cause=%v stack=%v", record["error.cause"], record["error.stack"])
	}

	points := mcpMetricPoints(t, reader)
	if len(points) != 1 || points[0].Value != 1 {
		t.Fatalf("metric points = %+v, want one point value 1", points)
	}

	labels := mcpAttrMap(points[0].Attributes.ToSlice())
	if labels["code"] != "internal" || labels["kind"] != "internal" || labels["model"] != "Widget" || labels["action"] != "panic" {
		t.Errorf("panic metric labels = %v", labels)
	}
}

func TestAdapter_customErrorReporterReplacesDefaultOnce(t *testing.T) {
	logs := captureMCPJSONLog(t)

	var (
		calls    int
		captured hexlog.ErrorReport
	)

	catalog := newWidgetCatalog(t, newWidgetRepo(), structuredErrorOption())
	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{
		ErrorReporter: func(_ context.Context, report hexlog.ErrorReport) {
			calls++
			captured = report
		},
	})
	client := connect(t, srv)

	callTool(t, client, "widget_reserve", fixtureArgs(t, "publish_arguments.json"))

	if calls != 1 {
		t.Fatalf("custom reporter calls = %d, want 1", calls)
	}

	if captured.Operation != "mcp.tool" || captured.Model != "Widget" || captured.Action != "reserve" ||
		captured.Envelope.Code != "widget.out_of_stock" {
		t.Errorf("captured report = %+v", captured)
	}

	if strings.TrimSpace(logs.String()) != "" {
		t.Errorf("custom reporter still emitted default logs: %s", logs.String())
	}
}
