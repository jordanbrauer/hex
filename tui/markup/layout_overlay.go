package markup

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// popupBorder holds the runes and enablement for one popup border style.
type popupBorder struct {
	enabled                         bool
	topLeft, top, topRight          string
	left, right                     string
	bottomLeft, bottom, bottomRight string
}

// popupBorderFor resolves a validated border attribute to its rune set.
func popupBorderFor(style string) popupBorder {
	switch style {
	case "single":
		return popupBorder{
			enabled: true,
			topLeft: "┌", top: "─", topRight: "┐",
			left: "│", right: "│",
			bottomLeft: "└", bottom: "─", bottomRight: "┘",
		}
	case "rounded":
		return popupBorder{
			enabled: true,
			topLeft: "╭", top: "─", topRight: "╮",
			left: "│", right: "│",
			bottomLeft: "╰", bottom: "─", bottomRight: "╯",
		}
	case "double":
		return popupBorder{
			enabled: true,
			topLeft: "╔", top: "═", topRight: "╗",
			left: "║", right: "║",
			bottomLeft: "╚", bottom: "═", bottomRight: "╝",
		}
	default:
		return popupBorder{}
	}
}

// renderOverlays composites every popup subtree over the flow-rendered lines.
// Popups never change flow geometry; they only replace cells inside their
// clamped viewport rectangle.
func (r *layoutRenderer) renderOverlays(l *Layout, base []string, width, height int) []string {
	popups := collectPopups(l.Root)
	if len(popups) == 0 || len(base) == 0 {
		return base
	}

	viewportW := width
	if viewportW <= 0 {
		viewportW = maxLineWidth(base)
	}

	viewportH := height
	if viewportH <= 0 {
		viewportH = len(base)
	}
	if viewportH > len(base) {
		viewportH = len(base)
	}

	if viewportW <= 0 || viewportH <= 0 {
		return base
	}

	lines := append([]string(nil), base...)
	for _, popup := range popups {
		if popup == nil || popup.Popup == nil {
			continue
		}

		anchor, ok := r.flowRects[popup.Popup.Anchor]
		if !ok {
			continue
		}

		overlay, rect, ok := renderPopup(r.content, popup, anchor, viewportW, viewportH)
		if !ok {
			continue
		}

		for i, popupLine := range overlay {
			row := rect.y + i
			if row < 0 || row >= len(lines) {
				continue
			}

			lines[row] = overlayLine(lines[row], popupLine, rect.x, rect.width)
		}
	}

	return lines
}

// collectPopups returns popup nodes in document order.
func collectPopups(root *Node) []*Node {
	var popups []*Node

	var walk func(*Node)
	walk = func(n *Node) {
		if n == nil {
			return
		}

		if n.Kind == NodePopup || n.Tag == "popup" {
			popups = append(popups, n)

			return
		}

		for _, child := range n.Children {
			walk(child)
		}
	}

	walk(root)

	return popups
}

// renderPopup renders one popup's bordered box, clamped to the viewport, and
// returns its lines along with the absolute rectangle they occupy. Popups whose
// dynamic content is empty or blank are omitted.
func renderPopup(content LayoutContent, popup *Node, anchor layoutRect, viewportW, viewportH int) ([]string, layoutRect, bool) {
	if popup == nil || popup.Popup == nil || viewportW <= 0 || viewportH <= 0 {
		return nil, layoutRect{}, false
	}

	spec := popup.Popup
	border := popupBorderFor(spec.Border)
	hInset, vInset := 0, 0
	if border.enabled {
		hInset, vInset = 1, 1
	}

	renderer := &layoutRenderer{content: content}
	naturalLines := renderer.renderVertical(popup, layoutArea{}, 0, 0, false, layoutPoint{})
	if allBlankLines(naturalLines) {
		return nil, layoutRect{}, false
	}

	outerW := resolvePopupWidth(popup, naturalLines, viewportW, hInset)
	if outerW <= 0 {
		return nil, layoutRect{}, false
	}

	innerW := max(outerW-2*hInset, 0)
	widthLines := renderer.renderVertical(popup, layoutArea{width: innerW}, 0, 0, false, layoutPoint{})
	outerH := resolvePopupHeight(popup, widthLines, viewportH, vInset)
	if outerH <= 0 {
		return nil, layoutRect{}, false
	}

	innerH := max(outerH-2*vInset, 0)
	finalLines := renderer.renderVertical(popup, layoutArea{width: innerW, height: innerH}, 0, 0, false, layoutPoint{})
	if allBlankLines(finalLines) {
		return nil, layoutRect{}, false
	}

	box := buildPopupBox(finalLines, outerW, outerH, border)
	if len(box) == 0 {
		return nil, layoutRect{}, false
	}

	x, y := popupPosition(spec, anchor, outerW, outerH, viewportW, viewportH)
	rect := layoutRect{x: x, y: y, width: outerW, height: outerH}

	return box, rect, true
}

// resolvePopupWidth computes the outer popup width, clamped to the viewport.
func resolvePopupWidth(popup *Node, naturalLines []string, viewportW, hInset int) int {
	outerW := maxLineWidth(naturalLines) + 2*hInset
	switch {
	case popup.Constraints.Width.Cells > 0:
		outerW = popup.Constraints.Width.Cells
	case popup.Constraints.Width.Fill:
		outerW = viewportW
	}

	return min(outerW, viewportW)
}

// resolvePopupHeight computes the outer popup height from natural content,
// explicit dimensions, max-height, and the viewport.
func resolvePopupHeight(popup *Node, widthLines []string, viewportH, vInset int) int {
	maxOuterH := viewportH
	if popup.Popup.MaxHeight > 0 && popup.Popup.MaxHeight < maxOuterH {
		maxOuterH = popup.Popup.MaxHeight
	}
	if maxOuterH <= 0 {
		return 0
	}

	outerH := len(widthLines) + 2*vInset
	switch {
	case popup.Constraints.Height.Cells > 0:
		outerH = popup.Constraints.Height.Cells
	case popup.Constraints.Height.Fill:
		outerH = maxOuterH
	}

	return min(outerH, maxOuterH)
}

// popupPosition returns the clamped top-left cell of a popup relative to its
// anchor component.
func popupPosition(spec *PopupSpec, anchor layoutRect, outerW, outerH, viewportW, viewportH int) (int, int) {
	placement := spec.Placement
	if placement == "" {
		placement = "above"
	}

	align := spec.Align
	if align == "" {
		align = "start"
	}

	x := anchor.x
	switch align {
	case "center":
		x = anchor.x + (anchor.width-outerW)/2
	case "end":
		x = anchor.x + anchor.width - outerW
	}

	y := anchor.y - outerH
	if placement == "below" {
		y = anchor.y + anchor.height
	}

	return clampPopupOrigin(x, outerW, viewportW), clampPopupOrigin(y, outerH, viewportH)
}

// clampPopupOrigin clamps one popup origin so the popup fits within limit.
func clampPopupOrigin(origin, size, limit int) int {
	origin = max(origin, 0)
	if origin+size > limit {
		origin = limit - size
	}

	return max(origin, 0)
}

// buildPopupBox pads or clips content into an outer-sized box, drawing the
// configured border around it. Width and height include the border.
func buildPopupBox(content []string, outerW, outerH int, border popupBorder) []string {
	if outerW <= 0 || outerH <= 0 {
		return nil
	}

	if !border.enabled {
		return sizeBlock(content, outerW, outerH)
	}

	innerW := max(outerW-2, 0)
	innerH := max(outerH-2, 0)
	sized := make([]string, innerH)
	if innerW > 0 && innerH > 0 {
		sized = sizeBlock(content, innerW, innerH)
	}

	top := border.topLeft + strings.Repeat(border.top, max(outerW-2, 0)) + border.topRight
	box := make([]string, 0, outerH)
	box = append(box, fitWidth(top, outerW))

	for _, line := range sized {
		interior := ""
		if innerW > 0 {
			interior = fitWidth(line, innerW)
		}
		row := border.left + interior + border.right
		box = append(box, fitWidth(row, outerW))
	}

	bottom := border.bottomLeft + strings.Repeat(border.bottom, max(outerW-2, 0)) + border.bottomRight
	box = append(box, fitWidth(bottom, outerW))

	return sizeBlock(box, outerW, outerH)
}

// allBlankLines reports whether every line has no visible non-space content
// once ANSI escape sequences are stripped.
func allBlankLines(lines []string) bool {
	for _, line := range lines {
		if strings.TrimSpace(ansi.Strip(line)) != "" {
			return false
		}
	}

	return true
}

// ansiToken is one decoded grapheme or escape sequence from a display line.
type ansiToken struct {
	text  string
	width int
	sgr   bool
}

// overlaySplit accumulates the base-line prefix and suffix around an overlay.
type overlaySplit struct {
	prefix         strings.Builder
	suffix         strings.Builder
	prefixCells    int
	cell           int
	x              int
	suffixStart    int
	active         []string
	activeAtStart  []string
	activeAtSuffix []string
	startCaptured  bool
	suffixCaptured bool
}

// overlayLine replaces base cells [x, x+width) with the overlay line while
// preserving base cells and styles on both sides. ANSI escape sequences occupy
// zero cells; wide graphemes are clipped safely with space padding.
func overlayLine(base, overlay string, x, width int) string {
	if width <= 0 || overlay == "" {
		return base
	}

	overlay = fitWidth(overlay, width)
	split := overlaySplit{x: x, suffixStart: x + width}
	for _, token := range tokenizeANSI(base) {
		split.writeToken(token)
	}

	return split.compose(overlay)
}

// writeToken classifies one base-line token into prefix, covered middle, or
// suffix while tracking active SGR state at each boundary.
func (s *overlaySplit) writeToken(token ansiToken) {
	s.captureBoundaries()
	if token.sgr {
		s.active = applySGR(s.active, token.text)
	}

	if token.width == 0 {
		s.writeZeroWidth(token)

		return
	}

	start := s.cell
	end := start + token.width
	s.cell = end

	switch {
	case end <= s.x:
		s.prefix.WriteString(token.text)
		s.prefixCells += token.width
	case start >= s.suffixStart:
		s.suffix.WriteString(token.text)
	case start >= s.x && end <= s.suffixStart:
		// Fully covered by the overlay.
	default:
		s.writeStraddle(start, end)
	}
}

// captureBoundaries snapshots active style state when crossing overlay edges.
func (s *overlaySplit) captureBoundaries() {
	if !s.startCaptured && s.cell >= s.x {
		s.activeAtStart = append([]string(nil), s.active...)
		s.startCaptured = true
	}
	if !s.suffixCaptured && s.cell >= s.suffixStart {
		s.activeAtSuffix = append([]string(nil), s.active...)
		s.suffixCaptured = true
	}
}

// writeZeroWidth routes an escape or control sequence to a visible side.
func (s *overlaySplit) writeZeroWidth(token ansiToken) {
	if s.cell < s.x {
		s.prefix.WriteString(token.text)

		return
	}
	if s.cell >= s.suffixStart {
		s.suffix.WriteString(token.text)
	}
}

// writeStraddle clips a wide grapheme crossing an overlay edge with spaces so
// later cells stay aligned.
func (s *overlaySplit) writeStraddle(start, end int) {
	if start < s.x {
		pad := min(s.x-start, end-start)
		s.prefix.WriteString(strings.Repeat(" ", pad))
		s.prefixCells += pad
	}
	if end > s.suffixStart {
		pad := end - max(start, s.suffixStart)
		s.suffix.WriteString(strings.Repeat(" ", pad))
	}
}

// compose joins the preserved prefix, overlay line, and styled suffix.
func (s *overlaySplit) compose(overlay string) string {
	if !s.startCaptured {
		s.activeAtStart = append([]string(nil), s.active...)
	}
	if !s.suffixCaptured {
		s.activeAtSuffix = append([]string(nil), s.active...)
	}
	if s.prefixCells < s.x {
		s.prefix.WriteString(strings.Repeat(" ", s.x-s.prefixCells))
	}

	var out strings.Builder
	out.WriteString(s.prefix.String())
	if len(s.activeAtStart) > 0 {
		out.WriteString(ansi.ResetStyle)
	}
	out.WriteString(overlay)

	suffixRaw := s.suffix.String()
	if suffixRaw != "" {
		if strings.Contains(overlay, "\x1b[") {
			out.WriteString(ansi.ResetStyle)
		}
		out.WriteString(strings.Join(s.activeAtSuffix, ""))
		out.WriteString(suffixRaw)
	}

	return out.String()
}

// tokenizeANSI decodes a line into zero-width escape sequences and printable
// grapheme tokens with display-cell widths.
func tokenizeANSI(line string) []ansiToken {
	if line == "" {
		return nil
	}

	parser := ansi.NewParser()
	state := byte(ansi.NormalState)
	rest := line
	tokens := make([]ansiToken, 0, len(line))

	for len(rest) > 0 {
		seq, width, n, newState := ansi.DecodeSequence(rest, state, parser)
		if n <= 0 {
			tokens = append(tokens, ansiToken{text: rest[:1]})
			rest = rest[1:]
			state = byte(ansi.NormalState)

			continue
		}

		tokens = append(tokens, ansiToken{
			text:  seq,
			width: width,
			sgr:   isSGRSequence(seq),
		})
		rest = rest[n:]
		state = newState
	}

	return tokens
}

// isSGRSequence reports whether seq is an ANSI SGR CSI sequence.
func isSGRSequence(seq string) bool {
	return strings.HasPrefix(seq, "\x1b[") && strings.HasSuffix(seq, "m")
}

// applySGR appends one SGR sequence to the active style state, clearing the
// state when the sequence contains a reset.
func applySGR(active []string, seq string) []string {
	params := strings.TrimSuffix(strings.TrimPrefix(seq, "\x1b["), "m")
	if sgrResets(params) {
		active = nil
	}

	if !sgrOnlyReset(params) {
		active = append(active, seq)
	}

	return active
}

// sgrResets reports whether any SGR parameter performs a full reset.
func sgrResets(params string) bool {
	if params == "" {
		return true
	}

	for _, part := range strings.Split(params, ";") {
		if part == "" || part == "0" {
			return true
		}
	}

	return false
}

// sgrOnlyReset reports whether the SGR parameters only reset style state.
func sgrOnlyReset(params string) bool {
	if strings.TrimSpace(params) == "" {
		return true
	}

	for _, part := range strings.Split(params, ";") {
		if part != "" && part != "0" {
			return false
		}
	}

	return true
}
