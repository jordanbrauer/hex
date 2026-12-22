package provider_test

import (
	"context"
	"embed"
	"io/fs"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex"
	hexbuild "github.com/jordanbrauer/hex/build"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/hextest"
	"github.com/jordanbrauer/hex/telemetry"
	"github.com/jordanbrauer/hex/telemetry/provider"
)

//go:embed testdata
var testdataFS embed.FS

func scenarioFS(t *testing.T, dir string) fs.FS {
	t.Helper()

	sub, err := fs.Sub(testdataFS, "testdata/"+dir)
	if err != nil {
		t.Fatalf("fs.Sub(testdata/%s): %v", dir, err)
	}

	return sub
}

func resourceAttrs(tp *telemetry.Provider) map[string]string {
	attrs := map[string]string{}
	for _, kv := range tp.Resource().Attributes() {
		attrs[string(kv.Key)] = kv.Value.AsString()
	}

	return attrs
}

func TestConfigs_exposeEmbeddedTelemetryDefaults(t *testing.T) {
	configs := provider.Configs()

	for _, name := range []string{"telemetry.toml", "telemetry.cue"} {
		data, err := fs.ReadFile(configs, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}

		if len(data) == 0 {
			t.Errorf("%s is empty", name)
		}
	}
}

func TestProvider_bootWiresConfigIntoResource(t *testing.T) {
	app := hextest.NewApp(t,
		&configprovider.Provider{
			Sources: []fs.FS{provider.Configs(), scenarioFS(t, "configured")},
		},
		&provider.Provider{
			AdditionalAttrs: map[string]string{"team": "platform"},
		},
	)

	tp, err := container.Make[*telemetry.Provider](app, "telemetry")
	if err != nil {
		t.Fatalf("Make(telemetry): %v", err)
	}

	attrs := resourceAttrs(tp)

	if attrs["service.name"] != "orders-api" {
		t.Errorf("service.name = %q, want orders-api", attrs["service.name"])
	}

	if attrs["service.version"] != "1.2.3" {
		t.Errorf("service.version = %q, want 1.2.3", attrs["service.version"])
	}

	if attrs["deployment.environment"] != "staging" {
		t.Errorf("deployment.environment = %q, want staging", attrs["deployment.environment"])
	}

	if attrs["team"] != "platform" {
		t.Errorf("team = %q, want platform", attrs["team"])
	}
}

func TestProvider_usesCustomNamespaceBindingAndServiceNameOverride(t *testing.T) {
	app := hextest.NewApp(t,
		&configprovider.Provider{
			Sources: []fs.FS{provider.Configs(), scenarioFS(t, "namespaced")},
		},
		&provider.Provider{
			Namespace:   "obs",
			Binding:     "otel",
			ServiceName: "override-service",
		},
	)

	tp, err := container.Make[*telemetry.Provider](app, "otel")
	if err != nil {
		t.Fatalf("Make(otel): %v", err)
	}

	attrs := resourceAttrs(tp)

	if attrs["service.name"] != "override-service" {
		t.Errorf("service.name = %q, want override-service", attrs["service.name"])
	}

	if attrs["service.version"] != "9.9.9" {
		t.Errorf("service.version = %q, want 9.9.9", attrs["service.version"])
	}

	if attrs["deployment.environment"] != "production" {
		t.Errorf("deployment.environment = %q, want production", attrs["deployment.environment"])
	}

	if app.Container().Has("telemetry") {
		t.Error(`Boot also bound default "telemetry"`)
	}
}

func TestProvider_bootDefaultsVersionToBuildVersion(t *testing.T) {
	app := hextest.NewApp(t,
		&configprovider.Provider{
			Sources: []fs.FS{provider.Configs(), scenarioFS(t, "minimal")},
		},
		&provider.Provider{},
	)

	tp, err := container.Make[*telemetry.Provider](app, "telemetry")
	if err != nil {
		t.Fatalf("Make(telemetry): %v", err)
	}

	attrs := resourceAttrs(tp)

	if attrs["service.name"] != "minimal" {
		t.Errorf("service.name = %q, want minimal", attrs["service.name"])
	}

	if attrs["service.version"] != hexbuild.Version() {
		t.Errorf("service.version = %q, want build version %q", attrs["service.version"], hexbuild.Version())
	}

	if got, ok := attrs["deployment.environment"]; ok {
		t.Errorf("deployment.environment = %q, want absent when unset", got)
	}
}

func TestProvider_bootRequiresConfigBinding(t *testing.T) {
	kernel := hex.New()

	if err := kernel.Register(&provider.Provider{ServiceName: "svc"}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	err := kernel.Bootstrap(context.Background())
	if err == nil || !strings.Contains(err.Error(), "resolve config") {
		t.Fatalf("Bootstrap without config = %v, want resolve-config error", err)
	}
}

func TestProvider_bootRequiresServiceName(t *testing.T) {
	kernel := hex.New()

	err := kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{provider.Configs()}},
		&provider.Provider{},
	)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	err = kernel.Bootstrap(context.Background())
	if err == nil || !strings.Contains(err.Error(), "ServiceName is required") {
		t.Fatalf("Bootstrap without service_name = %v, want ServiceName-required error", err)
	}
}

func TestProvider_shutdownBeforeBootIsNoOp(t *testing.T) {
	p := &provider.Provider{}

	if err := p.Shutdown(context.Background(), hex.New()); err != nil {
		t.Errorf("Shutdown error = %v", err)
	}
}

func TestProvider_shutdownFlushesBootedProvider(t *testing.T) {
	kernel := hex.New()

	err := kernel.Register(
		&configprovider.Provider{
			Sources: []fs.FS{provider.Configs(), scenarioFS(t, "configured")},
		},
		&provider.Provider{},
	)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	p, err := container.Make[*telemetry.Provider](kernel, "telemetry")
	if err != nil {
		t.Fatalf("Make(telemetry): %v", err)
	}

	if p.Resource() == nil {
		t.Fatal("Resource() returned nil")
	}

	if err := p.Shutdown(context.Background()); err != nil {
		t.Errorf("Shutdown error = %v", err)
	}
}
