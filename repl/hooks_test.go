package repl_test

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jordanbrauer/hex/repl"
)

func TestHooks_lifecycleEventsFire(t *testing.T) {
	hooks := repl.NewHookRegistry()

	var events []repl.HookEvent

	record := func(ev repl.HookEvent) error {
		events = append(events, ev)

		return nil
	}

	for _, name := range []string{
		repl.EventStart,
		repl.EventSubmit,
		repl.EventModeChange,
		repl.EventReset,
		repl.EventShutdown,
	} {
		if err := hooks.On(name, record); err != nil {
			t.Fatalf("hooks.On(%q): %v", name, err)
		}
	}

	m := repl.New(repl.Options{
		Modes: []repl.Mode{
			{Name: "teal", Aliases: []string{"tl"}, Prompt: "tl> "},
			{Name: "lua", Prompt: "lua> "},
		},
		Hooks:     hooks,
		Evaluator: repl.EchoEvaluator(),
	})

	m = sendSize(t, m, 80, 10)
	m = submitLine(t, m, "1 + 1")
	m = submitLine(t, m, ":mode lua")
	m = submitLine(t, m, ":reset")

	newModel, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlD})
	m = newModel.(repl.Model)

	if !emittedQuit(cmd) {
		t.Fatal("Ctrl+D should quit")
	}

	gotNames := make([]string, len(events))
	for i, ev := range events {
		gotNames[i] = ev.Name
	}

	want := []string{
		repl.EventStart,
		repl.EventSubmit,
		repl.EventModeChange,
		repl.EventReset,
		repl.EventShutdown,
	}
	if strings.Join(gotNames, ",") != strings.Join(want, ",") {
		t.Fatalf("events = %v, want %v", gotNames, want)
	}

	if events[1].Input != "1 + 1" || events[1].Mode != "teal" {
		t.Errorf("submit event = %+v, want input=1 + 1 mode=teal", events[1])
	}

	if events[2].Mode != "lua" {
		t.Errorf("mode.change event mode = %q, want lua", events[2].Mode)
	}

	// Shutdown fires only once even if multiple quit paths run.
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlD})

	if len(events) != len(want) {
		t.Errorf("shutdown fired more than once: events = %v", gotNames)
	}
}

func TestHooks_modeChangeOnlyFiresForExplicitSwitch(t *testing.T) {
	hooks := repl.NewHookRegistry()

	var events []repl.HookEvent
	if err := hooks.On(repl.EventModeChange, func(ev repl.HookEvent) error {
		events = append(events, ev)

		return nil
	}); err != nil {
		t.Fatalf("hooks.On: %v", err)
	}

	m := repl.New(repl.Options{
		Modes: []repl.Mode{
			{Name: "teal", Aliases: []string{"tl"}, Prompt: "tl> "},
			{Name: "lua", Prompt: "lua> "},
		},
		Hooks:     hooks,
		Evaluator: repl.EchoEvaluator(),
	})

	m = press(t, m, tea.KeyRunes, 'l')
	m = press(t, m, tea.KeyBackspace)
	m = press(t, m, tea.KeyBackspace)

	if len(events) != 0 {
		t.Fatalf("typed rune/backspace emitted mode.change: %+v", events)
	}

	m = submitLine(t, m, ":mode lua")

	if len(events) != 1 || events[0].Mode != "lua" {
		t.Fatalf("explicit :mode lua events = %+v, want one lua mode.change", events)
	}
}

func TestHooks_errorsSurfaceInTranscript(t *testing.T) {
	hooks := repl.NewHookRegistry()
	if err := hooks.On(repl.EventSubmit, func(ev repl.HookEvent) error {
		return errors.New("hook boom")
	}); err != nil {
		t.Fatalf("hooks.On: %v", err)
	}

	m := repl.New(repl.Options{
		Hooks:     hooks,
		Evaluator: repl.EchoEvaluator(),
	})

	m = submitLine(t, m, "hello")

	view := plainView(m)
	if !strings.Contains(view, "hook boom") {
		t.Errorf("hook error should surface in transcript:\n%s", view)
	}

	if !strings.Contains(view, "hello") {
		t.Errorf("evaluator output should still render:\n%s", view)
	}
}

func TestHooks_registryValidation(t *testing.T) {
	hooks := repl.NewHookRegistry()

	if err := hooks.On("", func(repl.HookEvent) error { return nil }); err == nil {
		t.Error("empty event name should fail")
	}

	if err := hooks.On(repl.EventStart, nil); err == nil {
		t.Error("nil hook should fail")
	}
}
