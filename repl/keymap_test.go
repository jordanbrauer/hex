package repl_test

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jordanbrauer/hex/repl"
)

func TestKeymaps_registrationValidationAndUnregister(t *testing.T) {
	keymaps := repl.NewKeymapRegistry()

	for _, bad := range []string{"", "ctrl-", "ctrl-1", "not-a-key"} {
		if err := keymaps.Register(bad, func(repl.CommandContext) repl.CommandResult { return repl.CommandResult{} }); err == nil {
			t.Errorf("Register(%q) should fail", bad)
		}
	}

	if err := keymaps.Register("ctrl-r", nil); err == nil {
		t.Error("nil keymap handler should fail")
	}

	if err := keymaps.Register("ctrl-r", func(repl.CommandContext) repl.CommandResult {
		return repl.CommandResult{Output: "r"}
	}); err != nil {
		t.Fatalf("Register ctrl-r: %v", err)
	}

	if err := keymaps.Register("ctrl+r", func(repl.CommandContext) repl.CommandResult {
		return repl.CommandResult{}
	}); err == nil {
		t.Error("duplicate normalized keymap should fail")
	}

	if _, ok := keymaps.Lookup("CTRL+R"); !ok {
		t.Error("Lookup should normalize key names")
	}

	if got := keymaps.Keys(); len(got) != 1 || got[0] != "ctrl-r" {
		t.Errorf("Keys = %v, want [ctrl-r]", got)
	}

	if !keymaps.Unregister("ctrl+r") {
		t.Error("Unregister should remove normalized key")
	}

	if _, ok := keymaps.Lookup("ctrl-r"); ok {
		t.Error("unregistered keymap still resolves")
	}

	if keymaps.Unregister("ctrl-r") {
		t.Error("second Unregister should report false")
	}
}

func TestKeymaps_dispatchAppliesResultAndSurfacesErrors(t *testing.T) {
	hooks := repl.NewHookRegistry()

	var modeEvents []repl.HookEvent
	if err := hooks.On(repl.EventModeChange, func(ev repl.HookEvent) error {
		modeEvents = append(modeEvents, ev)

		return nil
	}); err != nil {
		t.Fatalf("hooks.On: %v", err)
	}

	keymaps := repl.NewKeymapRegistry()
	if err := keymaps.Register("ctrl-r", func(ctx repl.CommandContext) repl.CommandResult {
		return repl.CommandResult{Output: "keymap output: " + ctx.AppName, Mode: "lua"}
	}); err != nil {
		t.Fatalf("register ctrl-r: %v", err)
	}

	if err := keymaps.Register("ctrl-x", func(repl.CommandContext) repl.CommandResult {
		return repl.CommandResult{Err: "keymap boom"}
	}); err != nil {
		t.Fatalf("register ctrl-x: %v", err)
	}

	m := repl.New(repl.Options{
		AppName: "shop",
		Modes: []repl.Mode{
			{Name: "teal", Aliases: []string{"tl"}, Prompt: "tl> "},
			{Name: "lua", Prompt: "lua> "},
		},
		Hooks:     hooks,
		Keymaps:   keymaps,
		Evaluator: repl.EchoEvaluator(),
	})

	m = press(t, m, tea.KeyCtrlR)

	if view := plainView(m); !strings.Contains(view, "keymap output: shop") {
		t.Errorf("keymap output not appended:\n%s", view)
	}

	if got := m.CurrentMode(); got != "lua" {
		t.Errorf("keymap mode result did not switch: CurrentMode=%q", got)
	}

	if len(modeEvents) != 1 || modeEvents[0].Mode != "lua" {
		t.Errorf("mode.change events = %+v, want one lua", modeEvents)
	}

	m = press(t, m, tea.KeyCtrlX)

	if view := plainView(m); !strings.Contains(view, "keymap boom") {
		t.Errorf("keymap error not surfaced:\n%s", view)
	}

	if got := inputValue(t, m, "lua> "); got != "" {
		t.Errorf("keymap control key should not type into input, got %q", got)
	}
}

func TestKeymaps_exitResultQuitsAndEmitsShutdown(t *testing.T) {
	hooks := repl.NewHookRegistry()

	var shutdown int
	if err := hooks.On(repl.EventShutdown, func(repl.HookEvent) error {
		shutdown++

		return nil
	}); err != nil {
		t.Fatalf("hooks.On: %v", err)
	}

	keymaps := repl.NewKeymapRegistry()
	if err := keymaps.Register("ctrl-q", func(repl.CommandContext) repl.CommandResult {
		return repl.CommandResult{Exit: true}
	}); err != nil {
		t.Fatalf("register ctrl-q: %v", err)
	}

	m := repl.New(repl.Options{Hooks: hooks, Keymaps: keymaps, Evaluator: repl.EchoEvaluator()})

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlQ})
	if !emittedQuit(cmd) {
		t.Fatal("keymap Exit result should schedule tea.Quit")
	}

	if shutdown != 1 {
		t.Errorf("shutdown hooks = %d, want 1", shutdown)
	}
}

func TestKeymaps_modelRegistrationSeam(t *testing.T) {
	m := repl.New(repl.Options{Evaluator: repl.EchoEvaluator()})

	if err := m.RegisterKeymap("alt-z", func(repl.CommandContext) repl.CommandResult {
		return repl.CommandResult{Output: "registered at runtime"}
	}); err != nil {
		t.Fatalf("RegisterKeymap: %v", err)
	}

	m = press(t, m, tea.KeyCtrlR)
	if got := inputValue(t, m, "> "); got != "" {
		t.Errorf("unbound ctrl-r should not type into input, got %q", got)
	}

	newModel, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}, Alt: true})
	m = newModel.(repl.Model)

	if view := plainView(m); !strings.Contains(view, "registered at runtime") {
		t.Errorf("runtime keymap did not fire:\n%s", view)
	}
}

func TestRegistries_unregisterAndSubscribeCleanup(t *testing.T) {
	commands := repl.NewCommandRegistry()
	if err := commands.Register(repl.Command{
		Name:        "greet",
		Aliases:     []string{"g"},
		Description: "Greet",
		Handler: func(repl.CommandContext, []string) repl.CommandResult {
			return repl.CommandResult{Output: "hi"}
		},
	}); err != nil {
		t.Fatalf("commands.Register: %v", err)
	}

	if !commands.Unregister("g") {
		t.Fatal("Unregister alias should remove command")
	}

	if _, ok := commands.Lookup("greet"); ok {
		t.Error("canonical command still resolves after alias unregister")
	}

	hud := repl.NewHUDRegistry()
	if err := hud.Register(repl.HUDSegment{Name: "x", Render: func(repl.HUDContext) string { return "x" }}); err != nil {
		t.Fatalf("hud.Register: %v", err)
	}

	if !hud.Unregister("x") || hud.Unregister("x") {
		t.Error("HUD Unregister should report removal once")
	}

	hooks := repl.NewHookRegistry()

	var calls []string

	first := func(repl.HookEvent) error { calls = append(calls, "first"); return nil }
	second := func(repl.HookEvent) error { calls = append(calls, "second"); return nil }

	cancelFirst, err := hooks.Subscribe(repl.EventSubmit, first)
	if err != nil {
		t.Fatalf("Subscribe first: %v", err)
	}

	cancelSecond, err := hooks.Subscribe(repl.EventSubmit, second)
	if err != nil {
		t.Fatalf("Subscribe second: %v", err)
	}

	cancelFirst()
	cancelFirst() // idempotent

	hooks.Emit(repl.EventSubmit, repl.HookEvent{Input: "x"})

	if strings.Join(calls, ",") != "second" {
		t.Errorf("calls after cancelFirst = %v, want [second]", calls)
	}

	cancelSecond()
	hooks.Emit(repl.EventSubmit, repl.HookEvent{Input: "y"})

	if strings.Join(calls, ",") != "second" {
		t.Errorf("cancelled hook ran: calls = %v", calls)
	}
}
