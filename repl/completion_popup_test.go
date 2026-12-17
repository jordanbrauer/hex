package repl_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/jordanbrauer/hex/repl"
)

// fullInputValue reads the input line of the default full-view layout, which
// sits immediately above the footer keyhints.
func fullInputValue(t *testing.T, m repl.Model, prompt string) string {
	t.Helper()

	lines := strings.Split(stripStyles(m.View()), "\n")
	if len(lines) < 2 {
		t.Fatalf("full view has %d lines, want input and footer lines", len(lines))
	}

	line := lines[len(lines)-2]
	after, ok := strings.CutPrefix(line, prompt)
	if !ok {
		t.Fatalf("full-view input line = %q, want prompt prefix %q", line, prompt)
	}

	return strings.TrimRight(after, " ")
}

// selectedCompletion returns the highlighted popup row text without its border
// and selection indicator.
func selectedCompletion(t *testing.T, m repl.Model) string {
	t.Helper()

	lines := strings.Split(stripStyles(m.View()), "\n")
	for i, line := range lines {
		if i >= len(lines)-2 {
			continue
		}

		if strings.HasPrefix(line, "│> ") {
			inner := strings.TrimSuffix(line, "│")
			inner = strings.TrimPrefix(inner, "│> ")

			return strings.TrimSpace(inner)
		}
	}

	t.Fatalf("no selected completion popup row in view:\n%s", stripStyles(m.View()))

	return ""
}

// popupVisible reports whether the rounded completion popup border is drawn.
func popupVisible(m repl.Model) bool {
	return strings.Contains(stripStyles(m.View()), "╭")
}

// popupBorderRows returns the first top-border and bottom-border line indices.
func popupBorderRows(t *testing.T, lines []string) (top, bottom int) {
	t.Helper()

	top, bottom = -1, -1
	for i, line := range lines {
		if strings.HasPrefix(line, "╭") {
			top = i
		}

		if strings.HasPrefix(line, "╰") {
			bottom = i
		}
	}

	if top < 0 || bottom <= top {
		t.Fatalf("popup border not found in view:\n%s", strings.Join(lines, "\n"))
	}

	return top, bottom
}

// scrollCompletionLines returns the plain lines inside the popup border
// (excluding top/bottom border rows).
func scrollCompletionLines(t *testing.T, m repl.Model) []string {
	t.Helper()

	lines := strings.Split(stripStyles(m.View()), "\n")
	top, bottom := popupBorderRows(t, lines)

	inner := make([]string, 0, bottom-top-1)
	for _, line := range lines[top+1 : bottom] {
		inner = append(inner, strings.TrimSuffix(strings.TrimPrefix(line, "│"), "│"))
	}

	return inner
}

func TestCompletionPopup_defaultLayoutDefinesPopupOverlayAndSlot(t *testing.T) {
	layout := repl.DefaultLayout()
	node := layout.Node("completion")
	if node == nil {
		t.Fatal("default layout missing completion popup node")
	}

	if node.Tag != "popup" || node.Kind != "popup" {
		t.Fatalf("completion node = %s/%s, want popup/popup", node.Tag, node.Kind)
	}

	if node.Popup == nil {
		t.Fatal("completion popup spec is nil")
	}

	if node.Popup.Anchor != "input" || node.Popup.Placement != "above" ||
		node.Popup.Align != "start" || node.Popup.Border != "rounded" ||
		node.Popup.MaxHeight != 10 {
		t.Errorf("completion popup spec = %+v, want anchor input, above, start, rounded, max-height 10", node.Popup)
	}

	if !node.Constraints.Width.Fill {
		t.Errorf("completion popup width = %+v, want fill", node.Constraints.Width)
	}

	slot := layout.Slot("completion")
	if slot == nil || slot.Kind != "slot" || slot.Name != "completion" {
		t.Fatalf("default layout completion slot = %+v, want named completion slot", slot)
	}
}

func TestCompletionPopup_typingOpensRankedPopupWithDisplayKindAndSelection(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt:    "> ",
		ViewMode:  repl.ViewFull,
		Width:     70,
		Height:    14,
		Evaluator: repl.EchoEvaluator(),
		Completer: func(_, _ string, _ int) ([]repl.Candidate, int) {
			return []repl.Candidate{
				{Text: "t__i__e"},
				{Text: "a_tie", Display: "a_tie()", Kind: "function"},
				{Text: "tie", Display: "tie()", Kind: "function"},
				{Text: "tie_longer"},
			}, 0
		},
	})

	m = typeString(t, m, "tie")

	if got := fullInputValue(t, m, "> "); got != "tie" {
		t.Fatalf("input = %q, want tie (typing must not accept)", got)
	}

	if !popupVisible(m) {
		t.Fatalf("popup not rendered after typing:\n%s", plainView(m))
	}

	if got := selectedCompletion(t, m); got != "tie() [function]" {
		t.Errorf("selected candidate = %q, want best-ranked tie() [function]", got)
	}

	view := plainView(m)
	for _, want := range []string{"tie_longer", "a_tie() [function]", "t__i__e"} {
		if !strings.Contains(view, want) {
			t.Errorf("popup missing candidate %q:\n%s", want, view)
		}
	}

	if !strings.Contains(view, "│  tie_longer") {
		t.Errorf("unselected candidate should use the blank marker:\n%s", view)
	}

	rankOrder := []string{"tie() [function]", "tie_longer", "a_tie() [function]", "t__i__e"}
	last := -1
	for _, label := range rankOrder {
		at := strings.Index(view, label)
		if at < 0 || at <= last {
			t.Errorf("candidate %q out of ranked order in:\n%s", label, view)
		}

		last = at
	}
}

func TestCompletionPopup_doesNotReflowTranscriptInputOrFooter(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt:    "> ",
		AppName:   "shop",
		Env:       "test",
		ViewMode:  repl.ViewFull,
		Width:     60,
		Height:    12,
		Evaluator: repl.EchoEvaluator(),
		Completer: func(_, input string, _ int) ([]repl.Candidate, int) {
			if strings.HasPrefix(input, "q") {
				return []repl.Candidate{{Text: "query"}, {Text: "quit"}}, 0
			}

			return nil, 0
		},
	})

	m = submitLine(t, m, "one")
	m = submitLine(t, m, "two")
	m = typeString(t, m, "q")

	if !popupVisible(m) {
		t.Fatalf("popup not visible after typing q:\n%s", plainView(m))
	}

	shown := strings.Split(plainView(m), "\n")

	m = press(t, m, tea.KeyEsc)
	hidden := strings.Split(plainView(m), "\n")

	if len(shown) != 12 || len(hidden) != 12 {
		t.Fatalf("line counts shown=%d hidden=%d, want 12 each", len(shown), len(hidden))
	}

	top, bottom := popupBorderRows(t, shown)

	inputRow := len(shown) - 2
	if bottom != inputRow-1 {
		t.Errorf("popup bottom row = %d, want directly above input row %d", bottom, inputRow)
	}

	if !strings.HasPrefix(shown[inputRow], "> q") || shown[inputRow] != hidden[inputRow] {
		t.Errorf("input row changed:\nshown:  %q\nhidden: %q", shown[inputRow], hidden[inputRow])
	}

	footerRow := len(shown) - 1
	if !strings.Contains(shown[footerRow], "Ctrl+O") || !strings.Contains(hidden[footerRow], "Ctrl+O") {
		t.Errorf("footer keyhints missing from last row:\nshown:  %q\nhidden: %q", shown[footerRow], hidden[footerRow])
	}

	for row := range shown {
		if row == footerRow || (row >= top && row <= bottom) {
			continue
		}

		if shown[row] != hidden[row] {
			t.Errorf("flow row %d changed when popup shown:\nshown:  %q\nhidden: %q", row, shown[row], hidden[row])
		}
	}
}

func TestCompletionPopup_keyNavigationCyclesAndResumesHistoryWhenClosed(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt:    "> ",
		ViewMode:  repl.ViewFull,
		Width:     70,
		Height:    14,
		Evaluator: repl.EchoEvaluator(),
		Completer: func(_, _ string, _ int) ([]repl.Candidate, int) {
			return []repl.Candidate{{Text: "q_one"}, {Text: "q_two"}, {Text: "q_three"}}, 0
		},
	}).SetHistory([]string{"older"})

	m = typeString(t, m, "q")

	steps := []struct {
		name string
		key  tea.KeyType
		want string
	}{
		{"initial", 0, "q_one"},
		{"tab forward", tea.KeyTab, "q_two"},
		{"tab forward wrap", tea.KeyTab, "q_three"},
		{"tab forward wraps to first", tea.KeyTab, "q_one"},
		{"shift-tab backward wraps to last", tea.KeyShiftTab, "q_three"},
		{"up moves backward", tea.KeyUp, "q_two"},
		{"down moves forward", tea.KeyDown, "q_three"},
		{"down wraps to first", tea.KeyDown, "q_one"},
	}

	for _, step := range steps {
		if step.key != 0 {
			m = press(t, m, step.key)
		}

		if got := selectedCompletion(t, m); got != step.want {
			t.Errorf("%s: selected = %q, want %q", step.name, got, step.want)
		}

		if got := fullInputValue(t, m, "> "); got != "q" {
			t.Errorf("%s: cycling changed input to %q", step.name, got)
		}
	}

	m = press(t, m, tea.KeyEsc)
	if popupVisible(m) {
		t.Fatal("Esc should dismiss the completion popup")
	}

	if got := fullInputValue(t, m, "> "); got != "q" {
		t.Errorf("Esc changed input to %q, want q", got)
	}

	m = press(t, m, tea.KeyEsc)
	if popupVisible(m) {
		t.Fatal("Esc with popup closed should not reopen it")
	}

	m = press(t, m, tea.KeyShiftTab)
	if !popupVisible(m) || selectedCompletion(t, m) != "q_one" {
		t.Fatalf("Shift+Tab should reopen popup on best candidate:\n%s", plainView(m))
	}

	m = press(t, m, tea.KeyEsc)
	m = press(t, m, tea.KeyUp)

	if got := fullInputValue(t, m, "> "); got != "older" {
		t.Errorf("Up with popup closed = %q, want history entry older", got)
	}

	if popupVisible(m) {
		t.Errorf("history navigation should not open the popup:\n%s", plainView(m))
	}
}

func TestCompletionPopup_enterAcceptsThenSecondEnterSubmits(t *testing.T) {
	var submitted []string

	m := repl.New(repl.Options{
		Prompt:   "> ",
		ViewMode: repl.ViewFull,
		Width:    70,
		Height:   14,
		Evaluator: repl.EvaluatorFunc(func(_, line string) repl.Result {
			submitted = append(submitted, line)

			return repl.Result{Output: line}
		}),
		Completer: func(_, _ string, _ int) ([]repl.Candidate, int) {
			return []repl.Candidate{
				{Text: "query", Display: "query()", Kind: "function"},
				{Text: "queryOne", Display: "queryOne()", Kind: "function"},
			}, 3
		},
	})

	m = typeString(t, m, "db.q")
	m = press(t, m, tea.KeyTab)

	if got := selectedCompletion(t, m); got != "queryOne() [function]" {
		t.Fatalf("Tab selection = %q, want queryOne", got)
	}

	m = press(t, m, tea.KeyEnter)

	if got := fullInputValue(t, m, "> "); got != "db.queryOne" {
		t.Errorf("accepted input = %q, want db.queryOne", got)
	}

	if len(submitted) != 0 {
		t.Errorf("first Enter submitted %v, want no submission", submitted)
	}

	if popupVisible(m) {
		t.Errorf("accepting should close the popup:\n%s", plainView(m))
	}

	press(t, m, tea.KeyEnter)

	if len(submitted) != 1 || submitted[0] != "db.queryOne" {
		t.Errorf("submissions = %v, want [db.queryOne]", submitted)
	}
}

func TestCompletionPopup_acceptReplacesTokenSpanPreservesSuffixAndMovesCursor(t *testing.T) {
	var submitted []string

	m := repl.New(repl.Options{
		Prompt:   "> ",
		ViewMode: repl.ViewFull,
		Width:    70,
		Height:   14,
		Evaluator: repl.EvaluatorFunc(func(_, line string) repl.Result {
			submitted = append(submitted, line)

			return repl.Result{Output: line}
		}),
		Completer: func(_, _ string, _ int) ([]repl.Candidate, int) {
			return []repl.Candidate{{Text: "query"}}, 3
		},
	})

	m = typeString(t, m, "db.q!")
	m = press(t, m, tea.KeyLeft)
	m = press(t, m, tea.KeyEnter)

	if got := fullInputValue(t, m, "> "); got != "db.query!" {
		t.Fatalf("accepted input = %q, want db.query!", got)
	}

	if popupVisible(m) || len(submitted) != 0 {
		t.Fatalf("accept should close popup without submitting: visible=%v submitted=%v", popupVisible(m), submitted)
	}

	m = typeString(t, m, "x")
	if got := fullInputValue(t, m, "> "); got != "db.queryx!" {
		t.Errorf("cursor after accept should sit before suffix, input = %q", got)
	}

	press(t, m, tea.KeyEnter)
	if len(submitted) != 1 || submitted[0] != "db.queryx!" {
		t.Errorf("submissions = %v, want [db.queryx!]", submitted)
	}
}

func TestCompletionPopup_escDismissesAndTypingUpdatesCandidates(t *testing.T) {
	var calls int

	m := repl.New(repl.Options{
		Prompt:    "> ",
		ViewMode:  repl.ViewFull,
		Width:     70,
		Height:    14,
		Evaluator: repl.EchoEvaluator(),
		Completer: func(_, input string, _ int) ([]repl.Candidate, int) {
			calls++

			switch input {
			case "q":
				return []repl.Candidate{{Text: "query"}, {Text: "quit"}}, 0
			case "qu":
				return []repl.Candidate{{Text: "query"}}, 0
			default:
				return nil, 0
			}
		},
	})

	m = typeString(t, m, "q")
	if !popupVisible(m) || selectedCompletion(t, m) != "query" {
		t.Fatalf("popup should open on q with query selected:\n%s", plainView(m))
	}

	m = press(t, m, tea.KeyEsc)
	if popupVisible(m) {
		t.Fatal("Esc should dismiss popup")
	}

	if got := fullInputValue(t, m, "> "); got != "q" {
		t.Errorf("Esc changed input to %q", got)
	}

	m = press(t, m, tea.KeyTab)
	if !popupVisible(m) || selectedCompletion(t, m) != "query" {
		t.Fatalf("Tab should reopen popup on best candidate:\n%s", plainView(m))
	}

	m = typeString(t, m, "u")
	if got := fullInputValue(t, m, "> "); got != "qu" {
		t.Fatalf("typing after reopen input = %q, want qu", got)
	}

	view := plainView(m)
	if !strings.Contains(view, "query") || strings.Contains(view, "quit") {
		t.Errorf("popup did not recompute {query} for qu:\n%s", view)
	}

	m = typeString(t, m, "x")
	if got := fullInputValue(t, m, "> "); got != "qux" {
		t.Fatalf("input = %q, want qux", got)
	}

	if popupVisible(m) {
		t.Errorf("no-match input should hide popup:\n%s", plainView(m))
	}

	m = press(t, m, tea.KeyBackspace)
	if !popupVisible(m) || selectedCompletion(t, m) != "query" {
		t.Errorf("backspace to qu should recompute and reopen popup:\n%s", plainView(m))
	}

	m = press(t, m, tea.KeyBackspace)
	m = press(t, m, tea.KeyBackspace)

	if got := fullInputValue(t, m, "> "); got != "" {
		t.Fatalf("input after clearing = %q, want empty", got)
	}

	if popupVisible(m) {
		t.Errorf("empty input should suppress popup:\n%s", plainView(m))
	}

	if calls == 0 {
		t.Error("completer was never called")
	}
}

// suppressionCompleter returns one displayable candidate for q/full-view checks
// and an empty-token candidate for foo(.
func suppressionCompleter() repl.Completer {
	candidates := []repl.Candidate{{Text: "query", Display: "query()", Kind: "function"}}

	return func(_, input string, cursor int) ([]repl.Candidate, int) {
		if input == "foo(" {
			return candidates, cursor
		}

		if strings.HasPrefix(input, "q") {
			return candidates, 0
		}

		return nil, 0
	}
}

func TestCompletionPopup_suppressesForEmptyNoMatchAndNoToken(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt: "> ", ViewMode: repl.ViewFull, Width: 60, Height: 12,
		Evaluator: repl.EchoEvaluator(), Completer: suppressionCompleter(),
	})

	if popupVisible(m) {
		t.Fatal("empty input should not show popup")
	}

	m = typeString(t, m, "zz")
	if popupVisible(m) {
		t.Errorf("no-match token should suppress popup:\n%s", plainView(m))
	}

	m = press(t, m, tea.KeyBackspace)
	m = press(t, m, tea.KeyBackspace)
	m = typeString(t, m, "foo(")
	if popupVisible(m) {
		t.Errorf("empty token should suppress candidates:\n%s", plainView(m))
	}

	colon := repl.New(repl.Options{
		Prompt: "> ", ViewMode: repl.ViewFull, Width: 60, Height: 12,
		Evaluator: repl.EchoEvaluator(),
	})
	colon = typeString(t, colon, ":")
	if popupVisible(colon) {
		t.Errorf("bare colon is not a completable token:\n%s", plainView(colon))
	}
}

func TestCompletionPopup_suppressesDuringHistorySearch(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt: "> ", ViewMode: repl.ViewFull, Width: 60, Height: 12,
		Evaluator: repl.EchoEvaluator(), Completer: suppressionCompleter(),
	}).SetHistory([]string{"query old"})

	m = typeString(t, m, "q")
	if !popupVisible(m) {
		t.Fatal("popup should open before search")
	}

	m = press(t, m, tea.KeyCtrlR)
	view := plainView(m)
	if !strings.Contains(view, "(reverse-i-search)") {
		t.Fatalf("search status missing:\n%s", view)
	}

	if strings.Contains(view, "╭") || strings.Contains(view, "query()") {
		t.Errorf("popup must be suppressed during history search:\n%s", view)
	}

	m = typeString(t, m, "o")
	if strings.Contains(plainView(m), "╭") {
		t.Errorf("typing search query must not open popup:\n%s", plainView(m))
	}

	m = press(t, m, tea.KeyEsc)
	if popupVisible(m) {
		t.Errorf("cancelling search should leave popup closed:\n%s", plainView(m))
	}
}

func TestCompletionPopup_suppressesWhileBrowserPanelOpen(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt: "> ", ViewMode: repl.ViewFull, Width: 80, Height: 14,
		Evaluator: repl.EchoEvaluator(), Completer: suppressionCompleter(), Catalog: testMetadataCatalog(),
	})

	m = typeString(t, m, "q")
	if !popupVisible(m) {
		t.Fatal("popup should open before panel")
	}

	m = press(t, m, tea.KeyCtrlB)
	view := plainView(m)
	if !strings.Contains(view, "Model browser") {
		t.Fatalf("browser panel did not open:\n%s", view)
	}

	if strings.Contains(view, "╭") || strings.Contains(view, "query()") {
		t.Errorf("popup must be suppressed while panel open:\n%s", view)
	}

	m = press(t, m, tea.KeyTab)
	if popupVisible(m) || fullInputValue(t, m, "> ") != "q" {
		t.Errorf("Tab with panel open must not open popup or mutate input:\n%s", plainView(m))
	}

	m = press(t, m, tea.KeyCtrlB)
	if popupVisible(m) {
		t.Errorf("closing panel should leave menu cleared until reopened:\n%s", plainView(m))
	}

	m = press(t, m, tea.KeyTab)
	if !popupVisible(m) {
		t.Errorf("Tab after closing panel should reopen popup:\n%s", plainView(m))
	}
}

func TestCompletionPopup_suppressesWhenBlurredAndReopensOnFocusTab(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt: "> ", ViewMode: repl.ViewFull, Width: 60, Height: 12,
		Evaluator: repl.EchoEvaluator(), Completer: suppressionCompleter(),
	})

	m = typeString(t, m, "q")
	if !popupVisible(m) {
		t.Fatal("popup should open while focused")
	}

	m.Blur()
	if popupVisible(m) {
		t.Errorf("blurred component must not render popup:\n%s", plainView(m))
	}

	m = typeString(t, m, "u")
	if got := fullInputValue(t, m, "> "); got != "q" {
		t.Errorf("blurred component accepted typing, input = %q", got)
	}

	m.Focus()
	if popupVisible(m) {
		t.Errorf("focus should start with cleared menu:\n%s", plainView(m))
	}

	m = press(t, m, tea.KeyTab)
	if !popupVisible(m) {
		t.Errorf("Tab after focus should reopen popup when candidates exist:\n%s", plainView(m))
	}
}

func TestCompletionPopup_compactModeKeepsInlineCompletionWithoutPopup(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt: "> ", Width: 60, Height: 12,
		Evaluator: repl.EchoEvaluator(), Completer: suppressionCompleter(),
	})

	m = typeString(t, m, "q")
	view := plainView(m)
	if strings.Contains(view, "╭") || strings.Contains(view, "query()") {
		t.Errorf("compact view must not render popup:\n%s", view)
	}

	m = press(t, m, tea.KeyTab)
	if got := inputValue(t, m, "> "); got != "query" {
		t.Errorf("compact Tab inline completion = %q, want query", got)
	}
}

func TestCompletionPopup_colonCommandAndModeArgumentCompletion(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt:    "> ",
		ViewMode:  repl.ViewFull,
		Width:     80,
		Height:    14,
		Modes:     []repl.Mode{{Name: "teal", Prompt: "tl> "}, {Name: "lua", Prompt: "lua> "}},
		Evaluator: repl.EchoEvaluator(),
	})

	m = typeString(t, m, ":he")
	if !popupVisible(m) {
		t.Fatalf("colon command popup did not open:\n%s", plainView(m))
	}

	selected := selectedCompletion(t, m)
	if !strings.Contains(selected, ":help") || !strings.Contains(selected, "[command]") {
		t.Errorf("selected command row = %q, want :help with command kind", selected)
	}

	m = press(t, m, tea.KeyEnter)
	if got := fullInputValue(t, m, "tl> "); got != ":help" {
		t.Fatalf("command accept input = %q, want :help", got)
	}

	if popupVisible(m) {
		t.Fatal("command accept should close popup")
	}

	m = press(t, m, tea.KeyEnter)
	if view := plainView(m); !strings.Contains(view, ":mode") || !strings.Contains(view, ":reset") {
		t.Errorf("second Enter should execute :help:\n%s", view)
	}

	m = typeString(t, m, ":mode l")
	if !popupVisible(m) {
		t.Fatalf("mode argument popup did not open:\n%s", plainView(m))
	}

	if got := selectedCompletion(t, m); got != "lua [mode]" {
		t.Errorf("mode selected = %q, want lua [mode]", got)
	}

	m = press(t, m, tea.KeyEnter)
	m = press(t, m, tea.KeyEnter)

	if got := m.CurrentMode(); got != "lua" {
		t.Errorf("CurrentMode = %q, want lua after second Enter", got)
	}
}

func TestCompletionPopup_scrollWindowBoundsRowsAndShowsOverflowIndicators(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt:    "> ",
		ViewMode:  repl.ViewFull,
		Width:     70,
		Height:    16,
		Evaluator: repl.EchoEvaluator(),
		Completer: func(_, _ string, _ int) ([]repl.Candidate, int) {
			cands := make([]repl.Candidate, 12)
			for i := range cands {
				cands[i] = repl.Candidate{Text: fmt.Sprintf("item%02d", i)}
			}

			return cands, 0
		},
	})

	m = typeString(t, m, "item")

	if got := selectedCompletion(t, m); got != "item00" {
		t.Fatalf("initial selected = %q, want item00", got)
	}

	view := plainView(m)
	if !strings.Contains(view, "↓ 5 below") {
		t.Errorf("top-of-list overflow indicator missing:\n%s", view)
	}

	if strings.Contains(view, "item07") || strings.Contains(view, "item11") {
		t.Errorf("top window should hide later candidates:\n%s", view)
	}

	rows := scrollCompletionLines(t, m)
	if len(rows) != 8 {
		t.Errorf("popup content rows = %d, want bounded 8", len(rows))
	}

	m = press(t, m, tea.KeyUp)

	if got := selectedCompletion(t, m); got != "item11" {
		t.Errorf("Up from first wraps to item11, got %q", got)
	}

	view = plainView(m)
	if !strings.Contains(view, "↑ 5 above") || strings.Contains(view, "item00") {
		t.Errorf("bottom window should show above indicator and hide item00:\n%s", view)
	}

	m = press(t, m, tea.KeyDown)
	if got := selectedCompletion(t, m); got != "item00" {
		t.Errorf("Down from last wraps to item00, got %q", got)
	}

	for range 6 {
		m = press(t, m, tea.KeyDown)
	}

	if got := selectedCompletion(t, m); got != "item06" {
		t.Fatalf("selected = %q, want item06", got)
	}

	view = plainView(m)
	if !strings.Contains(view, "↑ 3 above · ↓ 2 below") {
		t.Errorf("middle window overflow indicators missing:\n%s", view)
	}

	for _, want := range []string{"item03", "item06", "item09"} {
		if !strings.Contains(view, want) {
			t.Errorf("middle window missing %q:\n%s", want, view)
		}
	}

	for _, unwanted := range []string{"item00", "item02", "item10", "item11"} {
		if strings.Contains(view, unwanted) {
			t.Errorf("middle window unexpectedly contains %q:\n%s", unwanted, view)
		}
	}
}

func TestCompletionPopup_colonCommandCompletionPreservesCommandOrderAndCase(t *testing.T) {
	browser := repl.NewBrowserRegistry()
	for _, name := range []string{"Wxxxxxw", "Aw"} {
		if err := browser.Register(repl.ModelMetadata{Name: name, Table: name}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}

	m := repl.New(repl.Options{
		Prompt: "-> ", ViewMode: repl.ViewFull, Width: 70, Height: 14,
		Evaluator: repl.EchoEvaluator(), Browser: browser,
	})

	m = typeString(t, m, ":models w")
	if !popupVisible(m) {
		t.Fatalf("popup did not open for :models w:\n%s", plainView(m))
	}

	if got := selectedCompletion(t, m); got != "Aw [model]" {
		t.Fatalf("case-sensitive :models selection = %q, want Aw [model]", got)
	}

	m = press(t, m, tea.KeyTab)
	if got := selectedCompletion(t, m); got != "Wxxxxxw [model]" {
		t.Errorf("second :models candidate = %q, want Wxxxxxw [model]", got)
	}

	caseMismatch := repl.New(repl.Options{
		Prompt: "> ", ViewMode: repl.ViewFull, Width: 70, Height: 14,
		Evaluator: repl.EchoEvaluator(), Catalog: testMetadataCatalog(),
	})
	caseMismatch = typeString(t, caseMismatch, ":models widget")
	if popupVisible(caseMismatch) {
		t.Errorf("case-mismatched :models query should suppress popup:\n%s", plainView(caseMismatch))
	}

	noop := func(repl.CommandContext, []string) repl.CommandResult { return repl.CommandResult{} }
	custom := repl.New(repl.Options{
		Prompt: "> ", ViewMode: repl.ViewFull, Width: 70, Height: 14,
		Evaluator: repl.EchoEvaluator(),
		Commands: []repl.Command{{
			Name: "pick", Handler: noop,
			Complete: func(repl.CommandContext, []string, string) []repl.Candidate {
				return []repl.Candidate{{Text: "zzz", Kind: "custom"}, {Text: "aaa", Kind: "custom"}}
			},
		}},
	})

	custom = typeString(t, custom, ":pick a")
	if got := selectedCompletion(t, custom); got != "zzz [custom]" {
		t.Errorf("custom CommandCompleter order not preserved: selected %q, want zzz [custom]", got)
	}

	custom = press(t, custom, tea.KeyTab)
	if got := selectedCompletion(t, custom); got != "aaa [custom]" {
		t.Errorf("custom CommandCompleter second candidate = %q, want aaa [custom]", got)
	}
}

func TestCompletionPopup_customKeymapsTakePrecedence(t *testing.T) {
	candidates := []repl.Candidate{{Text: "query", Display: "query()", Kind: "function"}}
	completer := func(_, _ string, _ int) ([]repl.Candidate, int) { return candidates, 0 }

	t.Run("tab keymap", func(t *testing.T) {
		keymaps := repl.NewKeymapRegistry()
		if err := keymaps.Register("tab", func(repl.CommandContext) repl.CommandResult {
			return repl.CommandResult{Output: "tab keymap fired"}
		}); err != nil {
			t.Fatalf("register tab keymap: %v", err)
		}

		m := repl.New(repl.Options{
			Prompt: "> ", ViewMode: repl.ViewFull, Width: 70, Height: 14,
			Evaluator: repl.EchoEvaluator(), Completer: completer, Keymaps: keymaps,
		})

		m = typeString(t, m, "q")
		m = press(t, m, tea.KeyTab)

		view := plainView(m)
		if !strings.Contains(view, "tab keymap fired") {
			t.Errorf("custom tab keymap did not fire:\n%s", view)
		}

		if got := fullInputValue(t, m, "> "); got != "q" {
			t.Errorf("tab keymap input = %q, want q", got)
		}

		if popupVisible(m) {
			t.Errorf("handled keymap should clear stale popup:\n%s", view)
		}
	})

	t.Run("enter keymap", func(t *testing.T) {
		var submitted []string
		keymaps := repl.NewKeymapRegistry()
		if err := keymaps.Register("enter", func(repl.CommandContext) repl.CommandResult {
			return repl.CommandResult{Output: "enter keymap fired"}
		}); err != nil {
			t.Fatalf("register enter keymap: %v", err)
		}

		m := repl.New(repl.Options{
			Prompt: "> ", ViewMode: repl.ViewFull, Width: 70, Height: 14,
			Evaluator: repl.EvaluatorFunc(func(_, line string) repl.Result {
				submitted = append(submitted, line)

				return repl.Result{Output: line}
			}),
			Completer: completer, Keymaps: keymaps,
		})

		m = typeString(t, m, "q")
		m = press(t, m, tea.KeyEnter)

		view := plainView(m)
		if !strings.Contains(view, "enter keymap fired") {
			t.Errorf("custom enter keymap did not fire:\n%s", view)
		}

		if got := fullInputValue(t, m, "> "); got != "q" {
			t.Errorf("enter keymap should not accept candidate, input = %q", got)
		}

		if len(submitted) != 0 {
			t.Errorf("enter keymap submitted %v, want none", submitted)
		}

		if popupVisible(m) {
			t.Errorf("handled keymap should clear stale popup:\n%s", view)
		}
	})
}

func lifecycleCompleter() repl.Completer {
	candidates := []repl.Candidate{{Text: "query", Display: "query()", Kind: "function"}}

	return func(_, _ string, _ int) ([]repl.Candidate, int) { return candidates, 0 }
}

func TestCompletionPopup_resetClearsStaleMenu(t *testing.T) {
	completer := lifecycleCompleter()
	m := repl.New(repl.Options{
		Prompt: "> ", ViewMode: repl.ViewFull, Width: 70, Height: 14,
		Evaluator: repl.EchoEvaluator(), Completer: completer,
	})

	m = typeString(t, m, "q")
	if !popupVisible(m) {
		t.Fatal("popup should open")
	}

	m = typeString(t, m, "x")
	m = press(t, m, tea.KeyBackspace)
	m = press(t, m, tea.KeyBackspace)
	m = typeString(t, m, ":reset")
	m = press(t, m, tea.KeyEsc)
	m = press(t, m, tea.KeyEnter)

	if popupVisible(m) {
		t.Errorf("reset left popup visible:\n%s", plainView(m))
	}

	if got := fullInputValue(t, m, "> "); got != "" {
		t.Errorf("input after reset = %q, want empty", got)
	}
}

func TestCompletionPopup_submissionClearsStaleMenu(t *testing.T) {
	completer := lifecycleCompleter()
	m := repl.New(repl.Options{
		Prompt: "> ", ViewMode: repl.ViewFull, Width: 70, Height: 14,
		Evaluator: repl.EchoEvaluator(), Completer: completer,
	})

	m = typeString(t, m, "q")
	m = press(t, m, tea.KeyEsc)
	m = press(t, m, tea.KeyEnter)

	view := plainView(m)
	if popupVisible(m) || strings.Contains(view, "query()") {
		t.Errorf("submission left stale popup/candidate state:\n%s", view)
	}

	m = typeString(t, m, "q")
	if !popupVisible(m) || selectedCompletion(t, m) != "query() [function]" {
		t.Errorf("typing after submission should open fresh popup:\n%s", plainView(m))
	}
}

func TestCompletionPopup_viewSwitchClearsStaleMenu(t *testing.T) {
	completer := lifecycleCompleter()
	m := repl.New(repl.Options{
		Prompt: "> ", ViewMode: repl.ViewFull, Width: 70, Height: 14,
		Evaluator: repl.EchoEvaluator(), Completer: completer,
	})

	m = typeString(t, m, "q")
	m = press(t, m, tea.KeyCtrlO)
	if popupVisible(m) {
		t.Errorf("compact view shows popup:\n%s", plainView(m))
	}

	m = press(t, m, tea.KeyCtrlO)
	if popupVisible(m) {
		t.Errorf("full-view toggle should not restore stale popup:\n%s", plainView(m))
	}

	m = press(t, m, tea.KeyTab)
	if !popupVisible(m) {
		t.Errorf("Tab should reopen popup after view toggle:\n%s", plainView(m))
	}

	m = m.SetViewMode(repl.ViewCompact)
	if popupVisible(m) {
		t.Errorf("SetViewMode compact left popup:\n%s", plainView(m))
	}

	m = m.SetViewMode(repl.ViewFull)
	if popupVisible(m) {
		t.Errorf("SetViewMode full restored stale popup:\n%s", plainView(m))
	}
}

func TestCompletionPopup_windowResizeClearsStaleMenuAndReopens(t *testing.T) {
	completer := lifecycleCompleter()
	m := repl.New(repl.Options{
		Prompt: "> ", ViewMode: repl.ViewFull, Width: 70, Height: 14,
		Evaluator: repl.EchoEvaluator(), Completer: completer,
	})

	m = typeString(t, m, "q")
	m = sendSize(t, m, 40, 10)

	if popupVisible(m) {
		t.Errorf("WindowSizeMsg should clear popup:\n%s", plainView(m))
	}

	m = press(t, m, tea.KeyTab)
	view := plainView(m)
	if !strings.Contains(view, "╭") || !strings.Contains(view, "query()") {
		t.Errorf("Tab should reopen popup after resize:\n%s", view)
	}

	lines := strings.Split(view, "\n")
	if len(lines) != 10 {
		t.Errorf("resized full view lines = %d, want 10", len(lines))
	}

	for i, line := range lines {
		if width := lipgloss.Width(line); width > 40 {
			t.Errorf("resized line %d width = %d, want <= 40: %q", i, width, line)
		}
	}
}

func TestCompletionPopup_modeSwitchClearsMenuAndUsesNewMode(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt:   "> ",
		Modes:    []repl.Mode{{Name: "teal", Prompt: "tl> "}, {Name: "lua", Prompt: "lua> "}},
		ViewMode: repl.ViewFull, Width: 70, Height: 14,
		Evaluator: repl.EchoEvaluator(),
		Completer: func(mode, _ string, _ int) ([]repl.Candidate, int) {
			return []repl.Candidate{{Text: mode + "query", Display: mode + "()", Kind: "function"}}, 0
		},
	})

	m = typeString(t, m, "q")
	if got := selectedCompletion(t, m); got != "teal() [function]" {
		t.Fatalf("teal selected = %q", got)
	}

	m = press(t, m, tea.KeyBackspace)
	m = typeString(t, m, ":mode lua")
	m = press(t, m, tea.KeyEsc)
	m = press(t, m, tea.KeyEnter)

	if got := m.CurrentMode(); got != "lua" {
		t.Fatalf("mode = %q, want lua", got)
	}

	if popupVisible(m) {
		t.Errorf("mode switch should clear popup:\n%s", plainView(m))
	}

	m = typeString(t, m, "q")
	if got := selectedCompletion(t, m); got != "lua() [function]" {
		t.Errorf("lua selected = %q, want lua() [function]", got)
	}
}

func TestCompletionPopup_stylesANSIAndZeroStylesAreSafe(t *testing.T) {
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	defer lipgloss.SetColorProfile(previous)

	completer := func(_, _ string, _ int) ([]repl.Candidate, int) {
		return []repl.Candidate{
			{Text: "query", Display: "query()", Kind: "function"},
			{Text: "quit", Display: "quit()", Kind: "command"},
		}, 0
	}

	m := repl.New(repl.Options{
		Prompt: "> ", ViewMode: repl.ViewFull, Width: 60, Height: 12,
		Evaluator: repl.EchoEvaluator(), Completer: completer,
	})

	m = typeString(t, m, "q")
	raw := m.View()
	rawLines := strings.Split(raw, "\n")

	if len(rawLines) != 12 {
		t.Fatalf("styled view lines = %d, want 12", len(rawLines))
	}

	selectedRaw := ""
	for _, line := range rawLines {
		if strings.Contains(line, "> query() [function]") {
			selectedRaw = line

			break
		}
	}

	if selectedRaw == "" {
		t.Fatalf("styled selected row missing:\n%s", raw)
	}

	if !strings.Contains(selectedRaw, "\x1b[") {
		t.Errorf("selected row has no ANSI highlight: %q", selectedRaw)
	}

	for i, line := range rawLines {
		if width := lipgloss.Width(line); width != 60 {
			t.Errorf("styled line %d width = %d, want 60: %q", i, width, line)
		}
	}

	m = press(t, m, tea.KeyEsc)
	hiddenRawLines := strings.Split(m.View(), "\n")
	top, bottom := popupBorderRows(t, rawLines)

	for row := range rawLines {
		if row == len(rawLines)-1 || (row >= top && row <= bottom) {
			continue
		}

		if rawLines[row] != hiddenRawLines[row] {
			t.Errorf("ANSI row %d changed when popup shown:\nshown:  %q\nhidden: %q", row, rawLines[row], hiddenRawLines[row])
		}
	}

	zero := repl.New(repl.Options{
		Prompt: "> ", ViewMode: repl.ViewFull, Width: 60, Height: 12,
		Evaluator: repl.EchoEvaluator(), Completer: completer,
	}).SetStyles(repl.Styles{})

	zero = typeString(t, zero, "q")
	zeroPlain := plainView(zero)
	if !strings.Contains(zeroPlain, "│> query() [function]") {
		t.Errorf("zero Styles popup missing selected indicator:\n%s", zeroPlain)
	}
}

func TestCompletionPopup_embeddedHostAndStandaloneRunner(t *testing.T) {
	t.Run("embedded host", func(t *testing.T) {
		child := repl.New(repl.Options{
			Prompt: "> ", ViewMode: repl.ViewFull, Width: 70, Height: 14,
			Evaluator: repl.EchoEvaluator(),
			Completer: func(_, _ string, _ int) ([]repl.Candidate, int) {
				return []repl.Candidate{
					{Text: "query", Display: "query()", Kind: "function"},
					{Text: "queryOne", Display: "queryOne()", Kind: "function"},
				}, 0
			},
		})

		host := hostModel{repl: child}
		for _, r := range "q" {
			next, _ := host.Update(keyMsg(tea.KeyRunes, r))
			host = next.(hostModel)
		}

		if !strings.Contains(stripStyles(host.View()), "│> query() [function]") {
			t.Errorf("embedded host view missing popup:\n%s", stripStyles(host.View()))
		}

		next, _ := host.Update(keyMsg(tea.KeyTab))
		host = next.(hostModel)

		if !strings.Contains(stripStyles(host.View()), "│> queryOne() [function]") {
			t.Errorf("embedded host Tab did not cycle popup:\n%s", stripStyles(host.View()))
		}
	})

	t.Run("standalone runner", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()

		var submitted []string
		evaluator := repl.EvaluatorFunc(func(_, line string) repl.Result {
			submitted = append(submitted, line)

			return repl.Result{Output: line}
		})

		var out bytes.Buffer

		err := repl.Run(
			repl.Options{
				AppName:   "test",
				Width:     80,
				Height:    12,
				Evaluator: evaluator,
				Completer: func(_, _ string, _ int) ([]repl.Candidate, int) {
					return []repl.Candidate{{Text: "query", Display: "query()", Kind: "function"}}, 0
				},
			},
			tea.WithContext(ctx),
			// Ctrl+O full view, type q, accept with Enter, submit with Enter, quit.
			tea.WithInput(strings.NewReader("\x0fq\r\r\x04")),
			tea.WithOutput(&out),
			tea.WithoutSignalHandler(),
		)
		if err != nil {
			t.Fatalf("Run returned error: %v", err)
		}

		if joined := strings.Join(submitted, ","); joined != "query" {
			t.Errorf("submissions = %v, want [query]", submitted)
		}

		plain := runnerANSI.ReplaceAllString(out.String(), "")
		if !strings.Contains(plain, "query") {
			t.Errorf("standalone runner output missing submitted value:\n%s", plain)
		}
	})
}

func TestCompletionPopup_fullViewSizingClampsPopupToViewport(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt:    "> ",
		ViewMode:  repl.ViewFull,
		Width:     40,
		Height:    10,
		Evaluator: repl.EchoEvaluator(),
		Completer: func(_, _ string, _ int) ([]repl.Candidate, int) {
			cands := make([]repl.Candidate, 12)
			for i := range cands {
				cands[i] = repl.Candidate{Text: fmt.Sprintf("item%02d", i)}
			}

			return cands, 0
		},
	})

	m = typeString(t, m, "item")
	assertSizedView(t, m, 40, 10, true)

	m = sendSize(t, m, 30, 8)
	assertSizedView(t, m, 30, 8, false)

	m = press(t, m, tea.KeyTab)
	assertSizedView(t, m, 30, 8, true)

	m = sendSize(t, m, 20, 6)
	m = press(t, m, tea.KeyTab)
	assertSizedView(t, m, 20, 6, true)

	// In a short viewport the scroll window must keep the selected row
	// visible instead of clipping it below the popup box.
	m = press(t, m, tea.KeyDown)
	m = press(t, m, tea.KeyDown)
	assertSizedView(t, m, 20, 6, true)
	if got := selectedCompletion(t, m); got != "item02" {
		t.Errorf("selected row after short-viewport scroll = %q, want item02", got)
	}

	// A viewport with no transcript rows above the input has no room for the
	// bordered popup, so it is omitted without touching the input/footer rows.
	m = sendSize(t, m, 20, 4)
	m = press(t, m, tea.KeyTab)
	assertSizedView(t, m, 20, 4, false)
	if got := fullInputValue(t, m, "> "); got != "item" {
		t.Errorf("input after omitted popup = %q, want item", got)
	}
}

// assertSizedView checks the full view fills the viewport and contains or
// omits the popup as requested.
func assertSizedView(t *testing.T, m repl.Model, width, height int, wantPopup bool) {
	t.Helper()

	view := plainView(m)
	lines := strings.Split(view, "\n")
	if len(lines) != height {
		t.Fatalf("view lines = %d, want %d:\n%s", len(lines), height, view)
	}

	for i, line := range lines {
		if got := lipgloss.Width(line); got > width {
			t.Errorf("line %d width = %d, want <= %d: %q", i, got, width, line)
		}
	}

	if strings.Contains(view, "╭") != wantPopup {
		t.Errorf("popup visible = %v, want %v:\n%s", !wantPopup, wantPopup, view)
	}

	if wantPopup {
		if !strings.Contains(view, "│> item") {
			t.Errorf("sized popup missing highlighted candidate:\n%s", view)
		}

		if inputRow := lines[len(lines)-2]; !strings.HasPrefix(inputRow, "> item") {
			t.Errorf("popup clipped input row: %q", inputRow)
		}

		if footerRow := lines[len(lines)-1]; !strings.Contains(footerRow, "select") {
			t.Errorf("popup clipped footer keyhints row: %q", footerRow)
		}
	}
}
