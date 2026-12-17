// Package markup provides inline XML-style tags for styled terminal output.
//
// Supported tags:
//
//	<bold>text</bold>
//	<dim>text</dim>
//	<italic>text</italic>
//	<underline>text</underline>
//	<strikethrough>text</strikethrough>
//	<fg color="red">text</fg>
//	<fg color="#ff5733">text</fg>
//	<fg color="245">text</fg>
//	<bg color="blue">text</bg>
//	<ansi bold="true" fg="red" bg="#fff">text</ansi>
//
// Tags nest naturally — inner tags compose with the outer style:
//
//	<bold>hello <fg color="red">world</fg></bold>
//
// Self-closing elements:
//
//	<hr/>                         ── horizontal rule (═══...)
//	<check/>                      ── green ✓
//	<x/>                          ── red ✗
//	<warn/>                       ── yellow !
//
// Badges:
//
//	<tag>Custom</tag>             ── default badge
//	<tag color="success">Live</tag>
//	<tag color="info">Sandbox</tag>
//	<tag color="warning">Staging</tag>
//	<tag color="error">Failed</tag>
//
// Table support:
//
//	<table>
//	<tr><th>name</th><th>status</th></tr>
//	<tr><td>Acme</td><td><fg color="green">active</fg></td></tr>
//	</table>
//
// Layout support:
//
// ParseLayout parses a strict slot-based XML layout tree with fixed layout
// tags (screen, header, body, footer, row, col, slot), the fixed popup overlay
// tag (popup), and fixed component tags (console, hud, keyhints, panel) plus
// static id/name/width/height/focus attributes and popup anchor/placement/
// align/max-height/border attributes.
// Layout.Render substitutes runtime component and slot content, using Parse so
// inline styling, tables, badges, and icons work inside segment/text values.
// Popups render as post-flow, viewport-clamped ANSI-safe overlays without
// consuming flow space; empty popups are omitted.
// The DSL has no expressions, loops, conditionals, or generic component
// registry.
package markup

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// namedColors maps color names to ANSI color numbers.
var namedColors = map[string]string{
	"black":          "0",
	"red":            "1",
	"green":          "2",
	"yellow":         "3",
	"blue":           "4",
	"magenta":        "5",
	"cyan":           "6",
	"white":          "7",
	"bright-black":   "8",
	"gray":           "8",
	"grey":           "8",
	"bright-red":     "9",
	"bright-green":   "10",
	"bright-yellow":  "11",
	"bright-blue":    "12",
	"bright-magenta": "13",
	"bright-cyan":    "14",
	"bright-white":   "15",
}

// resolveColor converts a color string (name, hex, or ANSI number) to a
// lipgloss.Color value.
func resolveColor(s string) lipgloss.Color {
	s = strings.TrimSpace(strings.ToLower(s))

	if ansi, ok := namedColors[s]; ok {
		return lipgloss.Color(ansi)
	}

	// Hex (#rrggbb) and ANSI 256 numbers pass through directly.
	return lipgloss.Color(s)
}

// selfClosingTags is the set of tags that emit content immediately on
// the start element (they may appear as <tag/> in XML).
var selfClosingTags = map[string]bool{
	"hr":    true,
	"check": true,
	"x":     true,
	"warn":  true,
}

// ruleString is the horizontal rule used by <hr/>.
const ruleString = "══════════════════════════════════════════════════════════"

// renderSelfClosing returns the output for a self-closing element.
// The base style is composed onto the icon's own styling so outer
// decorations (e.g. <bold><check/></bold>) are preserved.
func renderSelfClosing(tag string, base lipgloss.Style) string {
	switch tag {
	case "hr":
		return base.Render(ruleString)
	case "check":
		return base.Foreground(lipgloss.Color("42")).Render("✓")
	case "x":
		return base.Foreground(lipgloss.Color("1")).Render("✗")
	case "warn":
		return base.Foreground(lipgloss.Color("3")).Render("!")
	default:
		return ""
	}
}

// selfClosingIcon returns the plain-text glyph for a self-closing tag,
// suitable for table column width calculations.
func selfClosingIcon(tag string) string {
	switch tag {
	case "hr":
		return ruleString
	case "check":
		return "✓"
	case "x":
		return "✗"
	case "warn":
		return "!"
	default:
		return ""
	}
}

// tagColors maps tag color attribute values to background/foreground pairs.
var tagColors = map[string][2]string{
	"success": {"#d1fadf", "#05603a"},
	"info":    {"#eaebff", "#030d8c"},
	"warning": {"#fef0c7", "#93370d"},
	"error":   {"#fef3f2", "#b42318"},
	"":        {"#d1fadf", "#05603a"}, // default = success
}

// renderTag produces a styled badge from a <tag> element's collected text.
func renderTag(text, color string) string {
	colors, ok := tagColors[color]
	if !ok {
		colors = tagColors[""]
	}

	return lipgloss.NewStyle().
		Bold(true).
		Background(lipgloss.Color(colors[0])).
		Foreground(lipgloss.Color(colors[1])).
		Padding(0, 1).
		Render(text)
}

// decorationTags is the set of tag names treated as decoration toggles.
var decorationTags = map[string]bool{
	"bold":          true,
	"dim":           true,
	"faint":         true,
	"italic":        true,
	"underline":     true,
	"strikethrough": true,
}

// applyDecoration returns a new style with the named decoration enabled.
func applyDecoration(s lipgloss.Style, name string) lipgloss.Style {
	switch name {
	case "bold":
		return s.Bold(true)
	case "dim", "faint":
		return s.Faint(true)
	case "italic":
		return s.Italic(true)
	case "underline":
		return s.Underline(true)
	case "strikethrough":
		return s.Strikethrough(true)
	default:
		return s
	}
}

// styleFromElement builds a lipgloss.Style delta from an XML start element,
// composing onto the provided base style. Unknown tags pass the base style
// through unchanged.
func styleFromElement(base lipgloss.Style, el xml.StartElement) lipgloss.Style {
	tag := el.Name.Local

	// Decoration tags: <bold>, <italic>, etc.
	if decorationTags[tag] {
		return applyDecoration(base, tag)
	}

	switch tag {
	case "fg":
		return styleFromColorTag(base, el, false)
	case "bg":
		return styleFromColorTag(base, el, true)
	case "ansi":
		return styleFromANSI(base, el)
	default:
		return base
	}
}

// styleFromColorTag applies <fg color="..."> / <bg color="...">. A repeated
// color attribute follows XML's last-wins rule, matching the original loop.
func styleFromColorTag(base lipgloss.Style, el xml.StartElement, background bool) lipgloss.Style {
	color, ok := lastColorAttribute(el)
	if !ok {
		return base
	}

	if background {
		return base.Background(resolveColor(color))
	}

	return base.Foreground(resolveColor(color))
}

// lastColorAttribute returns the last color="..." attribute on el.
func lastColorAttribute(el xml.StartElement) (string, bool) {
	var (
		value string
		found bool
	)

	for _, attr := range el.Attr {
		if attr.Name.Local == "color" {
			value, found = attr.Value, true
		}
	}

	return value, found
}

// styleFromANSI applies <ansi bold="true" fg="red" bg="#fff" ...>: fg/bg set
// colours, any other attribute is treated as a decoration toggle when truthy.
func styleFromANSI(base lipgloss.Style, el xml.StartElement) lipgloss.Style {
	s := base

	for _, attr := range el.Attr {
		switch attr.Name.Local {
		case "fg":
			s = s.Foreground(resolveColor(attr.Value))
		case "bg":
			s = s.Background(resolveColor(attr.Value))
		default:
			// Treat as decoration if value is "true" or the attr has no
			// meaningful value.
			if decorationTags[attr.Name.Local] && isTruthy(attr.Value) {
				s = applyDecoration(s, attr.Name.Local)
			}
		}
	}

	return s
}

// isTruthy returns true for "true", "1", "yes", or empty string (bare attr).
func isTruthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "1", "yes", "":
		return true
	default:
		return false
	}
}

// Parse processes inline XML-style tags in the input and returns a string
// with ANSI escape sequences applied via lipgloss. It uses the global
// lipgloss color profile, which is typically set at application startup
// via lipgloss.SetColorProfile.
//
// If the input contains no tags, it is returned unchanged. If the XML is
// malformed, the original input is returned unchanged.
func Parse(input string) string {
	return parse(input)
}

// SetColorProfile sets the lipgloss color profile globally. This is
// exposed for tests that need ANSI output in non-TTY environments.
func SetColorProfile(p termenv.Profile) {
	lipgloss.SetColorProfile(p)
}

// rootTag is the synthetic element that wraps the input so it forms a
// single XML document.
const rootTag = "_"

// badgeTag is the element name rendered as a coloured badge.
const badgeTag = "tag"

// styleFrame is one open element: the style it composes plus, for a
// <tag> badge, the requested colour and its buffered text.
type styleFrame struct {
	name  string
	style lipgloss.Style
	color string
	text  string
}

// parser carries the mutable state of one parse call: the output
// buffer, the open-element style stack and the table under
// construction (nil outside a table).
type parser struct {
	buf   strings.Builder
	stack []styleFrame
	table *tableBuilder
}

// newParser seeds the style stack with the synthetic root frame and
// pre-sizes the output buffer for the common case (output ≈ input
// length + ANSI codes).
func newParser(inputLen int) *parser {
	p := &parser{}
	p.buf.Grow(inputLen + 64)
	p.stack = append(p.stack, styleFrame{name: rootTag, style: lipgloss.NewStyle()})

	return p
}

// parse scans the input as XML, resolving elements to styles and
// emitting styled runs. It never returns an error: malformed markup
// yields the input unchanged.
func parse(input string) string {
	// Fast path: no markup at all (no tags, no entities).
	if !strings.Contains(input, "<") && !strings.Contains(input, "&") {
		return input
	}

	// Wrap in a synthetic root to form valid XML. If parsing fails
	// (malformed input), return the original input unchanged.
	decoder := xml.NewDecoder(strings.NewReader("<_>" + input + "</_>"))
	p := newParser(len(input))

	for {
		tok, err := decoder.Token()
		if err != nil {
			// EOF is normal completion. Any other error means
			// malformed input.
			if errors.Is(err, io.EOF) {
				return p.buf.String()
			}

			return input
		}

		p.token(tok)
	}
}

// token dispatches one XML token to the stage that handles it.
func (p *parser) token(tok xml.Token) {
	switch t := tok.(type) {
	case xml.StartElement:
		p.startElement(t)
	case xml.EndElement:
		p.endElement(t)
	case xml.CharData:
		p.charData(string(t))
	}
}

// startElement resolves a start tag: self-closing elements emit
// immediately, table structure mutates the table builder, a <tag>
// pushes a badge frame, and every other tag pushes a composed style.
func (p *parser) startElement(el xml.StartElement) {
	tag := el.Name.Local
	if tag == rootTag {
		return
	}

	if selfClosingTags[tag] {
		p.emitSelfClosing(tag)
		return
	}

	if p.startTableElement(tag) {
		return
	}

	if tag == badgeTag {
		p.pushBadge(el)
		return
	}

	p.pushStyle(el)
}

// startTableElement handles the table structural start tags. It
// reports whether tag was one, so the caller can fall through to the
// style tags.
func (p *parser) startTableElement(tag string) bool {
	switch tag {
	case "table":
		p.table = newTableBuilder()
	case "tr":
		if p.table != nil {
			p.table.startRow()
		}
	case "th":
		if p.table != nil {
			p.table.startCell(true)
		}
	case "td":
		if p.table != nil {
			p.table.startCell(false)
		}
	default:
		return false
	}

	return true
}

// endElement resolves a close tag: self-closing elements need no
// cleanup, table structure mutates the table builder, </tag> renders
// the buffered badge, and every other tag pops the style stack.
func (p *parser) endElement(el xml.EndElement) {
	tag := el.Name.Local
	if tag == rootTag || selfClosingTags[tag] {
		return
	}

	if p.endTableElement(tag) {
		return
	}

	if p.endBadge(tag) {
		return
	}

	p.popStyle()
}

// endTableElement handles the table structural close tags. It reports
// whether tag was one, so the caller can fall through to the style
// tags.
func (p *parser) endTableElement(tag string) bool {
	switch tag {
	case "table":
		if p.table != nil {
			p.buf.WriteString(p.table.render())
			p.table = nil
		}
	case "tr":
		if p.table != nil {
			p.table.endRow()
		}
	case "th", "td":
		if p.table != nil {
			p.table.endCell()
		}
	default:
		return false
	}

	return true
}

// emitSelfClosing writes a self-closing element's glyph, composed with
// the current style, to the open table cell or the output buffer.
func (p *parser) emitSelfClosing(tag string) {
	styled := renderSelfClosing(tag, p.currentStyle())
	if p.inCell() {
		p.table.writeCell(selfClosingIcon(tag), styled)
		return
	}

	p.buf.WriteString(styled)
}

// pushBadge opens a <tag> badge, recording its requested colour and
// inheriting the current style for stack bookkeeping.
func (p *parser) pushBadge(el xml.StartElement) {
	color := ""
	for _, attr := range el.Attr {
		if attr.Name.Local == "color" {
			color = attr.Value
		}
	}

	p.stack = append(p.stack, styleFrame{name: badgeTag, style: p.currentStyle(), color: color})
}

// endBadge renders a closing </tag> badge into the open table cell or
// the output buffer. It reports whether tag closed an open badge.
func (p *parser) endBadge(tag string) bool {
	if tag != badgeTag || !p.topIs(badgeTag) {
		return false
	}

	frame := p.stack[len(p.stack)-1]
	p.stack = p.stack[:len(p.stack)-1]
	p.emitBadge(frame)

	return true
}

// emitBadge renders the buffered badge text with its colour.
func (p *parser) emitBadge(frame styleFrame) {
	rendered := renderTag(frame.text, frame.color)
	if p.inCell() {
		p.table.writeCell(frame.text, rendered)
		return
	}

	p.buf.WriteString(rendered)
}

// pushStyle opens a style tag, composing its attributes onto the
// current style.
func (p *parser) pushStyle(el xml.StartElement) {
	p.stack = append(p.stack, styleFrame{
		name:  el.Name.Local,
		style: styleFromElement(p.currentStyle(), el),
	})
}

// popStyle closes the innermost style frame, keeping the synthetic root
// frame in place.
func (p *parser) popStyle() {
	if len(p.stack) > 1 {
		p.stack = p.stack[:len(p.stack)-1]
	}
}

// charData routes text to the badge buffer, the open table cell, the
// table's structural passthrough, or the styled output buffer.
func (p *parser) charData(text string) {
	// Inside a <tag> — buffer raw text for badge rendering.
	if p.topIs(badgeTag) {
		p.stack[len(p.stack)-1].text += text
		return
	}

	// Inside a table cell — buffer both raw and styled text.
	if p.inCell() {
		p.writeCell(text)
		return
	}

	// Inside a table but outside a cell — skip structural whitespace
	// (newlines between tags); pass any other text through unstyled.
	if p.table != nil {
		if !isTableStructuralWhitespace(text) {
			p.buf.WriteString(text)
		}

		return
	}

	p.writeStyled(text)
}

// writeCell appends the raw text (for width measurement) and its
// styled rendering to the open table cell.
func (p *parser) writeCell(text string) {
	styled := text
	if len(p.stack) > 1 {
		styled = p.currentStyle().Render(text)
	}

	p.table.writeCell(text, styled)
}

// writeStyled renders text with the current style, or writes it raw
// when no style is active.
func (p *parser) writeStyled(text string) {
	if len(p.stack) <= 1 {
		p.buf.WriteString(text)
		return
	}

	p.buf.WriteString(p.currentStyle().Render(text))
}

// currentStyle returns the style at the top of the stack, or a blank
// style when the stack is empty.
func (p *parser) currentStyle() lipgloss.Style {
	if len(p.stack) == 0 {
		return lipgloss.NewStyle()
	}

	return p.stack[len(p.stack)-1].style
}

// topIs reports whether name is the innermost open element above the
// synthetic root.
func (p *parser) topIs(name string) bool {
	return len(p.stack) > 1 && p.stack[len(p.stack)-1].name == name
}

// inCell reports whether the parser is inside a table cell.
func (p *parser) inCell() bool {
	return p.table != nil && p.table.cell != nil
}
