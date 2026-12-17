package lua_test

import (
	"io/fs"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/repl"
	repllua "github.com/jordanbrauer/hex/repl/lua"
)

type uiFixture struct {
	env      *hexlua.Environment
	commands *repl.CommandRegistry
	hud      *repl.HUDRegistry
	hooks    *repl.HookRegistry
	keymaps  *repl.KeymapRegistry
	scope    *repllua.Scope
}

func newUIFixture(t *testing.T) *uiFixture {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	f := &uiFixture{
		env:      env,
		commands: repl.NewCommandRegistry(),
		hud:      repl.NewHUDRegistry(),
		hooks:    repl.NewHookRegistry(),
		keymaps:  repl.NewKeymapRegistry(),
	}

	f.scope = repllua.NewScope(repllua.Target{
		Commands: f.commands,
		HUD:      f.hud,
		Hooks:    f.hooks,
		Keymaps:  f.keymaps,
	})

	if err := f.scope.Install(env); err != nil {
		t.Fatalf("scope.Install: %v", err)
	}

	t.Cleanup(func() { _ = f.scope.Close() })

	return f
}

func (f *uiFixture) model(opts repl.Options) repl.Model {
	opts.CommandRegistry = f.commands
	opts.HUD = f.hud
	opts.Hooks = f.hooks
	opts.Keymaps = f.keymaps

	if opts.Evaluator == nil {
		opts.Evaluator = repl.EchoEvaluator()
	}

	return repl.New(opts)
}

func TestModule_descriptorIsSchemaOnlyAndUIOnly(t *testing.T) {
	module := repllua.NewModule(repllua.Bindings{})

	if module.Name != "repl" {
		t.Fatalf("module.Name = %q, want repl", module.Name)
	}

	if module.Short == "" || module.Long == "" || module.Stub == "" || module.StubDoc == "" {
		t.Errorf("module docs/stub metadata not populated: %+v", module)
	}

	funcs := module.Functions()
	names := make([]string, len(funcs))

	for i, fn := range funcs {
		names[i] = fn.Name
		if fn.Doc == "" {
			t.Errorf("function %q has no doc", fn.Name)
		}
	}

	if strings.Join(names, ",") != "keymap,command,hud,on" {
		t.Fatalf("module functions = %v, want UI-only keymap/command/hud/on", names)
	}

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := module.Install(env); err != nil {
		t.Fatalf("Install zero-binding module: %v", err)
	}

	// Calling a registration function without a bound scope is a clean
	// (nil, errTable) tuple, not a panic.
	err := env.ExecString(`
		local repl = require("repl")
		local ok, err = repl.hud("x", function(ctx) return "x" end)
		if ok ~= nil then error("ok should be nil") end
		if not string.find(tostring(err), "not bound", 1, true) then error("unexpected err: " .. tostring(err)) end
	`, "unbound.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

const registerHooksScript = `

	local repl = require("repl")

	local ok1, err1 = repl.keymap("ctrl-r", function(ctx)
		return "keymap:" .. ctx.mode
	end)
	if not ok1 then error(err1) end

	local ok2, err2 = repl.command("hello", "Say hello", function(ctx, args)
		return "hello " .. (args[1] or "world") .. " from " .. ctx.app_name
	end)
	if not ok2 then error(err2) end

	local ok3, err3 = repl.hud("widgets", function(ctx)
		return "<bold>widgets</bold>: " .. tostring(ctx.models.count)
	end)
	if not ok3 then error(err3) end

	local ok4, err4 = repl.on("submit", function(ev)
		last_submit = ev.input .. "|" .. ev.mode .. "|" .. tostring(ev.error)
	end)
	if not ok4 then error(err4) end

	local ok5, err5 = repl.on("mode.change", function(ev)
		last_mode = ev.mode
	end)
	if not ok5 then error(err5) end
`

func TestRequireRepl_registersKeymapCommandHUDAndLifecycleEvents(t *testing.T) {
	f := newUIFixture(t)

	err := f.env.ExecString(registerHooksScript, "register_hooks.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	cmd, ok := f.commands.Lookup("hello")
	if !ok {
		t.Fatal("Lua command not registered")
	}

	if cmd.Description != "Say hello" {
		t.Errorf("command description = %q, want Say hello", cmd.Description)
	}

	evaluator := repl.EvaluatorFunc(func(mode, line string) repl.Result {
		if line == "boom" {
			return repl.Result{Err: "bad input"}
		}

		return repl.Result{Output: line}
	})

	m := f.model(repl.Options{
		AppName:   "shop",
		Env:       "local",
		Modes:     []repl.Mode{{Name: "teal", Aliases: []string{"tl"}, Prompt: "tl> "}, {Name: "lua", Prompt: "lua> "}},
		Catalog:   modelActionCatalog{models: 7, actions: 19},
		ViewMode:  repl.ViewFull,
		Width:     100,
		Height:    16,
		Evaluator: evaluator,
	})

	rawHUD := f.hud.Render(repl.HUDContext{AppName: "shop", Env: "local", Mode: "teal", Catalog: modelActionCatalog{models: 7, actions: 19}})
	if !strings.Contains(rawHUD, "<bold>widgets</bold>: 7") {
		t.Errorf("HUD callback markup was not preserved: %q", rawHUD)
	}

	view := plainView(m)
	for _, want := range []string{"widgets: 7", "app: shop", "env: local"} {
		if !strings.Contains(view, want) {
			t.Errorf("full HUD missing %q:\n%s", want, view)
		}
	}

	m = submitLine(t, m, ":help")
	if view := plainView(m); !strings.Contains(view, "hello") || !strings.Contains(view, "Say hello") {
		t.Errorf(":help missing Lua command/description:\n%s", view)
	}

	m = submitLine(t, m, ":hello alice")
	if view := plainView(m); !strings.Contains(view, "hello alice from shop") {
		t.Errorf("Lua command output missing:\n%s", view)
	}

	m = submitLine(t, m, "first line")
	if got := f.env.GetGlobal("last_submit").String(); got != "first line|teal|nil" {
		t.Errorf("submit event payload = %q, want first line|teal|nil", got)
	}

	m = press(t, m, tea.KeyCtrlR)
	if view := plainView(m); !strings.Contains(view, "keymap:teal") {
		t.Errorf("keymap callback output missing:\n%s", view)
	}

	m = submitLine(t, m, ":mode lua")
	if got := f.env.GetGlobal("last_mode").String(); got != "lua" {
		t.Errorf("mode.change event payload = %q, want lua", got)
	}

	// Error events carry the evaluator error string for submit hooks.
	m = submitLine(t, m, "boom")
	if got := f.env.GetGlobal("last_submit").String(); got != "boom|lua|bad input" {
		t.Errorf("error submit event payload = %q, want boom|lua|bad input", got)
	}

	if view := plainView(m); !strings.Contains(view, "bad input") {
		t.Errorf("evaluator error not shown before submit hook:\n%s", view)
	}
}

func TestRequireRepl_lifecycleEventsStartResetAndShutdown(t *testing.T) {
	f := newUIFixture(t)

	err := f.env.ExecString(`
		local repl = require("repl")
		repl.on("start", function(ev) seen = "start:" .. ev.mode end)
		repl.on("reset", function(ev) seen = "reset:" .. ev.mode end)
		repl.on("shutdown", function(ev) seen = "shutdown:" .. ev.mode end)
	`, "lifecycle_hooks.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	m := f.model(repl.Options{Modes: []repl.Mode{{Name: "teal", Prompt: "tl> "}}})

	m = press(t, m, tea.KeyCtrlO)
	if got := f.env.GetGlobal("seen").String(); got != "start:teal" {
		t.Errorf("start event = %q, want start:teal", got)
	}

	m = submitLine(t, m, ":reset")
	if got := f.env.GetGlobal("seen").String(); got != "reset:teal" {
		t.Errorf("reset event = %q, want reset:teal", got)
	}

	_ = submitLine(t, m, ":quit")
	if got := f.env.GetGlobal("seen").String(); got != "shutdown:teal" {
		t.Errorf("shutdown event = %q, want shutdown:teal", got)
	}
}

func TestRequireRepl_registrationErrorsAreTuples(t *testing.T) {
	f := newUIFixture(t)

	err := f.env.ExecString(`
		local repl = require("repl")

		local ok, err = repl.hud("x", "not a function")
		if ok ~= nil or err == nil then error("non-function callback should fail") end

		local ok2, err2 = repl.keymap("ctrl-r", function(ctx) return "one" end)
		if not ok2 then error(err2) end
		local ok3, err3 = repl.keymap("ctrl-r", function(ctx) return "two" end)
		if ok3 ~= nil or err3 == nil then error("duplicate keymap should fail") end

		local ok4, err4 = repl.command("dup", "First", function(ctx, args) return "" end)
		if not ok4 then error(err4) end
		local ok5, err5 = repl.command("dup", "Second", function(ctx, args) return "" end)
		if ok5 ~= nil or err5 == nil then error("duplicate command should fail") end

		local ok6, err6 = repl.on("not.an.event", function(ev) end)
		if ok6 ~= nil or err6 == nil then error("unknown event should fail") end

		local ok7, err7 = repl.command("models", "Shadow built-in", function(ctx, args) return "" end)
		if ok7 ~= nil or err7 == nil then error("built-in command name should be reserved") end
	`, "registration_errors.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestCallbacks_errorsSurfaceInREPLWithoutCrashing(t *testing.T) {
	f := newUIFixture(t)

	err := f.env.ExecString(`
		local repl = require("repl")

		repl.command("badcmd", "Fails", function(ctx, args)
			error("cmd boom")
		end)
		repl.command("explicit", "Explicit error", function(ctx, args)
			return nil, "explicit failure"
		end)
		repl.keymap("ctrl-r", function(ctx)
			error("keymap boom")
		end)
		repl.hud("badhud", function(ctx)
			error("hud boom")
		end)
		repl.on("submit", function(ev)
			error("hook boom")
		end)
	`, "bad_hooks.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	m := f.model(repl.Options{
		AppName:  "shop",
		ViewMode: repl.ViewFull,
		Width:    100,
		Height:   10,
	})

	if view := plainView(m); !strings.Contains(view, "badhud: error:") || !strings.Contains(view, "hud boom") {
		t.Errorf("HUD callback error not surfaced inline:\n%s", view)
	}

	m = submitLine(t, m, ":badcmd")
	if view := plainView(m); !strings.Contains(view, "cmd boom") {
		t.Errorf("command callback error not surfaced:\n%s", view)
	}

	m = submitLine(t, m, ":explicit")
	if view := plainView(m); !strings.Contains(view, "explicit failure") {
		t.Errorf("explicit callback error not surfaced:\n%s", view)
	}

	m = submitLine(t, m, "trigger-hook")
	if view := plainView(m); !strings.Contains(view, "hook boom") {
		t.Errorf("lifecycle hook error not surfaced:\n%s", view)
	}

	m = press(t, m, tea.KeyCtrlR)
	if view := plainView(m); !strings.Contains(view, "keymap boom") {
		t.Errorf("keymap callback error not surfaced:\n%s", view)
	}

	// The UI still evaluates after every callback error.
	m = submitLine(t, m, "still-alive")
	if view := plainView(m); !strings.Contains(view, "still-alive") {
		t.Errorf("REPL stopped working after callback errors:\n%s", view)
	}
}

type goScopeFixture struct {
	env      *hexlua.Environment
	commands *repl.CommandRegistry
	hud      *repl.HUDRegistry
	hooks    *repl.HookRegistry
	keymaps  *repl.KeymapRegistry
	scope    *repllua.Scope
	sawEvent repl.HookEvent
}

func newGoScopeFixture(t *testing.T) *goScopeFixture {
	t.Helper()

	f := &goScopeFixture{
		env:      hexlua.New(),
		commands: repl.NewCommandRegistry(),
		hud:      repl.NewHUDRegistry(),
		hooks:    repl.NewHookRegistry(),
		keymaps:  repl.NewKeymapRegistry(),
	}

	t.Cleanup(func() { _ = f.env.Close() })

	f.scope = repllua.NewScope(repllua.Target{
		Commands: f.commands,
		HUD:      f.hud,
		Hooks:    f.hooks,
		Keymaps:  f.keymaps,
	})

	if err := f.scope.Install(f.env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	if err := f.scope.Command(repl.Command{
		Name:        "gocmd",
		Description: "Go command",
		Handler: func(ctx repl.CommandContext, args []string) repl.CommandResult {
			return repl.CommandResult{Output: "go:" + strings.Join(args, ",")}
		},
	}); err != nil {
		t.Fatalf("scope.Command: %v", err)
	}

	if err := f.scope.Keymap("ctrl-r", func(ctx repl.CommandContext) repl.CommandResult {
		return repl.CommandResult{Output: "go-key:" + ctx.Mode}
	}); err != nil {
		t.Fatalf("scope.Keymap: %v", err)
	}

	if err := f.scope.HUD(repl.HUDSegment{Name: "go_hud", Render: func(ctx repl.HUDContext) string {
		return "go-hud:" + ctx.Mode
	}}); err != nil {
		t.Fatalf("scope.HUD: %v", err)
	}

	if err := f.scope.On(repl.EventSubmit, func(ev repl.HookEvent) error {
		f.sawEvent = ev

		return nil
	}); err != nil {
		t.Fatalf("scope.On: %v", err)
	}

	if err := f.scope.On("not.an.event", func(repl.HookEvent) error { return nil }); err == nil {
		t.Error("unknown lifecycle event should fail")
	}

	return f
}

func (f *goScopeFixture) model() repl.Model {
	return repl.New(repl.Options{
		Modes:           []repl.Mode{{Name: "teal", Prompt: "tl> "}},
		CommandRegistry: f.commands,
		HUD:             f.hud,
		Hooks:           f.hooks,
		Keymaps:         f.keymaps,
		ViewMode:        repl.ViewFull,
		Width:           80,
		Height:          8,
		Evaluator:       repl.EchoEvaluator(),
	})
}

func TestScope_goProviderSeamRegistersEquivalentHooks(t *testing.T) {
	f := newGoScopeFixture(t)
	m := f.model()

	if view := plainView(m); !strings.Contains(view, "go-hud:teal") {
		t.Errorf("Go HUD segment missing:\n%s", view)
	}

	m = submitLine(t, m, ":gocmd a b")
	if view := plainView(m); !strings.Contains(view, "go:a,b") {
		t.Errorf("Go command output missing:\n%s", view)
	}

	m = submitLine(t, m, "ping")
	if f.sawEvent.Input != "ping" {
		t.Errorf("Go hook event = %+v, want input ping", f.sawEvent)
	}

	m = press(t, m, tea.KeyCtrlR)
	if view := plainView(m); !strings.Contains(view, "go-key:teal") {
		t.Errorf("Go keymap output missing:\n%s", view)
	}
}

func TestScope_closeCleansUpGoHooksWithoutClosingEnv(t *testing.T) {
	f := newGoScopeFixture(t)

	if err := f.scope.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if _, ok := f.commands.Lookup("gocmd"); ok {
		t.Error("Go command leaked past scope Close")
	}

	if _, ok := f.keymaps.Lookup("ctrl-r"); ok {
		t.Error("Go keymap leaked past scope Close")
	}

	for _, seg := range f.hud.Segments() {
		if seg.Name == "go_hud" {
			t.Error("Go HUD segment leaked past scope Close")
		}
	}

	if errs := f.hooks.Emit(repl.EventSubmit, repl.HookEvent{Input: "after-close"}); len(errs) != 0 {
		t.Errorf("hooks.Emit after close errors = %v", errs)
	}

	if f.sawEvent.Input == "after-close" {
		t.Error("Go lifecycle hook ran after scope Close")
	}

	if err := f.env.ExecString(`assert(1 + 1 == 2)`, "after-close"); err != nil {
		t.Errorf("shared env closed by scope Close: %v", err)
	}
}

type modelActionCatalog struct {
	models  int
	actions int
}

func (c modelActionCatalog) ModelCount() int  { return c.models }
func (c modelActionCatalog) ActionCount() int { return c.actions }

func hookFixtureFS(t *testing.T, sub string) fs.FS {
	t.Helper()

	fsys, err := fs.Sub(fixtureFS, sub)
	if err != nil {
		t.Fatalf("fs.Sub(%q): %v", sub, err)
	}

	return fsys
}

func TestRequireRepl_hudOptionsOrderAlignAndUpdate(t *testing.T) {
	f := newUIFixture(t)

	err := f.env.ExecString(`
		local repl = require("repl")

		local ok1, err1 = repl.hud("late", function(ctx) return "late" end, {
			order = 20,
			align = "right",
			update = "render",
		})
		if not ok1 then error(err1) end

		local ok2, err2 = repl.hud("early", function(ctx) return "early" end, {
			order = -5,
			align = "left",
			update = "change",
		})
		if not ok2 then error(err2) end

		local bad1, msg1 = repl.hud("badalign", function(ctx) return "x" end, { align = "diagonal" })
		if bad1 ~= nil or msg1 == nil or not string.find(tostring(msg1), "align", 1, true) then
			error("invalid align should fail: " .. tostring(msg1))
		end

		local bad2, msg2 = repl.hud("badupdate", function(ctx) return "x" end, { update = "sometimes" })
		if bad2 ~= nil or msg2 == nil or not string.find(tostring(msg2), "update", 1, true) then
			error("invalid update should fail: " .. tostring(msg2))
		end
	`, "hud_options.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	segments := map[string]repl.HUDSegment{}
	for _, seg := range f.hud.Segments() {
		segments[seg.Name] = seg
	}

	late, ok := segments["late"]
	if !ok {
		t.Fatal("late HUD segment not registered")
	}

	if late.Order != 20 || late.Align != repl.HUDAlignRight || late.Update != repl.HUDUpdateOnRender {
		t.Errorf("late segment options = order:%d align:%v update:%v, want 20/right/render", late.Order, late.Align, late.Update)
	}

	early, ok := segments["early"]
	if !ok {
		t.Fatal("early HUD segment not registered")
	}

	if early.Order != -5 || early.Align != repl.HUDAlignLeft || early.Update != repl.HUDUpdateOnChange {
		t.Errorf("early segment options = order:%d align:%v update:%v, want -5/left/change", early.Order, early.Align, early.Update)
	}

	if _, ok := segments["badalign"]; ok {
		t.Error("segment with invalid align should not register")
	}

	if _, ok := segments["badupdate"]; ok {
		t.Error("segment with invalid update should not register")
	}

	// Registration through Lua shares the same deterministic ordering as Go
	// providers: early (left, -5) before late (right, 20).
	names := make([]string, 0, len(f.hud.Segments()))
	for _, seg := range f.hud.Segments() {
		names = append(names, seg.Name)
	}

	if got := strings.Join(names, ","); got != "early,late" {
		t.Errorf("HUD segment order = %s, want early,late", got)
	}

	rendered := stripStyles(f.hud.Render(repl.HUDContext{Width: 40}))
	if got := len(rendered); got != 40 {
		t.Errorf("aligned Lua HUD width = %d, want 40: %q", got, rendered)
	}

	if !strings.HasPrefix(rendered, "early") || !strings.HasSuffix(rendered, "late") {
		t.Errorf("Lua HUD alignment wrong: %q", rendered)
	}
}
