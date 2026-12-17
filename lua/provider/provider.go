// Package provider is the default hex/lua service provider.
//
// It constructs a shared *lua.Environment during Register and binds
// it into the container under "lua" so other providers can resolve
// it and contribute modules, globals, or preloaded scripts:
//
//	// In another provider's Register:
//	env, _ := container.Make[*hexlua.Environment](app, "lua")
//	env.PreloadModule("myapp", myModule.Loader)
//	env.SetGlobal("build_version", "v1.2.3")
//
// As a foundational convenience, this provider also installs the
// 'config', 'env', 'errors', 'events' and 'log' Lua modules automatically —
// all are always-available in a hex app, so binding them here avoids forcing
// every scaffold to wire dedicated bridge providers for them. Other services
// (db, cache, queue, ai, ...) are optional; their own providers install their
// Lua modules when they see a shared env in the container.
//
// Each module is a hex/lua descriptor installed with module.Install(env)
// (ADR-0026), so the runtime table, the Teal type stub and the hex(3)
// section all derive from one source.
//
// Register order: hex/config/provider first (its "config" binding
// is resolved here), then hex/log/provider, then this provider.
//
// Shutdown closes the environment.
package provider

import (
	"context"
	"embed"
	"io/fs"

	"github.com/jordanbrauer/hex/config"
	configlua "github.com/jordanbrauer/hex/config/lua"
	"github.com/jordanbrauer/hex/container"
	envlua "github.com/jordanbrauer/hex/env/lua"
	errorslua "github.com/jordanbrauer/hex/errors/lua"
	eventslua "github.com/jordanbrauer/hex/events/lua"
	loglua "github.com/jordanbrauer/hex/log/lua"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/provider"
)

//go:embed config
var configFS embed.FS

// Configs returns the embedded default TOML + CUE files this provider
// contributes to hex/config. Add it to hex/config.Provider.Sources to
// pick up the "repl" namespace (mode = "teal" | "lua" | "fennel";
// the embedded default is "fennel").
func Configs() fs.FS {
	sub, err := fs.Sub(configFS, "config")
	if err != nil {
		panic("lua/provider: embedded config subdir missing: " + err.Error())
	}

	return sub
}

// Provider wires a shared *hex/lua.Environment into the container.
// Other providers register modules/globals against it in their own
// Register phase.
type Provider struct {
	provider.Base

	// Binding is the container key for the environment. Defaults to
	// "lua".
	Binding string

	// Options are passed verbatim to hexlua.New.
	Options []hexlua.Option

	env *hexlua.Environment
}

// Register builds the environment, binds it into the container, and installs
// the foundational `config`, `env`, `errors`, `events` and `log` Lua modules.
func (p *Provider) Register(app provider.Application) error {
	binding := p.Binding
	if binding == "" {
		binding = "lua"
	}

	p.env = hexlua.New(p.Options...)

	app.Singleton(binding, func(*container.Container) (any, error) {
		return p.env, nil
	})

	if err := p.installConfigModule(app); err != nil {
		return err
	}

	if err := p.installLogModule(); err != nil {
		return err
	}

	if err := p.installEnvModule(app); err != nil {
		return err
	}

	if err := p.installErrorsModule(); err != nil {
		return err
	}

	return p.installEventsModule(app)
}

// installConfigModule installs the 'config' Lua module against the
// shared env. The *config.Store must already be bound in the
// container — the scaffolder registers hex/config/provider before
// this one. Silent no-op when the binding is missing, so that a
// test that only wants hex/lua without hex/config still works.
func (p *Provider) installConfigModule(app provider.Application) error {
	store, err := container.Make[*config.Store](app, "config")
	if err != nil || store == nil {
		return nil
	}

	return configlua.New(configlua.Bindings{Store: store}).Install(p.env)
}

// installEnvModule installs the 'env' Lua module. The current
// environment is captured from app.Environment() at install time.
func (p *Provider) installEnvModule(app provider.Application) error {
	return envlua.New(envlua.Bindings{Environment: app.Environment()}).Install(p.env)
}

// installEventsModule installs the 'events' Lua module. Uses the
// provider.Application itself as the emitter — it forwards to the
// app's events.Bus, so Lua-emitted events reach Go subscribers
// registered via app.On.
func (p *Provider) installEventsModule(app provider.Application) error {
	return eventslua.New(eventslua.Bindings{Emitter: app}).Install(p.env)
}

// installLogModule installs the 'log' Lua module. hex/log delegates
// to slog.Default at call time, so no container lookup is needed —
// the module is stateless.
func (p *Provider) installLogModule() error {
	return loglua.New(loglua.Bindings{}).Install(p.env)
}

// installErrorsModule installs the static 'errors' Lua module. It is
// stateless and wraps hex/errors directly, so no container lookup is needed.
func (p *Provider) installErrorsModule() error {
	return errorslua.New(errorslua.Bindings{}).Install(p.env)
}

// Shutdown closes the shared Lua environment.
func (p *Provider) Shutdown(_ context.Context, _ provider.Application) error {
	if p.env == nil {
		return nil
	}

	return p.env.Close()
}

// Compile-time confirmation the provider participates in shutdown.
var _ provider.Shutdowner = (*Provider)(nil)
