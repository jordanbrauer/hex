// Package site builds a queryable, cross-linked documentation site from a
// tree of markdown files (ADR-0022).
//
// It is the framework's docs engine: build once, then read entries, tags,
// the lexicon, stats, the link graph, and search from memory. Pages, Markdown
// parsing, frontmatter, and rendering come from hex/view (ADR-0028) —
// wikilinks and callouts are extenders over its pipeline — and indexing comes
// from hex/search. The package performs no I/O beyond the supplied source and
// imports no web framework or provider: it produces data, not routes. Serving
// lives in site/provider (inside an app kernel) and site/preview (the
// standalone development preview behind `hex gen docs --serve`).
//
// Example:
//
//	s, err := site.Build(ctx, site.Options{
//	    Source:   contentFS,
//	    Sections: []site.Section{{Name: "guides", Prefix: "/guides/", Title: "Guides"}},
//	    Info:     site.SiteInfo{Title: "My Docs"},
//	})
//	if err != nil { return err }
//	defer s.Close()
//
//	s.Entry("/guides/getting-started")
//	s.Search(ctx, "connection", 10)
//	s.Tags()
package site

import (
	"io/fs"
	"time"

	"github.com/yuin/goldmark"

	"github.com/jordanbrauer/hex/search"
	"github.com/jordanbrauer/hex/site/hooks"
	"github.com/jordanbrauer/hex/view"
)

// Options configures a Build.
type Options struct {
	// Source is the markdown content tree (embed.FS, os.DirFS, …).
	// Required.
	Source fs.FS

	// Sections declares the top-level content namespaces. Entries are
	// assigned to the longest matching prefix.
	Sections []Section

	// Info is the site's branding/meta.
	Info SiteInfo

	// AssetPrefix is the URL prefix the site's assets are served or exported
	// under. Redirect validation reserves this prefix (and its subtree) so a
	// redirect cannot shadow an asset route. Empty defaults to
	// asset.DefaultPrefix ("/assets/").
	AssetPrefix string

	// Mark configures the markdown pipeline through the shared view builder.
	// The site's wikilink and callout extenders are always added; Extensions
	// appends caller extenders after them.
	Mark view.Markdown

	// Extensions are extra goldmark extensions applied after the site's
	// pipeline (e.g. the Lua block extension).
	Extensions []goldmark.Extender

	// Search selects the fulltext index backend. Nil uses the
	// dependency-free memory driver. A provider-supplied Opener (e.g.
	// the sqlite FTS5 driver) plugs in here.
	Search search.Opener

	// Now overrides the clock used for freshness stats; nil uses
	// time.Now. Useful in tests.
	Now func() time.Time

	// Hooks is the build pipeline's action/filter registry. Nil (or an
	// empty registry) skips every hook invocation on a zero-allocation
	// fast path. site/provider supplies the "site.hooks" registry and
	// freezes it before the first build.
	Hooks *hooks.Registry

	// Redirects declares permanent redirects in code, alongside the
	// per-entry redirect_from frontmatter an author writes. A source (From)
	// and its target (To) are normalized route paths; the target must
	// resolve to a published entry or a configured section. Frontmatter is
	// the normal declaration form — this field is for redirects an app
	// derives at runtime, or one that points at a section landing page.
	Redirects []Redirect

	// API configures the optional API docs page fed by an OpenAPI document.
	// The zero value disables the page and hides the theme's API tab.
	API API
}

// Hit is one search result, enriched with its entry's display data.
type Hit struct {
	// Slug is the result entry's slug.
	Slug string

	// Title, Summary, Tags come from the entry.
	Title   string
	Summary string
	Tags    []string

	// Snippet is the best fragment, possibly empty.
	Snippet string

	// Score is relative within the result set (higher = better).
	Score float64
}

// searchSchema is the index shape the site builds: the same fields and weights
// the pre-port searcher used, so result quality carries over.
func searchSchema() search.Schema {
	return search.Schema{Fields: []search.Field{
		{Name: "title", Weight: 10},
		{Name: "aliases", Weight: 5},
		{Name: "tags", Weight: 3},
		{Name: "summary", Weight: 2},
		{Name: "body", Weight: 1},
	}}
}

// searchMode is how query terms combine: any term may match, which suits
// documentation search better than requiring every word.
const searchMode = search.ModeAny
