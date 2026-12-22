package provider_test

import (
	"context"
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/featureflag"
	"github.com/jordanbrauer/hex/featureflag/provider"
)

//go:embed testdata
var testdataFS embed.FS

func fixtureFS(t *testing.T) fs.FS {
	t.Helper()

	sub, err := fs.Sub(testdataFS, "testdata")
	if err != nil {
		t.Fatalf("fs.Sub(testdata): %v", err)
	}

	return sub
}

func resetDefault(t *testing.T) {
	t.Helper()

	featureflag.SetDefault(nil)
	t.Cleanup(func() { featureflag.SetDefault(nil) })
}

func boot(t *testing.T, p *provider.Provider) *hex.App {
	t.Helper()

	kernel := hex.New()

	if err := kernel.Register(p); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	return kernel
}

func TestProvider_registerDoesNotBindOrBuildClient(t *testing.T) {
	resetDefault(t)

	kernel := hex.New()
	p := &provider.Provider{FS: fixtureFS(t), File: "flags.yaml"}

	if err := p.Register(kernel); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if kernel.Container().Has("flags") {
		t.Fatal(`Register bound "flags"; Boot owns client construction`)
	}
}

func TestProvider_bootBindsClientFromFSAndInstallsDefault(t *testing.T) {
	resetDefault(t)

	p := &provider.Provider{
		FS:      fixtureFS(t),
		File:    "flags.yaml",
		Options: featureflag.Options{FileFormat: "yaml"},
	}
	kernel := boot(t, p)

	client, err := container.Make[*featureflag.Client](kernel, "flags")
	if err != nil {
		t.Fatalf("Make(flags): %v", err)
	}

	if featureflag.Default() != client {
		t.Errorf("featureflag.Default() did not receive the bound client")
	}

	got, err := client.BoolVariation("new-checkout", featureflag.NewContext("u1"), true)
	if err != nil {
		t.Fatalf("BoolVariation: %v", err)
	}

	if got {
		t.Errorf("new-checkout for non-beta user = true, want false")
	}
}

func TestProvider_bootBindsClientFromPathWithCustomBinding(t *testing.T) {
	resetDefault(t)

	data, err := fs.ReadFile(testdataFS, "testdata/flags.yaml")
	if err != nil {
		t.Fatalf("read flags fixture: %v", err)
	}

	path := filepath.Join(t.TempDir(), "flags.yaml")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write temp flags: %v", err)
	}

	kernel := boot(t, &provider.Provider{
		Binding: "flags.path",
		Path:    path,
		Options: featureflag.Options{FileFormat: "yaml"},
	})

	client, err := container.Make[*featureflag.Client](kernel, "flags.path")
	if err != nil {
		t.Fatalf("Make(flags.path): %v", err)
	}

	if featureflag.Default() != client {
		t.Errorf("featureflag.Default() did not receive the path client")
	}

	if kernel.Container().Has("flags") {
		t.Error(`Boot also bound default "flags"`)
	}
}

func TestProvider_skipDefaultLeavesDefaultUnset(t *testing.T) {
	resetDefault(t)

	kernel := boot(t, &provider.Provider{
		Binding:     "flags.local",
		FS:          fixtureFS(t),
		File:        "flags.yaml",
		Options:     featureflag.Options{FileFormat: "yaml"},
		SkipDefault: true,
	})

	if featureflag.Default() != nil {
		t.Error("featureflag.Default() was set despite SkipDefault")
	}

	if _, err := container.Make[*featureflag.Client](kernel, "flags.local"); err != nil {
		t.Fatalf("Make(flags.local): %v", err)
	}
}

func TestProvider_bootRequiresFlagSource(t *testing.T) {
	kernel := hex.New()

	if err := kernel.Register(&provider.Provider{}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	err := kernel.Bootstrap(context.Background())
	if err == nil || !strings.Contains(err.Error(), "no flag source configured") {
		t.Fatalf("Bootstrap without source = %v, want no-source error", err)
	}
}

func TestProvider_bootFailsWhenEmbeddedFileMissing(t *testing.T) {
	kernel := hex.New()

	if err := kernel.Register(&provider.Provider{
		FS:   fixtureFS(t),
		File: "missing.yaml",
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err == nil {
		t.Fatal("Bootstrap with missing embedded file returned nil error")
	}
}

func TestProvider_shutdownBeforeBootIsNoOp(t *testing.T) {
	p := &provider.Provider{}

	if err := p.Shutdown(context.Background(), hex.New()); err != nil {
		t.Errorf("Shutdown error = %v", err)
	}
}

func TestProvider_shutdownClosesBootedClient(t *testing.T) {
	resetDefault(t)

	kernel := hex.New()
	p := &provider.Provider{
		FS:      fixtureFS(t),
		File:    "flags.yaml",
		Options: featureflag.Options{FileFormat: "yaml"},
	}

	if err := kernel.Register(p); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	if err := p.Shutdown(context.Background(), kernel); err != nil {
		t.Errorf("Shutdown error = %v", err)
	}
}
