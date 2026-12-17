package provider_test

import (
	"context"
	"io/fs"
	"testing"

	glua "github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/config"
	"github.com/jordanbrauer/hex/container"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/lua/provider"
	hexprovider "github.com/jordanbrauer/hex/provider"
)

// extenderProvider stands in for a downstream provider (hex/ai/lua,
// third-party plugins, etc.) that resolves the shared env and adds
// its own module / global.
type extenderProvider struct {
	hexprovider.Base
	extended bool
}

func (p *extenderProvider) Register(app hexprovider.Application) error {
	env, err := container.Make[*hexlua.Environment](app, "lua")
	if err != nil {
		return err
	}

	env.PreloadModule("hello", func(L *glua.LState) int {
		mod := L.SetFuncs(L.NewTable(), map[string]glua.LGFunction{
			"say": func(L *glua.LState) int {
				L.Push(glua.LString("hi from Go"))

				return 1
			},
		})
		L.Push(mod)

		return 1
	})

	_ = env.SetGlobal("build_version", "test-1.2.3")

	p.extended = true

	return nil
}

func TestProvider_bindsEnvironmentAndSupportsExtensions(t *testing.T) {
	kernel := hex.New()

	ext := &extenderProvider{}

	if err := kernel.Register(&provider.Provider{}, ext); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	if !ext.extended {
		t.Fatalf("extender's Register did not run")
	}

	// Confirm the extension actually reached the shared env.
	envAny, err := kernel.Make("lua")
	if err != nil {
		t.Fatalf("Make lua: %v", err)
	}

	env := envAny.(*hexlua.Environment)

	err = env.ExecString(`
		local hello = require("hello")
		local got = hello.say()
		if got ~= "hi from Go" then error("bad say: " .. got) end

		if build_version ~= "test-1.2.3" then
			error("bad global: " .. tostring(build_version))
		end
	`, "extension_test.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestProvider_shutdownClosesEnvironment(t *testing.T) {
	kernel := hex.New()

	p := &provider.Provider{}

	if err := kernel.Register(p); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	if err := kernel.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	// A second Shutdown should still be a no-op — the provider does
	// not error on closed env.
	if err := kernel.Shutdown(context.Background()); err != nil {
		t.Fatalf("Second Shutdown: %v", err)
	}
}

// storeProvider binds a *config.Store under "config" the way
// hex/config/provider does, without touching config's package-level default.
// It stands in for the provider that must run before hex/lua/provider.
type storeProvider struct {
	hexprovider.Base
	store *config.Store
}

func (p *storeProvider) Register(app hexprovider.Application) error {
	store, err := config.Load(config.Config{
		Sources: []fs.FS{provider.Configs()},
	})
	if err != nil {
		return err
	}

	p.store = store

	app.Singleton("config", func(*container.Container) (any, error) {
		return p.store, nil
	})

	return nil
}

func TestProvider_installsTheFoundationalModules(t *testing.T) {
	kernel := hex.New(hex.WithEnvironment("test"))

	if err := kernel.Register(&storeProvider{}, &provider.Provider{}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	envAny, err := kernel.Make("lua")
	if err != nil {
		t.Fatalf("Make lua: %v", err)
	}

	env := envAny.(*hexlua.Environment)

	for _, name := range []string{"config", "env", "errors", "events", "log"} {
		if env.Types()[name] == "" {
			t.Errorf("%s has no registered Teal stub", name)
		}
	}

	err = env.ExecString(`
		local config = require("config")
		local mode, cerr = config.string("repl.mode")
		if cerr ~= nil then error(cerr) end
		if mode ~= "fennel" then error("repl.mode=" .. tostring(mode)) end

		local environment = require("env")
		local name, eerr = environment.current()
		if eerr ~= nil then error(eerr) end
		if name ~= "test" then error("env.current=" .. tostring(name)) end
		if environment.name ~= "test" then error("env.name=" .. tostring(environment.name)) end

		local emitted, verr = require("events").emit("app.ready")
		if verr ~= nil then error(verr) end
		if not emitted then error("events.emit returned false") end

		if type(require("log").info) ~= "function" then error("log.info is not a function") end

		local errors = require("errors")
		local def, derr = errors.conflict("widget.out_of_stock", "insufficient stock for {sku}")
		if derr ~= nil then error(derr) end
		if def:with({ sku = "A-1" }).message ~= "insufficient stock for A-1" then
			error("errors.with message=" .. tostring(def:with({ sku = "A-1" }).message))
		end
	`, "foundational_modules.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestProvider_omitsConfigWithoutABoundStore(t *testing.T) {
	kernel := hex.New()

	if err := kernel.Register(&provider.Provider{}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	envAny, err := kernel.Make("lua")
	if err != nil {
		t.Fatalf("Make lua: %v", err)
	}

	env := envAny.(*hexlua.Environment)

	if got := env.Types()["config"]; got != "" {
		t.Errorf("config stub registered without a store: %q", got)
	}

	// The other foundational modules do not depend on container bindings.
	for _, name := range []string{"env", "errors", "events", "log"} {
		if env.Types()[name] == "" {
			t.Errorf("%s has no registered Teal stub", name)
		}
	}

	err = env.ExecString(`
		if pcall(function() require("config") end) then
			error("require(\"config\") succeeded without a bound store")
		end
	`, "no_config_module.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}
