package repl_test

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/jordanbrauer/hex/repl"
)

// metadataCatalog is a fake ModelCatalog that returns cached model/action
// metadata and counts calls so tests can prove no work happens while hidden.
type metadataCatalog struct {
	models      int
	actions     int
	entries     []repl.ModelMetadata
	modelCalls  int
	actionCalls int
	listCalls   int
}

func (c *metadataCatalog) ModelCount() int {
	c.modelCalls++

	return c.models
}

func (c *metadataCatalog) ActionCount() int {
	c.actionCalls++

	return c.actions
}

func (c *metadataCatalog) Models() []repl.ModelMetadata {
	c.listCalls++

	out := make([]repl.ModelMetadata, len(c.entries))
	for i := range c.entries {
		out[i] = c.entries[i]
		out[i].Actions = append([]repl.ActionMetadata(nil), c.entries[i].Actions...)
	}

	return out
}

func testMetadataCatalog() *metadataCatalog {
	return &metadataCatalog{
		models:  2,
		actions: 3,
		entries: []repl.ModelMetadata{
			{
				Name:  "Widget",
				Table: "widgets",
				Actions: []repl.ActionMetadata{
					{Name: "index", Description: "List widgets", Kind: "index"},
					{Name: "store", Description: "Create widget", Kind: "store", Transactional: true},
				},
			},
			{
				Name:  "User",
				Table: "users",
				Actions: []repl.ActionMetadata{
					{Name: "show", Description: "Show user", Kind: "show"},
				},
			},
		},
	}
}

func TestBrowserPanel_hiddenByDefaultAndTogglesOnlyInFullView(t *testing.T) {
	catalog := testMetadataCatalog()

	m := repl.New(repl.Options{
		Catalog:   catalog,
		ViewMode:  repl.ViewFull,
		Width:     80,
		Height:    12,
		Evaluator: repl.EchoEvaluator(),
	})

	if m.PanelOpen() {
		t.Fatal("browser panel should be hidden by default in full view")
	}

	view := plainView(m)
	for _, want := range []string{"Model browser", "Widget", "List widgets"} {
		if strings.Contains(view, want) {
			t.Errorf("hidden browser panel rendered %q:\n%s", want, view)
		}
	}

	if catalog.listCalls != 0 {
		t.Errorf("hidden browser panel read metadata %d times, want 0", catalog.listCalls)
	}

	m = press(t, m, tea.KeyCtrlB)
	if !m.PanelOpen() {
		t.Fatal("Ctrl+B should open the browser panel in full view")
	}

	view = plainView(m)
	for _, want := range []string{
		"Model browser",
		"Widget (widgets)",
		"2 action(s)",
		"- index [index] — List widgets",
		"- store [store tx] — Create widget",
		"User (users)",
		"- show [show] — Show user",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("open browser panel missing %q:\n%s", want, view)
		}
	}

	if catalog.listCalls == 0 {
		t.Error("open browser panel did not read cached catalog metadata")
	}

	m = press(t, m, tea.KeyCtrlB)
	if m.PanelOpen() {
		t.Fatal("second Ctrl+B should close the browser panel")
	}

	view = plainView(m)
	if strings.Contains(view, "Model browser") || strings.Contains(view, "List widgets") {
		t.Errorf("closed browser panel still rendered:\n%s", view)
	}

	m = press(t, m, tea.KeyCtrlB)
	m = m.SetViewMode(repl.ViewCompact)
	if m.PanelOpen() || m.ViewMode() != repl.ViewCompact {
		t.Errorf("SetViewMode(compact) should close panel, panelOpen=%v viewMode=%v", m.PanelOpen(), m.ViewMode())
	}

	compactCatalog := testMetadataCatalog()
	compact := repl.New(repl.Options{
		Catalog:   compactCatalog,
		Width:     80,
		Height:    10,
		Evaluator: repl.EchoEvaluator(),
	})

	compact = press(t, compact, tea.KeyCtrlB)
	if compact.PanelOpen() || compact.ViewMode() != repl.ViewCompact {
		t.Fatalf("compact Ctrl+B should be a no-op, panelOpen=%v viewMode=%v", compact.PanelOpen(), compact.ViewMode())
	}

	compactView := plainView(compact)
	if strings.Contains(compactView, "Model browser") || strings.Contains(compactView, "app:") {
		t.Errorf("compact mode should stay unchanged with hidden browser/HUD:\n%s", compactView)
	}

	if compactCatalog.listCalls != 0 || compactCatalog.modelCalls != 0 {
		t.Errorf("compact mode touched catalog metadata: list=%d models=%d", compactCatalog.listCalls, compactCatalog.modelCalls)
	}
}

func TestBrowserPanel_navigationHelpAndKeyhints(t *testing.T) {
	m := repl.New(repl.Options{
		Catalog:   testMetadataCatalog(),
		ViewMode:  repl.ViewFull,
		Width:     90,
		Height:    14,
		Evaluator: repl.EchoEvaluator(),
	})

	closed := plainView(m)
	for _, want := range []string{"Ctrl+B", "models", "Ctrl+O"} {
		if !strings.Contains(closed, want) {
			t.Errorf("closed full-view keyhints missing %q:\n%s", want, closed)
		}
	}

	m = press(t, m, tea.KeyCtrlB)
	view := plainView(m)

	for _, want := range []string{
		"Model browser",
		"select",
		"collapse",
		"Enter toggle",
		"Esc close",
		"Ctrl+B hide",
		"↑/↓ select",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("open browser help/keyhints missing %q:\n%s", want, view)
		}
	}

	lines := strings.Split(view, "\n")
	if !lineContains(lines, "> [-] Widget (widgets)") {
		t.Errorf("first model row should be selected by default:\n%s", view)
	}

	m = press(t, m, tea.KeyDown)
	view = plainView(m)
	if !lineContains(strings.Split(view, "\n"), ">     - index [index]") {
		t.Errorf("Down should select the first action row:\n%s", view)
	}

	m = press(t, m, tea.KeyUp)
	m = press(t, m, tea.KeyUp)
	view = plainView(m)
	if !lineContains(strings.Split(view, "\n"), "> [-] Widget (widgets)") {
		t.Errorf("Up at the first row should clamp to the model header:\n%s", view)
	}

	m = press(t, m, tea.KeyEnter) // empty input + panel open toggles selection
	view = plainView(m)
	if strings.Contains(view, "- index [index]") {
		t.Errorf("Enter on model header should collapse its actions:\n%s", view)
	}

	if !strings.Contains(view, "[+] Widget (widgets)") {
		t.Errorf("collapsed model should show [+] marker:\n%s", view)
	}

	m = press(t, m, tea.KeyRight)
	view = plainView(m)
	if !strings.Contains(view, "- index [index]") {
		t.Errorf("Right should expand the selected model:\n%s", view)
	}

	m = press(t, m, tea.KeyLeft)
	view = plainView(m)
	if strings.Contains(view, "- index [index]") {
		t.Errorf("Left should collapse the selected model:\n%s", view)
	}

	m = press(t, m, tea.KeyRight)
	m = press(t, m, tea.KeyEsc)

	if m.PanelOpen() {
		t.Fatal("Esc should close the browser panel")
	}

	view = plainView(m)
	if strings.Contains(view, "Model browser") {
		t.Errorf("Esc-closed browser panel still rendered:\n%s", view)
	}

	if !strings.Contains(view, "Ctrl+B") {
		t.Errorf("default keyhints should return after closing panel:\n%s", view)
	}
}

func lineContains(lines []string, want string) bool {
	for _, line := range lines {
		if strings.Contains(line, want) {
			return true
		}
	}

	return false
}

func TestBrowserPanel_customProviderRegistrationsMergeDeterministically(t *testing.T) {
	catalog := testMetadataCatalog()

	browser := repl.NewBrowserRegistry()
	for _, meta := range []repl.ModelMetadata{
		{
			Name:  "Audit",
			Table: "audits",
			Actions: []repl.ActionMetadata{
				{Name: "record", Description: "Write audit entry", Kind: "custom"},
			},
		},
		{
			Name:  "Widget",
			Table: "widgets_v2",
			Actions: []repl.ActionMetadata{
				{Name: "index", Description: "Provider override", Kind: "index"},
			},
		},
	} {
		if err := browser.Register(meta); err != nil {
			t.Fatalf("register %s: %v", meta.Name, err)
		}
	}

	if err := browser.Register(repl.ModelMetadata{Name: "Bad", Actions: []repl.ActionMetadata{{Name: "dup"}, {Name: "dup"}}}); err == nil {
		t.Error("duplicate action names should fail registration")
	}

	if err := browser.Register(repl.ModelMetadata{Actions: []repl.ActionMetadata{{Name: "x"}}}); err == nil {
		t.Error("empty model name should fail registration")
	}

	m := repl.New(repl.Options{
		Catalog:   catalog,
		Browser:   browser,
		ViewMode:  repl.ViewFull,
		Width:     90,
		Height:    14,
		Evaluator: repl.EchoEvaluator(),
	})

	m = press(t, m, tea.KeyCtrlB)
	view := plainView(m)

	if !strings.Contains(view, "Widget (widgets_v2)") || !strings.Contains(view, "Provider override") {
		t.Errorf("provider registration did not override catalog metadata in place:\n%s", view)
	}

	if strings.Contains(view, "List widgets") || strings.Contains(view, "(widgets)") {
		t.Errorf("overridden catalog metadata still rendered:\n%s", view)
	}

	for _, want := range []string{"User (users)", "Audit (audits)", "- record [custom] — Write audit entry"} {
		if !strings.Contains(view, want) {
			t.Errorf("merged browser panel missing %q:\n%s", want, view)
		}
	}

	widgetAt := strings.Index(view, "Widget (widgets_v2)")
	userAt := strings.Index(view, "User (users)")
	auditAt := strings.Index(view, "Audit (audits)")
	if !(widgetAt >= 0 && userAt > widgetAt && auditAt > userAt) {
		t.Errorf("browser order should be catalog order with overrides in place then custom entries:\n%s", view)
	}

	if !browser.Unregister("Audit") || browser.Unregister("Audit") {
		t.Error("Unregister should remove a custom model once")
	}

	if got := browser.Models(); len(got) != 1 || got[0].Name != "Widget" {
		t.Errorf("Models after Unregister = %+v, want only Widget", got)
	}
}

func TestBrowserPanel_emptyStateAndWindowSizing(t *testing.T) {
	empty := repl.New(repl.Options{
		ViewMode:  repl.ViewFull,
		Width:     50,
		Height:    8,
		Evaluator: repl.EchoEvaluator(),
	})
	empty = press(t, empty, tea.KeyCtrlB)

	if view := plainView(empty); !strings.Contains(view, "No models or actions registered") {
		t.Errorf("empty browser panel missing empty state:\n%s", view)
	}

	catalog := &metadataCatalog{models: 8, actions: 24}
	for i := range 8 {
		catalog.entries = append(catalog.entries, repl.ModelMetadata{
			Name:  "Model" + string(rune('A'+i)),
			Table: "models",
			Actions: []repl.ActionMetadata{
				{Name: "index", Kind: "index", Description: "list"},
				{Name: "store", Kind: "store", Description: "create"},
				{Name: "destroy", Kind: "destroy", Description: "delete"},
			},
		})
	}

	m := repl.New(repl.Options{
		Catalog:   catalog,
		ViewMode:  repl.ViewFull,
		Width:     50,
		Height:    10,
		Evaluator: repl.EchoEvaluator(),
	})
	m = press(t, m, tea.KeyCtrlB)

	view := plainView(m)
	lines := strings.Split(view, "\n")
	if len(lines) != 10 {
		t.Fatalf("full view with open panel height = %d, want 10:\n%s", len(lines), view)
	}

	for i, line := range lines {
		if width := lipgloss.Width(line); width > 50 {
			t.Errorf("line %d width = %d, exceeds viewport 50: %q", i, width, line)
		}
	}

	if !strings.Contains(view, "Model browser") {
		t.Errorf("panel header should remain visible:\n%s", view)
	}

	if !strings.Contains(lines[len(lines)-1], "select") {
		t.Errorf("footer keyhints should remain visible at bottom:\n%s", view)
	}

	if !strings.Contains(lines[len(lines)-2], "> ") {
		t.Errorf("input line should remain visible above footer:\n%s", view)
	}

	// Navigating past the visible row window scrolls the selected row into
	// view without displacing the header, input, or footer.
	for range 6 {
		m = press(t, m, tea.KeyDown)
	}

	view = plainView(m)
	lines = strings.Split(view, "\n")
	if len(lines) != 10 {
		t.Fatalf("scrolled full view height = %d, want 10:\n%s", len(lines), view)
	}

	if !lineContains(lines, "> ") || !lineContains(lines, "Model browser") {
		t.Errorf("selected row or panel header missing after scrolling:\n%s", view)
	}

	if !strings.Contains(lines[len(lines)-2], "> ") || !strings.Contains(lines[len(lines)-1], "select") {
		t.Errorf("input/footer displaced after scrolling:\n%s", view)
	}

	m = sendSize(t, m, 34, 6)
	view = plainView(m)
	lines = strings.Split(view, "\n")
	if len(lines) != 6 {
		t.Fatalf("resized full view height = %d, want 6:\n%s", len(lines), view)
	}

	for i, line := range lines {
		if width := lipgloss.Width(line); width > 34 {
			t.Errorf("resized line %d width = %d, exceeds viewport 34: %q", i, width, line)
		}
	}

	if !strings.Contains(lines[len(lines)-2], "> ") {
		t.Errorf("input line should remain visible after resize:\n%s", view)
	}
}

func TestBrowserPanel_embeddedHostRendersAndNavigates(t *testing.T) {
	child := repl.New(repl.Options{
		Catalog:   testMetadataCatalog(),
		ViewMode:  repl.ViewFull,
		Width:     80,
		Height:    12,
		Evaluator: repl.EchoEvaluator(),
	})

	host := hostModel{repl: child}

	next, _ := host.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	host = next.(hostModel)

	view := stripStyles(host.View())
	if !strings.Contains(view, "Model browser") || !strings.Contains(view, "Widget (widgets)") {
		t.Errorf("embedded host view missing open browser panel:\n%s", view)
	}

	next, _ = host.Update(tea.KeyMsg{Type: tea.KeyDown})
	host = next.(hostModel)

	if !lineContains(strings.Split(stripStyles(host.View()), "\n"), ">     - index [index]") {
		t.Errorf("embedded host did not route panel navigation:\n%s", host.View())
	}
}
