package markup

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// LayoutContent supplies dynamic runtime content for one layout render.
// Component values are looked up by node ID first and then by fixed component
// tag; slot values are looked up by slot name. Every value is inline markup and
// is rendered through Parse, so styling tags, tables, badges, and icons work
// inside component and slot text.
type LayoutContent struct {
	// Components maps a node ID or component tag to its inline markup text.
	Components map[string]string
	// Slots maps a slot name to its inline markup text.
	Slots map[string]string
}

// layoutArea is the available box passed down the render tree. A zero axis
// means unconstrained.
type layoutArea struct {
	width  int
	height int
}

// layoutRenderer renders one layout tree with fixed content.
type layoutRenderer struct {
	content LayoutContent
}

// Render renders the layout tree with runtime component and slot content.
// width and height are the viewport in terminal cells; zero or negative values
// leave that axis unconstrained. The screen fills a non-zero viewport, body
// fills leftover vertical space when its height is unset, fill dimensions
// share remaining space in their parent stack, and component/slot content is
// parsed as inline markup.
func (l *Layout) Render(content LayoutContent, width, height int) string {
	if l == nil || l.Root == nil {
		return ""
	}

	r := layoutRenderer{content: content}
	area := layoutArea{width: max(width, 0), height: max(height, 0)}

	return strings.Join(r.renderNode(l.Root, area, false, false), "\n")
}

// renderNode renders one node with the given available box, applying its own
// static constraints and any default fill inherited from its parent.
func (r *layoutRenderer) renderNode(n *Node, avail layoutArea, defaultFillW, defaultFillH bool) []string {
	if n == nil {
		return nil
	}

	targetW := resolveDimension(n.Constraints.Width, avail.width, defaultFillW)
	targetH := resolveDimension(n.Constraints.Height, avail.height, defaultFillH)
	if n.Tag == "screen" {
		if targetW == 0 && avail.width > 0 {
			targetW = avail.width
		}
		if targetH == 0 && avail.height > 0 {
			targetH = avail.height
		}
	}

	switch n.Tag {
	case "console", "hud", "keyhints", "panel":
		return r.renderComponent(n, targetW, targetH)
	case "slot":
		return r.renderSlot(n, avail, targetW, targetH)
	case "row":
		return sizeBlock(r.renderRow(n, avail, targetW, targetH), targetW, targetH)
	case "screen":
		return sizeBlock(r.renderVertical(n, avail, targetW, targetH, true), targetW, targetH)
	default:
		return sizeBlock(r.renderVertical(n, avail, targetW, targetH, false), targetW, targetH)
	}
}

// resolveDimension turns a static dimension plus inherited fill into a concrete
// target size, or zero for natural sizing.
func resolveDimension(d Dimension, available int, defaultFill bool) int {
	if d.Cells > 0 {
		return d.Cells
	}

	if (d.Fill || defaultFill) && available > 0 {
		return available
	}

	return 0
}

// innerArea returns the box available to a node's children after its own
// concrete target dimensions are applied.
func innerArea(avail layoutArea, targetW, targetH int) layoutArea {
	if targetW > 0 {
		avail.width = targetW
	}

	if targetH > 0 {
		avail.height = targetH
	}

	return avail
}

// renderComponent renders one fixed component leaf.
func (r *layoutRenderer) renderComponent(n *Node, targetW, targetH int) []string {
	return sizeBlock(parseTextLines(r.componentText(n)), targetW, targetH)
}

// componentText returns the runtime text for a component, preferring its ID.
func (r *layoutRenderer) componentText(n *Node) string {
	if n.ID != "" {
		if text, ok := r.content.Components[n.ID]; ok {
			return text
		}
	}

	return r.content.Components[n.Tag]
}

// renderSlot renders a named slot from dynamic content, falling back to its
// static child nodes when no slot content is supplied.
func (r *layoutRenderer) renderSlot(n *Node, avail layoutArea, targetW, targetH int) []string {
	if text, ok := r.content.Slots[n.Name]; ok {
		return sizeBlock(parseTextLines(text), targetW, targetH)
	}

	if len(n.Children) == 0 {
		return sizeBlock(nil, targetW, targetH)
	}

	return sizeBlock(r.renderVertical(n, avail, targetW, targetH, false), targetW, targetH)
}

// parseTextLines renders inline markup and splits it into block lines.
func parseTextLines(text string) []string {
	rendered := Parse(text)
	if rendered == "" {
		return nil
	}

	return strings.Split(rendered, "\n")
}

// verticalEntry tracks one child during a vertical stack layout pass.
type verticalEntry struct {
	node  *Node
	fill  bool
	lines []string
}

// renderVertical lays out a node's children top to bottom, distributing
// leftover height across fill children after measuring natural heights.
func (r *layoutRenderer) renderVertical(n *Node, avail layoutArea, targetW, targetH int, screen bool) []string {
	inner := innerArea(avail, targetW, targetH)
	entries, fixed, fillCount := r.measureVertical(n.Children, inner, screen)
	remaining := distributeRemaining(inner.height, fixed, fillCount)

	allocIdx := 0
	for i := range entries {
		entry := &entries[i]
		if !entry.fill {
			continue
		}

		alloc := 0
		if allocIdx < len(remaining) {
			alloc = remaining[allocIdx]
		}

		allocIdx++

		if inner.height > 0 && alloc == 0 {
			entry.lines = nil
			continue
		}

		entry.lines = r.renderNode(entry.node, layoutArea{width: inner.width, height: alloc}, false, true)
	}

	var out []string
	for _, entry := range entries {
		out = append(out, entry.lines...)
	}

	return out
}

// measureVertical performs the first vertical pass: rendering non-fill
// children to natural height and marking fill children.
func (r *layoutRenderer) measureVertical(children []*Node, inner layoutArea, screen bool) ([]verticalEntry, int, int) {
	entries := make([]verticalEntry, len(children))
	fixed := 0
	fillCount := 0

	for i, child := range children {
		entry := verticalEntry{node: child, fill: verticalFill(child, screen)}
		entries[i] = entry
		if entry.fill {
			fillCount++

			continue
		}

		entries[i].lines = r.renderNode(child, layoutArea{width: inner.width}, false, false)
		fixed += len(entries[i].lines)
	}

	return entries, fixed, fillCount
}

// verticalFill reports whether a child consumes leftover vertical space.
func verticalFill(child *Node, screen bool) bool {
	if child.Constraints.Height.Fill {
		return true
	}

	if child.Constraints.Height.Cells > 0 {
		return false
	}

	return screen && child.Tag == "body"
}

// distributeRemaining splits leftover space evenly across fill children, giving
// the first remainder entries one extra cell.
func distributeRemaining(available, fixed, fillCount int) []int {
	if fillCount <= 0 {
		return nil
	}

	allocations := make([]int, fillCount)
	if available <= 0 {
		return allocations
	}

	remaining := max(available-fixed, 0)
	base := remaining / fillCount
	extra := remaining % fillCount

	for i := range allocations {
		allocations[i] = base
		if i < extra {
			allocations[i]++
		}
	}

	return allocations
}

// horizontalEntry tracks one child during a horizontal row layout pass.
type horizontalEntry struct {
	node  *Node
	fill  bool
	width int
	lines []string
}

// renderRow lays out a node's children left to right, distributing leftover
// width across fill children after measuring natural widths.
func (r *layoutRenderer) renderRow(n *Node, avail layoutArea, targetW, targetH int) []string {
	inner := innerArea(avail, targetW, targetH)
	entries, fixed, fillCount := r.measureHorizontal(n.Children, inner)
	remaining := distributeRemaining(inner.width, fixed, fillCount)

	r.renderHorizontalFill(entries, inner, remaining)

	return joinHorizontalEntries(entries)
}

// measureHorizontal renders non-fill children to natural width and marks fill
// children.
func (r *layoutRenderer) measureHorizontal(children []*Node, inner layoutArea) ([]horizontalEntry, int, int) {
	entries := make([]horizontalEntry, len(children))
	fixed := 0
	fillCount := 0

	for i, child := range children {
		fill := child.Constraints.Width.Fill && inner.width > 0
		entry := horizontalEntry{node: child, fill: fill}
		entries[i] = entry

		if fill {
			fillCount++

			continue
		}

		entry.lines, entry.width = r.measureHorizontalChild(child, inner)
		entries[i] = entry
		fixed += entry.width
	}

	return entries, fixed, fillCount
}

// measureHorizontalChild renders one non-fill child and returns its natural
// width.
func (r *layoutRenderer) measureHorizontalChild(child *Node, inner layoutArea) ([]string, int) {
	if child.Constraints.Width.Cells > 0 {
		width := child.Constraints.Width.Cells
		lines := r.renderNode(child, layoutArea{width: width, height: inner.height}, false, false)

		return lines, width
	}

	lines := r.renderNode(child, layoutArea{height: inner.height}, false, false)

	return lines, maxLineWidth(lines)
}

// renderHorizontalFill renders fill children with their allocated widths.
func (r *layoutRenderer) renderHorizontalFill(entries []horizontalEntry, inner layoutArea, allocations []int) {
	fillIdx := 0
	for i := range entries {
		if !entries[i].fill {
			continue
		}

		alloc := allocations[fillIdx]
		fillIdx++
		if alloc == 0 {
			entries[i].lines = nil
			entries[i].width = 0

			continue
		}

		entries[i].lines = r.renderNode(entries[i].node, layoutArea{width: alloc, height: inner.height}, false, false)
		entries[i].width = alloc
	}
}

// joinHorizontalEntries joins child blocks line by line, padding shorter
// blocks so columns stay aligned.
func joinHorizontalEntries(entries []horizontalEntry) []string {
	height := maxEntryHeight(entries)
	if height == 0 {
		return nil
	}

	lines := make([]string, height)
	for row := range height {
		var builder strings.Builder

		for _, entry := range entries {
			line := ""
			if row < len(entry.lines) {
				line = entry.lines[row]
			}

			builder.WriteString(fitWidth(line, entry.width))
		}

		lines[row] = builder.String()
	}

	return lines
}

// maxEntryHeight returns the tallest child block height.
func maxEntryHeight(entries []horizontalEntry) int {
	height := 0
	for _, entry := range entries {
		height = max(height, len(entry.lines))
	}

	return height
}

// maxLineWidth returns the widest display line in a block.
func maxLineWidth(lines []string) int {
	width := 0
	for _, line := range lines {
		width = max(width, lipgloss.Width(line))
	}

	return width
}

// sizeBlock clamps or pads a block to concrete target dimensions. Zero target
// dimensions leave that axis untouched.
func sizeBlock(lines []string, targetW, targetH int) []string {
	out := append([]string(nil), lines...)

	if targetW > 0 {
		for i := range out {
			out[i] = fitWidth(out[i], targetW)
		}
	}

	if targetH > 0 {
		if len(out) > targetH {
			out = out[:targetH]
		}

		for len(out) < targetH {
			out = append(out, blankLine(targetW))
		}
	}

	return out
}

// fitWidth truncates and pads one display line to width cells.
func fitWidth(line string, width int) string {
	if width <= 0 {
		return line
	}

	current := lipgloss.Width(line)
	if current > width {
		line = lipgloss.NewStyle().MaxWidth(width).Render(line)
		current = lipgloss.Width(line)
	}

	if current < width {
		line += strings.Repeat(" ", width-current)
	}

	return line
}

// blankLine returns an empty line padded to width cells.
func blankLine(width int) string {
	if width <= 0 {
		return ""
	}

	return strings.Repeat(" ", width)
}
