package provider_test

import (
	"context"
	"testing"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/container"
	hexlua "github.com/jordanbrauer/hex/lua"
	luaprovider "github.com/jordanbrauer/hex/lua/provider"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/search"
	searchluaprovider "github.com/jordanbrauer/hex/search/lua/provider"

	// The memory driver self-registers; it is the deterministic backend the
	// scripted index uses.
	_ "github.com/jordanbrauer/hex/search/memory"
)

// newIndex opens a fresh memory index with the fixed test schema.
func newIndex(t *testing.T) search.Index {
	t.Helper()

	opener, err := search.Open(context.Background(), search.Config{Driver: "memory"})
	if err != nil {
		t.Fatalf("search.Open(memory): %v", err)
	}

	ix, err := opener.Open(context.Background(), search.Schema{
		Fields: []search.Field{{Name: "title", Weight: 10}, {Name: "body"}},
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	t.Cleanup(func() { _ = ix.Close() })

	return ix
}

// bootProbe records, from its Boot hook, whether the search module is already
// on the shared environment. Register hooks all run before any Boot hook, so
// this observes the Register phase without relying on container internals.
type bootProbe struct {
	provider.Base
	sawModule bool
}

func (p *bootProbe) Boot(_ context.Context, app provider.Application) error {
	env, err := container.Make[*hexlua.Environment](app, "lua")
	if err != nil {
		return err
	}

	p.sawModule = env.Types()["search"] != ""

	return nil
}

func TestProvider_installsTheModuleInTheSharedEnvironment(t *testing.T) {
	index := newIndex(t)
	probe := &bootProbe{}
	kernel := hex.New()

	if err := kernel.Register(
		&luaprovider.Provider{},
		probe,
		&searchluaprovider.Provider{Index: index},
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	// Every provider's Register runs before any Boot, so a Boot-phase
	// observation proves the module was installed during Register.
	if !probe.sawModule {
		t.Error("search module was not installed during the Register phase")
	}

	env, err := container.Make[*hexlua.Environment](kernel, "lua")
	if err != nil {
		t.Fatalf("Make(lua): %v", err)
	}

	err = env.ExecString(`
		local search = require("search")

		local n, err = search.add({{id = "a", fields = {title = "Scripted", body = "from lua"}}})
		if err ~= nil then error(err) end
		if n ~= 1 then error("n=" .. tostring(n)) end

		local results, err = search.search({text = "scripted"})
		if err ~= nil then error(err) end
		if results.total ~= 1 or results.hits[1].id ~= "a" then
			error("script did not find its document")
		end
	`, "provider_boot.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	// The script wrote through the same index the application holds.
	res, err := index.Search(context.Background(), search.Query{Text: "scripted"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}

	if res.Total != 1 || res.Hits[0].ID != "a" {
		t.Errorf("index after script = %+v, want document a", res)
	}
}

func TestProvider_noOpWithoutASharedLuaEnvironment(t *testing.T) {
	kernel := hex.New()

	if err := kernel.Register(&searchluaprovider.Provider{Index: newIndex(t)}); err != nil {
		t.Fatalf("Register without a lua environment: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap without a lua environment: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	if _, err := kernel.Make("lua"); err == nil {
		t.Error("provider bound a lua environment it did not own")
	}
}

func TestProvider_ignoresACustomLuaBindingThatIsNotBound(t *testing.T) {
	kernel := hex.New()

	if err := kernel.Register(&searchluaprovider.Provider{
		Index:      newIndex(t),
		LuaBinding: "app.lua",
	}); err != nil {
		t.Fatalf("Register with an unbound custom lua key: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })
}
