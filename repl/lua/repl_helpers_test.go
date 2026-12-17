package lua_test

import (
	"embed"
	"regexp"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jordanbrauer/hex/repl"
)

//go:embed testdata
var fixtureFS embed.FS

var ansiEscape = regexp.MustCompile("\x1b\\[[0-9;]*m")

func stripStyles(s string) string { return ansiEscape.ReplaceAllString(s, "") }

func plainView(m repl.Model) string { return stripStyles(m.View()) }

func press(t *testing.T, m repl.Model, key tea.KeyType, runes ...rune) repl.Model {
	t.Helper()

	newModel, _ := m.Update(keyMsg(key, runes...))

	return newModel.(repl.Model)
}

func keyMsg(key tea.KeyType, runes ...rune) tea.KeyMsg {
	if len(runes) > 0 {
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: runes}
	}

	return tea.KeyMsg{Type: key}
}

func typeString(t *testing.T, m repl.Model, s string) repl.Model {
	t.Helper()

	for _, r := range s {
		m = press(t, m, tea.KeyRunes, r)
	}

	return m
}

func submitLine(t *testing.T, m repl.Model, line string) repl.Model {
	t.Helper()

	m = typeString(t, m, line)
	if m.ViewMode() == repl.ViewFull {
		m = press(t, m, tea.KeyEsc)
	}

	m = press(t, m, tea.KeyEnter)

	return m
}
