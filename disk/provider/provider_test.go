package provider_test

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/disk"
	"github.com/jordanbrauer/hex/disk/local"
	disklua "github.com/jordanbrauer/hex/disk/lua"
	diskprovider "github.com/jordanbrauer/hex/disk/provider"
	hexlua "github.com/jordanbrauer/hex/lua"
	luaprovider "github.com/jordanbrauer/hex/lua/provider"
	hexprovider "github.com/jordanbrauer/hex/provider"
)

//go:embed testdata
var testdataFS embed.FS

// boot assembles a hex.App with the config provider (loading the given
// testdata scenario as the sole source) followed by the disk provider,
// and runs Bootstrap. Boot errors are returned, not fatal, so failure
// scenarios can assert on them.
func boot(t *testing.T, scenario string, p *diskprovider.Provider) (*hex.App, error) {
	t.Helper()

	return bootWith(t, scenario, p)
}

// bootWith is boot with extra providers registered between config and the
// disk provider, which is how the shared Lua environment scenario is set
// up. Boot errors are returned, not fatal.
func bootWith(t *testing.T, scenario string, extras ...hexprovider.Service) (*hex.App, error) {
	t.Helper()

	src, err := fs.Sub(testdataFS, "testdata/"+scenario)
	if err != nil {
		t.Fatalf("sub testdata/%s: %v", scenario, err)
	}

	kernel := hex.New()

	providers := append([]hexprovider.Service{&provider.Provider{Sources: []fs.FS{src}}}, extras...)
	if err := kernel.Register(providers...); err != nil {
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

func TestProvider_installsDiskModuleOnSharedLuaEnvironment(t *testing.T) {
	roots := map[string]string{"uploads": t.TempDir(), "public": t.TempDir()}

	p := &diskprovider.Provider{
		Backend: func(name string, _ diskprovider.DiskConfig) (disk.Disk, error) {
			return local.New(local.Options{Root: roots[name]})
		},
	}

	app, err := bootWith(t, "ok", &luaprovider.Provider{}, p)
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = app.Shutdown(context.Background()) })

	env, err := container.Make[*hexlua.Environment](app, "lua")
	if err != nil {
		t.Fatalf("Make(lua): %v", err)
	}

	if got := env.Types()["disk"]; got != disklua.TypeStub {
		t.Errorf("Types()[\"disk\"] = %q, want the generated disk stub", got)
	}

	err = env.ExecString(`
		local disk = require("disk")
		local ok, err = disk.put("hello.txt", "from lua")
		if err ~= nil then error(err) end
		if not ok then error("put ok=false") end

		local body, err2 = disk.get("hello.txt")
		if err2 ~= nil then error(err2) end
		if body ~= "from lua" then error("body=" .. tostring(body)) end
	`, "disk_provider.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	// The module exposes the default disk: the "ok" scenario defaults to
	// uploads, so the file must land there and not on public.
	content, err := os.ReadFile(filepath.Join(roots["uploads"], "hello.txt")) //nolint:gosec // G304: roots are t.TempDir()s
	if err != nil {
		t.Fatalf("read default disk file: %v", err)
	}

	if string(content) != "from lua" {
		t.Errorf("default disk content = %q, want %q", content, "from lua")
	}

	if _, err := os.Stat(filepath.Join(roots["public"], "hello.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("file leaked to the non-default disk: %v", err)
	}
}

func TestProvider_noOpsWithoutSharedLuaEnvironment(t *testing.T) {
	p := &diskprovider.Provider{
		Backend: func(string, diskprovider.DiskConfig) (disk.Disk, error) {
			return local.New(local.Options{Root: t.TempDir()})
		},
	}

	app, err := boot(t, "ok", p)
	if err != nil {
		t.Fatalf("Bootstrap without a shared lua environment: %v", err)
	}

	mustResolveDisk(t, app, "disk")

	if _, err := container.Make[*hexlua.Environment](app, "lua"); err == nil {
		t.Fatal("expected no lua environment binding in this app")
	}
}
