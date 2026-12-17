package repl

import (
	"fmt"
	"strings"
)

// maxCompletionMenuRows bounds the visible lines rendered inside the full-view
// completion popup. The default layout reserves two border rows, so eight rows
// fill the popup's max-height of ten.
const maxCompletionMenuRows = 8

// completionMenu holds the full-view IDE-style completion popup state. It is
// deliberately separate from the compact view's inline completion cycle:
// opening the popup never mutates the input line until the user accepts a
// candidate with Enter.
type completionMenu struct {
	// active reports whether the popup is currently open.
	active bool
	// candidates are ranked best-first.
	candidates []Candidate
	// selected indexes candidates for the highlighted row.
	selected int
	// prefixStart is the byte offset where the completed token begins.
	prefixStart int
}

// completionMenuAllowed reports whether the full-view completion popup may be
// shown in the current component state.
func (m Model) completionMenuAllowed() bool {
	return m.viewMode == ViewFull && m.focused && !m.search.active && !m.panelOpen
}

// resetCompletionMenu closes the full-view completion popup and discards its
// candidates and selection.
func (m *Model) resetCompletionMenu() {
	m.completionMenu = completionMenu{}
}

// recomputeCompletionMenu recomputes ranked candidates for the current input
// token and opens the popup with the best candidate highlighted. Empty input,
// missing tokens, no matches, and suppressed UI states close the popup.
func (m *Model) recomputeCompletionMenu() {
	if !m.completionMenuAllowed() {
		m.resetCompletionMenu()

		return
	}

	value := m.input.Value()
	if value == "" {
		m.resetCompletionMenu()

		return
	}

	cursor := clampByteOffset(m.input.Position(), len(value))
	candidates, prefixStart, handled := m.completeDetailed(value, cursor)
	prefixStart = clampByteOffset(prefixStart, cursor)
	token := completionToken(value, prefixStart, cursor)
	if strings.TrimSpace(token) == "" || len(candidates) == 0 {
		m.resetCompletionMenu()

		return
	}

	if !handled {
		// Colon-command completion already applies its per-surface ranking
		// and case rules (for example case-sensitive :models matching), so
		// preserve its order instead of re-ranking it here.
		candidates = RankCandidates(value[prefixStart:cursor], candidates, false)
	}

	if len(candidates) == 0 {
		m.resetCompletionMenu()

		return
	}

	m.completionMenu = completionMenu{
		active:      true,
		candidates:  candidates,
		selected:    0,
		prefixStart: prefixStart,
	}
}

// completionToken returns the token fragment used to decide whether the user
// is completing anything at all. A bare leading colon is not a token.
func completionToken(input string, prefixStart, cursor int) string {
	token := input[prefixStart:cursor]
	if prefixStart == 0 && strings.HasPrefix(input, ":") {
		token = strings.TrimPrefix(token, ":")
	}

	return token
}

// clampByteOffset constrains offset to the inclusive byte range [0, limit].
func clampByteOffset(offset, limit int) int {
	if offset < 0 {
		return 0
	}

	if offset > limit {
		return limit
	}

	return offset
}

// handleCompletionTab opens the popup with the best candidate highlighted when
// closed, or cycles the highlighted candidate by delta when already open.
func (m *Model) handleCompletionTab(delta int) {
	if !m.completionMenuAllowed() {
		m.resetCompletionMenu()

		return
	}

	if !m.completionMenu.active {
		m.recomputeCompletionMenu()

		return
	}

	m.cycleCompletionMenu(delta)
}

// cycleCompletionMenu moves the highlighted candidate by delta, wrapping around
// the deterministic candidate order.
func (m *Model) cycleCompletionMenu(delta int) {
	n := len(m.completionMenu.candidates)
	if !m.completionMenu.active || n == 0 {
		return
	}

	m.completionMenu.selected = ((m.completionMenu.selected+delta)%n + n) % n
}

// acceptCompletionMenu replaces the current token span (prefixStart..cursor)
// with the highlighted candidate, moves the cursor after the replacement, and
// closes the popup without submitting the line.
func (m *Model) acceptCompletionMenu() {
	menu := m.completionMenu
	if !menu.active || len(menu.candidates) == 0 {
		m.resetCompletionMenu()

		return
	}

	selected := menu.selected
	if selected < 0 || selected >= len(menu.candidates) {
		selected = 0
	}

	value := m.input.Value()
	cursor := clampByteOffset(m.input.Position(), len(value))
	start := clampByteOffset(menu.prefixStart, cursor)
	replacement := menu.candidates[selected].Text

	m.input.SetValue(value[:start] + replacement + value[cursor:])
	m.input.SetCursor(start + len(replacement))
	m.resetCompletionMenu()
}

// completionMenuRowLimit bounds the popup content rows to the default cap and
// the transcript height above the input. The default layout reserves one row
// each for the header, input, and footer, and the popup border takes two more
// rows; a viewport without room for at least one content row omits the popup.
func (m Model) completionMenuRowLimit() int {
	if m.height > 0 {
		return min(maxCompletionMenuRows, max(m.height-5, 0))
	}

	return maxCompletionMenuRows
}

// renderCompletionMenu renders the popup's completion slot content, or "" when
// the popup is hidden so the markup layout omits the popup entirely.
func (m Model) renderCompletionMenu() string {
	if !m.completionMenu.active || len(m.completionMenu.candidates) == 0 || !m.completionMenuAllowed() {
		return ""
	}

	total := len(m.completionMenu.candidates)
	selected := m.completionMenu.selected
	if selected < 0 || selected >= total {
		selected = 0
	}

	limit := m.completionMenuRowLimit()
	if limit <= 0 {
		return ""
	}

	start, end, above, below := completionWindow(total, selected, limit)
	lines := make([]string, 0, end-start+1)

	for i := start; i < end; i++ {
		lines = append(lines, m.renderCompletionCandidate(m.completionMenu.candidates[i], i == selected))
	}

	if (above > 0 || below > 0) && end-start < limit {
		lines = append(lines, m.renderCompletionOverflow(above, below))
	}

	return strings.Join(lines, "\n")
}

// completionWindow returns the visible candidate slice around selected plus the
// number of hidden candidates above and below. When candidates overflow, one
// line is reserved for a combined overflow indicator.
func completionWindow(total, selected, maxRows int) (start, end, above, below int) {
	if total <= 0 || maxRows <= 0 {
		return 0, 0, 0, 0
	}

	if selected < 0 {
		selected = 0
	}

	if selected >= total {
		selected = total - 1
	}

	if total <= maxRows {
		return 0, total, 0, 0
	}

	candidateRows := max(maxRows-1, 1)
	start = selected - candidateRows/2
	if start < 0 {
		start = 0
	}

	if start > total-candidateRows {
		start = total - candidateRows
	}

	end = start + candidateRows
	if selected < start {
		start = selected
		end = min(total, start+candidateRows)
	}

	if selected >= end {
		end = selected + 1
		start = max(end-candidateRows, 0)
	}

	above = start
	below = total - end

	return start, end, above, below
}

// renderCompletionCandidate renders one candidate row with a selection marker,
// Display fallback to Text, optional kind label, and configured styles.
func (m Model) renderCompletionCandidate(candidate Candidate, selected bool) string {
	prefix := "  "
	if selected {
		prefix = "> "
	}

	label := sanitizePanelText(candidate.Display)
	if label == "" {
		label = sanitizePanelText(candidate.Text)
	}

	kind := sanitizePanelText(candidate.Kind)
	if selected {
		row := prefix + label
		if kind != "" {
			row += " [" + kind + "]"
		}

		return m.styles.CompletionSelected.Render(row)
	}

	row := m.styles.Completion.Render(prefix + label)
	if kind != "" {
		row += " " + m.styles.CompletionKind.Render("["+kind+"]")
	}

	return row
}

// renderCompletionOverflow renders the single overflow indicator line shown
// when more candidates exist above or below the visible window.
func (m Model) renderCompletionOverflow(above, below int) string {
	parts := make([]string, 0, 2)
	if above > 0 {
		parts = append(parts, fmt.Sprintf("↑ %d above", above))
	}

	if below > 0 {
		parts = append(parts, fmt.Sprintf("↓ %d below", below))
	}

	return m.styles.CompletionKind.Render("  " + strings.Join(parts, " · "))
}
