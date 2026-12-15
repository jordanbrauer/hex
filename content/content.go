// Package content is the opinion-free compatibility facade over the hex/view
// page loader (ADR-0028).
//
// The Page model, strict frontmatter parser, markdown pipeline, two-phase
// Scan/Render seam, and Load convenience now live in hex/view. This package
// re-exports them under the historical content names so existing content.Loader,
// content.Page, content.Markdown, and content.Unmarshal callers keep working
// without maintaining a second Markdown or frontmatter implementation.
//
// Loading is two-phase so cross-file render context (e.g. a wikilink resolver
// built from every page's title) can be constructed after frontmatter is known
// but before any body renders:
//
//	ld := content.Loader{Source: contentFS, Mark: view.DefaultMarkdown()}
//	pages, err := ld.Scan(ctx)      // frontmatter only
//	resolver.Index(pages)           // caller builds its cross-file index
//	pages, err = ld.Render(ctx, pages) // bodies: HTML, PlainText, TOC
//
// Load is the Scan+Render convenience for the common case. Typed
// interpretation is the caller's job (see Unmarshal); docs opinions —
// wikilinks, callouts, backlinks — arrive as caller-supplied goldmark
// extensions via Markdown.Extensions.
package content

import (
	"fmt"

	"github.com/yuin/goldmark/parser"
	"gopkg.in/yaml.v3"

	"github.com/jordanbrauer/hex/view"
)

// Heading is one entry in a Page's table of contents. It is an alias of
// view.Heading.
type Heading = view.Heading

// Page is one markdown content file, decoded and (after Render) rendered. It is
// an alias of view.Page.
type Page = view.Page

// Markdown configures the shared goldmark pipeline. It is an alias of
// view.Markdown; view.DefaultMarkdown returns the settled hex defaults.
type Markdown = view.Markdown

// Loader reads markdown content files from an fs.FS. It is an alias of
// view.Loader, so Scan, Render, Load, and RenderInline share the one view
// pipeline.
type Loader = view.Loader

// ContextPath is the parser.Context key under which Render stores the current
// page's source path. It mirrors view.ContextPath; treat it as read-only.
var ContextPath = view.ContextPath

// PagePath returns the source path of the page currently being rendered from a
// parser context, or "" outside a page render.
func PagePath(pc parser.Context) string {
	return view.PagePath(pc)
}

// Unmarshal decodes a page's raw frontmatter into v, giving callers typed (and,
// via yaml.Node targets, order-preserving) access without content knowing their
// schema:
//
//	var fm struct {
//	    Title string   `yaml:"title"`
//	    Tags  []string `yaml:"tags"`
//	}
//	if err := content.Unmarshal(page, &fm); err != nil { … }
//
// Pages without frontmatter unmarshal to v's zero value.
func Unmarshal[T any](p Page, v *T) error {
	if len(p.Frontmatter) == 0 {
		return nil
	}

	if err := yaml.Unmarshal(p.Frontmatter, v); err != nil {
		return fmt.Errorf("content: unmarshal frontmatter of %s: %w", p.Path, err)
	}

	return nil
}
