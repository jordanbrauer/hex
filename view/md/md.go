// Package md is the compatibility adapter that wires goldmark into hex/view as
// a Markdown-to-HTML Preprocessor.
//
// As of ADR-0028 hex/view owns first-class .md pages, the strict frontmatter
// parser, and the shared goldmark builder. Prefer view.New with its native .md
// support: Markdown pages are content by default (literal {{ stays literal and
// frontmatter is parsed strictly), and template actions require the explicit
// view.WithMarkdownTemplates opt-in. Use view.DefaultMarkdown with
// view.WithMarkdown to opt into raw HTML or heading attributes.
//
// This package remains for callers that still register a Preprocessor:
//
//	import (
//	    "github.com/jordanbrauer/hex/view"
//	    viewmd "github.com/jordanbrauer/hex/view/md"
//	)
//
//	engine, err := view.New(webViews,
//	    view.WithDir("web/views"),
//	    view.WithExtension(".gotmpl"),
//	    view.WithPreprocessor(".md", viewmd.Preprocess),
//	)
//
// The adapter converts Markdown to HTML and feeds it through html/template as
// before, so existing {{ .Title }} actions keep working. It uses the shared
// strict frontmatter parser (malformed or unterminated frontmatter is an
// error) and the settled safe defaults: GFM, footnotes, typographer, linkify,
// class-based chroma highlighting, and auto heading IDs on; definition lists,
// raw HTML (Unsafe), and heading attributes (WithAttribute) off. Callers
// relying on the old Unsafe or WithAttribute defaults opt into the shared
// Markdown config in view.
package md

import (
	"bytes"
	"fmt"

	"github.com/yuin/goldmark"

	"github.com/jordanbrauer/hex/view"
)

// Preprocess is a view.Preprocessor that renders Markdown to HTML using
// Default, stripping optional frontmatter through the shared strict parser.
//
// Deprecated: register the file as a first-class .md page with view.New, and
// opt into template actions with view.WithMarkdownTemplates when needed.
func Preprocess(name string, source []byte) (string, error) {
	return preprocess(defaultMD, name, source)
}

// New returns a Preprocessor bound to md. Use this when you have configured
// goldmark with extra extensions (wikilinks, callouts, custom node renderers).
// The source's optional frontmatter is still stripped by the shared strict
// parser before md converts the body.
//
//	md := goldmark.New(
//	    goldmark.WithExtensions(
//	        extension.GFM,
//	        myWikilinks(resolver),
//	    ),
//	)
//	view.New(fsys, view.WithPreprocessor(".md", viewmd.New(md)))
//
// Deprecated: use a first-class .md page with view.WithMarkdown and
// Markdown.Extensions, or view.WithPreprocessor for an explicitly custom
// Markdown-to-HTML transformer.
func New(md goldmark.Markdown) view.Preprocessor {
	return func(name string, source []byte) (string, error) {
		return preprocess(md, name, source)
	}
}

// Default returns a goldmark.Markdown configured with the shared hex defaults
// from view.DefaultMarkdown: GFM, footnotes, typographer, linkify, and
// class-based chroma highlighting on; definition lists, raw HTML, and heading
// attributes off; auto heading IDs on.
//
// Deprecated: use view.DefaultMarkdown().Build().
func Default() goldmark.Markdown {
	return view.DefaultMarkdown().Build()
}

// defaultMD is the shared goldmark instance backing Preprocess. Built once at
// package init; goldmark.Markdown is safe for concurrent use.
var defaultMD = Default()

// preprocess strips optional frontmatter with the shared strict parser and
// converts the body with md.
func preprocess(md goldmark.Markdown, name string, source []byte) (string, error) {
	_, _, body, err := view.ParseFrontmatter(source)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}

	var buf bytes.Buffer

	if err := md.Convert(body, &buf); err != nil {
		return "", err
	}

	return buf.String(), nil
}
