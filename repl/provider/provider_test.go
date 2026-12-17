package provider_test

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	glua "github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/config"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/env"
	"github.com/jordanbrauer/hex/events"
	hexlua "github.com/jordanbrauer/hex/lua"
	luaprovider "github.com/jordanbrauer/hex/lua/provider"
	"github.com/jordanbrauer/hex/model"
	modelprovider "github.com/jordanbrauer/hex/model/provider"
	hexprovider "github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/repl"
	replprovider "github.com/jordanbrauer/hex/repl/provider"
)

//go:embed testdata
var fixtureFS embed.FS

type fixtureWidget struct {
	ID string `model:"primary"`
}

type recordingApp struct {
	makeCalls  int
	singletons map[string]bool
}

func (a *recordingApp) Bind(string, container.Factory) {}

func (a *recordingApp) Singleton(name string, _ container.Factory) {
	if a.singletons == nil {
		a.singletons = map[string]bool{}
	}

	a.singletons[name] = true
}

func (a *recordingApp) Make(string) (any, error) {
	a.makeCalls++

	return nil, errors.New("unexpected Make")
}

func (a *recordingApp) On(string, events.Subscriber) func() { return func() {} }

func (a *recordingApp) Emit(string, ...any) error { return nil }

func (a *recordingApp) Environment() env.Environment { return env.Test }

type configFixtureProvider struct {
	hexprovider.Base

	fsys fs.FS
}

func (p *configFixtureProvider) Register(app hexprovider.Application) error {
	store, err := config.Load(config.Config{Sources: []fs.FS{p.fsys}})
	if err != nil {
		return err
	}

	app.Singleton("config", func(*container.Container) (any, error) {
		return store, nil
	})

	return nil
}

type usersProvider struct {
	hexprovider.Base
}

func (p *usersProvider) Register(app hexprovider.Application) error {
	env, err := container.Make[*hexlua.Environment](app, "lua")
	if err != nil {
		return err
	}

	env.PreloadModule("users", func(L *glua.LState) int {
		mod := L.SetFuncs(L.NewTable(), map[string]glua.LGFunction{
			"count": func(L *glua.LState) int {
				L.Push(glua.LNumber(42))

				return 1
			},
		})
		L.Push(mod)

		return 1
	})

	return nil
}

func fixtureSub(t *testing.T, name string) fs.FS {
	t.Helper()

	sub, err := fs.Sub(fixtureFS, name)
	if err != nil {
		t.Fatalf("fs.Sub(%q): %v", name, err)
	}

	return sub
}

func bootedApp(t *testing.T, environment env.Environment, providers ...hexprovider.Service) *hex.App {
	t.Helper()

	app := hex.New(hex.WithEnvironment(environment))

	if err := app.Register(providers...); err != nil {
		t.Fatalf("register: %v", err)
	}

	if err := app.Bootstrap(context.Background()); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = app.Shutdown(context.Background()) })

	return app
}

func luaEnvOf(t *testing.T, app *hex.App) *hexlua.Environment {
	t.Helper()

	luaEnv, err := container.Make[*hexlua.Environment](app, "lua")
	if err != nil {
		t.Fatalf("resolve lua environment: %v", err)
	}

	return luaEnv
}

func serviceOf(t *testing.T, app *hex.App) *replprovider.Service {
	t.Helper()

	service, err := container.Make[*replprovider.Service](app, replprovider.DefaultBinding)
	if err != nil {
		t.Fatalf("resolve repl service: %v", err)
	}

	return service
}

func TestProvider_registerBindsSurfaceAndRegistriesWithoutMake(t *testing.T) {
	app := &recordingApp{}
	provider := replprovider.Repl(replprovider.WithAppName("shop"))

	if err := provider.Register(app); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if app.makeCalls != 0 {
		t.Errorf("Register called Make %d times, want 0", app.makeCalls)
	}

	for _, name := range []string{
		replprovider.DefaultBinding,
		replprovider.DefaultBinding + ".commands",
		replprovider.DefaultBinding + ".hud",
		replprovider.DefaultBinding + ".hooks",
		replprovider.DefaultBinding + ".keymaps",
		replprovider.DefaultBinding + ".browser",
	} {
		if !app.singletons[name] {
			t.Errorf("Register did not bind %q", name)
		}
	}

	service := provider.Service()
	if service == nil {
		t.Fatal("Service() is nil after Register")
	}

	if service.Booted() {
		t.Error("Register booted the REPL service")
	}

	if service.Adapter() != nil || service.Scope() != nil || service.Env() != nil {
		t.Error("Register resolved runtime resources before Boot")
	}

	if service.Commands() == nil || service.HUD() == nil || service.Hooks() == nil || service.Keymaps() == nil || service.Browser() == nil {
		t.Error("Register did not create all REPL registries")
	}

	if _, err := service.ComponentOptions(""); err == nil {
		t.Error("ComponentOptions succeeded before Boot")
	}
}

func TestProvider_bootNoOpsWithoutOptionalDependencies(t *testing.T) {
	provider := replprovider.Repl(replprovider.WithAppName("demo"))
	app := bootedApp(t, env.Test, &luaprovider.Provider{}, provider)
	service := serviceOf(t, app)

	assertServiceRuntime(t, service, "demo", "test", "teal")
	if service.Catalog() != nil {
		t.Error("Catalog is non-nil without a model catalog binding")
	}

	if service.Banner() != "" {
		t.Errorf("Banner = %q, want empty", service.Banner())
	}

	if service.Env() != luaEnvOf(t, app) {
		t.Error("service did not resolve the shared Lua environment")
	}

	if service.Booted() != true {
		t.Error("service not marked booted")
	}

	err := service.Env().ExecString(`
		local repl = require("repl")
		if type(repl.command) ~= "function" then error("require(\"repl\") not installed") end
	`, "require_repl.lua")
	if err != nil {
		t.Fatalf("require(\"repl\") after Boot: %v", err)
	}

	opts, err := service.ComponentOptions("")
	if err != nil {
		t.Fatalf("ComponentOptions: %v", err)
	}

	if len(opts.Modes) != 3 || opts.Modes[0].Name != "teal" {
		t.Errorf("Modes = %+v, want teal first of three", opts.Modes)
	}

	if opts.Catalog != nil {
		t.Error("component options carry a catalog without a model binding")
	}

	if opts.Evaluator == nil || opts.Completer == nil {
		t.Error("component options missing adapter evaluator/completer")
	}

	if opts.CommandRegistry != service.Commands() || opts.HUD != service.HUD() ||
		opts.Hooks != service.Hooks() || opts.Keymaps != service.Keymaps() || opts.Browser != service.Browser() {
		t.Error("component options do not share the service registries")
	}
}

func TestProvider_bootResolvesConfigCatalogHooksAndBanner(t *testing.T) {
	provider := replprovider.Repl(
		replprovider.WithAppName("shop"),
		replprovider.WithHooks(fixtureSub(t, "testdata/hooks")),
	)

	app := bootedApp(t, env.Production,
		&luaprovider.Provider{},
		&configFixtureProvider{fsys: fixtureSub(t, "testdata/config")},
		&modelprovider.Provider{Models: []model.Definition{model.Define[fixtureWidget]()}},
		provider,
	)

	service := serviceOf(t, app)
	assertServiceRuntime(t, service, "shop", "production", "lua")

	if !strings.Contains(service.Banner(), "PRODUCTION") {
		t.Errorf("Banner = %q, want production warning", service.Banner())
	}

	catalog, err := container.Make[*model.Catalog](app, "models")
	if err != nil {
		t.Fatalf("resolve model catalog: %v", err)
	}

	wantActions := 0
	for _, schema := range catalog.Models() {
		wantActions += len(schema.Actions())
	}

	if service.Catalog() == nil {
		t.Fatal("Catalog is nil with a model binding")
	}

	if got := service.Catalog().ModelCount(); got != catalog.Len() {
		t.Errorf("ModelCount = %d, want %d", got, catalog.Len())
	}

	if got := service.Catalog().ActionCount(); got != wantActions {
		t.Errorf("ActionCount = %d, want %d", got, wantActions)
	}

	metadata, ok := service.Catalog().(repl.ModelCatalog)
	if !ok {
		t.Fatal("provider catalog adapter does not implement repl.ModelCatalog")
	}

	models := metadata.Models()
	if len(models) != catalog.Len() {
		t.Fatalf("catalog metadata models = %d, want %d", len(models), catalog.Len())
	}

	if models[0].Name != "fixtureWidget" || len(models[0].Actions) == 0 {
		t.Errorf("catalog metadata = %+v, want fixtureWidget with actions", models[0])
	}

	assertHookRegistrations(t, service)
	assertFixtureCommandResults(t, service)

	opts, err := service.ComponentOptions("")
	if err != nil {
		t.Fatalf("ComponentOptions: %v", err)
	}

	if opts.Modes[0].Name != "lua" {
		t.Errorf("default mode = %q, want lua", opts.Modes[0].Name)
	}

	if opts.AppName != "shop" || opts.Env != "production" {
		t.Errorf("component metadata = app=%q env=%q", opts.AppName, opts.Env)
	}

	if opts.Catalog == nil || opts.Catalog.ModelCount() != catalog.Len() {
		t.Error("component options did not carry catalog metadata")
	}

	if !strings.Contains(opts.Banner, "PRODUCTION") {
		t.Errorf("component banner = %q, want production warning", opts.Banner)
	}

	override, err := service.ComponentOptions("fennel")
	if err != nil {
		t.Fatalf("ComponentOptions(fennel): %v", err)
	}

	if override.Modes[0].Name != "fennel" {
		t.Errorf("override default mode = %q, want fennel", override.Modes[0].Name)
	}
}

func assertServiceRuntime(t *testing.T, service *replprovider.Service, appName, envLabel, mode string) {
	t.Helper()

	if service.AppName() != appName {
		t.Errorf("AppName = %q, want %q", service.AppName(), appName)
	}

	if service.EnvLabel() != envLabel {
		t.Errorf("EnvLabel = %q, want %q", service.EnvLabel(), envLabel)
	}

	if service.Mode() != mode {
		t.Errorf("Mode = %q, want %q", service.Mode(), mode)
	}

	if service.Adapter() == nil || service.Scope() == nil {
		t.Error("Boot did not create the Lua adapter and hook scope")
	}
}

func assertHookRegistrations(t *testing.T, service *replprovider.Service) {
	t.Helper()

	for _, name := range []string{"hello", "tealcmd"} {
		if _, ok := service.Commands().Lookup(name); !ok {
			t.Errorf("command %q not loaded from hook fixture", name)
		}
	}

	segments := map[string]bool{}
	for _, seg := range service.HUD().Segments() {
		segments[seg.Name] = true
	}

	for _, name := range []string{"fixture_hud", "teal_hud"} {
		if !segments[name] {
			t.Errorf("HUD segment %q not loaded from hook fixture", name)
		}
	}

	if _, ok := service.Keymaps().Lookup("ctrl-r"); !ok {
		t.Error("keymap ctrl-r not loaded from hook fixture")
	}

	errs := service.Hooks().Emit(repl.EventSubmit, repl.HookEvent{Input: "line", Mode: "lua"})
	if len(errs) != 0 {
		t.Fatalf("submit hook errors: %v", errs)
	}

	if got := service.Env().GetGlobal("last_submit").String(); got != "line|lua" {
		t.Errorf("last_submit = %q, want line|lua", got)
	}
}

func assertFixtureCommandResults(t *testing.T, service *replprovider.Service) {
	t.Helper()

	for _, tc := range []struct {
		line string
		want string
	}{
		{":hello bob", "hello bob (lua)"},
		{":tealcmd", "teal-command"},
	} {
		result := service.Commands().Execute(repl.CommandContext{AppName: "shop", Mode: "lua"}, tc.line)
		if result.Err != "" || result.Output != tc.want {
			t.Errorf("Execute(%q) = %+v, want output %q", tc.line, result, tc.want)
		}
	}
}

func TestProvider_shutdownCleansScopeAndSupportsReload(t *testing.T) {
	provider := replprovider.Repl(
		replprovider.WithAppName("demo"),
		replprovider.WithHooks(fixtureSub(t, "testdata/hooks")),
	)

	app := bootedApp(t, env.Test, &luaprovider.Provider{}, provider)
	service := serviceOf(t, app)
	luaEnv := luaEnvOf(t, app)

	if _, ok := service.Commands().Lookup("hello"); !ok {
		t.Fatal("fixture command missing before Shutdown")
	}

	if err := provider.Shutdown(context.Background(), app); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	assertShutdownCleanup(t, service, luaEnv)

	if err := provider.Shutdown(context.Background(), app); err != nil {
		t.Errorf("second Shutdown: %v", err)
	}

	if err := provider.Boot(context.Background(), app); err != nil {
		t.Fatalf("reload Boot: %v", err)
	}

	if !service.Booted() {
		t.Error("reload Boot did not mark service booted")
	}

	if _, ok := service.Commands().Lookup("hello"); !ok {
		t.Error("reload Boot did not load fixture hooks")
	}

	if err := luaEnv.ExecString(`require("repl")`, "reload_require.lua"); err != nil {
		t.Errorf("require(\"repl\") after reload: %v", err)
	}

	if err := provider.Shutdown(context.Background(), app); err != nil {
		t.Fatalf("Shutdown after reload: %v", err)
	}

	assertShutdownCleanup(t, service, luaEnv)
}

func assertShutdownCleanup(t *testing.T, service *replprovider.Service, luaEnv *hexlua.Environment) {
	t.Helper()

	if service.Booted() {
		t.Error("service still marked booted after Shutdown")
	}

	if service.Adapter() != nil || service.Scope() != nil || service.Env() != nil {
		t.Error("Shutdown left runtime resources attached")
	}

	if _, err := service.ComponentOptions(""); err == nil {
		t.Error("ComponentOptions succeeded after Shutdown")
	}

	for _, name := range []string{"hello", "tealcmd"} {
		if _, ok := service.Commands().Lookup(name); ok {
			t.Errorf("command %q leaked past Shutdown", name)
		}
	}

	for _, seg := range service.HUD().Segments() {
		if seg.Name == "fixture_hud" || seg.Name == "teal_hud" {
			t.Errorf("HUD segment %q leaked past Shutdown", seg.Name)
		}
	}

	if _, ok := service.Keymaps().Lookup("ctrl-r"); ok {
		t.Error("keymap leaked past Shutdown")
	}

	if err := luaEnv.ExecString(`assert(1 + 1 == 2)`, "env_open.lua"); err != nil {
		t.Errorf("shared env unusable after Shutdown: %v", err)
	}

	if err := luaEnv.ExecString(`
		if pcall(function() require("repl") end) then
			error("require(\"repl\") still resolves after Shutdown")
		end
	`, "require_closed.lua"); err != nil {
		t.Errorf("require(\"repl\") after Shutdown: %v", err)
	}
}

func TestProvider_bootFailureCleansPartialHookState(t *testing.T) {
	app := hex.New(hex.WithEnvironment(env.Test))
	luaProvider := &luaprovider.Provider{}
	provider := replprovider.Repl(replprovider.WithHooks(fixtureSub(t, "testdata/bad")))

	if err := app.Register(luaProvider, provider); err != nil {
		t.Fatalf("register: %v", err)
	}

	if err := luaProvider.Register(app); err != nil {
		t.Fatalf("lua Register: %v", err)
	}

	if err := provider.Register(app); err != nil {
		t.Fatalf("repl Register: %v", err)
	}

	luaEnv := luaEnvOf(t, app)
	t.Cleanup(func() { _ = luaEnv.Close() })

	err := provider.Boot(context.Background(), app)
	if err == nil {
		t.Fatal("Boot succeeded with a failing hook fixture")
	}

	for _, want := range []string{"20_broken.lua", "provider hook boom"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Boot error = %q, want it to contain %q", err, want)
		}
	}

	service := provider.Service()
	if service.Booted() {
		t.Error("failed Boot marked service booted")
	}

	if service.Adapter() != nil || service.Scope() != nil {
		t.Error("failed Boot left adapter/scope attached")
	}

	if _, ok := service.Commands().Lookup("partial"); ok {
		t.Error("partial hook command leaked after failed Boot")
	}

	if len(service.HUD().Segments()) != 0 || len(service.Keymaps().Keys()) != 0 {
		t.Error("partial hook registrations leaked after failed Boot")
	}

	if err := luaEnv.ExecString(`assert(1 + 1 == 2)`, "env_open.lua"); err != nil {
		t.Errorf("shared env unusable after failed Boot: %v", err)
	}

	if err := luaEnv.ExecString(`
		if pcall(function() require("repl") end) then
			error("require(\"repl\") still resolves after failed Boot")
		end
	`, "require_closed.lua"); err != nil {
		t.Errorf("require(\"repl\") after failed Boot: %v", err)
	}
}

func TestProvider_bootFailsWithoutLuaEnvironment(t *testing.T) {
	app := hex.New(hex.WithEnvironment(env.Test))
	provider := replprovider.Repl()

	if err := app.Register(provider); err != nil {
		t.Fatalf("register: %v", err)
	}

	err := app.Bootstrap(context.Background())
	if err == nil || !strings.Contains(err.Error(), "resolve lua environment") {
		t.Fatalf("Bootstrap error = %v, want resolve lua environment", err)
	}
}

type uiContributionProvider struct {
	hexprovider.Base
}

func (p *uiContributionProvider) Register(app hexprovider.Application) error {
	app.Singleton("test.ui", func(*container.Container) (any, error) { return p, nil })

	return nil
}

func (p *uiContributionProvider) Boot(_ context.Context, app hexprovider.Application) error {
	hud, err := container.Make[*repl.HUDRegistry](app, replprovider.DefaultBinding+".hud")
	if err != nil {
		return err
	}

	if err := hud.Register(repl.HUDSegment{
		Name:  "framework_hud",
		Order: -50,
		Align: repl.HUDAlignCenter,
		Render: func(ctx repl.HUDContext) string {
			return "framework:" + ctx.Mode
		},
	}); err != nil {
		return err
	}

	browser, err := container.Make[*repl.BrowserRegistry](app, replprovider.DefaultBinding+".browser")
	if err != nil {
		return err
	}

	return browser.Register(repl.ModelMetadata{
		Name:  "Plugin",
		Table: "plugins",
		Actions: []repl.ActionMetadata{
			{Name: "ping", Description: "Ping plugin", Kind: "custom"},
		},
	})
}

func TestProvider_goProvidersContributeHUDSegmentsAndBrowserMetadata(t *testing.T) {
	provider := replprovider.Repl(
		replprovider.WithAppName("shop"),
		replprovider.WithHooks(fixtureSub(t, "testdata/hooks")),
	)

	app := bootedApp(t, env.Test,
		&luaprovider.Provider{},
		&modelprovider.Provider{Models: []model.Definition{model.Define[fixtureWidget]()}},
		&uiContributionProvider{},
		provider,
	)

	service := serviceOf(t, app)

	segmentNames := make([]string, 0)
	for _, seg := range service.HUD().Segments() {
		segmentNames = append(segmentNames, seg.Name)
	}

	joined := strings.Join(segmentNames, ",")
	for _, want := range []string{"framework_hud", "fixture_hud", "teal_hud"} {
		if !strings.Contains(joined, want) {
			t.Errorf("HUD segments %v missing provider/Lua contribution %q", segmentNames, want)
		}
	}

	renderedHUD := service.HUD().Render(repl.HUDContext{
		AppName: "shop",
		Env:     "test",
		Mode:    "teal",
		Catalog: service.Catalog(),
		Width:   120,
	})
	if !strings.Contains(renderedHUD, "framework:teal") {
		t.Errorf("HUD render missing framework segment: %q", renderedHUD)
	}

	if !strings.Contains(renderedHUD, "fixture: shop") {
		t.Errorf("HUD render missing Lua fixture segment: %q", renderedHUD)
	}

	models := service.Browser().Models()
	if len(models) != 1 || models[0].Name != "Plugin" || len(models[0].Actions) != 1 {
		t.Fatalf("provider browser metadata = %+v, want Plugin/ping", models)
	}

	opts, err := service.ComponentOptions("")
	if err != nil {
		t.Fatalf("ComponentOptions: %v", err)
	}

	component := repl.New(opts)
	component = component.SetViewMode(repl.ViewFull)
	component = sizeModel(t, component, 100, 16)

	next, _ := component.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	component = next.(repl.Model)

	view := stripANSI(component.View())
	for _, want := range []string{
		"Model browser",
		"Plugin (plugins)",
		"- ping [custom] — Ping plugin",
		"fixtureWidget",
		"framework:teal",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("provider component full view missing %q:\n%s", want, view)
		}
	}
}

var ansiPattern = regexp.MustCompile("\x1b\\[[0-9;]*m")

func stripANSI(text string) string {
	return ansiPattern.ReplaceAllString(text, "")
}

func sizeModel(t *testing.T, model repl.Model, width, height int) repl.Model {
	t.Helper()

	next, _ := model.Update(tea.WindowSizeMsg{Width: width, Height: height})

	return next.(repl.Model)
}
