package markup_test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/tui/markup"

	"github.com/muesli/termenv"
	. "github.com/onsi/gomega"
)

func TestMain(m *testing.M) {
	// Force ANSI output so lipgloss emits escape codes in tests.
	markup.SetColorProfile(termenv.ANSI256)
	os.Exit(m.Run())
}

// hasANSI checks if a string contains ANSI escape sequences.
func hasANSI(s string) bool {
	return bytes.Contains([]byte(s), []byte("\x1b["))
}

func TestParseNoTags(t *testing.T) {
	I := NewWithT(t)

	I.Expect(markup.Parse("hello world")).To(Equal("hello world"))
}

func TestParseNoAngleBracketsFastPath(t *testing.T) {
	I := NewWithT(t)

	input := "no tags here, just text with symbols: 1 + 2 = 3"
	I.Expect(markup.Parse(input)).To(Equal(input))
}

func TestParseBold(t *testing.T) {
	I := NewWithT(t)

	result := markup.Parse("hello <bold>world</bold>!")

	I.Expect(result).To(ContainSubstring("world"))
	I.Expect(hasANSI(result)).To(BeTrue())
	I.Expect(result).To(HavePrefix("hello "))
	I.Expect(result).To(HaveSuffix("!"))
}

func TestParseDecorations(t *testing.T) {
	I := NewWithT(t)

	decorations := []string{"bold", "dim", "faint", "italic", "underline", "strikethrough"}

	for _, dec := range decorations {
		result := markup.Parse("<" + dec + ">text</" + dec + ">")
		I.Expect(hasANSI(result)).To(BeTrue(), "expected ANSI for <%s>", dec)
		// Note: lipgloss renders some decorations (e.g. underline)
		// character-by-character, so we check individual chars.
		I.Expect(result).To(ContainSubstring("t"), "expected text content for <%s>", dec)
	}
}

func TestParseFgNamedColor(t *testing.T) {
	I := NewWithT(t)

	result := markup.Parse(`<fg color="red">error</fg>`)

	I.Expect(hasANSI(result)).To(BeTrue())
	I.Expect(result).To(ContainSubstring("error"))
}

func TestParseFgHexColor(t *testing.T) {
	I := NewWithT(t)

	result := markup.Parse(`<fg color="#ff5733">hex</fg>`)

	I.Expect(hasANSI(result)).To(BeTrue())
	I.Expect(result).To(ContainSubstring("hex"))
}

func TestParseFgAnsi256(t *testing.T) {
	I := NewWithT(t)

	result := markup.Parse(`<fg color="245">gray</fg>`)

	I.Expect(hasANSI(result)).To(BeTrue())
	I.Expect(result).To(ContainSubstring("gray"))
}

func TestParseBgColor(t *testing.T) {
	I := NewWithT(t)

	result := markup.Parse(`<bg color="blue">highlight</bg>`)

	I.Expect(hasANSI(result)).To(BeTrue())
	I.Expect(result).To(ContainSubstring("highlight"))
}

func TestParseNested(t *testing.T) {
	I := NewWithT(t)

	result := markup.Parse(`<bold>hello <fg color="red">world</fg> bye</bold>`)

	I.Expect(result).To(ContainSubstring("hello"))
	I.Expect(result).To(ContainSubstring("world"))
	I.Expect(result).To(ContainSubstring("bye"))
	I.Expect(hasANSI(result)).To(BeTrue())
}

func TestParseStyleCompound(t *testing.T) {
	I := NewWithT(t)

	result := markup.Parse(`<ansi bold="true" fg="red" bg="white">compound</ansi>`)

	I.Expect(hasANSI(result)).To(BeTrue())
	I.Expect(result).To(ContainSubstring("compound"))
}

func TestParseStylePartialAttrs(t *testing.T) {
	I := NewWithT(t)

	result := markup.Parse(`<ansi fg="cyan">partial</ansi>`)

	I.Expect(hasANSI(result)).To(BeTrue())
	I.Expect(result).To(ContainSubstring("partial"))
}

func TestParseStyleDecorationFalse(t *testing.T) {
	I := NewWithT(t)

	result := markup.Parse(`<ansi bold="false">no</ansi>`)

	I.Expect(result).To(Equal("no"))
}

func TestParseStyleDecorationTrue(t *testing.T) {
	I := NewWithT(t)

	result := markup.Parse(`<ansi bold="true">yes</ansi>`)

	I.Expect(hasANSI(result)).To(BeTrue())
	I.Expect(result).To(ContainSubstring("yes"))
}

func TestParseUnknownTagPassesThrough(t *testing.T) {
	I := NewWithT(t)

	result := markup.Parse("<unknown>text</unknown>")

	I.Expect(result).To(Equal("text"))
}

func TestParseMixedTextAndTags(t *testing.T) {
	I := NewWithT(t)

	result := markup.Parse("one <bold>two</bold> three <italic>four</italic> five")

	I.Expect(result).To(ContainSubstring("one "))
	I.Expect(result).To(ContainSubstring("two"))
	I.Expect(result).To(ContainSubstring(" three "))
	I.Expect(result).To(ContainSubstring("four"))
	I.Expect(result).To(HaveSuffix(" five"))
	I.Expect(hasANSI(result)).To(BeTrue())
}

func TestParseMultiline(t *testing.T) {
	I := NewWithT(t)

	input := "<bold>Header</bold>\n  line1\n  <fg color=\"red\">line2</fg>"
	result := markup.Parse(input)

	I.Expect(result).To(ContainSubstring("Header"))
	I.Expect(result).To(ContainSubstring("\n  line1\n  "))
	I.Expect(result).To(ContainSubstring("line2"))
}

func TestParseMalformedGraceful(t *testing.T) {
	I := NewWithT(t)

	// Unclosed tag — should render what it can without panicking.
	result := markup.Parse("hello <bold>world")

	I.Expect(result).To(ContainSubstring("hello"))
}

func TestParseEmptyInput(t *testing.T) {
	I := NewWithT(t)

	I.Expect(markup.Parse("")).To(Equal(""))
}

func TestParseNamedColorVariants(t *testing.T) {
	I := NewWithT(t)

	colors := []string{"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white", "gray", "grey"}

	for _, color := range colors {
		result := markup.Parse(`<fg color="` + color + `">text</fg>`)
		I.Expect(hasANSI(result)).To(BeTrue(), "expected ANSI for color %s", color)
	}
}

func TestParseBrightColors(t *testing.T) {
	I := NewWithT(t)

	result := markup.Parse(`<fg color="bright-red">bright</fg>`)

	I.Expect(hasANSI(result)).To(BeTrue())
	I.Expect(result).To(ContainSubstring("bright"))
}

func TestParseDeeplyNested(t *testing.T) {
	I := NewWithT(t)

	result := markup.Parse(`<bold><italic><fg color="red">deep</fg></italic></bold>`)

	I.Expect(result).To(ContainSubstring("deep"))
	I.Expect(hasANSI(result)).To(BeTrue())
}

// --- Table support ---

func TestParseTableBasic(t *testing.T) {
	I := NewWithT(t)

	input := `<table>
<tr><th>name</th><th>status</th></tr>
<tr><td>Acme</td><td>active</td></tr>
<tr><td>Globex</td><td>inactive</td></tr>
</table>`

	result := markup.Parse(input)

	// Headers should be bold.
	I.Expect(hasANSI(result)).To(BeTrue())
	// All text should be present.
	I.Expect(result).To(ContainSubstring("name"))
	I.Expect(result).To(ContainSubstring("status"))
	I.Expect(result).To(ContainSubstring("Acme"))
	I.Expect(result).To(ContainSubstring("active"))
	I.Expect(result).To(ContainSubstring("Globex"))
	I.Expect(result).To(ContainSubstring("inactive"))
}

func TestParseTableColumnAlignment(t *testing.T) {
	I := NewWithT(t)

	// "Acme" (4) vs "Globex Corp" (11) — first column should pad Acme.
	input := `<table>
<tr><th>name</th><th>id</th></tr>
<tr><td>Acme</td><td>1</td></tr>
<tr><td>Globex Corp</td><td>2</td></tr>
</table>`

	result := markup.Parse(input)
	lines := strings.Split(strings.TrimSpace(result), "\n")

	// Should have 3 lines (header + 2 data rows).
	I.Expect(len(lines)).To(BeNumerically(">=", 3))
}

func TestParseTableStyledCells(t *testing.T) {
	I := NewWithT(t)

	input := `<table>
<tr><th>name</th><th>status</th></tr>
<tr><td>Acme</td><td><fg color="green">active</fg></td></tr>
</table>`

	result := markup.Parse(input)

	I.Expect(hasANSI(result)).To(BeTrue())
	I.Expect(result).To(ContainSubstring("Acme"))
	I.Expect(result).To(ContainSubstring("active"))
}

func TestParseTableSurroundedByText(t *testing.T) {
	I := NewWithT(t)

	input := "before\n<table>\n<tr><td>a</td><td>b</td></tr>\n</table>\nafter"
	result := markup.Parse(input)

	I.Expect(result).To(HavePrefix("before\n"))
	I.Expect(result).To(HaveSuffix("after"))
	I.Expect(result).To(ContainSubstring("a"))
	I.Expect(result).To(ContainSubstring("b"))
}

func TestParseTableEmpty(t *testing.T) {
	I := NewWithT(t)

	input := "<table></table>"
	result := markup.Parse(input)

	I.Expect(result).To(Equal(""))
}

func TestParseTableNestedStyles(t *testing.T) {
	I := NewWithT(t)

	// Style tags inside cells should compose correctly.
	input := `<table>
<tr><td><bold><fg color="red">error</fg></bold></td><td>details</td></tr>
</table>`

	result := markup.Parse(input)

	I.Expect(hasANSI(result)).To(BeTrue())
	I.Expect(result).To(ContainSubstring("error"))
	I.Expect(result).To(ContainSubstring("details"))
}

// --- Self-closing elements ---

func TestParseHorizontalRule(t *testing.T) {
	I := NewWithT(t)

	result := markup.Parse("above\n<hr/>\nbelow")

	I.Expect(result).To(ContainSubstring("══════"))
	I.Expect(result).To(HavePrefix("above\n"))
	I.Expect(result).To(HaveSuffix("\nbelow"))
}

func TestParseCheckIcon(t *testing.T) {
	I := NewWithT(t)

	result := markup.Parse("<check/> done")

	I.Expect(result).To(ContainSubstring("✓"))
	I.Expect(hasANSI(result)).To(BeTrue())
	I.Expect(result).To(ContainSubstring("done"))
}

func TestParseXIcon(t *testing.T) {
	I := NewWithT(t)

	result := markup.Parse("<x/> failed")

	I.Expect(hasANSI(result)).To(BeTrue())
	I.Expect(result).To(ContainSubstring("failed"))
}

func TestParseWarnIcon(t *testing.T) {
	I := NewWithT(t)

	result := markup.Parse("<warn/> caution")

	I.Expect(result).To(ContainSubstring("!"))
	I.Expect(hasANSI(result)).To(BeTrue())
}

func TestParseIconsInTableCells(t *testing.T) {
	I := NewWithT(t)

	input := `<table>
<tr><td><check/></td><td>passing</td></tr>
<tr><td><x/></td><td>failing</td></tr>
</table>`

	result := markup.Parse(input)

	I.Expect(result).To(ContainSubstring("✓"))
	I.Expect(hasANSI(result)).To(BeTrue())
	I.Expect(result).To(ContainSubstring("passing"))
	I.Expect(result).To(ContainSubstring("failing"))
}

// --- Tag badges ---

func TestParseTagDefault(t *testing.T) {
	I := NewWithT(t)

	result := markup.Parse("<tag>Production</tag>")

	I.Expect(result).To(ContainSubstring("Production"))
	I.Expect(hasANSI(result)).To(BeTrue())
}

func TestParseTagColors(t *testing.T) {
	I := NewWithT(t)

	colors := []string{"success", "info", "warning", "error"}

	for _, color := range colors {
		result := markup.Parse(`<tag color="` + color + `">Label</tag>`)
		I.Expect(hasANSI(result)).To(BeTrue(), "expected ANSI for tag color %s", color)
		I.Expect(result).To(ContainSubstring("Label"), "expected text for tag color %s", color)
	}
}

func TestParseTagInline(t *testing.T) {
	I := NewWithT(t)

	result := markup.Parse(`hello <tag color="info">Sandbox</tag> world`)

	I.Expect(result).To(HavePrefix("hello "))
	I.Expect(result).To(HaveSuffix(" world"))
	I.Expect(result).To(ContainSubstring("Sandbox"))
}

func TestParseTagInTableCell(t *testing.T) {
	I := NewWithT(t)

	input := `<table>
<tr><td>App</td><td><tag color="success">Live</tag></td></tr>
</table>`

	result := markup.Parse(input)

	I.Expect(result).To(ContainSubstring("App"))
	I.Expect(result).To(ContainSubstring("Live"))
	I.Expect(hasANSI(result)).To(BeTrue())
}

// --- Byte-exact output parity ---
//
// These cases pin the parser's exact output, ANSI escape sequences
// included, for the behaviours the staged refactor must preserve:
// nesting, self-closing elements, malformed input, attribute styles,
// XML entity escaping, and table emission.

func TestParse_nestsStylesInDeclarationOrder(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "bold wrapping italic",
			input: `<bold><italic>deep</italic></bold>`,
			want:  "\x1b[1;3mdeep\x1b[0m",
		},
		{
			name:  "sibling styles",
			input: `<bold>a</bold><italic>b</italic>`,
			want:  "\x1b[1ma\x1b[0m\x1b[3mb\x1b[0m",
		},
		{
			name:  "foreground composes with bold",
			input: `a <bold>b <fg color="red">c</fg> d</bold> e`,
			want:  "a \x1b[1mb \x1b[0m\x1b[1;31mc\x1b[0m\x1b[1m d\x1b[0m e",
		},
		{
			name:  "inner color restores outer color on close",
			input: `<fg color="red"><fg color="blue">x</fg>y</fg>`,
			want:  "\x1b[34mx\x1b[0m\x1b[31my\x1b[0m",
		},
		{
			name:  "unknown tag keeps the enclosing style",
			input: `<bold><unknown>x</unknown></bold>`,
			want:  "\x1b[1mx\x1b[0m",
		},
		{
			name:  "table row outside a table is swallowed",
			input: `<bold><tr>x</tr></bold>`,
			want:  "\x1b[1mx\x1b[0m",
		},
		{
			name:  "table cells outside a table are swallowed",
			input: `<td>x</td><th>y</th>`,
			want:  "xy",
		},
		{
			name:  "empty decoration emits nothing",
			input: `<bold></bold>`,
			want:  "",
		},
		{
			name:  "badge buffers only its direct text",
			input: `<tag><bold>b</bold></tag>`,
			want:  "\x1b[1mb\x1b[0m\x1b[48;5;194m \x1b[0m\x1b[1;38;5;23;48;5;194m\x1b[0m\x1b[48;5;194m \x1b[0m",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			NewWithT(t).Expect(markup.Parse(tt.input)).To(Equal(tt.want))
		})
	}
}

func TestParse_emitsSelfClosingElements(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "check",
			input: `<check/>`,
			want:  "\x1b[38;5;42m✓\x1b[0m",
		},
		{
			name:  "x",
			input: `<x/>`,
			want:  "\x1b[31m✗\x1b[0m",
		},
		{
			name:  "warn",
			input: `<warn/>`,
			want:  "\x1b[33m!\x1b[0m",
		},
		{
			name:  "horizontal rule",
			input: `<hr/>`,
			want:  "══════════════════════════════════════════════════════════",
		},
		{
			name:  "check composed with an outer style",
			input: `<bold><check/></bold>`,
			want:  "\x1b[1;38;5;42m✓\x1b[0m",
		},
		{
			name:  "icons inside table cells",
			input: `<table><tr><td><check/></td><td>ok</td></tr></table>`,
			want:  "\x1b[38;5;42m✓\x1b[0m  ok",
		},
		{
			name:  "icon stays in its padded column",
			input: `<table><tr><td>aaa</td><td><check/></td></tr><tr><td>b</td><td>c</td></tr></table>`,
			want:  "aaa  \x1b[38;5;42m✓\x1b[0m\nb    c",
		},
		{
			name:  "styled text after a self-closing element",
			input: `<bold><check/>after</bold>`,
			want:  "\x1b[1;38;5;42m✓\x1b[0m\x1b[1mafter\x1b[0m",
		},
		{
			name:  "horizontal rule inside a table cell",
			input: `<table><tr><td><hr/></td></tr></table>`,
			want:  "══════════════════════════════════════════════════════════",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			NewWithT(t).Expect(markup.Parse(tt.input)).To(Equal(tt.want))
		})
	}
}

func TestParse_returnsInputUnchangedForMalformedMarkup(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "unclosed decoration", input: `hello <bold>world`},
		{name: "bare less-than", input: `a < b`},
		{name: "raw ampersand", input: `a & b`},
		{name: "mismatched close tag", input: `<bold>text</italic>`},
		{name: "stray close tag", input: `</bold>`},
		{name: "empty tag", input: `<>`},
		{name: "unclosed tag with entity", input: `<bold>a &amp;`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			NewWithT(t).Expect(markup.Parse(tt.input)).To(Equal(tt.input))
		})
	}
}

func TestParse_resolvesAttributeStyles(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "named foreground",
			input: `<fg color="red">x</fg>`,
			want:  "\x1b[31mx\x1b[0m",
		},
		{
			name:  "hex foreground",
			input: `<fg color="#ff5733">x</fg>`,
			want:  "\x1b[38;5;203mx\x1b[0m",
		},
		{
			name:  "named background",
			input: `<bg color="blue">x</bg>`,
			want:  "\x1b[44mx\x1b[0m",
		},
		{
			name:  "compound ansi attributes",
			input: `<ansi bold="true" fg="red" bg="white">x</ansi>`,
			want:  "\x1b[1;31;47mx\x1b[0m",
		},
		{
			name:  "ansi without decorations",
			input: `<ansi fg="red" bg="white">x</ansi>`,
			want:  "\x1b[31;47mx\x1b[0m",
		},
		{
			name:  "truthy dim attribute",
			input: `<ansi dim="yes">x</ansi>`,
			want:  "\x1b[2mx\x1b[0m",
		},
		{
			name:  "truthy underline attribute",
			input: `<ansi underline="1">x</ansi>`,
			want:  "\x1b[4;4mx\x1b[0m",
		},
		{
			name:  "false decoration attribute",
			input: `<ansi bold="false">x</ansi>`,
			want:  "x",
		},
		{
			name:  "unknown ansi attribute is ignored",
			input: `<ansi blink="true">x</ansi>`,
			want:  "x",
		},
		{
			name:  "foreground without a color attribute",
			input: `<fg>bare</fg>`,
			want:  "bare",
		},
		{
			name:  "unresolvable color renders plain",
			input: `<fg color="notacolor">x</fg>`,
			want:  "x",
		},
		{
			name:  "last duplicate color attribute wins",
			input: `<fg color="red" color="blue">x</fg>`,
			want:  "\x1b[34mx\x1b[0m",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			NewWithT(t).Expect(markup.Parse(tt.input)).To(Equal(tt.want))
		})
	}
}

// TestParse_rendersBadgeTags covers the <tag> badge separately from the
// attribute-style tags: the badge owns its palette and padding.
func TestParse_rendersBadgeTags(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "badge with an info color",
			input: `<tag color="info">Live</tag>`,
			want:  "\x1b[48;5;195m \x1b[0m\x1b[1;38;5;18;48;5;195mLive\x1b[0m\x1b[48;5;195m \x1b[0m",
		},
		{
			name:  "badge without a color uses the default",
			input: `<tag>Default</tag>`,
			want:  "\x1b[48;5;194m \x1b[0m\x1b[1;38;5;23;48;5;194mDefault\x1b[0m\x1b[48;5;194m \x1b[0m",
		},
		{
			name:  "badge with an unknown color falls back",
			input: `<tag color="nope">Fallback</tag>`,
			want:  "\x1b[48;5;194m \x1b[0m\x1b[1;38;5;23;48;5;194mFallback\x1b[0m\x1b[48;5;194m \x1b[0m",
		},
		{
			name:  "badge ignores the enclosing style",
			input: `<bold><tag color="success">Live</tag></bold>`,
			want:  "\x1b[48;5;194m \x1b[0m\x1b[1;38;5;23;48;5;194mLive\x1b[0m\x1b[48;5;194m \x1b[0m",
		},
		{
			name:  "badge preserves its surrounding whitespace",
			input: `<tag>  x  </tag>`,
			want:  "\x1b[48;5;194m \x1b[0m\x1b[1;38;5;23;48;5;194m  x  \x1b[0m\x1b[48;5;194m \x1b[0m",
		},
		{
			name:  "last duplicate badge color attribute wins",
			input: `<tag color="info" color="error">x</tag>`,
			want:  "\x1b[48;5;231m \x1b[0m\x1b[1;38;5;124;48;5;231mx\x1b[0m\x1b[48;5;231m \x1b[0m",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			NewWithT(t).Expect(markup.Parse(tt.input)).To(Equal(tt.want))
		})
	}
}

func TestParse_decodesXMLEntities(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "ampersand entity",
			input: `a &amp; b`,
			want:  "a & b",
		},
		{
			name:  "escaped tags stay literal",
			input: `&lt;bold&gt;not a tag&lt;/bold&gt;`,
			want:  "<bold>not a tag</bold>",
		},
		{
			name:  "numeric entities",
			input: `&#65;&#66;`,
			want:  "AB",
		},
		{
			name:  "entities inside a styled run",
			input: `<fg color="red">a &amp; b</fg>`,
			want:  "\x1b[31ma & b\x1b[0m",
		},
		{
			name:  "entities inside a badge",
			input: `<tag>&lt;Live&gt;</tag>`,
			want:  "\x1b[48;5;194m \x1b[0m\x1b[1;38;5;23;48;5;194m<Live>\x1b[0m\x1b[48;5;194m \x1b[0m",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			NewWithT(t).Expect(markup.Parse(tt.input)).To(Equal(tt.want))
		})
	}
}

func TestParse_emitsByteExactTables(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "empty table",
			input: `<table></table>`,
			want:  "",
		},
		{
			name:  "single cell",
			input: `<table><tr><td>a</td></tr></table>`,
			want:  "a",
		},
		{
			name:  "structural whitespace inside a table is skipped",
			input: "<table>\n<tr><td>a</td></tr></table>",
			want:  "a",
		},
		{
			name:  "header and styled cell with icon",
			input: `<table><tr><th>name</th><th>status</th></tr><tr><td>Acme</td><td><fg color="green">active</fg></td></tr></table>`,
			want:  "\x1b[1mname\x1b[0m  \x1b[1mstatus\x1b[0m\nAcme  \x1b[32mactive\x1b[0m",
		},
		{
			name:  "table surrounded by text",
			input: "before\n<table><tr><td>a</td></tr></table>\nafter",
			want:  "before\na\nafter",
		},
		{
			name:  "text after a table is styled again",
			input: "before\n<table><tr><td>a</td></tr></table><bold>after</bold>",
			want:  "before\na\x1b[1mafter\x1b[0m",
		},
		{
			name:  "badge in a padded cell",
			input: `<table><tr><td>aaa</td><td><tag color="info">Live</tag></td></tr><tr><td>b</td><td>c</td></tr></table>`,
			want:  "aaa  \x1b[48;5;195m \x1b[0m\x1b[1;38;5;18;48;5;195mLive\x1b[0m\x1b[48;5;195m \x1b[0m\nb    c",
		},
		{
			name:  "table cells after a closed table are swallowed",
			input: `<table><tr><td>a</td></tr></table><td>x</td>`,
			want:  "ax",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			NewWithT(t).Expect(markup.Parse(tt.input)).To(Equal(tt.want))
		})
	}
}
