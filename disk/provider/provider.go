// Package provider is the default hex/disk service provider.
//
// It reads named disk definitions from the "disk" config namespace and
// binds each into the container as "disk.<name>", plus the configured
// default under the bare "disk" binding — the container-resolution story
// promised by the hex/disk package doc. v1 only understands the local
// driver; add a Backend hook to plug in S3/MinIO/GCS/etc. from your app.
//
// The same configuration also builds a disk.Mounts resolver, bound as
// "disk.mounts", so callers can address a named disk through a
// <driver>://<disk-name>/<path> DSN without hard-coding container keys.
//
// When a shared hex/lua environment is bound, Register also installs the
// "disk" Lua module: the module's functions use the default disk, and
// disk.mount(name) hands out a handle bound to any configured disk. A hex
// application without Lua boots unchanged.
package provider

import (
	"embed"
	"fmt"
	"io/fs"
	"sort"

	"github.com/jordanbrauer/hex/config"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/disk"
	"github.com/jordanbrauer/hex/disk/local"
	disklua "github.com/jordanbrauer/hex/disk/lua"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/provider"
)

//go:embed config
var configFS embed.FS

const (
	// resolverBinding is the container key the disk.Mounts resolver is
	// bound under.
	resolverBinding = "disk.mounts"

	// reservedDiskName is the disk name that would collide with
	// resolverBinding ("disk." + reservedDiskName).
	reservedDiskName = "mounts"
)

// Configs returns the embedded default TOML + CUE files this provider
// contributes to hex/config. Add it to hex/config.Provider.Sources.
func Configs() fs.FS {
	sub, err := fs.Sub(configFS, "config")
	if err != nil {
		panic("disk/provider: embedded config subdir missing: " + err.Error())
	}

	return sub
}

// DiskConfig is one named disk's configuration, decoded from a
// [disks.<name>] table in the disk namespace.
type DiskConfig struct {
	// Driver selects the backend implementation. v1 ships "local".
	Driver string `mapstructure:"driver"`

	// Root is the driver-specific root location. For the local driver
	// it is a directory path, resolved to an absolute path at build.
	Root string `mapstructure:"root"`
}

// namespaceConfig mirrors the disk config namespace.
type namespaceConfig struct {
	// Default names the disk bound under the bare "disk" binding.
	Default string `mapstructure:"default"`

	// Disks maps disk names to their configuration. Each entry is
	// bound as "disk.<name>".
	Disks map[string]DiskConfig `mapstructure:"disks"`
}

// Provider binds configured disks into the container.
type Provider struct {
	provider.Base

	// Namespace is the config namespace read for disk settings.
	// Defaults to "disk".
	Namespace string

	// Backend overrides the built-in driver selection. When set, it is
	// called once per configured disk entry and its return value is
	// bound directly — the provider does not consult the entry's
	// driver field in that case.
	Backend func(name string, cfg DiskConfig) (disk.Disk, error)

	disks  map[string]disk.Disk
	mounts *disk.Mounts
}

// Register reads the disk namespace and binds every configured disk as
// "disk.<name>", plus the default disk under the bare "disk" binding.
func (p *Provider) Register(app provider.Application) error {
	store, err := container.Make[*config.Store](app, "config")
	if err != nil {
		return fmt.Errorf("disk/provider: resolve config: %w", err)
	}

	ns := p.Namespace
	if ns == "" {
		ns = "disk"
	}

	var cfg namespaceConfig
	if err := store.Unmarshal(ns, &cfg); err != nil {
		return fmt.Errorf("disk/provider: decode namespace %q: %w", ns, err)
	}

	if len(cfg.Disks) == 0 {
		return fmt.Errorf("disk/provider: namespace %q defines no disks", ns)
	}

	// "mounts" is the resolver binding, not a disk: a disk with that
	// name would silently overwrite it, so refuse the configuration.
	if _, reserved := cfg.Disks[reservedDiskName]; reserved {
		return fmt.Errorf("disk/provider: disk name %q is reserved for the %q binding", reservedDiskName, resolverBinding)
	}

	p.disks = make(map[string]disk.Disk, len(cfg.Disks))
	mounts := make([]disk.Mount, 0, len(cfg.Disks))

	for name, dc := range cfg.Disks {
		d, err := p.buildBackend(name, dc)
		if err != nil {
			return err
		}

		p.disks[name] = d
		mounts = append(mounts, disk.Mount{Name: name, Driver: driverName(dc.Driver), Disk: d})

		app.Singleton("disk."+name, func(*container.Container) (any, error) {
			return d, nil
		})
	}

	def, err := p.defaultName(cfg)
	if err != nil {
		return err
	}

	p.mounts, err = disk.NewMounts(def, mounts...)
	if err != nil {
		return fmt.Errorf("disk/provider: %w", err)
	}

	app.Singleton(resolverBinding, func(*container.Container) (any, error) {
		return p.mounts, nil
	})

	app.Singleton("disk", func(*container.Container) (any, error) {
		return p.disks[def], nil
	})

	return p.installLuaModule(app)
}

// installLuaModule installs the 'disk' Lua module against the shared
// *hex/lua.Environment when one is bound. The module's functions expose the
// default disk and disk.mount(name) hands out handles for the rest; it
// silently no-ops otherwise — hex/disk is usable without Lua.
//
// Like the other binding providers, the environment must already be bound
// when Register runs, i.e. hex/lua/provider is registered before this one.
func (p *Provider) installLuaModule(app provider.Application) error {
	env, err := container.Make[*hexlua.Environment](app, "lua")
	if err != nil || env == nil {
		return nil
	}

	bindings := disklua.Bindings{Mounts: p.mounts}
	if p.mounts != nil {
		bindings.Disk = p.mounts.Default()
	}

	return disklua.New(bindings).Install(env)
}

// defaultName resolves which disk the bare "disk" binding points at.
// An explicit default wins; a single-disk namespace defaults to that
// disk. Multiple disks with no default is a configuration error.
func (p *Provider) defaultName(cfg namespaceConfig) (string, error) {
	if cfg.Default != "" {
		if _, ok := cfg.Disks[cfg.Default]; !ok {
			return "", fmt.Errorf("disk/provider: default %q is not a configured disk", cfg.Default)
		}

		return cfg.Default, nil
	}

	if len(cfg.Disks) == 1 {
		for name := range cfg.Disks {
			return name, nil
		}
	}

	names := make([]string, 0, len(cfg.Disks))
	for name := range cfg.Disks {
		names = append(names, name)
	}

	sort.Strings(names)

	return "", fmt.Errorf("disk/provider: multiple disks configured (%v) but no default set", names)
}

// driverName returns the configured driver name, defaulting to "local" for an
// entry that omits it — the same default buildBackend applies. A Backend hook
// does not change it: DSNs validate against the configuration, so a disk built
// by a custom Backend is addressed by the driver its entry names.
func driverName(driver string) string {
	if driver == "" {
		return "local"
	}

	return driver
}

// buildBackend constructs one disk. The Backend hook wins when set;
// otherwise the entry's driver selects a built-in implementation.
// Unknown drivers are an error — silently substituting a local disk
// for a misconfigured cloud one would be worse than failing to boot.
func (p *Provider) buildBackend(name string, cfg DiskConfig) (disk.Disk, error) {
	if p.Backend != nil {
		return p.Backend(name, cfg)
	}

	switch cfg.Driver {
	case "", "local":
		d, err := local.New(local.Options{Root: cfg.Root})
		if err != nil {
			return nil, fmt.Errorf("disk/provider: disk %q: %w", name, err)
		}

		return d, nil
	default:
		return nil, fmt.Errorf("disk/provider: disk %q: unknown driver %q (supply a Backend hook for custom drivers)", name, cfg.Driver)
	}
}
