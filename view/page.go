package view

import (
	"html/template"
	"time"
)

// Heading is one entry in a Page's table of contents.
type Heading struct {
	// Level is the heading depth (1 for "#", 2 for "##", …).
	Level int

	// ID is the anchor id assigned by goldmark's auto-heading-ID generator;
	// it matches the id in the rendered HTML.
	ID string

	// Text is the heading's plain-text content.
	Text string
}

// Page is one markdown page, scanned and (after Render) rendered. It is the
// single page model shared by view, the content compatibility facade, and the
// docs profile.
type Page struct {
	// Path is the page's path within the source FS, e.g.
	// "entries/connection-account.md".
	Path string

	// Slug is the page's URL-ish identifier. Default derivation is the path
	// minus extension, lowercased, spaces to hyphens, rooted with "/".
	// Override via Loader.Slug.
	Slug string

	// Meta is the parsed frontmatter, untyped. Keys are whatever the author
	// wrote; view attaches no meaning to them.
	Meta map[string]any

	// Frontmatter is the raw YAML between the --- fences, kept so callers can
	// decode typed structs or preserve key order. Nil when the file has no
	// frontmatter.
	Frontmatter []byte

	// HTML is the rendered body. Populated by Render, empty after Scan.
	HTML template.HTML

	// PlainText is the rendered body with markup stripped — headings,
	// paragraphs, and code spans as text. Intended for search indexing and
	// MCP-style content tools. Populated by Render.
	PlainText string

	// TOC lists the body's headings in document order with their anchor IDs.
	// Populated by Render.
	TOC []Heading

	// Modified is the file's modification time from the source FS, when the
	// FS provides one (embed.FS does not).
	Modified time.Time

	// body is the post-frontmatter markdown carried from Scan to Render.
	body []byte
}
