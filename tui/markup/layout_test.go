package markup_test

import (
	"embed"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/tui/markup"

	"github.com/charmbracelet/lipgloss"
)

//go:embed testdata
var layoutFixtureFS embed.FS

// layoutFixture reads a real fixture file from testdata.
func layoutFixture(t *testing.T, name string) string {
	t.Helper()

	data, err := layoutFixtureFS.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}

	return string(data)
}

// mustParseLayout parses a fixture or fails the test.
func mustParseLayout(t *testing.T, name string) *markup.Layout {
	t.Helper()

	layout, err := markup.ParseLayout(layoutFixture(t, name))
	if err != nil {
		t.Fatalf("ParseLayout(%s): %v", name, err)
	}

	return layout
}

func TestParseLayout_parsesFixedLayoutAndComponentTree(t *testing.T) {
	layout := mustParseLayout(t, "repl_layout.xml")

	if layout.Root == nil {
		t.Fatal("root is nil")
	}

	if layout.Root.Tag != "screen" || layout.Root.Kind != markup.NodeRegion {
		t.Fatalf("root = %s/%s, want screen/region", layout.Root.Tag, layout.Root.Kind)
	}

	if len(layout.Root.Children) != 3 {
		t.Fatalf("root children = %d, want header/body/footer", len(layout.Root.Children))
	}

	body := layout.Root.Children[1]
	if body.Tag != "body" || len(body.Children) != 1 || body.Children[0].Tag != "row" {
		t.Fatalf("body tree = %+v, want a single row child", body)
	}

	if !body.Children[0].Constraints.Height.Fill {
		t.Errorf("body row height = %+v, want fill", body.Children[0].Constraints.Height)
	}

	assertLayoutNode(t, layout, markup.Node{
		Tag: "hud", Kind: markup.NodeComponent, ID: "app-hud",
		Constraints: markup.Constraints{Width: markup.Dimension{Fill: true}, Height: markup.Dimension{Cells: 1}},
	})
	assertLayoutNode(t, layout, markup.Node{
		Tag: "console", Kind: markup.NodeComponent, ID: "repl",
		Constraints: markup.Constraints{Height: markup.Dimension{Fill: true}, Focus: true},
	})
	assertLayoutNode(t, layout, markup.Node{
		Tag: "keyhints", Kind: markup.NodeComponent, ID: "keys",
		Constraints: markup.Constraints{Width: markup.Dimension{Fill: true}, Height: markup.Dimension{Cells: 1}},
	})
}

func assertLayoutNode(t *testing.T, layout *markup.Layout, want markup.Node) {
	t.Helper()

	got := layout.Node(want.ID)
	if got == nil {
		t.Fatalf("node %q not found", want.ID)
	}

	if got.Tag != want.Tag || got.Kind != want.Kind {
		t.Errorf("node %q = %s/%s, want %s/%s", want.ID, got.Tag, got.Kind, want.Tag, want.Kind)
	}

	if got.Constraints != want.Constraints {
		t.Errorf("node %q constraints = %+v, want %+v", want.ID, got.Constraints, want.Constraints)
	}
}

func TestParseLayout_parsesNestedSlotsWithFallbackContent(t *testing.T) {
	layout := mustParseLayout(t, "repl_layout.xml")

	sidebar := layout.Slot("sidebar")
	if sidebar == nil || sidebar.Kind != markup.NodeSlot {
		t.Fatalf("sidebar slot = %+v, want slot node", sidebar)
	}

	if sidebar.Constraints.Width.Cells != 20 || !sidebar.Constraints.Height.Fill {
		t.Errorf("sidebar constraints = %+v, want width 20 and height fill", sidebar.Constraints)
	}

	if len(sidebar.Children) != 1 || sidebar.Children[0].Tag != "col" {
		t.Fatalf("sidebar fallback children = %+v, want one col", sidebar.Children)
	}

	if len(sidebar.Children[0].Children) != 1 || sidebar.Children[0].Children[0].ID != "sidebar-console" {
		t.Errorf("sidebar fallback tree not preserved: %+v", sidebar.Children[0].Children)
	}

	transcript := layout.Slot("transcript")
	if transcript == nil || !transcript.Constraints.Height.Fill {
		t.Fatalf("transcript slot = %+v, want height fill", transcript)
	}

	if len(transcript.Children) != 0 {
		t.Errorf("transcript slot children = %d, want none", len(transcript.Children))
	}

	if layout.Slot("missing") != nil {
		t.Error("missing slot should return nil")
	}

	if layout.Node("missing") != nil {
		t.Error("missing node should return nil")
	}
}

func TestParseLayout_rejectsMalformedFixtures(t *testing.T) {
	tests := []struct {
		fixture string
		want    string
	}{
		{"bad_unknown_tag.xml", "unknown tag <widget>"},
		{"bad_unknown_attribute.xml", `unknown attribute "theme"`},
		{"bad_attribute_on_region.xml", `unknown attribute "focus"`},
		{"bad_width.xml", "invalid width"},
		{"bad_height.xml", "invalid height"},
		{"bad_focus.xml", "invalid focus"},
		{"bad_slot_missing_name.xml", "<slot> requires a non-empty name"},
		{"bad_duplicate_slot.xml", `duplicate slot name "main"`},
		{"bad_duplicate_id.xml", `duplicate id "repl"`},
		{"bad_component_children.xml", "<console> cannot contain child elements"},
		{"bad_panel_children.xml", "<panel> cannot contain child elements"},
		{"bad_duplicate_region.xml", "duplicate <body> region"},
		{"bad_header_outside_screen.xml", "<header> is not allowed inside <body>"},
		{"bad_component_direct_screen.xml", "<console> is not allowed directly inside <screen>"},
		{"bad_root_tag.xml", "layout root must be <screen>"},
		{"bad_raw_text.xml", "unexpected text content in layout"},
		{"bad_nested_screen.xml", "<screen> is not allowed inside <body>"},
		{"bad_unclosed.xml", "malformed XML"},
		{"bad_multiple_roots.xml", "multiple root elements"},
		{"bad_conditional_tag.xml", "unknown tag <if>"},
		{"bad_template_text.xml", "unexpected text content in layout"},
		{"bad_empty_id.xml", `attribute "id" on <console> cannot be empty`},
		{"bad_name_on_component.xml", `unknown attribute "name"`},
	}

	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			layout, err := markup.ParseLayout(layoutFixture(t, tt.fixture))
			if err == nil {
				t.Fatalf("ParseLayout succeeded, want error containing %q", tt.want)
			}

			if layout != nil {
				t.Errorf("layout = %+v on error, want nil", layout)
			}

			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %q, want substring %q", err.Error(), tt.want)
			}

			if !strings.Contains(err.Error(), "markup: layout:") {
				t.Errorf("error = %q, want markup: layout: prefix", err.Error())
			}
		})
	}
}

func TestLayoutValidate_rejectsInvalidMutationsAndConstructedTrees(t *testing.T) {
	mutations := []struct {
		name   string
		mutate func(*markup.Layout)
		want   string
	}{
		{
			name:   "non-screen root",
			mutate: func(l *markup.Layout) { l.Root.Tag = "row" },
			want:   "layout root must be <screen>",
		},
		{
			name:   "duplicate slot name",
			mutate: func(l *markup.Layout) { l.Slot("transcript").Name = "sidebar" },
			want:   `duplicate slot name "sidebar"`,
		},
		{
			name: "both fixed and fill dimension",
			mutate: func(l *markup.Layout) {
				l.Node("repl").Constraints.Width = markup.Dimension{Cells: 10, Fill: true}
			},
			want: "cannot be both fixed and fill",
		},
		{
			name:   "focus on a region",
			mutate: func(l *markup.Layout) { l.Root.Children[0].Constraints.Focus = true },
			want:   "<header> cannot be focused",
		},
		{
			name: "unknown constructed tag",
			mutate: func(l *markup.Layout) {
				l.Root.Children[0].Children = append(l.Root.Children[0].Children, &markup.Node{
					Kind: markup.NodeComponent, Tag: "widget",
				})
			},
			want: "unknown tag <widget>",
		},
	}

	for _, tt := range mutations {
		t.Run(tt.name, func(t *testing.T) {
			layout := mustParseLayout(t, "repl_layout.xml")
			tt.mutate(layout)

			err := layout.Validate()
			if err == nil {
				t.Fatalf("Validate succeeded, want error containing %q", tt.want)
			}

			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %q, want substring %q", err.Error(), tt.want)
			}
		})
	}

	var nilLayout *markup.Layout
	if err := nilLayout.Validate(); err == nil {
		t.Error("nil layout Validate should fail")
	}
}

func TestLayoutRender_rendersRegionsSlotsAndComponents(t *testing.T) {
	layout := mustParseLayout(t, "repl_layout.xml")
	content := markup.LayoutContent{
		Components: map[string]string{
			"app-hud":         "HUD",
			"keys":            "keys",
			"repl":            "console",
			"sidebar-console": "side",
		},
		Slots: map[string]string{
			"transcript": "transcript body",
		},
	}

	out := layout.Render(content, 40, 8)
	lines := strings.Split(out, "\n")

	if len(lines) != 8 {
		t.Fatalf("render height = %d lines, want viewport height 8:\n%s", len(lines), out)
	}

	for i, line := range lines {
		if width := lipgloss.Width(line); width != 40 {
			t.Errorf("line %d width = %d, want 40: %q", i, width, line)
		}
	}

	if !strings.HasPrefix(lines[0], "HUD") {
		t.Errorf("first line = %q, want header HUD", lines[0])
	}

	if !strings.HasPrefix(lines[len(lines)-1], "keys") {
		t.Errorf("last line = %q, want footer keys", lines[len(lines)-1])
	}

	for _, want := range []string{"side", "transcript body", "console"} {
		if !strings.Contains(out, want) {
			t.Fatalf("render missing %q:\n%s", want, out)
		}
	}

	if !strings.Contains(lines[1], "side") || !strings.Contains(lines[1], "transcript body") {
		t.Errorf("body row line = %q, want sidebar and transcript side by side", lines[1])
	}

	index := func(text string) int { return strings.Index(out, text) }
	if !(index("HUD") < index("side") && index("side") < index("transcript body") && index("transcript body") < index("console") && index("console") < index("keys")) {
		t.Errorf("render order is not header/row/footer:\n%s", out)
	}
}

func TestParseLayout_parsesAndRendersPanelComponent(t *testing.T) {
	layout := mustParseLayout(t, "panel_layout.xml")

	panel := layout.Node("browser")
	if panel == nil || panel.Tag != "panel" || panel.Kind != markup.NodeComponent {
		t.Fatalf("browser panel = %+v, want panel/component", panel)
	}

	if !panel.Constraints.Width.Fill {
		t.Errorf("browser panel width = %+v, want fill", panel.Constraints.Width)
	}

	hidden := layout.Render(markup.LayoutContent{
		Components: map[string]string{
			"top":  "HUD",
			"repl": "console",
			"keys": "keys",
		},
	}, 30, 5)
	if strings.Contains(hidden, "browser") {
		t.Errorf("hidden panel with no content should render zero lines:\n%s", hidden)
	}

	if lines := strings.Split(hidden, "\n"); len(lines) != 5 {
		t.Errorf("hidden panel layout height = %d, want 5:\n%s", len(lines), hidden)
	}

	opened := layout.Render(markup.LayoutContent{
		Components: map[string]string{
			"top":     "HUD",
			"repl":    "console",
			"browser": "browser line one\nbrowser line two",
			"keys":    "keys",
		},
	}, 30, 6)
	for _, want := range []string{"browser line one", "browser line two"} {
		if !strings.Contains(opened, want) {
			t.Errorf("opened panel render missing %q:\n%s", want, opened)
		}
	}

	if lines := strings.Split(opened, "\n"); len(lines) != 6 {
		t.Errorf("opened panel layout height = %d, want 6:\n%s", len(lines), opened)
	}

	for i, line := range strings.Split(opened, "\n") {
		if width := lipgloss.Width(line); width != 30 {
			t.Errorf("line %d width = %d, want 30: %q", i, width, line)
		}
	}
}

func TestLayoutRender_appliesFixedWidthTruncationAndHeight(t *testing.T) {
	layout := mustParseLayout(t, "repl_layout.xml")
	content := markup.LayoutContent{
		Components: map[string]string{
			"app-hud":         "header line one\nheader line two",
			"keys":            "keys",
			"repl":            "console",
			"sidebar-console": "side",
		},
		Slots: map[string]string{"transcript": "transcript body is long"},
	}

	out := layout.Render(content, 30, 6)
	lines := strings.Split(out, "\n")
	if len(lines) != 6 {
		t.Fatalf("render height = %d lines, want 6:\n%s", len(lines), out)
	}

	for i, line := range lines {
		if width := lipgloss.Width(line); width != 30 {
			t.Errorf("line %d width = %d, want 30: %q", i, width, line)
		}
	}

	if !strings.HasPrefix(lines[0], "header line one") || strings.Contains(out, "header line two") {
		t.Errorf("height-1 header should keep one line:\n%s", out)
	}

	if !strings.Contains(lines[1], "transcrip") || strings.Contains(out, "transcript body is long") {
		t.Errorf("fill-width transcript should truncate to the remaining 10 cells:\n%s", out)
	}
}

func TestLayoutRender_prefersDynamicSlotContentOverFallback(t *testing.T) {
	layout := mustParseLayout(t, "repl_layout.xml")
	content := markup.LayoutContent{
		Components: map[string]string{
			"app-hud":         "HUD",
			"keys":            "keys",
			"repl":            "console",
			"sidebar-console": "fallback",
		},
		Slots: map[string]string{
			"sidebar":    "SIDEBAR",
			"transcript": "transcript",
		},
	}

	out := layout.Render(content, 40, 8)
	if !strings.Contains(out, "SIDEBAR") {
		t.Fatalf("render missing dynamic slot content:\n%s", out)
	}

	if strings.Contains(out, "fallback") {
		t.Errorf("fallback slot content should be suppressed by dynamic slot content:\n%s", out)
	}
}

func TestLayoutRender_rendersInlineMarkupInsideContent(t *testing.T) {
	layout := mustParseLayout(t, "repl_layout.xml")
	bold := layoutFixture(t, "inline_bold.txt")
	badge := layoutFixture(t, "inline_badge.txt")
	table := layoutFixture(t, "inline_table.txt")

	content := markup.LayoutContent{
		Components: map[string]string{
			"app-hud":         bold + " " + badge,
			"keys":            "keys",
			"repl":            table,
			"sidebar-console": "side",
		},
		Slots: map[string]string{
			"transcript": bold,
		},
	}

	out := layout.Render(content, 60, 12)

	if !hasANSI(out) {
		t.Fatalf("rendered layout should contain ANSI styling:\n%q", out)
	}

	for _, want := range []string{
		markup.Parse(bold),
		markup.Parse(badge),
		"Acme",
		"status",
		markup.Parse(`<fg color="green">active</fg>`),
	} {
		if !strings.Contains(out, want) {
			t.Errorf("render missing inline markup output %q:\n%q", want, out)
		}
	}
}

func TestLayoutRender_handlesEmptyLayoutAndMissingContent(t *testing.T) {
	layout := mustParseLayout(t, "repl_layout.xml")

	if got := layout.Render(markup.LayoutContent{}, 0, 0); got == "" {
		t.Error("unconstrained render of a valid layout should not be empty")
	}

	var nilLayout *markup.Layout
	if got := nilLayout.Render(markup.LayoutContent{}, 10, 10); got != "" {
		t.Errorf("nil layout render = %q, want empty", got)
	}
}
