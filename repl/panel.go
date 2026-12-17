package repl

import (
	"fmt"
	"strings"
)

// browserRow is one visible row in the model/action browser panel: either a
// model header or one of its actions.
type browserRow struct {
	model    ModelMetadata
	action   ActionMetadata
	isAction bool
}

// browserRows flattens the merged catalog/provider metadata into visible rows
// in deterministic order, respecting per-model collapse state.
func (m Model) browserRows() []browserRow {
	models := mergedBrowserModels(m.catalog, m.browser)

	rows := make([]browserRow, 0)
	for _, meta := range models {
		rows = append(rows, browserRow{model: meta})
		if m.collapsedModels[meta.Name] {
			continue
		}

		for _, action := range meta.Actions {
			rows = append(rows, browserRow{model: meta, action: action, isAction: true})
		}
	}

	return rows
}

// clampedBrowserCursor returns the current panel cursor constrained to rows.
func (m Model) clampedBrowserCursor(rows []browserRow) int {
	if len(rows) == 0 {
		return 0
	}

	if m.panelCursor < 0 {
		return 0
	}

	if m.panelCursor >= len(rows) {
		return len(rows) - 1
	}

	return m.panelCursor
}

// toggleBrowserPanel shows or hides the browser panel. Opening resets the
// selection to the first row and expands every model.
func (m *Model) toggleBrowserPanel() {
	m.resetCompletionMenu()

	if m.panelOpen {
		m.closeBrowserPanel()

		return
	}

	m.panelOpen = true
	m.panelCursor = 0
	m.collapsedModels = nil
}

// closeBrowserPanel hides the browser panel.
func (m *Model) closeBrowserPanel() {
	m.panelOpen = false
	m.resetCompletionMenu()
}

// moveBrowserCursor moves the panel selection by delta rows without wrapping.
func (m *Model) moveBrowserCursor(delta int) {
	rows := m.browserRows()
	if len(rows) == 0 {
		m.panelCursor = 0

		return
	}

	next := m.clampedBrowserCursor(rows) + delta
	if next < 0 {
		next = 0
	}

	if next >= len(rows) {
		next = len(rows) - 1
	}

	m.panelCursor = next
}

// toggleSelectedModel collapses or expands the model owning the selected row.
func (m *Model) toggleSelectedModel() {
	rows := m.browserRows()
	if len(rows) == 0 {
		return
	}

	row := rows[m.clampedBrowserCursor(rows)]
	// collapsedModels[name] == true means the model is collapsed, so toggling
	// expands it; false means it is expanded, so toggling collapses it.
	m.setModelExpanded(row.model.Name, m.collapsedModels[row.model.Name])
}

// setSelectedModelExpanded collapses or expands the model owning the selected
// row.
func (m *Model) setSelectedModelExpanded(expanded bool) {
	rows := m.browserRows()
	if len(rows) == 0 {
		return
	}

	row := rows[m.clampedBrowserCursor(rows)]
	m.setModelExpanded(row.model.Name, expanded)
}

// setModelExpanded updates collapse state for name and keeps the cursor on the
// model header when its actions disappear.
func (m *Model) setModelExpanded(name string, expanded bool) {
	if m.collapsedModels == nil {
		m.collapsedModels = map[string]bool{}
	}

	if expanded {
		delete(m.collapsedModels, name)
	} else {
		m.collapsedModels[name] = true
	}

	rows := m.browserRows()
	if !expanded {
		for i, row := range rows {
			if !row.isAction && row.model.Name == name {
				m.panelCursor = i

				return
			}
		}
	}

	m.panelCursor = m.clampedBrowserCursor(rows)
}

// renderBrowserPanel renders the browser panel when open; it returns "" when
// hidden or in compact mode so the panel takes no layout lines by default.
func (m Model) renderBrowserPanel() string {
	if !m.panelOpen || m.viewMode != ViewFull {
		return ""
	}

	header := "<bold>Model browser</bold> <dim>↑/↓ select · ←/→ collapse · Enter toggle · Esc close</dim>"

	rows := m.browserRows()
	if len(rows) == 0 {
		return header + "\n<dim>No models or actions registered</dim>"
	}

	cursor := m.clampedBrowserCursor(rows)
	start, end := visibleBrowserRows(len(rows), cursor, m.height)

	lines := make([]string, 0, end-start+1)
	lines = append(lines, header)

	for i := start; i < end; i++ {
		lines = append(lines, m.renderBrowserRow(rows[i], i == cursor))
	}

	return strings.Join(lines, "\n")
}

// visibleBrowserRows returns the row window rendered for the panel viewport,
// keeping the selected row visible. height <= 0 leaves every row visible.
func visibleBrowserRows(rowCount, cursor, height int) (start, end int) {
	if height <= 0 {
		return 0, rowCount
	}

	// Leave room for the layout chrome (header, input, footer) and at least
	// one transcript line; the layout renderer also clips to the viewport
	// height.
	budget := max(height-4, 1)
	rowBudget := budget - 1
	if rowBudget <= 0 {
		return 0, 0
	}

	if cursor >= rowBudget {
		start = cursor - rowBudget + 1
	}

	end = min(start+rowBudget, rowCount)
	if end <= start {
		start = max(end-rowBudget, 0)
	}

	return start, end
}

// renderBrowserRow formats one model header or action row.
func (m Model) renderBrowserRow(row browserRow, selected bool) string {
	prefix := "  "
	if selected {
		prefix = "> "
	}

	if !row.isAction {
		marker := "[-]"
		if m.collapsedModels[row.model.Name] {
			marker = "[+]"
		}

		label := sanitizePanelText(row.model.Name)
		if table := sanitizePanelText(row.model.Table); table != "" {
			label += " (" + table
			if collection := sanitizePanelText(row.model.Collection); collection != "" && collection != table {
				label += "; collection: " + collection
			}
			label += ")"
		} else if collection := sanitizePanelText(row.model.Collection); collection != "" {
			label += " (collection: " + collection + ")"
		}

		return fmt.Sprintf("%s%s %s — %d action(s)", prefix, marker, label, len(row.model.Actions))
	}

	label := "    - " + sanitizePanelText(row.action.Name)
	if kind := sanitizePanelText(row.action.Kind); kind != "" {
		label += " [" + kind
		if row.action.Transactional {
			label += " tx"
		}
		label += "]"
	} else if row.action.Transactional {
		label += " [tx]"
	}

	if desc := sanitizePanelText(row.action.Description); desc != "" {
		label += " — " + desc
	}

	return prefix + label
}

// renderKeyhints returns the full-view footer hints for the current panel
// state.
func (m Model) renderKeyhints() string {
	if m.panelOpen && m.viewMode == ViewFull {
		return "<bold>↑/↓</bold> select  <bold>←/→</bold> collapse/expand  <bold>Enter</bold> toggle  <bold>Esc</bold> close  <bold>Ctrl+B</bold> hide"
	}

	if m.viewMode == ViewFull && m.completionMenu.active {
		return "<bold>Tab/↑/↓</bold> select  <bold>Enter</bold> accept  <bold>Esc</bold> dismiss  <bold>Ctrl+O</bold> compact"
	}

	return "<bold>Ctrl+O</bold> compact  <bold>Ctrl+B</bold> models  <bold>Ctrl+R</bold> search  <bold>Tab</bold> complete  <bold>Ctrl+D</bold> quit  <bold>:</bold> commands"
}

// sanitizePanelText replaces line breaks so provider metadata cannot break the
// one-row-per-item panel layout.
func sanitizePanelText(text string) string {
	text = strings.TrimSpace(text)
	text = strings.ReplaceAll(text, "\r\n", " ")
	text = strings.ReplaceAll(text, "\n", " ")
	text = strings.ReplaceAll(text, "\r", " ")

	return text
}

// invalidateHUD tells the shared HUD registry to recompute cached segments on
// the next render after a lifecycle event or metadata update.
func (m *Model) invalidateHUD() {
	if m.hud != nil {
		m.hud.Invalidate()
	}
}
