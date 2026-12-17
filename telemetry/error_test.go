package telemetry_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/telemetry"
)

type modelScopedError struct {
	base *errors.Error
}

func (e *modelScopedError) Error() string  { return e.base.Error() }
func (e *modelScopedError) Unwrap() error  { return e.base }
func (e *modelScopedError) Model() string  { return "Widget" }
func (e *modelScopedError) Action() string { return "reserve" }

func setupMeterRecorder(t *testing.T) *sdkmetric.ManualReader {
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

func errorMetricPoints(t *testing.T, reader *sdkmetric.ManualReader) []metricdata.DataPoint[int64] {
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

func attributeMap(attrs []attribute.KeyValue) map[string]string {
	out := make(map[string]string, len(attrs))
	for _, attr := range attrs {
		out[string(attr.Key)] = attr.Value.String()
	}

	return out
}

func assertNoLeak(t *testing.T, where string, attrs map[string]string) {
	t.Helper()

	for key, value := range attrs {
		for _, leaked := range []string{"hunter2", "A-1", "req-123", "user-42", "warehouse", "secret"} {
			if strings.Contains(key, leaked) || strings.Contains(value, leaked) {
				t.Errorf("%s leaked %q in %s=%q", where, leaked, key, value)
			}
		}
	}

	for _, forbidden := range []string{
		telemetry.AttrErrorMessage,
		telemetry.AttrErrorFields,
		telemetry.AttrErrorAttrs,
		telemetry.AttrErrorDetails,
		telemetry.AttrErrorCause,
		telemetry.AttrErrorStack,
		telemetry.AttrRequestID,
		telemetry.AttrPrincipal,
		"request_id", "principal", "message", "cause", "stack",
	} {
		if _, ok := attrs[forbidden]; ok {
			t.Errorf("%s carries forbidden attribute %q", where, forbidden)
		}
	}
}

func TestNewErrorReport_projectsCanonicalFieldsAndCorrelation(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder), sdktrace.WithSampler(sdktrace.AlwaysSample()))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })

	ctx, span := provider.Tracer("hex/telemetry_test").Start(context.Background(), "reserve-widget")
	ctx = telemetry.WithPrincipal(ctx, "user-42")

	wrapped := &modelScopedError{base: errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}").
		With("sku", "A-1").
		WithFields(errors.FieldError{Field: "sku", Code: "min", Message: "too few"}).
		WithDetail("warehouse", "west").
		WithInternal("secret_token", "hunter2").
		Wrap(fmt.Errorf("reservation failed"))}

	report := telemetry.NewErrorReport(ctx, wrapped)
	span.End()

	if report.Error == nil || report.Error.Code() != "widget.out_of_stock" {
		t.Errorf("Error = %v", report.Error)
	}

	if report.Envelope.Code != "widget.out_of_stock" || report.Envelope.Kind != errors.KindConflict ||
		report.Envelope.Message != "insufficient stock for A-1" {
		t.Errorf("Envelope = %+v", report.Envelope)
	}

	if report.Envelope.Attrs["sku"] != "A-1" || report.Envelope.Details["warehouse"] != "west" {
		t.Errorf("Envelope attrs/details = %+v/%+v", report.Envelope.Attrs, report.Envelope.Details)
	}

	if len(report.Envelope.Fields) != 1 || report.Envelope.Fields[0].Field != "sku" {
		t.Errorf("Envelope fields = %+v", report.Envelope.Fields)
	}

	if report.Model != "Widget" || report.Action != "reserve" {
		t.Errorf("model/action = %q/%q, want Widget/reserve", report.Model, report.Action)
	}

	if report.Correlation.TraceID != span.SpanContext().TraceID().String() ||
		report.Correlation.SpanID != span.SpanContext().SpanID().String() ||
		report.Correlation.Principal != "user-42" {
		t.Errorf("Correlation = %+v", report.Correlation)
	}

	if report.Cause != wrapped {
		t.Errorf("Cause = %v, want original wrapped error", report.Cause)
	}

	if telemetry.PrincipalFromContext(context.Background()) != "" {
		t.Error("PrincipalFromContext(background) = non-empty")
	}
}

func TestRecordError_recordsBoundedSpanEventAndMetricLabels(t *testing.T) {
	reader := setupMeterRecorder(t)

	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder), sdktrace.WithSampler(sdktrace.AlwaysSample()))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })

	ctx, span := provider.Tracer("hex/telemetry_test").Start(context.Background(), "http-request")

	err := errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}").
		With("sku", "A-1").
		WithFields(errors.FieldError{Field: "sku", Code: "min", Message: "too few"}).
		WithDetail("warehouse", "west").
		WithInternal("secret_token", "hunter2").
		Wrap(fmt.Errorf("database password is hunter2"))

	report := telemetry.NewErrorReport(ctx, err)
	report.Operation = "http.request"
	report.Model = "Widget"
	report.Action = "reserve"
	report.Correlation.RequestID = "req-123"
	report.Correlation.Principal = "user-42"
	report.Cause = err
	report.Stack = []byte("goroutine 1 [running]: secret stack hunter2")

	telemetry.RecordError(ctx, report)
	span.End()

	ended := recorder.Ended()
	if len(ended) != 1 {
		t.Fatalf("ended spans = %d, want 1", len(ended))
	}

	recorded := ended[0]
	spanAttrs := attributeMap(recorded.Attributes())
	for key, want := range map[string]string{
		telemetry.AttrErrorCode:      "widget.out_of_stock",
		telemetry.AttrErrorKind:      "conflict",
		telemetry.AttrErrorRetryable: "false",
		telemetry.AttrErrorOperation: "http.request",
		telemetry.AttrErrorModel:     "Widget",
		telemetry.AttrErrorAction:    "reserve",
	} {
		if got := spanAttrs[key]; got != want {
			t.Errorf("span %s = %q, want %q", key, got, want)
		}
	}

	assertNoLeak(t, "span attributes", spanAttrs)

	if len(recorded.Events()) != 1 || recorded.Events()[0].Name != "error" {
		t.Fatalf("span events = %+v, want one error event", recorded.Events())
	}

	eventAttrs := attributeMap(recorded.Events()[0].Attributes)
	if eventAttrs[telemetry.AttrErrorCode] != "widget.out_of_stock" || eventAttrs[telemetry.AttrErrorKind] != "conflict" {
		t.Errorf("span event attrs = %v", eventAttrs)
	}

	assertNoLeak(t, "span event attributes", eventAttrs)

	if recorded.Status().Code != codes.Error {
		t.Errorf("span status = %v, want Error", recorded.Status().Code)
	}

	points := errorMetricPoints(t, reader)
	if len(points) != 1 || points[0].Value != 1 {
		t.Fatalf("metric points = %+v, want one point with value 1", points)
	}

	labels := attributeMap(points[0].Attributes.ToSlice())
	for key, want := range map[string]string{
		telemetry.MetricLabelCode:      "widget.out_of_stock",
		telemetry.MetricLabelKind:      "conflict",
		telemetry.MetricLabelOperation: "http.request",
		telemetry.MetricLabelModel:     "Widget",
		telemetry.MetricLabelAction:    "reserve",
	} {
		if got := labels[key]; got != want {
			t.Errorf("metric %s = %q, want %q", key, got, want)
		}
	}

	if len(labels) != 5 {
		t.Errorf("metric labels = %v, want exactly code/kind/operation/model/action", labels)
	}

	assertNoLeak(t, "metric labels", labels)
}

func TestRecordError_internalPlainErrorKeepsSecretsOutOfSpanAndMetrics(t *testing.T) {
	reader := setupMeterRecorder(t)

	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder), sdktrace.WithSampler(sdktrace.AlwaysSample()))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })

	ctx, span := provider.Tracer("hex/telemetry_test").Start(context.Background(), "boom")
	report := telemetry.NewErrorReport(ctx, fmt.Errorf("database password is hunter2"))
	report.Operation = "job.run"
	report.Correlation.RequestID = "req-123"
	report.Correlation.Principal = "user-42"
	report.Stack = []byte("goroutine 1: secret stack hunter2")

	telemetry.RecordError(ctx, report)
	span.End()

	ended := recorder.Ended()
	if len(ended) != 1 {
		t.Fatalf("ended spans = %d, want 1", len(ended))
	}

	spanAttrs := attributeMap(ended[0].Attributes())
	if spanAttrs[telemetry.AttrErrorCode] != "internal" || spanAttrs[telemetry.AttrErrorKind] != "internal" {
		t.Errorf("span attrs = %v", spanAttrs)
	}

	assertNoLeak(t, "span attributes", spanAttrs)

	points := errorMetricPoints(t, reader)
	if len(points) != 1 {
		t.Fatalf("metric points = %+v, want 1", points)
	}

	labels := attributeMap(points[0].Attributes.ToSlice())
	if labels[telemetry.MetricLabelCode] != "internal" || labels[telemetry.MetricLabelKind] != "internal" ||
		labels[telemetry.MetricLabelOperation] != "job.run" || len(labels) != 3 {
		t.Errorf("metric labels = %v", labels)
	}

	assertNoLeak(t, "metric labels", labels)
}

func TestRecordError_warnSeverityDoesNotFailSpan(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder), sdktrace.WithSampler(sdktrace.AlwaysSample()))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })

	ctx, span := provider.Tracer("hex/telemetry_test").Start(context.Background(), "missing")
	report := telemetry.NewErrorReport(ctx, errors.NotFound("widget.not_found", "missing"))
	report.Operation = "http.request"
	report.Severity = telemetry.SeverityWarn

	telemetry.RecordError(ctx, report)
	span.End()

	ended := recorder.Ended()
	if len(ended) != 1 {
		t.Fatalf("ended spans = %d, want 1", len(ended))
	}

	if ended[0].Status().Code == codes.Error {
		t.Error("warn severity marked the span as failed")
	}
}
