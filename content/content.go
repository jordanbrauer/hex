// Package content loads a tree of markdown files with YAML frontmatter
// from an fs.FS and yields presentation-ready Page values (ADR-0019).
//
// content is deliberately opinion-free: it does not know what a tag,
// alias, owner, or section is. It produces untyped metadata plus rendered
// HTML; typed interpretation is the caller's job (see Unmarshal). Docs
// opinions — wikilinks, callouts, backlinks — arrive as caller-supplied
// goldmark extensions via Markdown.Extensions.
//
// Loading is two-phase so cross-file render context (e.g. a wikilink
// resolver built from every page's title) can be constructed after
// frontmatter is known but before any body renders:
//
//	ld := content.Loader{Source: contentFS}
//	pages, err := ld.Scan(ctx)      // frontmatter only
//	resolver.Index(pages)           // caller builds its cross-file index
//	pages, err = ld.Render(ctx, pages) // bodies: HTML, PlainText, TOC
//
// Load is the Scan+Render convenience for the common case.
//
// content is the "Hugo reads your content/ directory" primitive — the
// loading half of a content site, not a CMS: there is no authoring UI,
// no write path, no workflow.
package content

import (
	"html/template"
	"time"
)

// Heading is one entry in a Page's table of contents.
type Heading struct {
	// Level is the heading depth (1 for "#", 2 for "##", …).
	Level int

	// ID is the anchor id assigned by goldmark's auto-heading-ID
	// generator; it matches the id in the rendered HTML.
	ID string

	// Text is the heading's plain-text content.
	Text string
}

// Page is one markdown content file, decoded and (after Render) rendered.
type Page struct {
	// Path is the file's path within the source FS, e.g.
	// "entries/connection-account.md".
	Path string

	// Slug is the page's URL-ish identifier. Default derivation is the
	// path minus extension, lowercased, spaces to hyphens, rooted with
	// "/". Override via Loader.Slug.
	Slug string

	// Meta is the parsed frontmatter, untyped. Keys are whatever the
	// author wrote; content attaches no meaning to them.
	Meta map[string]any

	// Frontmatter is the raw YAML between the --- fences, kept so
	// callers can decode typed structs (see Unmarshal) or preserve key
	// order (yaml.Node / MapSlice decodes). Nil when the file has no
	// frontmatter.
	Frontmatter []byte

	// HTML is the rendered body. Populated by Render, empty after Scan.
	HTML template.HTML

	// PlainText is the rendered body with markup stripped — headings,
	// paragraphs, and code spans as text. Intended for search indexing
	// and MCP-style content tools. Populated by Render.
	PlainText string

	// TOC lists the body's headings in document order with their anchor
	// ids. Populated by Render.
	TOC []Heading

	// Modified is the file's modification time from the source FS, when
	// the FS provides one (embed.FS does not).
	Modified time.Time

	// body is the post-frontmatter markdown, carried from Scan to
	// Render.
	body []byte
}
