// Package provider wires hex/repl into a hex application as an optional,
// first-class service provider and standalone command.
//
// Register binds the shared REPL surface service and its command, HUD, hook,
// keymap, and browser metadata registries into the container without starting
// UI or performing I/O. Boot resolves the shared Lua environment, optional
// config store and model catalog, builds the repl/lua adapter and hook scope,
// installs require("repl"), and loads embedded app/repl hook scripts from the
// configured fs.FS. Shutdown closes the hook scope and adapter without closing
// the shared Lua environment, which is owned by hex/lua/provider.
//
// Generated applications register Repl() in app/boot.go and mount Command(app)
// in app/command/root.go. No app/repl/*.{lua,tl,fnl} scripts are generated;
// applications embed their own scripts and pass them with WithHooks or
// Provider.Hooks.
package provider

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/jordanbrauer/hex/config"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/env"
	hexlua "github.com/jordanbrauer/hex/lua"
	luarepl "github.com/jordanbrauer/hex/lua/repl"
	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/repl"
	repllua "github.com/jordanbrauer/hex/repl/lua"
)

const (
	// DefaultBinding is the container key for the *Service bound by Provider.
	DefaultBinding = "repl"

	// DefaultLuaBinding is the container key for the shared
	// *hex/lua.Environment resolved during Boot.
	DefaultLuaBinding = "lua"

	// DefaultConfigBinding is the container key for the optional *config.Store
	// consulted for repl.mode during Boot.
	DefaultConfigBinding = "config"

	// DefaultModelBinding is the container key for the optional *model.Catalog
	// used for HUD and command model/action counts.
	DefaultModelBinding = "models"
)

// Option configures a Provider constructed with New or Repl.
type Option func(*Provider)

// WithHooks sets the optional embedded app/repl hook script filesystem. The
// filesystem may contain an app/repl directory or be rooted at app/repl; every
// *.lua, *.tl, and *.fnl script loads in lexical path order during Boot.
func WithHooks(fsys fs.FS) Option {
	return func(p *Provider) { p.Hooks = fsys }
}

// WithAppName overrides the application name shown in prompts, modes, and the
// HUD. The default is the running executable's basename.
func WithAppName(name string) Option {
	return func(p *Provider) { p.AppName = name }
}

// WithMode overrides the default REPL language ("teal", "lua", or "fennel",
// plus "tl" and "fnl" aliases). The default reads repl.mode from config and
// falls back to Teal.
func WithMode(mode string) Option {
	return func(p *Provider) { p.Mode = mode }
}

// WithBanner sets extra text shown at the top of a REPL session. A production
// environment warning is appended when the app runs in production.
func WithBanner(banner string) Option {
	return func(p *Provider) { p.Banner = banner }
}

// WithCatalog overrides the optional model catalog metadata source. By default
// Boot adapts the *model.Catalog bound under "models" when present.
func WithCatalog(catalog repl.Catalog) Option {
	return func(p *Provider) { p.Catalog = catalog }
}

// Provider wires the REPL surface service, hook scope, Lua adapter, and
// standalone command into a hex application.
type Provider struct {
	provider.Base

	// Binding is the container key for the *Service. Defaults to
	// DefaultBinding ("repl").
	Binding string

	// LuaBinding is the container key for the shared *hex/lua.Environment.
	// Defaults to DefaultLuaBinding ("lua").
	LuaBinding string

	// ConfigBinding is the container key for the optional *config.Store.
	// Defaults to DefaultConfigBinding ("config").
	ConfigBinding string

	// ModelBinding is the container key for the optional *model.Catalog.
	// Defaults to DefaultModelBinding ("models").
	ModelBinding string

	// Hooks is the optional embedded app/repl hook script filesystem. Nil is a
	// no-op: require("repl") is still installed, but no scripts load.
	Hooks fs.FS

	// AppName overrides the application name shown in prompts and the HUD.
	// Empty uses the running executable's basename, then "app".
	AppName string

	// Mode overrides the default REPL language. Empty reads repl.mode from
	// config and falls back to Teal.
	Mode string

	// Banner adds extra text to the REPL startup banner. A production
	// environment warning is appended when the app runs in production.
	Banner string

	// Catalog optionally overrides the model catalog metadata source used for
	// HUD and command counts. Nil adapts the *model.Catalog binding when one is
	// present.
	Catalog repl.Catalog

	service *Service
}

// New constructs a Provider configured by opts.
func New(opts ...Option) *Provider {
	p := &Provider{}
	for _, opt := range opts {
		if opt != nil {
			opt(p)
		}
	}

	return p
}

// Repl returns a Provider configured by opts. It is the factory generated
// applications call from app/provider/repl.go.
func Repl(opts ...Option) *Provider {
	return New(opts...)
}

// Service returns the surface service bound by Register, or nil before
// Register runs.
func (p *Provider) Service() *Service {
	return p.service
}

// binding returns the configured container key for *Service.
func (p *Provider) binding() string {
	if p.Binding != "" {
		return p.Binding
	}

	return DefaultBinding
}

// luaBinding returns the configured container key for the Lua environment.
func (p *Provider) luaBinding() string {
	if p.LuaBinding != "" {
		return p.LuaBinding
	}

	return DefaultLuaBinding
}

// configBinding returns the configured container key for the config store.
func (p *Provider) configBinding() string {
	if p.ConfigBinding != "" {
		return p.ConfigBinding
	}

	return DefaultConfigBinding
}

// modelBinding returns the configured container key for the model catalog.
func (p *Provider) modelBinding() string {
	if p.ModelBinding != "" {
		return p.ModelBinding
	}

	return DefaultModelBinding
}

// Register creates the shared REPL surface service and binds it along with its
// command, HUD, hook, keymap, and browser metadata registries into the
// container. It does no I/O, starts no UI or goroutine, and never calls
// container.Make: runtime dependencies resolve in Boot.
func (p *Provider) Register(app provider.Application) error {
	service := &Service{
		commands: repl.NewCommandRegistry(),
		hud:      repl.NewHUDRegistry(),
		hooks:    repl.NewHookRegistry(),
		keymaps:  repl.NewKeymapRegistry(),
		browser:  repl.NewBrowserRegistry(),
	}

	p.service = service

	binding := p.binding()

	app.Singleton(binding, func(*container.Container) (any, error) {
		return service, nil
	})
	app.Singleton(binding+".commands", func(*container.Container) (any, error) {
		return service.Commands(), nil
	})
	app.Singleton(binding+".hud", func(*container.Container) (any, error) {
		return service.HUD(), nil
	})
	app.Singleton(binding+".hooks", func(*container.Container) (any, error) {
		return service.Hooks(), nil
	})
	app.Singleton(binding+".keymaps", func(*container.Container) (any, error) {
		return service.Keymaps(), nil
	})
	app.Singleton(binding+".browser", func(*container.Container) (any, error) {
		return service.Browser(), nil
	})

	return nil
}

// Boot resolves the shared Lua environment, optional config store, optional
// model catalog, and hook filesystem; builds the repl/lua adapter and hook
// scope; installs require("repl"); and loads embedded hook scripts. Any failure
// closes the partially-built scope and adapter before returning.
func (p *Provider) Boot(_ context.Context, app provider.Application) error {
	service := p.service
	if service == nil {
		return errors.New("repl/provider: Boot called before Register")
	}

	if err := service.Close(); err != nil {
		return fmt.Errorf("repl/provider: close previous runtime: %w", err)
	}

	luaEnv, err := container.Make[*hexlua.Environment](app, p.luaBinding())
	if err != nil {
		return fmt.Errorf("repl/provider: resolve lua environment %q: %w", p.luaBinding(), err)
	}

	if luaEnv == nil {
		return fmt.Errorf("repl/provider: lua environment %q is nil", p.luaBinding())
	}

	appName := p.resolveAppName()
	mode := p.resolveMode(app)
	banner := p.resolveBanner(app.Environment())
	catalog := p.resolveCatalog(app)

	adapter, err := repllua.NewAdapter(luaEnv, repllua.AdapterOptions{
		AppName: appName,
		Mode:    toLuaMode(mode),
	})
	if err != nil {
		return fmt.Errorf("repl/provider: create lua adapter: %w", err)
	}

	scope := repllua.NewScope(repllua.Target{
		Commands: service.commands,
		HUD:      service.hud,
		Hooks:    service.hooks,
		Keymaps:  service.keymaps,
	})

	if err := scope.Install(luaEnv); err != nil {
		_ = adapter.Close()

		return fmt.Errorf("repl/provider: install hook scope: %w", err)
	}

	if p.Hooks != nil {
		if err := scope.LoadFS(p.Hooks); err != nil {
			closeErr := scope.Close()
			_ = adapter.Close()

			return errors.Join(fmt.Errorf("repl/provider: load hooks: %w", err), closeErr)
		}
	}

	service.setRuntime(runtimeState{
		env:      luaEnv,
		adapter:  adapter,
		scope:    scope,
		catalog:  catalog,
		appName:  appName,
		envLabel: app.Environment().String(),
		mode:     mode,
		banner:   banner,
	})

	return nil
}

// Shutdown closes the REPL hook scope and Lua adapter without closing the
// shared *hex/lua.Environment. It is idempotent and safe before Boot.
func (p *Provider) Shutdown(context.Context, provider.Application) error {
	if p.service == nil {
		return nil
	}

	return p.service.Close()
}

// resolveAppName picks the configured name, then the executable basename.
func (p *Provider) resolveAppName() string {
	if name := strings.TrimSpace(p.AppName); name != "" {
		return name
	}

	return binaryName()
}

// resolveMode picks the default language: explicit Mode, then repl.mode from
// the optional config store, then Teal.
func (p *Provider) resolveMode(app provider.Application) string {
	if mode, ok := parseMode(p.Mode); ok {
		return mode
	}

	store, err := container.Make[*config.Store](app, p.configBinding())
	if err == nil && store != nil {
		if mode, ok := parseMode(store.String("repl.mode")); ok {
			return mode
		}
	}

	return "teal"
}

// resolveCatalog adapts the optional model catalog binding to repl.Catalog.
func (p *Provider) resolveCatalog(app provider.Application) repl.Catalog {
	if p.Catalog != nil {
		return p.Catalog
	}

	catalog, err := container.Make[*model.Catalog](app, p.modelBinding())
	if err != nil || catalog == nil {
		return nil
	}

	return modelCatalog{catalog: catalog}
}

// resolveBanner returns the configured banner plus the production warning.
func (p *Provider) resolveBanner(environment env.Environment) string {
	banner := strings.TrimSpace(p.Banner)

	if environment != env.Production {
		return banner
	}

	warning := "\u26a0  connected to PRODUCTION \u2014 writes are real."
	if banner == "" {
		return warning
	}

	return banner + "\n" + warning
}

// parseMode normalizes a language mode name or alias to its canonical name.
func parseMode(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "teal", "tl":
		return "teal", true
	case "lua":
		return "lua", true
	case "fennel", "fnl":
		return "fennel", true
	default:
		return "", false
	}
}

// toLuaMode maps a canonical mode string to lua/repl's Mode.
func toLuaMode(mode string) luarepl.Mode {
	switch mode {
	case "lua":
		return luarepl.ModeLua
	case "fennel":
		return luarepl.ModeFennel
	default:
		return luarepl.ModeTeal
	}
}

// binaryName returns the executable's basename for prompts and the HUD,
// falling back to "app" when argv is unavailable.
func binaryName() string {
	if len(os.Args) == 0 || os.Args[0] == "" {
		return "app"
	}

	name := filepath.Base(os.Args[0])
	if name == "" || name == "." || name == "/" {
		return "app"
	}

	return name
}

// Compile-time confirmation the provider participates in both lifecycle phases.
var (
	_ provider.Service    = (*Provider)(nil)
	_ provider.Shutdowner = (*Provider)(nil)
)

// runtimeState holds the container-resolved runtime resources owned by Boot.
type runtimeState struct {
	env      *hexlua.Environment
	adapter  *repllua.Adapter
	scope    *repllua.Scope
	catalog  repl.Catalog
	appName  string
	envLabel string
	mode     string
	banner   string
}

// modelCatalog adapts *model.Catalog's cached metadata to repl.Catalog and
// repl.ModelCatalog.
type modelCatalog struct {
	catalog *model.Catalog
}

// Compile-time confirmation the adapter supplies both count and metadata
// catalog capabilities.
var _ repl.ModelCatalog = modelCatalog{}

// ModelCount returns the number of registered model schemas.
func (c modelCatalog) ModelCount() int {
	if c.catalog == nil {
		return 0
	}

	return c.catalog.Len()
}

// ActionCount returns the total number of actions across registered models.
func (c modelCatalog) ActionCount() int {
	if c.catalog == nil {
		return 0
	}

	total := 0
	for _, schema := range c.catalog.Models() {
		total += len(schema.Actions())
	}

	return total
}

// Models returns cached model/action metadata in catalog registration and
// action order. It only reads the in-memory model.Catalog and never queries a
// database.
func (c modelCatalog) Models() []repl.ModelMetadata {
	if c.catalog == nil {
		return nil
	}

	schemas := c.catalog.Models()
	out := make([]repl.ModelMetadata, 0, len(schemas))

	for _, schema := range schemas {
		actions := schema.Actions()
		metaActions := make([]repl.ActionMetadata, 0, len(actions))

		for _, action := range actions {
			metaActions = append(metaActions, repl.ActionMetadata{
				Name:          action.Name,
				Description:   action.Description,
				Kind:          string(action.Kind),
				Transactional: action.Transactional,
			})
		}

		out = append(out, repl.ModelMetadata{
			Name:       schema.Name(),
			Table:      schema.Table(),
			Collection: schema.Collection(),
			Actions:    metaActions,
		})
	}

	return out
}
