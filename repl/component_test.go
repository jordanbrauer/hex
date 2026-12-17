package repl_test

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jordanbrauer/hex/repl"
)

func echoModel(t *testing.T) repl.Model {
	t.Helper()

	return repl.New(repl.Options{
		Prompt:    "> ",
		Evaluator: repl.EchoEvaluator(),
	})
}

func TestEvaluatorCalledOnEnter(t *testing.T) {
	var received string

	m := repl.New(repl.Options{
		Prompt: "> ",
		Evaluator: repl.EvaluatorFunc(func(mode, line string) repl.Result {
			received = line

			return repl.Result{Output: "ok"}
		}),
	})

	m = typeString(t, m, "hello")
	m = press(t, m, tea.KeyEnter)

	if received != "hello" {
		t.Errorf("evaluator got %q, want %q", received, "hello")
	}

	if got := m.Submissions(); len(got) != 1 || got[0] != "hello" {
		t.Errorf("submissions = %v, want [hello]", got)
	}

	if joined := strings.Join(m.Echoes(), "\n"); !strings.Contains(joined, "ok") {
		t.Errorf("echoes missing evaluator output:\n%s", joined)
	}
}

func TestEmptyLineNotSubmitted(t *testing.T) {
	m := repl.New(repl.Options{
		Evaluator: repl.EvaluatorFunc(func(mode, line string) repl.Result {
			t.Errorf("evaluator called with empty line: %q", line)

			return repl.Result{}
		}),
	})

	m = press(t, m, tea.KeyEnter)

	if len(m.Submissions()) != 0 {
		t.Errorf("empty line should not be submitted")
	}
}

func TestExitResultQuits(t *testing.T) {
	m := repl.New(repl.Options{
		Evaluator: repl.EvaluatorFunc(func(mode, line string) repl.Result {
			return repl.Result{Exit: true}
		}),
	})

	m = typeString(t, m, "exit")

	newModel, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = newModel.(repl.Model)

	if !emittedQuit(cmd) {
		t.Error("exit result should schedule tea.Quit")
	}

	if got := m.Submissions(); len(got) != 1 || got[0] != "exit" {
		t.Errorf("submissions = %v, want [exit]", got)
	}
}

func TestCtrlDQuits(t *testing.T) {
	m := echoModel(t)

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlD})
	if !emittedQuit(cmd) {
		t.Error("Ctrl+D should return tea.Quit")
	}
}

func TestHistoryUpDown(t *testing.T) {
	m := echoModel(t)

	for _, line := range []string{"one", "two", "three"} {
		m = submitLine(t, m, line)
	}

	if got := len(m.History()); got != 3 {
		t.Fatalf("history len=%d, want 3", got)
	}

	m = typeString(t, m, "live")
	m = press(t, m, tea.KeyUp)

	if got := inputValue(t, m, "> "); got != "three" {
		t.Errorf("Up: got %q, want three", got)
	}

	m = press(t, m, tea.KeyUp)
	if got := inputValue(t, m, "> "); got != "two" {
		t.Errorf("Up*2: got %q, want two", got)
	}

	m = press(t, m, tea.KeyDown)
	if got := inputValue(t, m, "> "); got != "three" {
		t.Errorf("Down: got %q, want three", got)
	}

	m = press(t, m, tea.KeyDown)
	if got := inputValue(t, m, "> "); got != "live" {
		t.Errorf("Down back to live: got %q", got)
	}
}

func TestBannerEmittedOnce(t *testing.T) {
	m := repl.New(repl.Options{
		Banner:    "welcome",
		Evaluator: repl.EchoEvaluator(),
	})

	m = press(t, m, tea.KeyRunes, 'x')
	firstEchoes := len(m.Echoes())

	if !strings.Contains(strings.Join(m.Echoes(), "\n"), "welcome") {
		t.Fatalf("banner not emitted: %v", m.Echoes())
	}

	m = press(t, m, tea.KeyRunes, 'y')
	if len(m.Echoes()) != firstEchoes {
		t.Errorf("banner should not repeat: echoes grew %d -> %d", firstEchoes, len(m.Echoes()))
	}
}

func TestHistoryLimit(t *testing.T) {
	m := repl.New(repl.Options{
		HistoryLimit: 2,
		Evaluator:    repl.EchoEvaluator(),
	})

	for _, line := range []string{"a", "b", "c"} {
		m = submitLine(t, m, line)
	}

	history := m.History()
	if len(history) != 2 {
		t.Errorf("expected trimmed history len=2, got %d", len(history))
	}

	if history[0] != "b" || history[1] != "c" {
		t.Errorf("oldest entry not evicted: %v", history)
	}
}

func TestSetHistoryRestoresAndNavigates(t *testing.T) {
	m := echoModel(t).SetHistory([]string{"saved"})
	m = press(t, m, tea.KeyUp)

	if got := inputValue(t, m, "> "); got != "saved" {
		t.Errorf("restored history Up: got %q, want saved", got)
	}
}

func TestErrorResultRenders(t *testing.T) {
	m := repl.New(repl.Options{
		Evaluator: repl.EvaluatorFunc(func(mode, line string) repl.Result {
			return repl.Result{Err: "boom"}
		}),
	})

	m = submitLine(t, m, "bad")

	if !strings.Contains(plainView(m), "boom") {
		t.Errorf("error not rendered:\n%s", plainView(m))
	}
}

func TestModes_typedRunesAtEmptyPromptInsertInsteadOfSwitching(t *testing.T) {
	for _, tc := range []struct {
		name string
		rune rune
	}{
		{"lua activator rune", 'l'},
		{"fennel activator rune", 'f'},
		{"teal activator rune", 't'},
		{"ordinary rune", 'x'},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := repl.New(repl.Options{
				Modes: []repl.Mode{
					{Name: "teal", Aliases: []string{"tl"}, Prompt: "(teal)> "},
					{Name: "lua", Prompt: "(lua)> "},
					{Name: "fennel", Aliases: []string{"fnl"}, Prompt: "(fennel)> "},
				},
				Evaluator: repl.EchoEvaluator(),
			})

			m = press(t, m, tea.KeyRunes, tc.rune)

			if got := m.CurrentMode(); got != "teal" {
				t.Errorf("typing %q switched mode to %q, want teal", tc.rune, got)
			}

			if got := inputValue(t, m, "(teal)> "); got != string(tc.rune) {
				t.Errorf("input = %q, want %q", got, string(tc.rune))
			}
		})
	}
}

func TestModes_typingDefaultActivatorInOtherModeInsertsInput(t *testing.T) {
	m := repl.New(repl.Options{
		Modes: []repl.Mode{
			{Name: "teal", Aliases: []string{"tl"}, Prompt: "(teal)> "},
			{Name: "lua", Prompt: "(lua)> "},
		},
		Evaluator: repl.EchoEvaluator(),
	})

	m = submitLine(t, m, ":mode lua")
	if got := m.CurrentMode(); got != "lua" {
		t.Fatalf("after :mode lua: mode = %q, want lua", got)
	}

	m = press(t, m, tea.KeyRunes, 't')

	if got := m.CurrentMode(); got != "lua" {
		t.Errorf("typing 't' switched mode to %q, want lua", got)
	}

	if got := inputValue(t, m, "(lua)> "); got != "t" {
		t.Errorf("input = %q, want t", got)
	}
}

func TestModes_backspaceAtEmptyPromptDoesNotReturnToDefault(t *testing.T) {
	m := repl.New(repl.Options{
		Modes: []repl.Mode{
			{Name: "teal", Aliases: []string{"tl"}, Prompt: "(teal)> "},
			{Name: "lua", Prompt: "(lua)> "},
		},
		Evaluator: repl.EchoEvaluator(),
	})

	m = submitLine(t, m, ":mode lua")
	if got := m.CurrentMode(); got != "lua" {
		t.Fatalf("expected lua, got %q", got)
	}

	m = press(t, m, tea.KeyBackspace)

	if got := m.CurrentMode(); got != "lua" {
		t.Errorf("backspace at empty prompt switched mode to %q, want lua", got)
	}

	if got := inputValue(t, m, "(lua)> "); got != "" {
		t.Errorf("input = %q, want empty", got)
	}
}

func TestModes_backspaceMidInputEditsWithoutSwitchingMode(t *testing.T) {
	m := repl.New(repl.Options{
		Modes: []repl.Mode{
			{Name: "teal", Aliases: []string{"tl"}, Prompt: "(teal)> "},
			{Name: "lua", Prompt: "(lua)> "},
		},
		Evaluator: repl.EchoEvaluator(),
	})

	m = submitLine(t, m, ":mode lua")
	m = typeString(t, m, "ab")
	m = press(t, m, tea.KeyBackspace)

	if got := m.CurrentMode(); got != "lua" {
		t.Errorf("backspace mid-input switched mode to %q", got)
	}

	if got := inputValue(t, m, "(lua)> "); got != "a" {
		t.Errorf("input = %q, want 'a'", got)
	}
}

func TestContinuation_incompleteBuffersAndSwitchesPrompt(t *testing.T) {
	var seen []string

	m := repl.New(repl.Options{
		Prompt:             "> ",
		ContinuationPrompt: ". ",
		Evaluator: repl.EvaluatorFunc(func(_, line string) repl.Result {
			seen = append(seen, line)

			if !strings.Contains(line, "end") {
				return repl.Result{Incomplete: true}
			}

			return repl.Result{Output: "done"}
		}),
	})

	m = submitLine(t, m, "function foo()")

	if !m.InContinuation() {
		t.Fatalf("expected InContinuation after incomplete submit")
	}

	if view := plainView(m); !strings.Contains(view, ". ") {
		t.Errorf("prompt should be continuation '. ', view: %q", view)
	}

	m = submitLine(t, m, "  print(1)")

	if !m.InContinuation() {
		t.Fatalf("still expected InContinuation after second incomplete line")
	}

	m = submitLine(t, m, "end")

	if m.InContinuation() {
		t.Errorf("should have exited continuation after 'end'")
	}

	if len(seen) != 3 {
		t.Fatalf("evaluator calls = %d, want 3: %v", len(seen), seen)
	}

	if want := "function foo()"; seen[0] != want {
		t.Errorf("seen[0] = %q, want %q", seen[0], want)
	}

	if want := "function foo()\n  print(1)\nend"; seen[2] != want {
		t.Errorf("seen[2] = %q, want %q", seen[2], want)
	}

	if got := m.Submissions(); len(got) != 1 || got[0] != seen[2] {
		t.Errorf("submissions = %v, want [%q]", got, seen[2])
	}
}

func TestContinuation_ctrlCAborts(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt: "> ",
		Evaluator: repl.EvaluatorFunc(func(_, _ string) repl.Result {
			return repl.Result{Incomplete: true}
		}),
	})

	m = submitLine(t, m, "function foo()")

	if !m.InContinuation() {
		t.Fatalf("expected continuation state")
	}

	newModel, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	m = newModel.(repl.Model)

	if emittedQuit(cmd) {
		t.Errorf("Ctrl+C in continuation should NOT quit")
	}

	if m.InContinuation() {
		t.Errorf("Ctrl+C in continuation should reset")
	}
}

func TestContinuation_ctrlCOutsideContinuationStillQuits(t *testing.T) {
	m := echoModel(t)

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if !emittedQuit(cmd) {
		t.Errorf("Ctrl+C outside continuation should return tea.Quit")
	}
}

func TestContinuation_modePromptUsedInMultiModeSetup(t *testing.T) {
	m := repl.New(repl.Options{
		Modes: []repl.Mode{
			{
				Name:               "teal",
				Prompt:             "teal> ",
				ContinuationPrompt: "teal. ",
			},
		},
		Evaluator: repl.EvaluatorFunc(func(_, _ string) repl.Result { return repl.Result{Incomplete: true} }),
	})

	m = submitLine(t, m, "function foo()")

	if view := plainView(m); !strings.Contains(view, "teal. ") {
		t.Errorf("expected mode's ContinuationPrompt in view, got %q", view)
	}
}

func TestCompletion_singleMatchInserts(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt:    "> ",
		Evaluator: repl.EchoEvaluator(),
		Completer: func(_, input string, cursor int) ([]repl.Candidate, int) {
			return []repl.Candidate{{Text: "query"}}, 0
		},
	})

	m = typeString(t, m, "q")
	m = press(t, m, tea.KeyTab)

	if got := inputValue(t, m, "> "); got != "query" {
		t.Errorf("input = %q, want query", got)
	}
}

func TestCompletion_cyclesOnRepeatedTab(t *testing.T) {
	cands := []repl.Candidate{{Text: "query"}, {Text: "queryOne"}, {Text: "quit"}}

	m := repl.New(repl.Options{
		Prompt:    "> ",
		Evaluator: repl.EchoEvaluator(),
		Completer: func(_, input string, cursor int) ([]repl.Candidate, int) {
			return cands, 0
		},
	})

	m = typeString(t, m, "q")

	m = press(t, m, tea.KeyTab)
	if got := inputValue(t, m, "> "); got != "query" {
		t.Errorf("first tab: %q, want query", got)
	}

	m = press(t, m, tea.KeyTab)
	if got := inputValue(t, m, "> "); got != "queryOne" {
		t.Errorf("second tab: %q, want queryOne", got)
	}

	m = press(t, m, tea.KeyTab)
	if got := inputValue(t, m, "> "); got != "quit" {
		t.Errorf("third tab: %q, want quit", got)
	}

	m = press(t, m, tea.KeyTab)
	if got := inputValue(t, m, "> "); got != "query" {
		t.Errorf("fourth tab (wrap): %q, want query", got)
	}
}

func TestCompletion_shiftTabCyclesBackward(t *testing.T) {
	cands := []repl.Candidate{{Text: "one"}, {Text: "two"}, {Text: "three"}}

	m := repl.New(repl.Options{
		Prompt:    "> ",
		Evaluator: repl.EchoEvaluator(),
		Completer: func(_, _ string, _ int) ([]repl.Candidate, int) {
			return cands, 0
		},
	})

	m = typeString(t, m, "o")

	m = press(t, m, tea.KeyTab)
	if got := inputValue(t, m, "> "); got != "one" {
		t.Errorf("first tab: %q", got)
	}

	m = press(t, m, tea.KeyShiftTab)
	if got := inputValue(t, m, "> "); got != "three" {
		t.Errorf("shift-tab (wrap backward): %q, want three", got)
	}
}

func TestCompletion_prefixReplacement(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt:    "> ",
		Evaluator: repl.EchoEvaluator(),
		Completer: func(_, input string, cursor int) ([]repl.Candidate, int) {
			return []repl.Candidate{{Text: "query"}, {Text: "queryOne"}}, 3
		},
	})

	m = typeString(t, m, "db.q")
	m = press(t, m, tea.KeyTab)

	if got := inputValue(t, m, "> "); got != "db.query" {
		t.Errorf("first tab: %q, want db.query", got)
	}

	m = press(t, m, tea.KeyTab)
	if got := inputValue(t, m, "> "); got != "db.queryOne" {
		t.Errorf("second tab: %q, want db.queryOne", got)
	}
}

func TestCompletion_typingAfterTabCommitsAndResets(t *testing.T) {
	var calls int

	m := repl.New(repl.Options{
		Prompt:    "> ",
		Evaluator: repl.EchoEvaluator(),
		Completer: func(_, _ string, _ int) ([]repl.Candidate, int) {
			calls++

			return []repl.Candidate{{Text: "query"}, {Text: "queryOne"}}, 0
		},
	})

	m = typeString(t, m, "q")
	m = press(t, m, tea.KeyTab)

	if got := inputValue(t, m, "> "); got != "query" {
		t.Fatalf("first tab: %q", got)
	}

	m = typeString(t, m, "z")

	if got := inputValue(t, m, "> "); got != "queryz" {
		t.Fatalf("input after typing: %q", got)
	}

	m = press(t, m, tea.KeyTab)

	if calls != 2 {
		t.Errorf("completer calls = %d, want 2 (fresh completion after typing)", calls)
	}

	if got := inputValue(t, m, "> "); got != "query" {
		t.Errorf("tab after typing: %q, want query (fresh cycle, not queryOne)", got)
	}
}

func TestCompletion_emptyCandidatesIsNoOp(t *testing.T) {
	var calls int

	m := repl.New(repl.Options{
		Prompt:    "> ",
		Evaluator: repl.EchoEvaluator(),
		Completer: func(_, _ string, _ int) ([]repl.Candidate, int) {
			calls++

			return nil, 0
		},
	})

	m = typeString(t, m, "xyz")
	m = press(t, m, tea.KeyTab)

	if got := inputValue(t, m, "> "); got != "xyz" {
		t.Errorf("input should be unchanged with no candidates: %q", got)
	}

	m = press(t, m, tea.KeyTab)

	if calls != 2 {
		t.Errorf("completer calls = %d, want 2 (no cycle active)", calls)
	}

	if got := inputValue(t, m, "> "); got != "xyz" {
		t.Errorf("input should still be unchanged: %q", got)
	}
}

func TestView_compactShowsTranscriptPromptAndInput(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt:    "> ",
		Banner:    "welcome",
		Evaluator: repl.EchoEvaluator(),
	})

	m = submitLine(t, m, "hi")

	view := plainView(m)
	lines := strings.Split(view, "\n")

	if len(lines) < 3 {
		t.Fatalf("compact view should include transcript and input; got:\n%s", view)
	}

	if !strings.Contains(view, "welcome") {
		t.Errorf("compact view missing banner:\n%s", view)
	}

	if !strings.Contains(view, "hi") {
		t.Errorf("compact view missing echoed input/output:\n%s", view)
	}

	if got := inputValue(t, m, "> "); got != "" {
		t.Errorf("input should be empty after submit, got %q", got)
	}
}

func TestModel_satisfiesTeaModelAndEmbedsInHost(t *testing.T) {
	child := repl.New(repl.Options{Evaluator: repl.EchoEvaluator()})

	var model tea.Model = child
	if model.Init() == nil {
		t.Error("focused component Init should return blink cmd")
	}

	host := hostModel{repl: child}
	host.repl = typeString(t, host.repl, "a")
	host.repl = press(t, host.repl, tea.KeyEnter)

	if !strings.Contains(stripStyles(host.View()), "a") {
		t.Errorf("embedded component view missing transcript: %q", host.View())
	}
}

type hostModel struct {
	repl repl.Model
	seen int
}

func (h hostModel) Init() tea.Cmd { return h.repl.Init() }

func (h hostModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(tea.KeyMsg); ok {
		h.seen++
	}

	next, cmd := h.repl.Update(msg)
	h.repl = next.(repl.Model)

	return h, cmd
}

func (h hostModel) View() string { return h.repl.View() }

func TestFocusBlur_controlsKeyHandling(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt:    "> ",
		Evaluator: repl.EchoEvaluator(),
	})

	if !m.Focused() {
		t.Fatal("new component should be focused")
	}

	m.Blur()

	if m.Focused() {
		t.Fatal("Blur should clear focused state")
	}

	m = typeString(t, m, "ignored")
	if got := inputValue(t, m, "> "); got != "" {
		t.Errorf("blurred component should ignore keys, input = %q", got)
	}

	m = sendSize(t, m, 30, 10)
	if w, h := m.Size(); w != 30 || h != 10 {
		t.Errorf("blurred component should still handle window size: got %dx%d", w, h)
	}

	cmd := m.Focus()

	if !m.Focused() {
		t.Fatal("Focus should set focused state")
	}

	if cmd == nil {
		t.Error("Focus should return a blink cmd")
	}

	m = typeString(t, m, "ok")
	if got := inputValue(t, m, "> "); got != "ok" {
		t.Errorf("focused component should accept keys, input = %q", got)
	}
}

func TestWindowSize_clipsCompactTranscriptAndTracksSize(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt:    "> ",
		Evaluator: repl.EchoEvaluator(),
	})

	for _, line := range []string{"one", "two", "three", "four", "five"} {
		m = submitLine(t, m, line)
	}

	m = sendSize(t, m, 24, 4)

	if w, h := m.Size(); w != 24 || h != 4 {
		t.Fatalf("Size = %dx%d, want 24x4", w, h)
	}

	lines := strings.Split(plainView(m), "\n")
	if len(lines) != 4 {
		t.Fatalf("compact view lines = %d, want 4:\n%s", len(lines), plainView(m))
	}

	if !strings.Contains(lines[3], "> ") {
		t.Errorf("last line should be prompt/input, got %q", lines[3])
	}

	if strings.Contains(plainView(m), "one") || strings.Contains(plainView(m), "two") {
		t.Errorf("expected oldest transcript lines to be clipped:\n%s", plainView(m))
	}

	if !strings.Contains(plainView(m), "five") {
		t.Errorf("newest transcript content should remain visible:\n%s", plainView(m))
	}
}

func TestViewToggle_ctrlOTogglesCompactAndFull(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt:    "> ",
		AppName:   "myapp",
		Env:       "local",
		Evaluator: repl.EchoEvaluator(),
	})

	if got := m.ViewMode(); got != repl.ViewCompact {
		t.Fatalf("initial view mode = %v, want compact", got)
	}

	initial := plainView(m)
	if strings.Contains(initial, "app: myapp") || strings.Contains(initial, "Ctrl+O") {
		t.Errorf("compact view should hide HUD and key hints:\n%s", initial)
	}

	m = press(t, m, tea.KeyCtrlO)

	if got := m.ViewMode(); got != repl.ViewFull {
		t.Fatalf("after Ctrl+O view mode = %v, want full", got)
	}

	full := plainView(m)
	if !strings.Contains(full, "app: myapp") || !strings.Contains(full, "env: local") {
		t.Errorf("full view missing HUD app/env:\n%s", full)
	}

	if !strings.Contains(full, "Ctrl+O") {
		t.Errorf("full view missing key hints:\n%s", full)
	}

	m = press(t, m, tea.KeyCtrlO)

	if got := m.ViewMode(); got != repl.ViewCompact {
		t.Fatalf("after second Ctrl+O view mode = %v, want compact", got)
	}

	if strings.Contains(plainView(m), "app: myapp") {
		t.Errorf("compact view should hide HUD again:\n%s", plainView(m))
	}
}

func TestAltScreenToggle_emitsAltScreenCommand(t *testing.T) {
	m := repl.New(repl.Options{
		Evaluator: repl.EchoEvaluator(),
		AltScreen: true,
	})

	m, cmd := pressCmd(t, m, tea.KeyCtrlO)
	if cmd == nil {
		t.Fatal("full toggle with AltScreen should return enter-alt-screen cmd")
	}

	_, cmd = pressCmd(t, m, tea.KeyCtrlO)
	if cmd == nil {
		t.Fatal("compact toggle with AltScreen should return exit-alt-screen cmd")
	}
}
