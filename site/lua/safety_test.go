package lua_test

import (
	"context"
	"strings"
	"testing"

	"github.com/yuin/goldmark"
	glua "github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex/errors"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/site"
	"github.com/jordanbrauer/hex/site/hooks"
	"github.com/jordanbrauer/hex/site/lua"
)

func buildHooksSetup(t *testing.T, content, scripts string, setup func(*hexlua.Environment)) (*site.Site, *hexlua.Environment, *hooks.Registry, error) {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	blocks := lua.NewBlocks()
	registry := hooks.New()

	installModule(t, env, lua.Bindings{Blocks: blocks, Hooks: registry})

	if setup != nil {
		setup(env)
	}

	if scripts != "" {
		if err := lua.LoadFS(env, sub(t, "hooks/scripts/"+scripts)); err != nil {
			return nil, env, registry, err
		}
	}

	built, err := site.Build(context.Background(), site.Options{
		Source:     sub(t, "hooks/"+content),
		Extensions: []goldmark.Extender{blocks.Extension()},
		Hooks:      registry,
		Info: site.SiteInfo{
			Title:       "Hooks Test",
			Description: "A test site.",
			GitHubURL:   "https://example.com/repo",
		},
		Sections: []site.Section{{Name: "guides", Prefix: "/guides/", Title: "Guides"}},
	})

	return built, env, registry, err
}

func installPanicGlobal(setupEnv func(*hexlua.Environment)) func(*hexlua.Environment) {
	return func(env *hexlua.Environment) {
		if setupEnv != nil {
			setupEnv(env)
		}

		env.L.SetGlobal("boom", env.L.NewFunction(func(*glua.LState) int {
			panic("go binding exploded")
		}))
	}
}

func TestFilter_structuredLuaErrorFailsBuildWithCanonicalCode(t *testing.T) {
	built, _, _, err := buildHooksSetup(t, "content", "structured", nil)
	if built != nil {
		_ = built.Close()
	}

	if err == nil {
		t.Fatal("build succeeded with a structured Lua filter error")
	}

	if !strings.Contains(err.Error(), "insufficient stock for A-1") {
		t.Errorf("build error = %v, want structured message", err)
	}

	if got := errors.CodeOf(err); got != "widget.out_of_stock" {
		t.Errorf("CodeOf = %q, want widget.out_of_stock", got)
	}

	if got := errors.KindOf(err); got != errors.KindConflict {
		t.Errorf("KindOf = %q, want conflict", got)
	}

	if got := errors.AttrsOf(err); got["sku"] != "A-1" {
		t.Errorf("AttrsOf = %+v, want sku=A-1", got)
	}
}

func TestFilter_goBindingPanicFailsBuildWithTraceback(t *testing.T) {
	built, _, _, err := buildHooksSetup(t, "content", "panic", installPanicGlobal(nil))
	if built != nil {
		_ = built.Close()
	}

	if err == nil {
		t.Fatal("build succeeded with a panicking Lua binding")
	}

	for _, want := range []string{"go binding exploded", "stack traceback", `filter "markdown.html"`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("build error = %v, want %q", err, want)
		}
	}

	if got := errors.CodeOf(err); got != "lua.callback_panic" {
		t.Errorf("CodeOf = %q, want lua.callback_panic", got)
	}
}

func TestAction_goBindingPanicLogsTracebackAndContinues(t *testing.T) {
	logs := captureLog(t)

	built, env, _, err := buildHooksSetup(t, "content", "panic-action", installPanicGlobal(nil))
	if err != nil {
		t.Fatalf("build with panicking action: %v", err)
	}

	defer func() { _ = built.Close() }()

	logged := logs.String()
	for _, want := range []string{"action failed", "go binding exploded", "stack traceback"} {
		if !strings.Contains(logged, want) {
			t.Errorf("action logs missing %q:\n%s", want, logged)
		}
	}

	if got := global(t, env, "hook_log"); got != "ran;" {
		t.Errorf("hook_log = %q, want ran;", got)
	}
}

func TestBlock_goBindingPanicFailsBuildWithTraceback(t *testing.T) {
	built, _, _, err := buildHooksSetup(t, "blocks-content", "panic-block", installPanicGlobal(nil))
	if built != nil {
		_ = built.Close()
	}

	if err == nil {
		t.Fatal("build succeeded with a panicking block binding")
	}

	for _, want := range []string{"go binding exploded", "stack traceback", `block "greeting"`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("build error = %v, want %q", err, want)
		}
	}

	if got := errors.CodeOf(err); got != "lua.callback_panic" {
		t.Errorf("CodeOf = %q, want lua.callback_panic", got)
	}
}
