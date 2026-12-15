package view

import (
	"github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	gmhtml "github.com/yuin/goldmark/renderer/html"
)

// Markdown configures the shared goldmark pipeline used by view pages, the
// content compatibility facade, and the docs profile.
//
// The zero value is a minimal CommonMark pipeline: raw HTML is escaped and no
// optional extensions are enabled. DefaultMarkdown returns the settled hex
// defaults for a page pipeline. Auto heading IDs are always enabled so table
// of contents anchors always match the rendered HTML.
type Markdown struct {
	// GFM enables tables, strikethrough, task lists, and autolinks.
	GFM bool

	// Footnotes enables [^1]-style footnotes.
	Footnotes bool

	// DefinitionList enables definition lists. Off by default.
	DefinitionList bool

	// Typographer enables smart quotes, dashes, and ellipses.
	Typographer bool

	// Linkify turns bare URLs into links.
	Linkify bool

	// Highlight enables chroma syntax highlighting for fenced code blocks.
	// Output is class-based with an empty class prefix and no line numbers,
	// so the stylesheet owns colors.
	Highlight bool

	// Unsafe passes raw HTML in markdown through to the output. Off means
	// raw HTML is not rendered (goldmark replaces it with an HTML comment) —
	// the safe default.
	Unsafe bool

	// WithAttribute enables heading attribute syntax ({#id .class}). Off by
	// default.
	WithAttribute bool

	// Extensions are caller-supplied goldmark extenders (wikilinks, callouts,
	// …), applied after the built-ins. This is the seam that keeps docs
	// opinions out of the shared pipeline.
	Extensions []goldmark.Extender
}

// DefaultMarkdown returns the settled hex Markdown defaults: GFM, footnotes,
// typographer, linkify, and class-based chroma highlighting are on; definition
// lists, raw HTML, and heading attributes are off. Auto heading IDs are always
// on.
func DefaultMarkdown() Markdown {
	return Markdown{
		GFM:         true,
		Footnotes:   true,
		Typographer: true,
		Linkify:     true,
		Highlight:   true,
	}
}

// Build assembles the goldmark.Markdown for this configuration. It is the one
// goldmark builder shared by view pages, the content facade, and view/md.
func (m Markdown) Build() goldmark.Markdown {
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
			highlighting.WithFormatOptions(
				html.WithClasses(true),
				html.ClassPrefix(""),
				html.WithLineNumbers(false),
			),
		))
	}

	exts = append(exts, m.Extensions...)

	popts := []parser.Option{parser.WithAutoHeadingID()}
	if m.WithAttribute {
		popts = append(popts, parser.WithAttribute())
	}

	var ropts []renderer.Option
	if m.Unsafe {
		ropts = append(ropts, gmhtml.WithUnsafe())
	}

	return goldmark.New(
		goldmark.WithParserOptions(popts...),
		goldmark.WithRendererOptions(ropts...),
		goldmark.WithExtensions(exts...),
	)
}
