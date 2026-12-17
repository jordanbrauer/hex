package lua_test

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	bddlua "github.com/jordanbrauer/hex/bdd/lua"
	hexlog "github.com/jordanbrauer/hex/log"
)

//go:embed testdata/reporting
var reportingFS embed.FS

func TestStep_failureReportsCanonicalLogFieldsOnce(t *testing.T) {
	if os.Getenv("BDD_LUA_HELPER") == "reporting-default" {
		sub, err := fs.Sub(reportingFS, "testdata/reporting")
		if err != nil {
			t.Fatal(err)
		}

		reader := setupBDDMeter(t)

		suites, err := bddlua.LoadFS(t, sub)
		if err != nil {
			t.Fatalf("LoadFS: %v", err)
		}

		for _, suite := range suites {
			suite.Run()
		}

		printBDDMetric(t, reader)

		return
	}

	out, err := runHelperTest(t, "TestStep_failureReportsCanonicalLogFieldsOnce", "reporting-default")
	if err == nil {
		t.Fatalf("helper test unexpectedly passed:\n%s", out)
	}

	text := string(out)

	if got := strings.Count(text, "bdd/lua: step failed"); got != 1 {
		t.Errorf("canonical step report logged %d times, want 1:\n%s", got, text)
	}

	for _, want := range []string{
		"bdd/lua: step failed",
		"error.code=widget.out_of_stock",
		"error.kind=conflict",
		"error.message=insufficient stock for A-1",
		"error.operation=bdd.step",
		"bdd.step=^the record is reserved$",
		"stack traceback",
		"fields: sku(min): must order at least one",
		"attrs: available=1 requested=3 sku=A-1",
		"METRIC code=widget.out_of_stock kind=conflict operation=bdd.step value=1",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("failure output missing %q:\n%s", want, text)
		}
	}
}

func setupBDDMeter(t *testing.T) *sdkmetric.ManualReader {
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

func printBDDMetric(t *testing.T, reader *sdkmetric.ManualReader) {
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

			for _, point := range sum.DataPoints {
				labels := map[string]string{}
				for _, attr := range point.Attributes.ToSlice() {
					labels[string(attr.Key)] = attr.Value.String()
				}

				fmt.Printf("METRIC code=%s kind=%s operation=%s value=%d\n",
					labels["code"], labels["kind"], labels["operation"], point.Value)
			}
		}
	}
}

func TestStep_customReporterReplacesDefaultOnce(t *testing.T) {
	if os.Getenv("BDD_LUA_HELPER") == "reporting-custom" {
		sub, err := fs.Sub(reportingFS, "testdata/reporting")
		if err != nil {
			t.Fatal(err)
		}

		var calls int

		suites, err := bddlua.LoadFS(t, sub, bddlua.WithErrorReporter(func(_ context.Context, report hexlog.ErrorReport) {
			calls++

			fmt.Printf("CUSTOM_REPORT code=%s kind=%s operation=%s message=%s stack=%t cause=%t\n",
				report.Envelope.Code,
				report.Envelope.Kind,
				report.Operation,
				report.Envelope.Message,
				len(report.Stack) > 0,
				report.Cause != nil,
			)
		}))
		if err != nil {
			t.Fatalf("LoadFS: %v", err)
		}

		for _, suite := range suites {
			suite.Run()
		}

		fmt.Printf("CUSTOM_REPORT_COUNT=%d\n", calls)

		return
	}

	out, err := runHelperTest(t, "TestStep_customReporterReplacesDefaultOnce", "reporting-custom")
	if err == nil {
		t.Fatalf("helper test unexpectedly passed:\n%s", out)
	}

	text := string(out)

	if got := strings.Count(text, "CUSTOM_REPORT code="); got != 1 {
		t.Errorf("custom reporter called %d times, want 1:\n%s", got, text)
	}

	if !strings.Contains(text, "CUSTOM_REPORT code=widget.out_of_stock kind=conflict operation=bdd.step message=insufficient stock for A-1 stack=true cause=true") {
		t.Errorf("custom report fields missing:\n%s", text)
	}

	if strings.Contains(text, "bdd/lua: step failed") {
		t.Errorf("custom reporter still emitted default log:\n%s", text)
	}
}
