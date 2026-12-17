package repl

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// historySearch holds the component's transient reverse incremental history
// search state. It never mutates the session history or evaluator state.
type historySearch struct {
	active         bool
	query          string
	matches        []int // indices into Model.history, newest first
	selected       int   // index into matches
	originalInput  string
	originalCursor int
}

// beginHistorySearch enters reverse incremental history search over the
// component's in-memory history, preserving the pre-search input for cancel.
func (m *Model) beginHistorySearch() {
	m.resetCompletionMenu()
	m.search = historySearch{
		active:         true,
		originalInput:  m.input.Value(),
		originalCursor: m.input.Position(),
	}
	m.recomputeHistorySearchMatches(true)
}

// resetHistorySearch clears all transient search state.
func (m *Model) resetHistorySearch() {
	m.search = historySearch{}
}

// recomputeHistorySearchMatches rebuilds newest-first substring matches for
// the current query. An empty query matches every history entry.
func (m *Model) recomputeHistorySearchMatches(resetSelection bool) {
	matches := make([]int, 0, len(m.history))

	for i := len(m.history) - 1; i >= 0; i-- {
		if m.search.query == "" || strings.Contains(m.history[i], m.search.query) {
			matches = append(matches, i)
		}
	}

	m.search.matches = matches

	if len(matches) == 0 || resetSelection || m.search.selected < 0 || m.search.selected >= len(matches) {
		m.search.selected = 0
	}
}

// appendHistorySearchQuery appends text to the search query and refreshes the
// match list, selecting the newest match.
func (m *Model) appendHistorySearchQuery(text string) {
	if text == "" {
		return
	}

	m.search.query += text
	m.recomputeHistorySearchMatches(true)
}

// backspaceHistorySearch removes the last rune from the search query and
// refreshes the match list.
func (m *Model) backspaceHistorySearch() {
	runes := []rune(m.search.query)
	if len(runes) == 0 {
		return
	}

	m.search.query = string(runes[:len(runes)-1])
	m.recomputeHistorySearchMatches(true)
}

// cycleHistorySearch moves through matches deterministically. Positive delta
// selects older entries, negative delta selects newer entries, and both wrap
// around the match list.
func (m *Model) cycleHistorySearch(delta int) {
	if len(m.search.matches) == 0 {
		return
	}

	n := len(m.search.matches)
	m.search.selected = ((m.search.selected+delta)%n + n) % n
}

// selectedHistorySearchEntry returns the currently selected history entry.
func (m *Model) selectedHistorySearchEntry() (string, bool) {
	if len(m.search.matches) == 0 || m.search.selected < 0 || m.search.selected >= len(m.search.matches) {
		return "", false
	}

	idx := m.search.matches[m.search.selected]
	if idx < 0 || idx >= len(m.history) {
		return "", false
	}

	return m.history[idx], true
}

// acceptHistorySearch copies the selected history entry into the input line
// and exits search without submitting.
func (m *Model) acceptHistorySearch() {
	entry, ok := m.selectedHistorySearchEntry()
	m.resetHistorySearch()

	if !ok {
		return
	}

	m.input.SetValue(entry)
	m.input.CursorEnd()
	m.historyIdx = -1
	m.liveInput = ""
}

// cancelHistorySearch exits search and restores the pre-search input and
// cursor position.
func (m *Model) cancelHistorySearch() {
	originalInput := m.search.originalInput
	originalCursor := m.search.originalCursor
	m.resetHistorySearch()

	m.input.SetValue(originalInput)
	m.input.SetCursor(originalCursor)
}

// renderHistorySearch renders the compact/full search status line, or "" when
// search is inactive.
func (m Model) renderHistorySearch() string {
	if !m.search.active {
		return ""
	}

	prefix := fmt.Sprintf("(reverse-i-search)`%s': ", m.search.query)
	if len(m.search.matches) == 0 {
		return m.styles.Banner.Render(prefix + "no matches")
	}

	entry, _ := m.selectedHistorySearchEntry()
	status := fmt.Sprintf(
		"%s%d/%d %s",
		prefix,
		m.search.selected+1,
		len(m.search.matches),
		sanitizePanelText(entry),
	)

	return m.styles.Banner.Render(status)
}

// handleHistorySearchKey consumes key messages while reverse history search
// is active. Registered keymaps are dispatched before this handler.
func (m Model) handleHistorySearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyCtrlR, tea.KeyUp:
		m.cycleHistorySearch(1)
	case tea.KeyDown:
		m.cycleHistorySearch(-1)
	case tea.KeyEnter:
		m.acceptHistorySearch()
	case tea.KeyEsc, tea.KeyCtrlC:
		m.cancelHistorySearch()
	case tea.KeyBackspace, tea.KeyCtrlH:
		m.backspaceHistorySearch()
	case tea.KeyRunes:
		if !msg.Alt {
			m.appendHistorySearchQuery(string(msg.Runes))
		}
	case tea.KeySpace:
		m.appendHistorySearchQuery(" ")
	case tea.KeyCtrlD:
		m.emitShutdown()

		return m, tea.Quit
	case tea.KeyCtrlO:
		return m.toggleView()
	}

	return m, nil
}
