package provider_test

import (
	"context"
	"embed"
	"io/fs"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/container"
	hexlua "github.com/jordanbrauer/hex/lua"
	luaprovider "github.com/jordanbrauer/hex/lua/provider"
	hexprovider "github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/site/hooks"
	siteluaprovider "github.com/jordanbrauer/hex/site/lua/provider"
	"github.com/jordanbrauer/hex/site/provider"
)

//go:embed testdata/scripts
var scriptsFS embed.FS

//go:embed testdata/lua-content
var luaContentFS embed.FS

// scripts returns the embedded Lua script fixtures.
func scripts(t *testing.T) fs.FS {
	t.Helper()

	sub, err := fs.Sub(scriptsFS, "testdata/scripts")
	if err != nil {
		t.Fatalf("sub testdata/scripts: %v", err)
	}

	return sub
}

// luaContent returns a content tree whose only rendered page uses a Lua block,
// so the block extension attached at Boot is exercised end to end.
func luaContent(t *testing.T) fs.FS {
	t.Helper()

	sub, err := fs.Sub(luaContentFS, "testdata/lua-content")
	if err != nil {
		t.Fatalf("sub testdata/lua-content: %v", err)
	}

	return sub
}

// TestProvider_luaFilterAndBlockReachTheServedSite proves the boot order:
// site/provider binds "site.hooks" and registers "site.blocks" as a Boot-time
// soft dependency, this provider's Register loads the fixtures (scripts and
// block registry) in between, and Boot — which freezes the registry and builds
// — runs afterwards. The very first build therefore sees both the Lua block
// handler and the Lua filter.
func TestProvider_luaFilterAndBlockReachTheServedSite(t *testing.T) {
	stub, siteProvider, kernel := bootWith(t, false, false, []hexprovider.Service{
		&luaprovider.Provider{},
		&siteluaprovider.Provider{Source: scripts(t)},
	}, func(p *provider.Provider) {
		p.Source = luaContent(t)
	})

	rec := get(t, stub, "/guides/getting-started")
	if rec.Code != 200 {
		t.Fatalf("GET getting-started = %d, want 200", rec.Code)
	}

	body := rec.Body.String()

	if !strings.Contains(body, `<aside class="lua-block">hello</aside>`) {
		t.Errorf("Lua block handler output missing from the first build: %.400q", body)
	}

	if !strings.Contains(body, "lua-hook") {
		t.Errorf("Lua filter output missing from the first build: %.400q", body)
	}

	env, err := container.Make[*hexlua.Environment](kernel, "lua")
	if err != nil {
		t.Fatalf("Make(lua): %v", err)
	}

	if got := env.GetGlobal("serve_started").String(); got != "1" {
		t.Errorf("serve.started action ran %s times, want 1", got)
	}

	registry, err := container.Make[*hooks.Registry](kernel, "site.hooks")
	if err != nil {
		t.Fatalf("Make(site.hooks): %v", err)
	}

	if !registry.Frozen() {
		t.Error("registry is not frozen after Boot")
	}

	// The freeze is visible from Lua too: a script loaded after Boot cannot
	// add a hook, so reloads rebuild through the same set.
	err = env.ExecString(`
		local site = require("site")
		local ok, err = site.filter("markdown.html", function(html, page) return html end)
		assert(ok == nil and err ~= nil, "registration after Boot was accepted")
		assert(string.find(tostring(err), "frozen"), "message: " .. tostring(err))
	`, "after_boot.lua")
	if err != nil {
		t.Fatalf("post-Boot registration: %v", err)
	}

	// A reload rebuilds through the frozen registry: the block and the filter
	// still apply.
	if err := siteProvider.Reload(context.Background()); err != nil {
		t.Fatalf("Reload: %v", err)
	}

	rec = get(t, stub, "/guides/getting-started")
	body = rec.Body.String()

	if rec.Code != 200 ||
		!strings.Contains(body, `class="lua-block"`) ||
		!strings.Contains(body, "lua-hook") {
		t.Errorf("reloaded site lost the Lua block or filter: %d %.400q", rec.Code, body)
	}
}

// TestProvider_goOnlyAppKeepsTheDefaultRegistry guards the other half of the
// ordering decision: without site/lua/provider the site provider still binds an
// empty registry, so Go hooks and the /stats route work unchanged.
func TestProvider_goOnlyAppKeepsTheDefaultRegistry(t *testing.T) {
	_, _, kernel := boot(t, false, false)

	registry, err := container.Make[*hooks.Registry](kernel, "site.hooks")
	if err != nil {
		t.Fatalf("Make(site.hooks): %v", err)
	}

	if registry == nil {
		t.Fatal("site.hooks resolved to nil")
	}

	if registry.HasFilters(hooks.MarkdownHTML) || registry.HasActions(hooks.BuildAfter) {
		t.Error("default registry is not empty")
	}
}
