package provider_test

import (
	"context"
	"embed"
	"io/fs"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/disk"
	"github.com/jordanbrauer/hex/disk/local"
	diskprovider "github.com/jordanbrauer/hex/disk/provider"
)

//go:embed testdata
var testdataFS embed.FS

// boot assembles a hex.App with the config provider (loading the given
// testdata scenario as the sole source) followed by the disk provider,
// and runs Bootstrap. Boot errors are returned, not fatal, so failure
// scenarios can assert on them.
func boot(t *testing.T, scenario string, p *diskprovider.Provider) (*hex.App, error) {
	t.Helper()

	src, err := fs.Sub(testdataFS, "testdata/"+scenario)
	if err != nil {
		t.Fatalf("sub testdata/%s: %v", scenario, err)
	}

	kernel := hex.New()

	if err := kernel.Register(&provider.Provider{Sources: []fs.FS{src}}, p); err != nil {
		t.Fatalf("Register: %v", err)
	}

	return kernel, kernel.Bootstrap(context.Background())
}

func mustResolveDisk(t *testing.T, app *hex.App, binding string) disk.Disk {
	t.Helper()

	d, err := container.Make[disk.Disk](app, binding)
	if err != nil {
		t.Fatalf("Make(%q): %v", binding, err)
	}

	return d
}

func TestProvider_bindsEachConfiguredDiskAndTheDefaultAlias(t *testing.T) {
	app, err := boot(t, "ok", &diskprovider.Provider{})
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	uploads := mustResolveDisk(t, app, "disk.uploads")
	public := mustResolveDisk(t, app, "disk.public")
	def := mustResolveDisk(t, app, "disk")

	if _, ok := uploads.(*local.Local); !ok {
		t.Errorf("disk.uploads: expected *local.Local, got %T", uploads)
	}

	if def != uploads {
		t.Errorf("bare disk binding: expected the default (uploads) disk, got a different instance")
	}

	if def == public {
		t.Errorf("bare disk binding: expected uploads, got public")
	}
}

func TestProvider_backendHookOverridesDriverSelection(t *testing.T) {
	calls := map[string]diskprovider.DiskConfig{}

	p := &diskprovider.Provider{
		Backend: func(name string, cfg diskprovider.DiskConfig) (disk.Disk, error) {
			calls[name] = cfg

			return local.New(local.Options{Root: t.TempDir()})
		},
	}

	app, err := boot(t, "unknowndriver", p)
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	cfg, ok := calls["archive"]
	if !ok {
		t.Fatalf("Backend hook not called for configured disk; calls: %v", calls)
	}

	if cfg.Driver != "s3" || cfg.Root != "bucket-name" {
		t.Errorf("hook received wrong config: %+v", cfg)
	}

	mustResolveDisk(t, app, "disk.archive")
	mustResolveDisk(t, app, "disk")
}

func TestProvider_errorsOnUnknownDriverWithoutBackendHook(t *testing.T) {
	_, err := boot(t, "unknowndriver", &diskprovider.Provider{})
	if err == nil || !strings.Contains(err.Error(), "unknown driver") {
		t.Fatalf("expected unknown-driver error, got: %v", err)
	}
}

func TestProvider_errorsWhenMultipleDisksHaveNoDefault(t *testing.T) {
	_, err := boot(t, "nodefault", &diskprovider.Provider{})
	if err == nil || !strings.Contains(err.Error(), "no default") {
		t.Fatalf("expected no-default error, got: %v", err)
	}
}

func TestProvider_errorsWhenDefaultNamesAMissingDisk(t *testing.T) {
	_, err := boot(t, "baddefault", &diskprovider.Provider{})
	if err == nil || !strings.Contains(err.Error(), "not a configured disk") {
		t.Fatalf("expected missing-default error, got: %v", err)
	}
}

func TestProvider_errorsWhenNamespaceDefinesNoDisks(t *testing.T) {
	_, err := boot(t, "empty", &diskprovider.Provider{})
	if err == nil || !strings.Contains(err.Error(), "no disks") {
		t.Fatalf("expected no-disks error, got: %v", err)
	}
}

func TestConfigs_exposesEmbeddedDefaultsThatBootCleanly(t *testing.T) {
	src := diskprovider.Configs()

	for _, name := range []string{"disk.toml", "disk.cue"} {
		if _, err := fs.Stat(src, name); err != nil {
			t.Errorf("embedded config missing %s: %v", name, err)
		}
	}

	kernel := hex.New()

	if err := kernel.Register(&provider.Provider{Sources: []fs.FS{src}}, &diskprovider.Provider{}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap with embedded defaults: %v", err)
	}

	mustResolveDisk(t, kernel, "disk")
	mustResolveDisk(t, kernel, "disk.local")
}
