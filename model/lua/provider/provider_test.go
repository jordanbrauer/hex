package provider_test

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/env"
	hexlua "github.com/jordanbrauer/hex/lua"
	luaprovider "github.com/jordanbrauer/hex/lua/provider"
	"github.com/jordanbrauer/hex/model"
	modellua "github.com/jordanbrauer/hex/model/lua"
	modelluaprovider "github.com/jordanbrauer/hex/model/lua/provider"
	modelprovider "github.com/jordanbrauer/hex/model/provider"
	hexprovider "github.com/jordanbrauer/hex/provider"
	replprovider "github.com/jordanbrauer/hex/repl/provider"
)

func bootedApp(t *testing.T, providers ...hexprovider.Service) *hex.App {
	t.Helper()

	app := hex.New(hex.WithEnvironment(env.Test))

	if err := app.Register(providers...); err != nil {
		t.Fatalf("register: %v", err)
	}

	if err := app.Bootstrap(context.Background()); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = app.Shutdown(context.Background()) })

	return app
}

func seededRepo() *widgetRepo {
	repo := newWidgetRepo()
	repo.records["w1"] = Widget{
		ID:     "w1",
		Name:   "Sprocket",
		Secret: "top-secret",
	}

	return repo
}

func modelApp(t *testing.T, provider *modelluaprovider.Provider) *hex.App {
	t.Helper()

	if provider == nil {
		provider = &modelluaprovider.Provider{}
	}

	repo := seededRepo()

	return bootedApp(t,
		&luaprovider.Provider{},
		&modelprovider.Provider{Models: []model.Definition{
			model.Define[Widget](model.WithRepository(repo)),
		}},
		provider,
		replprovider.Repl(),
	)
}

func luaEnvOf(t *testing.T, app *hex.App) *hexlua.Environment {
	t.Helper()

	env, err := app.Container().Make("lua")
	if err != nil {
		t.Fatalf("container Make lua: %v", err)
	}

	luaEnv, ok := env.(*hexlua.Environment)
	if !ok {
		t.Fatalf("lua binding = %T", env)
	}

	return luaEnv
}

func TestProvider_installsModelModulesIntoSharedEnvironment(t *testing.T) {
	app := modelApp(t, nil)
	luaEnv := luaEnvOf(t, app)

	stub := luaEnv.Types()["widgets"]
	if stub == "" {
		t.Fatal("widgets Teal stub was not registered on the shared environment")
	}

	for _, want := range []string{
		"local record widgets",
		"show: function(widget_id: string, include: {string})",
		"local record widget_page",
		"filters: {string:any}",
	} {
		if !strings.Contains(stub, want) {
			t.Errorf("widgets stub missing %q:\n%s", want, stub)
		}
	}

	if err := luaEnv.ExecString(fixture(t, "show.lua"), "show.lua"); err != nil {
		t.Fatalf("show.lua: %v", err)
	}
}

func TestProvider_runCommandInvokesModelAction(t *testing.T) {
	app := modelApp(t, nil)
	luaEnv := luaEnvOf(t, app)

	var out bytes.Buffer
	luaEnv.SetStdout(&out)

	cmd := luaprovider.RunCommand(app)
	cmd.SetArgs([]string{"-c", fixture(t, "run_command.lua")})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)

	if err := cmd.Execute(); err != nil {
		t.Fatalf("run command: %v", err)
	}

	if strings.TrimSpace(out.String()) != "Sprocket" {
		t.Errorf("run output = %q, want Sprocket", out.String())
	}
}

func TestProvider_replCommandInvokesModelActionWithTealStub(t *testing.T) {
	app := modelApp(t, nil)

	var out, errOut bytes.Buffer
	luaEnvOf(t, app).SetStdout(&out)

	cmd := replprovider.Command(app)

	cmd.SetArgs([]string{"--mode", "teal"})
	cmd.SetIn(strings.NewReader(fixture(t, "repl_input.txt")))
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)

	if err := cmd.Execute(); err != nil {
		t.Fatalf("repl command: %v", err)
	}

	if !strings.Contains(out.String(), "Sprocket") {
		t.Errorf("repl output = %q, want Sprocket", out.String())
	}

	if errOut.Len() > 0 {
		t.Errorf("repl stderr = %q, want empty", errOut.String())
	}
}

func TestProvider_isNoOpWithoutLuaEnvironment(t *testing.T) {
	app := hex.New(hex.WithEnvironment(env.Test))

	if err := app.Register(
		&modelprovider.Provider{Models: []model.Definition{model.Define[Widget]()}},
		&modelluaprovider.Provider{},
	); err != nil {
		t.Fatalf("register: %v", err)
	}

	if err := app.Bootstrap(context.Background()); err != nil {
		t.Fatalf("bootstrap without lua provider: %v", err)
	}

	t.Cleanup(func() { _ = app.Shutdown(context.Background()) })
}

func TestProvider_failsWhenCatalogIsMissing(t *testing.T) {
	app := hex.New(hex.WithEnvironment(env.Test))

	if err := app.Register(&luaprovider.Provider{}, &modelluaprovider.Provider{}); err != nil {
		t.Fatalf("register: %v", err)
	}

	err := app.Bootstrap(context.Background())
	if err == nil || !strings.Contains(err.Error(), "resolve catalog") {
		t.Fatalf("bootstrap error = %v, want resolve catalog", err)
	}
}

func TestInstall_selectionComposesWithManualModules(t *testing.T) {
	// Install directly exercises the helper an app's own Boot hook can call.
	catalog, err := model.NewCatalog(
		model.Define[Widget](model.WithRepository(seededRepo())),
	)
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := modelluaprovider.Install(env, catalog, modellua.Options{
		Models:  []string{"Widget"},
		Actions: map[string][]string{"Widget": {"show"}},
	}); err != nil {
		t.Fatalf("Install: %v", err)
	}

	manual := hexlua.NewModule("manual")
	manual.StubDoc = "Type stub for the manual module."
	manual.Func("hello", func(*hexlua.Call) (hexlua.Value, error) {
		return "hi", nil
	}, hexlua.Returns("string", "string"))

	if err := manual.Install(env); err != nil {
		t.Fatalf("install manual: %v", err)
	}

	stub := env.Types()["widgets"]
	if strings.Contains(stub, "store: function") {
		t.Errorf("selected-only stub unexpectedly contains store:\n%s", stub)
	}

	if err := env.ExecString(fixture(t, "selection.lua"), "selection.lua"); err != nil {
		t.Fatalf("exec: %v", err)
	}
}

func TestProvider_bootAppliesModelAndActionSelection(t *testing.T) {
	app := modelApp(t, &modelluaprovider.Provider{
		Models:  []string{"Widget"},
		Actions: map[string][]string{"Widget": {"show"}},
	})

	luaEnv := luaEnvOf(t, app)
	stub := luaEnv.Types()["widgets"]
	if strings.Contains(stub, "store: function") {
		t.Errorf("boot selection stub unexpectedly contains store:\n%s", stub)
	}

	manual := hexlua.NewModule("manual")
	manual.StubDoc = "Type stub for the manual module."
	manual.Func("hello", func(*hexlua.Call) (hexlua.Value, error) {
		return "hi", nil
	}, hexlua.Returns("string", "string"))

	if err := manual.Install(luaEnv); err != nil {
		t.Fatalf("install manual: %v", err)
	}

	if err := luaEnv.ExecString(fixture(t, "selection.lua"), "selection.lua"); err != nil {
		t.Fatalf("exec selection: %v", err)
	}
}
