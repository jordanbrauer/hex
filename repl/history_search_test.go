package repl_test

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jordanbrauer/hex/repl"
)

func historySearchModel(t *testing.T, history ...string) repl.Model {
	t.Helper()

	return repl.New(repl.Options{
		Prompt:    "> ",
		Evaluator: repl.EchoEvaluator(),
	}).SetHistory(history)
}

func TestHistorySearch_ctrlREntersWithoutEvaluatingOrMutatingHistory(t *testing.T) {
	history := []string{"one", "two", "three"}
	calls := 0
	m := repl.New(repl.Options{
		Prompt: "> ",
		Evaluator: repl.EvaluatorFunc(func(_, line string) repl.Result {
			calls++

			return repl.Result{Output: line}
		}),
	}).SetHistory(history)

	m = press(t, m, tea.KeyCtrlR)

	if calls != 0 || len(m.Submissions()) != 0 {
		t.Fatalf("entering search evaluated input: calls=%d submissions=%v", calls, m.Submissions())
	}

	if got := m.History(); strings.Join(got, ",") != strings.Join(history, ",") {
		t.Errorf("entering search mutated history = %v, want %v", got, history)
	}

	view := plainView(m)
	for _, want := range []string{"(reverse-i-search)`': ", "1/3 three"} {
		if !strings.Contains(view, want) {
			t.Errorf("empty-query search status missing %q:\n%s", want, view)
		}
	}

	if got := inputValue(t, m, "> "); got != "" {
		t.Errorf("entering search changed input = %q", got)
	}
}

func TestHistorySearch_filtersNewestFirstAndCyclesDeterministically(t *testing.T) {
	m := historySearchModel(t, "make test", "go test ./...", "make build", "echo hi")
	m = press(t, m, tea.KeyCtrlR)
	m = typeString(t, m, "test")

	view := plainView(m)
	for _, want := range []string{"(reverse-i-search)`test': ", "1/2 go test ./..."} {
		if !strings.Contains(view, want) {
			t.Errorf("filtered search status missing %q:\n%s", want, view)
		}
	}

	m = press(t, m, tea.KeyCtrlR)
	if got := plainView(m); !strings.Contains(got, "2/2 make test") {
		t.Errorf("repeated Ctrl+R did not select older match:\n%s", got)
	}

	m = press(t, m, tea.KeyCtrlR)
	if got := plainView(m); !strings.Contains(got, "1/2 go test ./...") {
		t.Errorf("repeated Ctrl+R did not wrap to newest match:\n%s", got)
	}

	m = press(t, m, tea.KeyUp)
	if got := plainView(m); !strings.Contains(got, "2/2 make test") {
		t.Errorf("Up did not select older match:\n%s", got)
	}

	m = press(t, m, tea.KeyDown)
	if got := plainView(m); !strings.Contains(got, "1/2 go test ./...") {
		t.Errorf("Down did not select newer match:\n%s", got)
	}

	m = press(t, m, tea.KeyDown)
	if got := plainView(m); !strings.Contains(got, "2/2 make test") {
		t.Errorf("Down did not wrap to older match:\n%s", got)
	}
}

func TestHistorySearch_noMatchesShowsStatusAndQueryEditsWithBackspace(t *testing.T) {
	m := historySearchModel(t, "alpha", "beta", "alphabet")
	m = typeString(t, m, "draft")
	m = press(t, m, tea.KeyCtrlR)
	m = typeString(t, m, "zzz")

	view := plainView(m)
	if !strings.Contains(view, "(reverse-i-search)`zzz': no matches") {
		t.Errorf("no-match status missing:\n%s", view)
	}

	if got := inputValue(t, m, "> "); got != "draft" {
		t.Errorf("search changed pre-search input = %q", got)
	}

	m = press(t, m, tea.KeyEnter)
	if got := inputValue(t, m, "> "); got != "draft" {
		t.Errorf("Enter on no matches should leave input unchanged, got %q", got)
	}

	if strings.Contains(plainView(m), "(reverse-i-search)") {
		t.Errorf("Enter on no matches should exit search:\n%s", plainView(m))
	}

	m = press(t, m, tea.KeyCtrlR)
	m = typeString(t, m, "alph")
	m = press(t, m, tea.KeyCtrlR)
	if got := plainView(m); !strings.Contains(got, "2/2 alpha") {
		t.Errorf("expected older alpha match before backspace:\n%s", got)
	}

	m = press(t, m, tea.KeyBackspace)
	if got := plainView(m); !strings.Contains(got, "(reverse-i-search)`alp': 1/2 alphabet") {
		t.Errorf("backspace should edit query and reset selection:\n%s", got)
	}

	m = press(t, m, tea.KeyBackspace)
	if got := plainView(m); !strings.Contains(got, "(reverse-i-search)`al': 1/2 alphabet") {
		t.Errorf("second backspace should edit query:\n%s", got)
	}

	m = press(t, m, tea.KeyCtrlH)
	if got := plainView(m); !strings.Contains(got, "(reverse-i-search)`a': 1/3 alphabet") {
		t.Errorf("ctrl-h backspace should edit query:\n%s", got)
	}
}

func TestHistorySearch_enterAcceptsIntoInputWithoutSubmitting(t *testing.T) {
	calls := 0
	history := []string{"one", "two", "three"}
	m := repl.New(repl.Options{
		Prompt: "> ",
		Evaluator: repl.EvaluatorFunc(func(_, line string) repl.Result {
			calls++

			return repl.Result{Output: line}
		}),
	}).SetHistory(history)

	m = typeString(t, m, "draft")
	m = press(t, m, tea.KeyCtrlR)
	m = typeString(t, m, "tw")
	m = press(t, m, tea.KeyEnter)

	if got := inputValue(t, m, "> "); got != "two" {
		t.Errorf("accepted input = %q, want two", got)
	}

	if calls != 0 || len(m.Submissions()) != 0 {
		t.Errorf("accepting search result submitted input: calls=%d submissions=%v", calls, m.Submissions())
	}

	if strings.Contains(plainView(m), "(reverse-i-search)") {
		t.Errorf("accepting should exit search:\n%s", plainView(m))
	}

	if got := m.History(); strings.Join(got, ",") != strings.Join(history, ",") {
		t.Errorf("accepting mutated history = %v, want %v", got, history)
	}

	m = press(t, m, tea.KeyEnter)
	if calls != 1 || len(m.Submissions()) != 1 || m.Submissions()[0] != "two" {
		t.Errorf("next Enter should submit accepted input: calls=%d submissions=%v", calls, m.Submissions())
	}
}

func TestHistorySearch_escAndCtrlCCancelAndRestoreInputAndCursor(t *testing.T) {
	m := historySearchModel(t, "one", "two")
	m = typeString(t, m, "draft")
	m = press(t, m, tea.KeyLeft)
	m = press(t, m, tea.KeyLeft)
	m = press(t, m, tea.KeyCtrlR)
	m = typeString(t, m, "one")
	m = press(t, m, tea.KeyEsc)

	if strings.Contains(plainView(m), "(reverse-i-search)") {
		t.Errorf("Esc should exit search:\n%s", plainView(m))
	}

	if got := inputValue(t, m, "> "); got != "draft" {
		t.Errorf("Esc restore input = %q, want draft", got)
	}

	m = typeString(t, m, "!")
	if got := inputValue(t, m, "> "); got != "dra!ft" {
		t.Errorf("Esc did not restore pre-search cursor position, input = %q", got)
	}

	m = press(t, m, tea.KeyCtrlR)
	m = typeString(t, m, "zzz")

	newModel, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	m = newModel.(repl.Model)

	if emittedQuit(cmd) {
		t.Error("Ctrl+C during search should cancel search, not quit")
	}

	if strings.Contains(plainView(m), "(reverse-i-search)") {
		t.Errorf("Ctrl+C should exit search:\n%s", plainView(m))
	}

	if got := inputValue(t, m, "> "); got != "dra!ft" {
		t.Errorf("Ctrl+C restore input = %q, want dra!ft", got)
	}
}

func TestHistorySearch_historyLimitBoundsSearch(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt:       "> ",
		HistoryLimit: 2,
		Evaluator:    repl.EchoEvaluator(),
	})

	for _, line := range []string{"a", "b", "c"} {
		m = submitLine(t, m, line)
	}

	m = press(t, m, tea.KeyCtrlR)
	if got := plainView(m); !strings.Contains(got, "(reverse-i-search)`': 1/2 c") {
		t.Errorf("limited history empty-query status wrong:\n%s", got)
	}

	m = typeString(t, m, "a")
	if got := plainView(m); !strings.Contains(got, "no matches") {
		t.Errorf("evicted history entry should not match:\n%s", got)
	}

	m = press(t, m, tea.KeyEsc)
	m = press(t, m, tea.KeyCtrlR)
	m = typeString(t, m, "b")
	if got := plainView(m); !strings.Contains(got, "1/1 b") {
		t.Errorf("retained history entry should match:\n%s", got)
	}
}

func TestHistorySearch_resetClearsSearchAndHistory(t *testing.T) {
	m := historySearchModel(t, "one", "two")
	if err := m.RegisterKeymap("ctrl-g", func(repl.CommandContext) repl.CommandResult {
		return repl.CommandResult{Reset: true}
	}); err != nil {
		t.Fatalf("RegisterKeymap: %v", err)
	}

	m = press(t, m, tea.KeyCtrlR)
	m = typeString(t, m, "one")
	if !strings.Contains(plainView(m), "(reverse-i-search)") {
		t.Fatal("expected active search before reset")
	}

	m = press(t, m, tea.KeyCtrlG)
	if strings.Contains(plainView(m), "(reverse-i-search)") {
		t.Errorf(":reset should clear search state:\n%s", plainView(m))
	}

	if got := m.History(); len(got) != 0 {
		t.Errorf(":reset should clear history, got %v", got)
	}
}

func TestHistorySearch_shutdownClearsSearch(t *testing.T) {
	m := historySearchModel(t, "one")
	m = press(t, m, tea.KeyCtrlR)
	m = typeString(t, m, "on")

	newModel, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlD})
	m = newModel.(repl.Model)

	if !emittedQuit(cmd) {
		t.Fatal("Ctrl+D in search should quit")
	}

	if strings.Contains(plainView(m), "(reverse-i-search)") {
		t.Errorf("shutdown should clear search state:\n%s", plainView(m))
	}
}

func TestHistorySearch_blurClearsSearch(t *testing.T) {
	m := historySearchModel(t, "one")
	m = typeString(t, m, "draft")
	m = press(t, m, tea.KeyCtrlR)
	m = typeString(t, m, "one")

	m.Blur()

	if m.Focused() {
		t.Fatal("Blur should unfocus")
	}

	if strings.Contains(plainView(m), "(reverse-i-search)") {
		t.Errorf("Blur should clear search state:\n%s", plainView(m))
	}

	m.Focus()
	m = typeString(t, m, "!")

	if got := inputValue(t, m, "> "); got != "draft!" {
		t.Errorf("typing after blur/focus should edit input, got %q", got)
	}
}

func TestHistorySearch_windowSizeClearsSearch(t *testing.T) {
	m := historySearchModel(t, "one")
	m = typeString(t, m, "draft")
	m = press(t, m, tea.KeyCtrlR)
	m = typeString(t, m, "one")

	m = sendSize(t, m, 40, 10)

	if strings.Contains(plainView(m), "(reverse-i-search)") {
		t.Errorf("WindowSizeMsg should clear search state:\n%s", plainView(m))
	}

	m = typeString(t, m, "!")

	if got := inputValue(t, m, "> "); got != "draft!" {
		t.Errorf("typing after resize should edit input, got %q", got)
	}
}

func TestHistorySearch_setHistoryClearsSearch(t *testing.T) {
	m := historySearchModel(t, "one")
	m = press(t, m, tea.KeyCtrlR)
	m = typeString(t, m, "on")

	m = m.SetHistory([]string{"new"})

	if strings.Contains(plainView(m), "(reverse-i-search)") {
		t.Errorf("SetHistory should clear search state:\n%s", plainView(m))
	}
}

func TestHistorySearch_embedsInHostAndFullView(t *testing.T) {
	t.Run("embedded host", func(t *testing.T) {
		child := repl.New(repl.Options{Prompt: "> ", Evaluator: repl.EchoEvaluator()}).SetHistory([]string{"one", "two"})
		host := hostModel{repl: child}

		next, _ := host.Update(keyMsg(tea.KeyCtrlR))
		host = next.(hostModel)

		if !strings.Contains(stripStyles(host.View()), "(reverse-i-search)`': 1/2 two") {
			t.Errorf("embedded host view missing search status: %q", host.View())
		}

		next, _ = host.Update(keyMsg(tea.KeyRunes, 'o', 'n', 'e'))
		host = next.(hostModel)
		next, _ = host.Update(keyMsg(tea.KeyEnter))
		host = next.(hostModel)

		if strings.Contains(stripStyles(host.View()), "(reverse-i-search)") {
			t.Errorf("embedded host should exit search on Enter:\n%s", stripStyles(host.View()))
		}
	})

	t.Run("full view and view toggle keep search visible", func(t *testing.T) {
		m := historySearchModel(t, "make test", "echo hi")
		m = press(t, m, tea.KeyCtrlR)
		m = typeString(t, m, "make")

		m = press(t, m, tea.KeyCtrlO)
		if got := m.ViewMode(); got != repl.ViewFull {
			t.Fatalf("ViewMode = %v, want full", got)
		}

		view := plainView(m)
		for _, want := range []string{"(reverse-i-search)`make': ", "1/1 make test", "Ctrl+R", "search"} {
			if !strings.Contains(view, want) {
				t.Errorf("full view missing %q:\n%s", want, view)
			}
		}

		m = sendSize(t, m, 80, 12)
		if lines := strings.Split(plainView(m), "\n"); len(lines) != 12 {
			t.Errorf("full view line count = %d, want 12:\n%s", len(lines), plainView(m))
		}
		// Resizing clears search state; entering it again must still render in full view.
		m = press(t, m, tea.KeyCtrlR)
		m = typeString(t, m, "make")

		view = plainView(m)
		if !strings.Contains(view, "1/1 make test") {
			t.Errorf("full view missing search status after re-entry:\n%s", view)
		}

		if lines := strings.Split(view, "\n"); len(lines) != 12 {
			t.Errorf("full view with search line count = %d, want 12:\n%s", len(lines), view)
		}

		m = press(t, m, tea.KeyCtrlO)
		if got := m.ViewMode(); got != repl.ViewCompact {
			t.Fatalf("ViewMode = %v, want compact", got)
		}

		if got := plainView(m); !strings.Contains(got, "1/1 make test") {
			t.Errorf("compact view missing search status after toggle:\n%s", got)
		}
	})
}

func TestHistorySearch_customCtrlRKeymapTakesPrecedence(t *testing.T) {
	m := historySearchModel(t, "one")
	if err := m.RegisterKeymap("ctrl-r", func(repl.CommandContext) repl.CommandResult {
		return repl.CommandResult{Output: "custom ctrl-r"}
	}); err != nil {
		t.Fatalf("RegisterKeymap: %v", err)
	}

	m = press(t, m, tea.KeyCtrlR)

	view := plainView(m)
	if !strings.Contains(view, "custom ctrl-r") {
		t.Errorf("custom ctrl-r keymap did not run:\n%s", view)
	}

	if strings.Contains(view, "(reverse-i-search)") {
		t.Errorf("built-in search should not run when ctrl-r keymap is registered:\n%s", view)
	}

	if !m.Keymaps().Unregister("ctrl-r") {
		t.Fatal("Unregister ctrl-r")
	}

	m = press(t, m, tea.KeyCtrlR)
	if !strings.Contains(plainView(m), "(reverse-i-search)") {
		t.Errorf("built-in search should run after ctrl-r keymap is removed:\n%s", plainView(m))
	}
}

func TestHistorySearch_preservesContinuationState(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt:             "> ",
		ContinuationPrompt: ". ",
		Evaluator: repl.EvaluatorFunc(func(_, line string) repl.Result {
			if !strings.Contains(line, "end") {
				return repl.Result{Incomplete: true}
			}

			return repl.Result{Output: line}
		}),
	}).SetHistory([]string{"end"})

	m = submitLine(t, m, "function foo()")
	if !m.InContinuation() {
		t.Fatal("expected continuation")
	}

	m = press(t, m, tea.KeyCtrlR)
	m = typeString(t, m, "en")
	m = press(t, m, tea.KeyDown)

	newModel, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	m = newModel.(repl.Model)

	if emittedQuit(cmd) {
		t.Error("Ctrl+C during search in continuation should not quit")
	}

	if !m.InContinuation() {
		t.Error("cancelling search should preserve continuation state")
	}

	m = press(t, m, tea.KeyCtrlR)
	m = typeString(t, m, "end")
	m = press(t, m, tea.KeyEnter)

	if !m.InContinuation() {
		t.Error("accepting a search result should preserve continuation state")
	}

	if got := inputValue(t, m, ". "); got != "end" {
		t.Errorf("accepted continuation input = %q, want end", got)
	}

	m = press(t, m, tea.KeyEnter)
	if m.InContinuation() {
		t.Error("submitting accepted continuation line should complete transfer")
	}

	if got := m.Submissions(); len(got) != 1 || got[0] != "function foo()\nend" {
		t.Errorf("submissions = %v, want [function foo()\\nend]", got)
	}
}

func TestHistorySearch_resetsCompletionCycle(t *testing.T) {
	cands := []repl.Candidate{{Text: "query"}, {Text: "queryOne"}}
	m := repl.New(repl.Options{
		Prompt:    "> ",
		Evaluator: repl.EchoEvaluator(),
		Completer: func(_, _ string, _ int) ([]repl.Candidate, int) {
			return cands, 0
		},
	}).SetHistory([]string{"make test"})

	m = typeString(t, m, "q")
	m = press(t, m, tea.KeyTab)
	if got := inputValue(t, m, "> "); got != "query" {
		t.Fatalf("first tab input = %q, want query", got)
	}

	m = press(t, m, tea.KeyCtrlR)
	m = typeString(t, m, "make")
	m = press(t, m, tea.KeyEsc)

	if got := inputValue(t, m, "> "); got != "query" {
		t.Errorf("cancel should restore completed input, got %q", got)
	}

	m = press(t, m, tea.KeyTab)
	if got := inputValue(t, m, "> "); got != "query" {
		t.Errorf("Ctrl+R should reset completion cycle; tab input = %q, want query", got)
	}
}

func TestHistorySearch_preservesPanelState(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt:    "> ",
		Catalog:   testMetadataCatalog(),
		ViewMode:  repl.ViewFull,
		Width:     80,
		Height:    14,
		Evaluator: repl.EchoEvaluator(),
	}).SetHistory([]string{"make test"})
	m = press(t, m, tea.KeyCtrlB)

	if !m.PanelOpen() {
		t.Fatal("expected browser panel open")
	}

	m = press(t, m, tea.KeyCtrlR)
	if got := plainView(m); !strings.Contains(got, "(reverse-i-search)") {
		t.Errorf("search status missing with panel open:\n%s", got)
	}

	m = press(t, m, tea.KeyEsc)
	if !m.PanelOpen() {
		t.Error("Esc cancelling search should not close browser panel")
	}

	m = press(t, m, tea.KeyCtrlR)
	m = press(t, m, tea.KeyEnter)
	if !m.PanelOpen() {
		t.Error("Enter accepting search should not toggle browser panel")
	}

	if got := plainView(m); !strings.Contains(got, "> make test") {
		t.Errorf("accepted input not rendered in full view:\n%s", got)
	}
}
