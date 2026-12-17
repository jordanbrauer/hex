package repl_test

import (
	"reflect"
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jordanbrauer/hex/repl"
)

// ansiEscape matches the SGR sequences lipgloss emits when a colour profile is
// active. Tests assert on the text users see, not on styling.
var ansiEscape = regexp.MustCompile("\x1b\\[[0-9;]*m")

// stripStyles returns the plain text View renders.
func stripStyles(s string) string { return ansiEscape.ReplaceAllString(s, "") }

// inputValue reads the text currently in the model's input line from the last
// line of the compact view.
func inputValue(t *testing.T, m repl.Model, prompt string) string {
	t.Helper()

	view := stripStyles(m.View())
	lines := strings.Split(view, "\n")
	line := lines[len(lines)-1]

	after, ok := strings.CutPrefix(line, prompt)
	if !ok {
		t.Fatalf("View() last line = %q, want it to start with prompt %q", line, prompt)
	}

	return strings.TrimSuffix(after, " ")
}

// emittedQuit reports whether running cmd (or anything a Batch/Sequence
// bundles) resolves to tea.QuitMsg.
func emittedQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}

	return messageQuits(cmd())
}

func messageQuits(msg tea.Msg) bool {
	if _, ok := msg.(tea.QuitMsg); ok {
		return true
	}

	value := reflect.ValueOf(msg)
	if value.Kind() != reflect.Slice {
		return false
	}

	for i := range value.Len() {
		sub, ok := value.Index(i).Interface().(tea.Cmd)
		if ok && emittedQuit(sub) {
			return true
		}
	}

	return false
}

// press sends a key message through Update and returns the updated model.
func press(t *testing.T, m repl.Model, key tea.KeyType, runes ...rune) repl.Model {
	t.Helper()

	newModel, _ := m.Update(keyMsg(key, runes...))

	return newModel.(repl.Model)
}

// pressCmd sends a key message through Update and returns model plus command.
func pressCmd(t *testing.T, m repl.Model, key tea.KeyType, runes ...rune) (repl.Model, tea.Cmd) {
	t.Helper()

	newModel, cmd := m.Update(keyMsg(key, runes...))

	return newModel.(repl.Model), cmd
}

func keyMsg(key tea.KeyType, runes ...rune) tea.KeyMsg {
	if len(runes) > 0 {
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: runes}
	}

	return tea.KeyMsg{Type: key}
}

// typeString sends each rune through Update.
func typeString(t *testing.T, m repl.Model, s string) repl.Model {
	t.Helper()

	for _, r := range s {
		m = press(t, m, tea.KeyRunes, r)
	}

	return m
}

// submitLine types line and presses Enter. In full view any completion popup
// opened while typing is dismissed first so the line submits instead of
// accepting a highlighted suggestion.
func submitLine(t *testing.T, m repl.Model, line string) repl.Model {
	t.Helper()

	m = typeString(t, m, line)
	if m.ViewMode() == repl.ViewFull {
		m = press(t, m, tea.KeyEsc)
	}

	m = press(t, m, tea.KeyEnter)

	return m
}

// sendSize sends a WindowSizeMsg through Update.
func sendSize(t *testing.T, m repl.Model, width, height int) repl.Model {
	t.Helper()

	newModel, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: height})

	return newModel.(repl.Model)
}

// plainView returns the unstyled view.
func plainView(m repl.Model) string {
	return stripStyles(m.View())
}
