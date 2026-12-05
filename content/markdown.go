package content

import (
	"github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	gmhtml "github.com/yuin/goldmark/renderer/html"
)

// Markdown configures the goldmark pipeline the Loader renders with.
//
// The zero value is a minimal, safe pipeline (CommonMark only, raw HTML
// escaped, no extensions). The hex defaults — GFM, footnotes,
// typographer, linkify, class-based highlighting — live in the provider's
// embedded config; set the fields directly when constructing a Loader by
// hand.
type Markdown struct {
	// GFM enables tables, strikethrough, task lists, and autolinks.
	GFM bool

	// Footnotes enables [^1]-style footnotes.
	Footnotes bool

	// DefinitionList enables definition lists.
	DefinitionList bool

	// Typographer enables smart quotes, dashes, and ellipsis.
	Typographer bool

	// Linkify turns bare URLs into links.
	Linkify bool

	// Highlight enables chroma syntax highlighting for fenced code
	// blocks. Output is class-based (class="chroma …"), so the site's
	// stylesheet owns colors — content ships no CSS.
	Highlight bool

	// Unsafe passes raw HTML in markdown through to the output. Off
	// means raw HTML is escaped — the safe default for untrusted
	// content.
	Unsafe bool

	// Extensions are caller-supplied goldmark extenders (wikilinks,
	// callouts, …), applied after the built-ins. This is the seam that
	// keeps docs opinions out of content.
	Extensions []goldmark.Extender
}

// build assembles the goldmark.Markdown for this configuration.
func (m Markdown) build() goldmark.Markdown {
	var exts []goldmark.Extender

	if m.GFM {
		exts = append(exts, extension.GFM)
	}

	if m.Footnotes {
		exts = append(exts, extension.Footnote)
	}

	if m.DefinitionList {
		exts = append(exts, extension.DefinitionList)
	}

	if m.Typographer {
		exts = append(exts, extension.Typographer)
	}

	if m.Linkify {
		exts = append(exts, extension.Linkify)
	}

	if m.Highlight {
		exts = append(exts, highlighting.NewHighlighting(
			highlighting.WithStyle("github"),
			highlighting.WithFormatOptions(html.WithClasses(true)),
		))
	}

	exts = append(exts, m.Extensions...)

	var ropts []renderer.Option
	if m.Unsafe {
		ropts = append(ropts, gmhtml.WithUnsafe())
	}

	return goldmark.New(
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithRendererOptions(ropts...),
		goldmark.WithExtensions(exts...),
	)
}
