package lua_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/jordanbrauer/hex/errors"
	hexlog "github.com/jordanbrauer/hex/log"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/repl"
	repllua "github.com/jordanbrauer/hex/repl/lua"
)

func captureREPLJSONLog(t *testing.T) *bytes.Buffer {
	t.Helper()

	previousLevel := hexlog.GetLevel()
	hexlog.Init(hexlog.WithLevel(hexlog.InfoLevel))
	t.Cleanup(func() {
		hexlog.Init(hexlog.WithLevel(previousLevel))
		hexlog.SetOutput(os.Stderr)
	})

	var buf bytes.Buffer

	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))

	t.Cleanup(func() { slog.SetDefault(previous) })

	return &buf
}

func setupREPLMeterReader(t *testing.T) *sdkmetric.ManualReader {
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

func replMetricPoints(t *testing.T, reader *sdkmetric.ManualReader) []metricdata.DataPoint[int64] {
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

func decodeREPLLogRecord(t *testing.T, buf *bytes.Buffer) map[string]any {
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

func TestAdapter_evaluationFailureReportsCanonicalFieldsOnce(t *testing.T) {
	logs := captureREPLJSONLog(t)
	reader := setupREPLMeterReader(t)

	adapter, env := newTestAdapter(t, repllua.AdapterOptions{})

	probe := hexlua.NewModule("probe").Func("fail", func(*hexlua.Call) (hexlua.Value, error) {
		return nil, errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}").
			With("sku", "A-1").
			WithFields(errors.FieldError{Field: "sku", Code: "min", Message: "too few"}).
			WithDetail("warehouse", "west").
			WithInternal("secret_token", "token-123").
			Wrap(fmt.Errorf("database password is hunter2"))
	})
	if err := probe.Install(env); err != nil {
		t.Fatalf("Install probe: %v", err)
	}

	result := adapter.Evaluate("lua", `local probe = require("probe"); local value, err = probe.fail(); if err ~= nil then error(err) end`)
	if result.Error == nil || result.Err == "" {
		t.Fatalf("Evaluate result = %+v, want structured error", result)
	}

	for _, leak := range []string{"token-123", "secret_token", "hunter2", "database password", "stack traceback"} {
		if strings.Contains(result.Err, leak) || strings.Contains(result.Output, leak) {
			t.Errorf("REPL transcript leaked %q: err=%q output=%q", leak, result.Err, result.Output)
		}
	}

	record := decodeREPLLogRecord(t, logs)
	if record["level"] != "ERROR" || record["msg"] != "repl/lua: evaluation failed" {
		t.Errorf("level/msg = %v/%v, want ERROR/repl/lua: evaluation failed", record["level"], record["msg"])
	}

	want := map[string]string{
		"error.code":      "widget.out_of_stock",
		"error.kind":      "conflict",
		"error.message":   "insufficient stock for A-1",
		"error.operation": "repl.evaluate",
	}
	for key, value := range want {
		if got := record[key]; got != value {
			t.Errorf("%s = %v, want %q", key, got, value)
		}
	}

	if record["error.retryable"] != false {
		t.Errorf("error.retryable = %v, want false", record["error.retryable"])
	}

	attrs, ok := record["error.attrs"].(map[string]any)
	if !ok || attrs["sku"] != "A-1" {
		t.Errorf("error.attrs = %#v, want sku=A-1", record["error.attrs"])
	}

	if _, leaked := attrs["secret_token"]; leaked {
		t.Errorf("error.attrs leaked secret_token: %#v", attrs)
	}

	if details, ok := record["error.details"].(map[string]any); !ok || details["warehouse"] != "west" {
		t.Errorf("error.details = %#v, want warehouse=west", record["error.details"])
	}

	if !strings.Contains(fmt.Sprint(record["error.stack"]), "stack traceback") {
		t.Errorf("error.stack = %v, want local traceback", record["error.stack"])
	}

	assertREPLMetricLabels(t, reader)
}

func assertREPLMetricLabels(t *testing.T, reader *sdkmetric.ManualReader) {
	t.Helper()

	points := replMetricPoints(t, reader)
	if len(points) != 1 || points[0].Value != 1 {
		t.Fatalf("metric points = %+v, want one point value 1", points)
	}

	labels := map[string]string{}
	for _, attr := range points[0].Attributes.ToSlice() {
		labels[string(attr.Key)] = attr.Value.String()
	}

	if labels["code"] != "widget.out_of_stock" || labels["kind"] != "conflict" ||
		labels["operation"] != "repl.evaluate" || len(labels) != 3 {
		t.Errorf("metric labels = %v", labels)
	}
}

func TestCallbacks_reportCanonicalLogFieldsOnce(t *testing.T) {
	logs := captureREPLJSONLog(t)

	f := newUIFixture(t)

	err := f.env.ExecString(`
		local repl = require("repl")

		repl.command("badcmd", "Fails", function(ctx, args)
			return nil, {
				code = "widget.out_of_stock",
				kind = "conflict",
				message = "insufficient stock for A-1",
				visibility = "public",
				retryable = false,
				attrs = { sku = "A-1" },
			}
		end)
	`, "reporting_hooks.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	result := f.commands.Execute(repl.CommandContext{AppName: "shop", Mode: "lua"}, ":badcmd")
	if result.Error == nil {
		t.Fatalf("command result = %+v, want structured error", result)
	}

	if strings.Contains(result.Err+result.Output, "stack traceback") {
		t.Errorf("callback transcript leaked traceback: %q", result.Err)
	}

	record := decodeREPLLogRecord(t, logs)
	if record["msg"] != "repl/lua: callback failed" || record["error.operation"] != "repl.callback" {
		t.Errorf("log msg/operation = %v/%v", record["msg"], record["error.operation"])
	}

	if record["error.code"] != "widget.out_of_stock" || record["error.kind"] != "conflict" {
		t.Errorf("log error = %v/%v", record["error.code"], record["error.kind"])
	}

	if !strings.Contains(fmt.Sprint(record["source"]), "badcmd") {
		t.Errorf("source attr = %v, want command source", record["source"])
	}

	if !strings.Contains(fmt.Sprint(record["error.cause"]), "insufficient stock for A-1") {
		t.Errorf("error.cause = %v, want local error detail", record["error.cause"])
	}
}
