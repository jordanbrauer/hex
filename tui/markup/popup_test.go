package markup_test

import (
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/tui/markup"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// popupLines renders and splits a layout output into lines.
func popupLines(t *testing.T, out string) []string {
	t.Helper()

	return strings.Split(out, "\n")
}

// assertLineWidths checks every rendered line has the expected display width.
func assertLineWidths(t *testing.T, lines []string, width int) {
	t.Helper()

	for i, line := range lines {
		if got := lipgloss.Width(line); got != width {
			t.Errorf("line %d width = %d, want %d: %q", i, got, width, line)
		}
	}
}

// plainPopupLines strips ANSI styling from rendered lines for geometry checks.
func plainPopupLines(lines []string) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = ansi.Strip(line)
	}

	return out
}

// popupTestContent builds dynamic content for the shared popup fixtures.
func popupTestContent() markup.LayoutContent {
	return markup.LayoutContent{
		Components: map[string]string{
			"top":         "top",
			"transcript":  "T1\nT2\nT3\nT4\nT5\nT6",
			"anchor":      "> input",
			"below":       "B1\nB2\nB3\nB4\nB5\nB6",
			"keys":        "keys",
			"popup-title": "title",
		},
		Slots: map[string]string{
			"items": "one\ntwo",
		},
	}
}

func TestParseLayout_parsesPopupNodesAndStaticAttributes(t *testing.T) {
	tests := []struct {
		fixture   string
		id        string
		anchor    string
		placement string
		align     string
		border    string
		maxHeight int
		widthFill bool
		width     int
	}{
		{
			fixture: "popup_layout.xml", id: "completion", anchor: "anchor",
			placement: "above", align: "start", border: "rounded", maxHeight: 4, widthFill: true,
		},
		{
			fixture: "popup_below_center.xml", id: "completion", anchor: "anchor",
			placement: "below", align: "center", border: "single", width: 10,
		},
		{
			fixture: "popup_above_end.xml", id: "completion", anchor: "anchor",
			placement: "above", align: "end", border: "double", width: 10,
		},
		{
			fixture: "popup_nested.xml", id: "pop", anchor: "anchor",
			placement: "below", align: "start", border: "none", width: 16,
		},
		{
			fixture: "popup_clamp.xml", id: "sheet", anchor: "anchor",
			placement: "above", align: "center", border: "rounded", width: 20,
		},
	}

	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			layout := mustParseLayout(t, tt.fixture)
			node := layout.Node(tt.id)
			if node == nil {
				t.Fatalf("popup node %q not found", tt.id)
			}

			if node.Kind != markup.NodePopup || node.Tag != "popup" {
				t.Fatalf("popup node = %s/%s, want popup/popup", node.Tag, node.Kind)
			}

			if node.Popup == nil {
				t.Fatal("popup spec is nil")
			}

			if node.Popup.Anchor != tt.anchor || node.Popup.Placement != tt.placement ||
				node.Popup.Align != tt.align || node.Popup.Border != tt.border ||
				node.Popup.MaxHeight != tt.maxHeight {
				t.Errorf("popup spec = %+v, want anchor=%s placement=%s align=%s border=%s max-height=%d",
					node.Popup, tt.anchor, tt.placement, tt.align, tt.border, tt.maxHeight)
			}

			if node.Constraints.Width.Fill != tt.widthFill || node.Constraints.Width.Cells != tt.width {
				t.Errorf("popup width = %+v, want fill=%v cells=%d", node.Constraints.Width, tt.widthFill, tt.width)
			}
		})
	}
}

func TestParseLayout_preservesNestedPopupChildrenAndDefaults(t *testing.T) {
	layout := mustParseLayout(t, "popup_layout.xml")
	completion := layout.Node("completion")
	if len(completion.Children) != 1 || completion.Children[0].Tag != "col" {
		t.Fatalf("popup children = %+v, want a col", completion.Children)
	}

	col := completion.Children[0]
	if len(col.Children) != 2 || col.Children[0].ID != "popup-title" || col.Children[1].Name != "items" {
		t.Fatalf("popup nested children = %+v, want console plus slot", col.Children)
	}

	defaults := mustParseLayout(t, "popup_defaults.xml").Node("pop")
	if defaults.Popup.Align != "start" || defaults.Popup.Border != "none" || defaults.Popup.MaxHeight != 0 {
		t.Errorf("popup defaults = %+v, want align start, border none, max-height 0", defaults.Popup)
	}
}

func TestParseLayout_rejectsMalformedPopupFixtures(t *testing.T) {
	tests := []struct {
		fixture string
		want    string
	}{
		{"bad_popup_unknown_attribute.xml", `unknown attribute "theme" on <popup>`},
		{"bad_popup_missing_id.xml", "<popup> requires a non-empty id attribute"},
		{"bad_popup_missing_anchor.xml", `<popup> requires an "anchor" attribute`},
		{"bad_popup_missing_placement.xml", `<popup> requires a "placement" attribute`},
		{"bad_popup_unknown_anchor.xml", `popup "pop" anchor "missing" does not match any flow component`},
		{"bad_popup_anchor_not_component.xml", `popup "pop" anchor "panel-slot" is not a flow component`},
		{"bad_popup_placement.xml", `invalid placement "inside" on <popup>`},
		{"bad_popup_align.xml", `invalid align "left" on <popup>`},
		{"bad_popup_border.xml", `invalid border "thick" on <popup>`},
		{"bad_popup_max_height.xml", `invalid max-height "fill" on <popup>`},
		{"bad_popup_max_height_zero.xml", `invalid max-height "0" on <popup>`},
		{"bad_popup_nested.xml", "<popup> is not allowed inside <popup>"},
		{"bad_popup_outside_screen.xml", "<popup> is not allowed inside <body>"},
		{"bad_popup_focus.xml", `unknown attribute "focus" on <popup>`},
		{"bad_popup_attribute_on_component.xml", `unknown attribute "anchor" on <console>`},
		{"bad_popup_duplicate_id.xml", `duplicate id "pop"`},
		{"bad_popup_raw_text.xml", "unexpected text content in layout"},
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

func TestLayoutValidate_rejectsInvalidConstructedPopupSpecs(t *testing.T) {
	mutations := []struct {
		name   string
		mutate func(*markup.Layout)
		want   string
	}{
		{
			name:   "missing popup spec",
			mutate: func(l *markup.Layout) { l.Node("completion").Popup = nil },
			want:   "<popup> requires popup attributes",
		},
		{
			name:   "missing anchor",
			mutate: func(l *markup.Layout) { l.Node("completion").Popup.Anchor = "" },
			want:   `<popup> requires an "anchor" attribute`,
		},
		{
			name:   "missing placement",
			mutate: func(l *markup.Layout) { l.Node("completion").Popup.Placement = "" },
			want:   `<popup> requires a "placement" attribute`,
		},
		{
			name:   "invalid placement",
			mutate: func(l *markup.Layout) { l.Node("completion").Popup.Placement = "inside" },
			want:   `invalid placement "inside" on <popup>`,
		},
		{
			name:   "invalid align",
			mutate: func(l *markup.Layout) { l.Node("completion").Popup.Align = "left" },
			want:   `invalid align "left" on <popup>`,
		},
		{
			name:   "invalid border",
			mutate: func(l *markup.Layout) { l.Node("completion").Popup.Border = "thick" },
			want:   `invalid border "thick" on <popup>`,
		},
		{
			name:   "negative max height",
			mutate: func(l *markup.Layout) { l.Node("completion").Popup.MaxHeight = -1 },
			want:   "invalid max-height -1 on <popup>",
		},
		{
			name:   "unknown anchor",
			mutate: func(l *markup.Layout) { l.Node("completion").Popup.Anchor = "missing" },
			want:   `popup "completion" anchor "missing" does not match any flow component`,
		},
	}

	for _, tt := range mutations {
		t.Run(tt.name, func(t *testing.T) {
			layout := mustParseLayout(t, "popup_layout.xml")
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
}

func TestLayoutRender_rendersPopupAboveAnchorWithMaxHeightAndRoundedBorder(t *testing.T) {
	layout := mustParseLayout(t, "popup_layout.xml")
	out := layout.Render(popupTestContent(), 30, 15)
	lines := popupLines(t, out)

	if len(lines) != 15 {
		t.Fatalf("render height = %d, want 15:\n%s", len(lines), out)
	}

	assertLineWidths(t, lines, 30)

	plain := plainPopupLines(lines)
	// Anchor is at row 7; the max-height-4 popup sits directly above it.
	if !strings.HasPrefix(plain[7], "> input") {
		t.Errorf("anchor row 7 = %q, want input prefix", plain[7])
	}

	if !strings.HasPrefix(plain[3], "╭") || !strings.HasSuffix(plain[3], "╮") {
		t.Errorf("popup top border row 3 = %q, want rounded corners", plain[3])
	}

	if !strings.Contains(plain[4], "title") {
		t.Errorf("popup content row 4 = %q, want title", plain[4])
	}

	if !strings.Contains(plain[5], "one") {
		t.Errorf("popup content row 5 = %q, want first item", plain[5])
	}

	if strings.Contains(out, "two") {
		t.Errorf("max-height 4 should clip the third content row:\n%s", out)
	}

	if !strings.HasPrefix(plain[6], "╰") || !strings.HasSuffix(plain[6], "╯") {
		t.Errorf("popup bottom border row 6 = %q, want rounded corners", plain[6])
	}

	if !strings.HasPrefix(plain[14], "keys") {
		t.Errorf("footer row 14 = %q, want key hints", plain[14])
	}
}

func TestLayoutRender_positionsPopupBelowCenterAligned(t *testing.T) {
	layout := mustParseLayout(t, "popup_below_center.xml")
	out := layout.Render(popupTestContent(), 30, 15)
	lines := popupLines(t, out)
	plain := plainPopupLines(lines)

	if len(lines) != 15 {
		t.Fatalf("render height = %d, want 15", len(lines))
	}

	assertLineWidths(t, lines, 30)
	// Anchor is row 7, so a below popup starts at row 8; width 10 centered on 30 is col 10.
	if got, want := ansi.Cut(plain[8], 10, 20), "┌────────┐"; got != want {
		t.Errorf("center top border = %q, want %q", got, want)
	}

	if got, want := ansi.Cut(plain[9], 10, 20), "│one     │"; got != want {
		t.Errorf("center content row = %q, want %q", got, want)
	}

	if got, want := ansi.Cut(plain[11], 10, 20), "└────────┘"; got != want {
		t.Errorf("center bottom border = %q, want %q", got, want)
	}

	if strings.HasPrefix(plain[8], "┌") {
		t.Errorf("center popup should not start at column 0: %q", plain[8])
	}
}

func TestLayoutRender_positionsPopupAboveEndAligned(t *testing.T) {
	layout := mustParseLayout(t, "popup_above_end.xml")
	out := layout.Render(popupTestContent(), 30, 15)
	lines := popupLines(t, out)
	plain := plainPopupLines(lines)

	assertLineWidths(t, lines, 30)
	// Above row 7 with height 4 starts at row 3; end-aligned width 10 on 30 is col 20.
	if got, want := ansi.Cut(plain[3], 20, 30), "╔════════╗"; got != want {
		t.Errorf("end top border = %q, want %q", got, want)
	}

	if got, want := ansi.Cut(plain[4], 20, 30), "║one     ║"; got != want {
		t.Errorf("end content row = %q, want %q", got, want)
	}

	if got, want := ansi.Cut(plain[6], 20, 30), "╚════════╝"; got != want {
		t.Errorf("end bottom border = %q, want %q", got, want)
	}
}

func TestLayoutRender_omitsEmptyPopupWithoutReflowingFlow(t *testing.T) {
	layout := mustParseLayout(t, "popup_layout.xml")

	hiddenContent := popupTestContent()
	delete(hiddenContent.Slots, "items")
	delete(hiddenContent.Components, "popup-title")

	hiddenOut := layout.Render(hiddenContent, 30, 15)
	hidden := popupLines(t, hiddenOut)
	assertLineWidths(t, hidden, 30)

	if len(hidden) != 15 {
		t.Fatalf("hidden render height = %d, want 15", len(hidden))
	}

	for _, border := range []string{"╭", "╮", "╰", "╯", "│"} {
		if strings.Contains(hiddenOut, border) {
			t.Errorf("hidden popup with blank content should not draw border %q:\n%s", border, hiddenOut)
		}
	}

	plainHidden := plainPopupLines(hidden)
	if !strings.HasPrefix(plainHidden[7], "> input") || !strings.HasPrefix(plainHidden[14], "keys") {
		t.Errorf("hidden flow geometry changed:\n%s", hiddenOut)
	}

	whitespace := popupTestContent()
	whitespace.Components["popup-title"] = "   "
	whitespace.Slots["items"] = " \n  "
	if got := layout.Render(whitespace, 30, 15); got != hiddenOut {
		t.Errorf("whitespace-only popup should be omitted like blank content:\n%s", got)
	}

	shownOut := layout.Render(popupTestContent(), 30, 15)
	shown := popupLines(t, shownOut)
	if len(shown) != len(hidden) {
		t.Fatalf("shown render height = %d, want %d", len(shown), len(hidden))
	}

	// Popup occupies rows 3-6; every other flow row must be byte-identical.
	for row := range shown {
		if row >= 3 && row <= 6 {
			continue
		}

		if shown[row] != hidden[row] {
			t.Errorf("flow row %d changed when popup shown:\n hidden: %q\n shown:  %q", row, hidden[row], shown[row])
		}
	}

	assertLineWidths(t, shown, 30)
}

func TestLayoutRender_rendersNestedPopupRowsComponentsAndSlots(t *testing.T) {
	layout := mustParseLayout(t, "popup_nested.xml")
	content := markup.LayoutContent{
		Components: map[string]string{
			"top":    "top",
			"anchor": "> input",
			"keys":   "keys",
			"left":   "L",
		},
		Slots: map[string]string{
			"right": "R",
		},
	}

	out := layout.Render(content, 24, 6)
	lines := popupLines(t, out)
	if len(lines) != 6 {
		t.Fatalf("render height = %d, want 6", len(lines))
	}

	assertLineWidths(t, lines, 24)
	plain := plainPopupLines(lines)
	// Borderless popup sits directly below the anchor row and is 16 cells wide.
	if got := ansi.Cut(plain[2], 0, 16); got != "L     R         " {
		t.Errorf("nested row popup = %q, want left console and fill slot", got)
	}

	if !strings.HasPrefix(plain[5], "keys") {
		t.Errorf("footer row = %q, want keys", plain[5])
	}

	hidden := layout.Render(markup.LayoutContent{
		Components: map[string]string{
			"top":    "top",
			"anchor": "> input",
			"keys":   "keys",
		},
	}, 24, 6)
	if strings.Contains(hidden, "L") || strings.Contains(hidden, "R") {
		t.Errorf("empty nested popup should be omitted:\n%s", hidden)
	}

	if hiddenLines := popupLines(t, hidden); len(hiddenLines) != 6 {
		t.Errorf("hidden render height = %d, want 6", len(hiddenLines))
	}
}

func TestLayoutRender_clampsPopupToViewportHeightWidthAndMaxHeight(t *testing.T) {
	layout := mustParseLayout(t, "popup_clamp.xml")
	content := markup.LayoutContent{
		Components: map[string]string{
			"anchor": "top",
			"rest":   "rest",
		},
		Slots: map[string]string{
			"items": "line1\nline2\nline3\nline4\nline5\nline6",
		},
	}

	out := layout.Render(content, 12, 4)
	lines := popupLines(t, out)
	if len(lines) != 4 {
		t.Fatalf("clamped render height = %d, want 4:\n%s", len(lines), out)
	}

	assertLineWidths(t, lines, 12)
	plain := plainPopupLines(lines)
	if !strings.HasPrefix(plain[0], "╭") || !strings.HasSuffix(plain[0], "╮") {
		t.Errorf("clamped top border = %q, want rounded width 12", plain[0])
	}

	if !strings.Contains(plain[1], "line1") || !strings.Contains(plain[2], "line2") {
		t.Errorf("clamped content rows = %q / %q, want line1 and line2", plain[1], plain[2])
	}

	if strings.Contains(out, "line3") {
		t.Errorf("viewport/max-height clamp should clip line3 onward:\n%s", out)
	}

	if !strings.HasPrefix(plain[3], "╰") || !strings.HasSuffix(plain[3], "╯") {
		t.Errorf("clamped bottom border = %q, want rounded", plain[3])
	}

	maxHeightLayout := mustParseLayout(t, "popup_layout.xml")
	maxContent := popupTestContent()
	maxContent.Components["popup-title"] = "title"
	maxContent.Slots["items"] = "one\ntwo\nthree\nfour"
	maxOut := maxHeightLayout.Render(maxContent, 30, 15)
	maxPlain := plainPopupLines(popupLines(t, maxOut))
	if !strings.HasPrefix(maxPlain[3], "╭") || !strings.HasPrefix(maxPlain[6], "╰") {
		t.Errorf("max-height 4 popup should span rows 3-6:\n%s", maxOut)
	}

	if strings.Contains(maxOut, "three") || strings.Contains(maxOut, "four") {
		t.Errorf("max-height 4 popup should clip extra content:\n%s", maxOut)
	}
}

func TestLayoutRender_handlesTinyBorderedPopupDimensions(t *testing.T) {
	layout := mustParseLayout(t, "popup_clamp.xml")
	content := markup.LayoutContent{
		Components: map[string]string{
			"anchor": "top",
			"rest":   "rest",
		},
		Slots: map[string]string{
			"items": "line1\nline2\nline3",
		},
	}

	tests := []struct {
		name   string
		width  int
		height int
		want   []string
	}{
		{
			name:  "width 2 height 3 drops content into zero-width interior",
			width: 2, height: 3,
			want: []string{"╭╮", "││", "╰╯"},
		},
		{
			name:  "width 4 height 2 emits only border rows",
			width: 4, height: 2,
			want: []string{"╭──╮", "╰──╯"},
		},
		{
			name:  "width 1 height 1 clips border safely",
			width: 1, height: 1,
			want: []string{"╭"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := layout.Render(content, tt.width, tt.height)
			lines := popupLines(t, out)
			if len(lines) != tt.height {
				t.Fatalf("render height = %d, want %d:\n%s", len(lines), tt.height, out)
			}

			assertLineWidths(t, lines, tt.width)
			plain := plainPopupLines(lines)
			for i, want := range tt.want {
				if plain[i] != want {
					t.Errorf("row %d = %q, want %q", i, plain[i], want)
				}
			}
		})
	}
}

func TestLayoutRender_rendersPopupDefaultsWithoutBorder(t *testing.T) {
	layout := mustParseLayout(t, "popup_defaults.xml")
	out := layout.Render(markup.LayoutContent{
		Components: map[string]string{"anchor": ">"},
		Slots:      map[string]string{"items": "ok\nno"},
	}, 12, 4)
	lines := popupLines(t, out)
	assertLineWidths(t, lines, 12)
	plain := plainPopupLines(lines)

	if got, want := ansi.Cut(plain[1], 0, 2), "ok"; got != want {
		t.Errorf("popup row 1 = %q, want %q", got, want)
	}

	if got, want := ansi.Cut(plain[2], 0, 2), "no"; got != want {
		t.Errorf("popup row 2 = %q, want %q", got, want)
	}

	for _, border := range []string{"│", "╭", "╮", "╰", "╯"} {
		if strings.Contains(out, border) {
			t.Errorf("default-border popup should not draw border %q:\n%s", border, out)
		}
	}
}

func TestLayoutRender_compositesANSIOverlayPreservingBaseStylesAndWideCells(t *testing.T) {
	layout := mustParseLayout(t, "popup_below_center.xml")

	redWideLine := `<fg color="red">` + strings.Repeat("界", 15) + `</fg>`
	baseContent := markup.LayoutContent{
		Components: map[string]string{
			"top":        "top",
			"transcript": "T1\nT2\nT3\nT4\nT5\nT6",
			"anchor":     "> input",
			"below":      strings.Join([]string{redWideLine, redWideLine, redWideLine, redWideLine, redWideLine, redWideLine}, "\n"),
			"keys":       "keys",
		},
	}

	hiddenOut := layout.Render(baseContent, 30, 15)

	shownContent := baseContent
	shownContent.Slots = map[string]string{
		"items": "<fg color=\"green\">ok</fg>\n<fg color=\"cyan\">no</fg>",
	}
	shownOut := layout.Render(shownContent, 30, 15)
	shown := popupLines(t, shownOut)
	hidden := popupLines(t, hiddenOut)

	if len(shown) != 15 {
		t.Fatalf("render height = %d, want 15", len(shown))
	}

	assertLineWidths(t, shown, 30)

	// Rows outside the popup rectangle (rows 8-11) must match the hidden base.
	for row := range shown {
		if row >= 8 && row <= 11 {
			continue
		}

		if shown[row] != hidden[row] {
			t.Errorf("base row %d changed outside popup rectangle:\n hidden: %q\n shown:  %q", row, hidden[row], shown[row])
		}
	}

	if !hasANSI(shownOut) {
		t.Fatalf("expected ANSI-styled overlay output:\n%q", shownOut)
	}

	plainRow := ansi.Strip(shown[9])
	wantRow := strings.Repeat("界", 5) + "│ok      │" + strings.Repeat("界", 5)
	if plainRow != wantRow {
		t.Errorf("ANSI/wide row content = %q, want %q", plainRow, wantRow)
	}

	rawRow := shown[9]
	leftBorder := strings.Index(rawRow, "│")
	if leftBorder < 0 {
		t.Fatalf("styled row missing left popup border: %q", rawRow)
	}

	rightBorder := strings.LastIndex(rawRow, "│")
	if rightBorder <= leftBorder {
		t.Fatalf("styled row missing right popup border: %q", rawRow)
	}

	prefix := rawRow[:leftBorder]
	content := rawRow[leftBorder+len("│") : rightBorder]
	suffix := rawRow[rightBorder+len("│"):]
	if !hasANSI(prefix) || strings.Contains(ansi.Strip(prefix), "│") {
		t.Errorf("base prefix lost ANSI styling or content: %q", prefix)
	}

	if !hasANSI(content) {
		t.Errorf("popup content should keep its own ANSI styling: %q", content)
	}

	if !hasANSI(suffix) || ansi.Strip(suffix) != strings.Repeat("界", 5) {
		t.Errorf("base suffix after popup should retain cells and ANSI styling: %q", suffix)
	}
}

func TestLayoutRender_clipsWideGraphemeStraddlingPopupEdge(t *testing.T) {
	layout := mustParseLayout(t, "popup_below_center.xml")
	popup := layout.Node("completion")
	popup.Popup.Align = "start"
	popup.Constraints.Width = markup.Dimension{Cells: 9}
	if err := layout.Validate(); err != nil {
		t.Fatalf("Validate mutated popup: %v", err)
	}

	redWideLine := `<fg color="red">` + strings.Repeat("界", 15) + `</fg>`
	out := layout.Render(markup.LayoutContent{
		Components: map[string]string{
			"top":        "top",
			"transcript": "T1\nT2\nT3\nT4\nT5\nT6",
			"anchor":     "> input",
			"below":      strings.Join([]string{redWideLine, redWideLine, redWideLine, redWideLine, redWideLine, redWideLine}, "\n"),
			"keys":       "keys",
		},
		Slots: map[string]string{"items": "ok"},
	}, 30, 15)
	lines := popupLines(t, out)
	assertLineWidths(t, lines, 30)

	// Width 9 ends at cell 9, inside the fifth two-cell wide grapheme.
	got := ansi.Strip(lines[8])
	want := "┌───────┐" + " " + strings.Repeat("界", 10)
	if got != want {
		t.Errorf("straddling wide-cell row = %q, want %q", got, want)
	}
}
