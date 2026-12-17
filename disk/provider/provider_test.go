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

	mounts, err := container.Make[*disk.Mounts](app, "disk.mounts")
	if err != nil {
		t.Fatalf("Make(disk.mounts): %v", err)
	}

	if mounts.Default() == nil {
		t.Error("mount resolver has no default disk")
	}

	if _, err := container.Make[*hexlua.Environment](app, "lua"); err == nil {
		t.Fatal("expected no lua environment binding in this app")
	}
}

// localBackend returns one local disk per configured disk in a per-test
// temporary root, recording each built instance by mount name. It lets a
// scenario with different configured drivers exercise DSN validation while
// every backend stays a local directory.
func localBackend(t *testing.T) (func(string, diskprovider.DiskConfig) (disk.Disk, error), map[string]disk.Disk) {
	t.Helper()

	built := map[string]disk.Disk{}

	backend := func(name string, _ diskprovider.DiskConfig) (disk.Disk, error) {
		d, err := local.New(local.Options{Root: t.TempDir()})
		if err != nil {
			return nil, err
		}

		built[name] = d

		return d, nil
	}

	return backend, built
}

func TestProvider_bindsMountResolverFromConfiguredDisks(t *testing.T) {
	backend, built := localBackend(t)

	app, err := boot(t, "drivers", &diskprovider.Provider{Backend: backend})
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	mounts, err := container.Make[*disk.Mounts](app, "disk.mounts")
	if err != nil {
		t.Fatalf("Make(disk.mounts): %v", err)
	}

	if got := mounts.Default(); got != built["uploads"] {
		t.Errorf("Default() is not the configured default disk")
	}

	// The existing container bindings are unchanged and hold the same disk
	// instances the resolver returns.
	if got := mustResolveDisk(t, app, "disk.media"); got != built["media"] {
		t.Errorf("disk.media is not the disk the Backend built for media")
	}

	if got := mustResolveDisk(t, app, "disk"); got != built["uploads"] {
		t.Errorf("bare disk binding is not the default uploads disk")
	}
}

func TestProvider_mountResolverResolvesConfiguredDSNs(t *testing.T) {
	backend, built := localBackend(t)

	app, err := boot(t, "drivers", &diskprovider.Provider{Backend: backend})
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	mounts, err := container.Make[*disk.Mounts](app, "disk.mounts")
	if err != nil {
		t.Fatalf("Make(disk.mounts): %v", err)
	}

	tests := map[string]struct {
		ref      string
		wantDisk disk.Disk
		wantPath string
	}{
		"s3 mount":                    {"s3://media/avatars/42.png", built["media"], "avatars/42.png"},
		"local mount":                 {"local://uploads/backup.zip", built["uploads"], "backup.zip"},
		"plain path uses the default": {"notes/hello.txt", built["uploads"], "notes/hello.txt"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			gotDisk, gotPath, err := mounts.Resolve(tt.ref)
			if err != nil {
				t.Fatalf("Resolve(%q): %v", tt.ref, err)
			}

			if gotDisk != tt.wantDisk {
				t.Errorf("Resolve(%q) disk is not the configured mount's disk", tt.ref)
			}

			if gotPath != tt.wantPath {
				t.Errorf("Resolve(%q) path = %q, want %q", tt.ref, gotPath, tt.wantPath)
			}
		})
	}
}

func TestProvider_mountResolverRejectsInvalidRefs(t *testing.T) {
	backend, _ := localBackend(t)

	app, err := boot(t, "drivers", &diskprovider.Provider{Backend: backend})
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	mounts, err := container.Make[*disk.Mounts](app, "disk.mounts")
	if err != nil {
		t.Fatalf("Make(disk.mounts): %v", err)
	}

	tests := map[string]struct {
		ref     string
		wantErr error
	}{
		"unknown mount":   {"s3://archive/backup.zip", disk.ErrUnknownMount},
		"driver mismatch": {"local://media/avatars/42.png", disk.ErrDriverMismatch},
		"absolute path":   {"s3://media//etc/passwd", disk.ErrInvalidPath},
		"traversal":       {"local://uploads/../escape.txt", disk.ErrInvalidPath},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			gotDisk, gotPath, err := mounts.Resolve(tt.ref)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Resolve(%q) error = %v, want %v", tt.ref, err, tt.wantErr)
			}

			if gotDisk != nil || gotPath != "" {
				t.Errorf("Resolve(%q) = (%v, %q) on failure, want (nil, \"\")", tt.ref, gotDisk, gotPath)
			}
		})
	}
}

func TestProvider_luaMountHandlesAddressNamedDisks(t *testing.T) {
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

	err = env.ExecString(`
		local disk = require("disk")

		local public, err = disk.mount("public")
		if err ~= nil then error(err) end

		local ok, err = public.put("hello.txt", "public")
		if err ~= nil then error(err) end
		if not ok then error("put ok=false") end

		local body, err = public.get("hello.txt")
		if err ~= nil then error(err) end
		if body ~= "public" then error("body=" .. tostring(body)) end

		local missing, err = disk.mount("archive")
		if missing ~= nil then error("unknown mount value not nil") end
		if not string.find(tostring(err), "unknown mount", 1, true) then
			error("unexpected message: " .. tostring(err))
		end
	`, "disk_provider_mount.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	content, err := os.ReadFile(filepath.Join(roots["public"], "hello.txt")) //nolint:gosec // G304: roots are t.TempDir()s
	if err != nil {
		t.Fatalf("read named mount file: %v", err)
	}

	if string(content) != "public" {
		t.Errorf("public disk content = %q, want %q", content, "public")
	}

	if _, err := os.Stat(filepath.Join(roots["uploads"], "hello.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("file leaked to the default disk: %v", err)
	}
}

func TestProvider_errorsWhenADiskUsesTheResolverBindingName(t *testing.T) {
	_, err := boot(t, "reservedmount", &diskprovider.Provider{})
	if err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Fatalf("expected reserved-name error, got: %v", err)
	}
}

func TestConfigs_schemaAcceptsNonLocalDriverNames(t *testing.T) {
	src, err := fs.Sub(testdataFS, "testdata/drivers")
	if err != nil {
		t.Fatalf("sub testdata/drivers: %v", err)
	}

	backend, _ := localBackend(t)
	kernel := hex.New()

	// Layer the provider's own defaults under the scenario, the wiring
	// hex/config.Provider documents, so its CUE schema validates an s3
	// driver name rather than rejecting it.
	if err := kernel.Register(
		&provider.Provider{Sources: []fs.FS{diskprovider.Configs(), src}},
		&diskprovider.Provider{Backend: backend},
	); err != nil {
		t.Fatalf("Register with embedded defaults + s3 driver config: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	mounts, err := container.Make[*disk.Mounts](kernel, "disk.mounts")
	if err != nil {
		t.Fatalf("Make(disk.mounts): %v", err)
	}

	if _, _, err := mounts.Resolve("s3://media/avatars/42.png"); err != nil {
		t.Errorf("Resolve(s3://media/avatars/42.png): %v", err)
	}
}
