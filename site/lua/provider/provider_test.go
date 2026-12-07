package provider_test

import (
	"context"
	"embed"
	"io/fs"
	"strings"
	"testing"

	"github.com/yuin/goldmark"

	"github.com/jordanbrauer/hex"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	hexlua "github.com/jordanbrauer/hex/lua"
	luaprovider "github.com/jordanbrauer/hex/lua/provider"
	hexprovider "github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/site"
	"github.com/jordanbrauer/hex/site/hooks"
	"github.com/jordanbrauer/hex/site/lua"
	"github.com/jordanbrauer/hex/site/lua/provider"
)

// goldmark is imported for the extension type in Build options.
var _ = goldmark.New

//go:embed testdata
var testdataFS embed.FS

func sub(t *testing.T, dir string) fs.FS {
	t.Helper()

	s, err := fs.Sub(testdataFS, "testdata/"+dir)
	if err != nil {
		t.Fatalf("sub %s: %v", dir, err)
	}

	return s
}

// contentProvider binds the fixture content FS under "content" so the site
// provider can resolve it, standing in for content/provider.
type contentProvider struct {
	hexprovider.Base

	src fs.FS
}

func (p *contentProvider) Register(app hexprovider.Application) error {
	app.Singleton("content", func(*container.Container) (any, error) { return p.src, nil })

	return nil
}

func boot(t *testing.T, withLua bool) (*hex.App, error) {
	t.Helper()

	kernel := hex.New()

	providers := []hexprovider.Service{
		&configprovider.Provider{Sources: []fs.FS{}},
		&luaprovider.Provider{},
	}

	providers = append(providers, &provider.Provider{Source: sub(t, "scripts")})

	kernelProviders := providers

	if err := kernel.Register(kernelProviders...); err != nil {
		t.Fatalf("Register: %v", err)
	}

	return kernel, kernel.Bootstrap(context.Background())
}

func TestProvider_bindsBlocksLoadedFromScripts(t *testing.T) {
	kernel, err := boot(t, true)
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	blocks, err := container.Make[*lua.Blocks](kernel, "site.blocks")
	if err != nil {
		t.Fatalf("Make(site.blocks): %v", err)
	}

	if names := blocks.Names(); len(names) != 1 || names[0] != "span" {
		t.Fatalf("Names() = %v, want [span]", names)
	}

	fn, _ := blocks.Handler("span")
	out, err := fn(lua.BlockContext{Args: "hi", Body: "bold"})
	if err != nil {
		t.Fatalf("handler: %v", err)
	}

	if !strings.Contains(out, "<span") || !strings.Contains(out, "hi") {
		t.Errorf("handler output = %q", out)
	}
}

func TestProvider_requiresLuaEnvironment(t *testing.T) {
	kernel := hex.New()

	err := kernel.Register(
		&configprovider.Provider{},
		&provider.Provider{},
	)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err == nil ||
		!strings.Contains(err.Error(), `"lua"`) {
		t.Fatalf("Bootstrap without lua env = %v, want a missing-lua-binding error", err)
	}
}

func TestProvider_blocksExtensionComposesWithSiteBuild(t *testing.T) {
	// Build a site with the provider-loaded registry attached, proving the
	// end-to-end wiring consumers get.
	kernel, err := boot(t, true)
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	blocks, err := container.Make[*lua.Blocks](kernel, "site.blocks")
	if err != nil {
		t.Fatalf("Make: %v", err)
	}

	site, err := site.Build(context.Background(), site.Options{
		Source:     sub(t, "content"),
		Extensions: []goldmark.Extender{blocks.Extension()},
	})
	if err != nil {
		t.Fatalf("Build with provider blocks: %v", err)
	}

	defer func() { _ = site.Close() }()

	if html := string(site.Entry("/index").HTML); !strings.Contains(html, `<span class="lua">hello</span>`) {
		t.Errorf("Lua block did not render: %.200q", html)
	}
}

// hooksProvider binds a site.hooks registry the way site/provider does, so the
// Lua provider's script loading has a registry to register into.
type hooksProvider struct {
	hexprovider.Base

	registry *hooks.Registry
}

func (p *hooksProvider) Register(app hexprovider.Application) error {
	p.registry = hooks.New()

	app.Singleton("site.hooks", func(*container.Container) (any, error) {
		return p.registry, nil
	})

	return nil
}

func TestProvider_registersFiltersAndBlocksIntoTheBoundHookRegistry(t *testing.T) {
	kernel := hex.New()
	stub := &hooksProvider{}

	err := kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{}},
		&luaprovider.Provider{},
		stub,
		&provider.Provider{Source: sub(t, "hooks")},
	)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	if stub.registry == nil || !stub.registry.HasFilters(hooks.MarkdownHTML) {
		t.Fatal("Lua filter did not reach the bound site.hooks registry")
	}

	blocks, err := container.Make[*lua.Blocks](kernel, "site.blocks")
	if err != nil {
		t.Fatalf("Make(site.blocks): %v", err)
	}

	built, err := site.Build(context.Background(), site.Options{
		Source:     sub(t, "content"),
		Extensions: []goldmark.Extender{blocks.Extension()},
		Hooks:      stub.registry,
	})
	if err != nil {
		t.Fatalf("Build with the provider registry: %v", err)
	}

	defer func() { _ = built.Close() }()

	html := string(built.Entry("/index").HTML)

	if !strings.Contains(html, `<span class="lua">hello</span>`) {
		t.Errorf("block registered by the same module did not render: %.300q", html)
	}

	if !strings.Contains(html, "<!-- lua-hook -->") {
		t.Errorf("Lua filter did not shape the build: %.300q", html)
	}

	env, err := container.Make[*hexlua.Environment](kernel, "lua")
	if err != nil {
		t.Fatalf("Make(lua): %v", err)
	}

	if got := env.GetGlobal("hook_log").String(); got != "filtered:/index;" {
		t.Errorf("filter callback did not receive the page context: hook_log = %q", got)
	}
}

func TestProvider_reportsMissingHookRegistryWhenScriptsRegisterFilters(t *testing.T) {
	kernel := hex.New()

	err := kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{}},
		&luaprovider.Provider{},
		&provider.Provider{Source: sub(t, "no-hooks")},
	)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	err = kernel.Bootstrap(context.Background())
	if err == nil || !strings.Contains(err.Error(), "site.hooks") {
		t.Fatalf("Bootstrap without site/provider = %v, want a missing site.hooks error", err)
	}
}
