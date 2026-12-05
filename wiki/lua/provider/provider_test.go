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
	luaprovider "github.com/jordanbrauer/hex/lua/provider"
	hexprovider "github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/wiki"
	"github.com/jordanbrauer/hex/wiki/lua"
	"github.com/jordanbrauer/hex/wiki/lua/provider"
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

// contentProvider binds the fixture content FS under "content" so the wiki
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

	blocks, err := container.Make[*lua.Blocks](kernel, "wiki.blocks")
	if err != nil {
		t.Fatalf("Make(wiki.blocks): %v", err)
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

func TestProvider_blocksExtensionComposesWithWikiBuild(t *testing.T) {
	// Build a site with the provider-loaded registry attached, proving the
	// end-to-end wiring consumers get.
	kernel, err := boot(t, true)
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	blocks, err := container.Make[*lua.Blocks](kernel, "wiki.blocks")
	if err != nil {
		t.Fatalf("Make: %v", err)
	}

	site, err := wiki.Build(context.Background(), wiki.Options{
		Source:     sub(t, "content"),
		Extensions: []goldmark.Extender{blocks.Extension()},
	})
	if err != nil {
		t.Fatalf("Build with provider blocks: %v", err)
	}

	defer site.Close()

	if html := string(site.Entry("/index").HTML); !strings.Contains(html, `<span class="lua">hello</span>`) {
		t.Errorf("Lua block did not render: %.200q", html)
	}
}
