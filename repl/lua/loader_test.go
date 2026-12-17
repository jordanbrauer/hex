package lua_test

import (
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/repl"
	repllua "github.com/jordanbrauer/hex/repl/lua"
)

func TestLoadFS_loadsLuaTealAndFennelScriptsAndIsScoped(t *testing.T) {
	f := newUIFixture(t)

	if err := f.scope.LoadFS(hookFixtureFS(t, "testdata/hooks")); err != nil {
		t.Fatalf("scope.LoadFS: %v", err)
	}

	assertFixtureCommands(t, f)
	assertFixtureHUDAndKeymap(t, f)
	assertFixtureSubmitHook(t, f)

	if err := f.scope.Close(); err != nil {
		t.Fatalf("scope.Close: %v", err)
	}

	assertFixtureCleanedUp(t, f)
	assertFixtureReloads(t, f)
}

func assertFixtureCommands(t *testing.T, f *uiFixture) {
	t.Helper()

	for _, tc := range []struct {
		name string
		desc string
	}{
		{"greet", "Greet from a Lua hook"},
		{"tealcmd", "Command registered from Teal"},
		{"fennelcmd", "Command registered from Fennel"},
	} {
		cmd, ok := f.commands.Lookup(tc.name)
		if !ok {
			t.Fatalf("command %q not registered from fixture", tc.name)
		}

		if cmd.Description != tc.desc {
			t.Errorf("command %q description = %q, want %q", tc.name, cmd.Description, tc.desc)
		}
	}

	ctx := repl.CommandContext{AppName: "shop", Env: "local", Mode: "lua"}

	for _, tc := range []struct {
		line string
		want string
	}{
		{":greet bob", "hello bob (lua)"},
		{":tealcmd", "teal-command"},
		{":fennelcmd", "fennel-command:lua"},
	} {
		result := f.commands.Execute(ctx, tc.line)
		if result.Err != "" || result.Output != tc.want {
			t.Errorf("Execute(%q) = %+v, want output %q", tc.line, result, tc.want)
		}
	}
}

func assertFixtureHUDAndKeymap(t *testing.T, f *uiFixture) {
	t.Helper()

	segmentNames := map[string]bool{}
	for _, seg := range f.hud.Segments() {
		segmentNames[seg.Name] = true
	}

	for _, name := range []string{"script_hud", "teal_hud", "fennel_hud"} {
		if !segmentNames[name] {
			t.Errorf("HUD segment %q not registered from fixture", name)
		}
	}

	if _, ok := f.keymaps.Lookup("ctrl-r"); !ok {
		t.Error("keymap ctrl-r not registered from fixture")
	}
}

func assertFixtureSubmitHook(t *testing.T, f *uiFixture) {
	t.Helper()

	errs := f.hooks.Emit(repl.EventSubmit, repl.HookEvent{
		Input: "fixture-line",
		Mode:  "lua",
	})
	if len(errs) != 0 {
		t.Fatalf("submit hook errors: %v", errs)
	}

	if got := f.env.GetGlobal("last_submit").String(); got != "fixture-line|lua" {
		t.Errorf("loaded submit hook did not run: last_submit=%q", got)
	}
}

func assertFixtureCleanedUp(t *testing.T, f *uiFixture) {
	t.Helper()

	for _, name := range []string{"greet", "tealcmd", "fennelcmd"} {
		if _, ok := f.commands.Lookup(name); ok {
			t.Errorf("command %q leaked past Close", name)
		}
	}

	for _, seg := range f.hud.Segments() {
		switch seg.Name {
		case "script_hud", "teal_hud", "fennel_hud":
			t.Errorf("HUD segment %q leaked past Close", seg.Name)
		}
	}

	if _, ok := f.keymaps.Lookup("ctrl-r"); ok {
		t.Error("keymap leaked past Close")
	}

	if err := f.env.ExecString(`local repl = require("repl")`, "after-close.lua"); err == nil {
		t.Error("require(\"repl\") still resolves after scope Close")
	}
}

func assertFixtureReloads(t *testing.T, f *uiFixture) {
	t.Helper()

	if err := f.env.ExecString(`last_submit = nil`, "reset-marker.lua"); err != nil {
		t.Fatalf("env unusable after Close: %v", err)
	}

	reloaded := repllua.NewScope(repllua.Target{
		Commands: f.commands,
		HUD:      f.hud,
		Hooks:    f.hooks,
		Keymaps:  f.keymaps,
	})
	t.Cleanup(func() { _ = reloaded.Close() })

	if err := reloaded.Install(f.env); err != nil {
		t.Fatalf("reload Install: %v", err)
	}

	if err := reloaded.LoadFS(hookFixtureFS(t, "testdata/hooks/app/repl")); err != nil {
		t.Fatalf("reload LoadFS: %v", err)
	}

	if _, ok := f.commands.Lookup("greet"); !ok {
		t.Error("reloaded fixture command not registered (duplicate cleanup or module uninstall failed)")
	}

	if err := reloaded.LoadFS(hookFixtureFS(t, "testdata/hooks/app/repl")); err == nil {
		t.Error("second LoadFS in same scope should fail on duplicate registrations")
	}

	if err := reloaded.Close(); err != nil {
		t.Fatalf("reloaded Close: %v", err)
	}

	if err := f.env.ExecString(`assert(1 + 1 == 2)`, "still-open.lua"); err != nil {
		t.Errorf("shared env unusable after reload Close: %v", err)
	}
}

func TestLoadFS_reportsScriptErrorWithPath(t *testing.T) {
	f := newUIFixture(t)

	err := f.scope.LoadFS(hookFixtureFS(t, "testdata/bad"))
	if err == nil {
		t.Fatal("LoadFS accepted a script that raises an error")
	}

	for _, want := range []string{"app/repl/broken.lua", "script boom"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("LoadFS error = %q, want it to contain %q", err, want)
		}
	}

	if err := f.env.ExecString(`assert(1 + 1 == 2)`, "after-bad-script.lua"); err != nil {
		t.Errorf("env unusable after script load error: %v", err)
	}
}

func TestLoadFS_requiresInstalledScopeAndEnvironment(t *testing.T) {
	env := newUIFixture(t).env

	if err := repllua.LoadFS(nil, hookFixtureFS(t, "testdata/hooks")); err == nil {
		t.Error("LoadFS with nil env should fail")
	}

	if err := repllua.LoadFS(env, nil); err != nil {
		t.Errorf("LoadFS with nil fs should be a no-op: %v", err)
	}

	scope := repllua.NewScope(repllua.Target{})
	if err := scope.LoadFS(hookFixtureFS(t, "testdata/hooks")); err == nil {
		t.Error("scope.LoadFS before Install should fail")
	}

	if err := scope.Install(nil); err == nil {
		t.Error("scope.Install with nil env should fail")
	}
}
