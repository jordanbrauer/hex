package hooks

import "time"

// Section is the hook-side view of a site section: a top-level content
// namespace such as "guides" at "/guides/".
type Section struct {
	// Name is the section identifier, e.g. "guides".
	Name string

	// Prefix is the slug prefix that routes pages into the section,
	// e.g. "/guides/".
	Prefix string

	// Title is the display name, e.g. "Guides".
	Title string
}

// Field is one ordered frontmatter key/value pair. An infobox keeps its
// authored order through this type.
type Field struct {
	// Key is the frontmatter key.
	Key string

	// Value is the decoded YAML value; it may carry [[wikilinks]].
	Value any
}

// Frontmatter is the hook-side view of a page's decoded frontmatter. It
// mirrors site.Frontmatter without importing the site package (site imports
// hooks, never the other way around).
type Frontmatter struct {
	// Title is the page title from frontmatter.
	Title string

	// Summary is the short description from frontmatter.
	Summary string

	// Aliases are alternate titles wikilinks may resolve to.
	Aliases []string

	// RedirectFrom lists retired routes that permanently redirect here.
	// They are URLs, not wikilink titles: unlike Aliases, a redirect source
	// never resolves a [[wikilink]].
	RedirectFrom []string

	// Tags are the page's categories, in authored form.
	Tags []string

	// Owner is the CODEOWNERS-style handle that owns the page.
	Owner string

	// VerifiedUntil is the freshness deadline; the zero time means the
	// page carries no verification signal.
	VerifiedUntil time.Time

	// Infobox is the ordered metadata card, values unrendered.
	Infobox []Field

	// Extra holds every frontmatter key the engine does not interpret.
	Extra map[string]any
}

// Flags are page-state booleans derived from frontmatter. The engine derives
// Draft from an author's "draft: true"; a filter may replace the whole set.
type Flags struct {
	// Draft marks a page the author considers unpublished.
	Draft bool
}

// TOCItem is one heading in a page's rendered outline.
type TOCItem struct {
	// Level is the heading depth (2 for h2, 3 for h3, …).
	Level int

	// ID is the anchor target in the rendered HTML.
	ID string

	// Text is the visible heading text.
	Text string
}

// Page is the hook-side identity of one page: what a hook may inspect and,
// for entry.finalized, replace. The build applies a returned Page's Title,
// Summary, Meta and Flags; SourcePath and Section are scan-assigned and
// informational. Slug is read-only — changing it fails the build, because it
// is the page's URL and the corpus' link key.
type Page struct {
	// Slug is the page's URL, e.g. "/guides/getting-started".
	Slug string

	// Title is the frontmatter title, or a humanized slug tail.
	Title string

	// Summary is the frontmatter summary.
	Summary string

	// SourcePath is the page's path within the content FS.
	SourcePath string

	// Section is the section the slug prefix selects (zero when none).
	Section Section

	// Meta is the decoded frontmatter.
	Meta Frontmatter

	// Flags are the derived page-state booleans.
	Flags Flags
}

// PageContext is the explicit, documented context passed to page-scoped
// filters and actions. It is passed by value and is read-only: a filter
// changes the corpus by returning a replacement value, never by mutating the
// context. Contained slices and maps are shared with the build, so callers
// that need to keep or alter them must copy first.
//
// HTML, PlainText, and TOC are populated only for the hook that owns that
// artifact (markdown.html, page.plaintext, page.toc respectively) and for the
// page.rendered action, which sees the finished page.
type PageContext struct {
	Page

	// HTML is the rendered body at the hook's invocation point.
	HTML string

	// PlainText is the markup-stripped body at the hook's invocation point.
	PlainText string

	// TOC is the rendered outline at the hook's invocation point.
	TOC []TOCItem
}

// SiteInfo mirrors site.SiteInfo: the site's branding and meta.
type SiteInfo struct {
	// Title is the site's display name.
	Title string

	// Description is the site's one-line description.
	Description string

	// GitHubURL is the repository the site documents.
	GitHubURL string
}

// EntrySummary is one page as seen from a site-scoped context, without its
// body: enough to inspect or order the corpus cheaply.
type EntrySummary struct {
	// Slug is the page's URL.
	Slug string

	// Title is the page's display title.
	Title string

	// Summary is the page's short description.
	Summary string
}

// SiteContext is the explicit, documented context passed to site-scoped
// filters and actions. It is passed by value and is read-only; slices are
// shared with the build.
//
// Entries reflect the corpus at the hook's invocation point: empty for
// build.before, the ordered published corpus after site.entries for
// build.after and search.document.
type SiteContext struct {
	// Info is the site's branding and meta.
	Info SiteInfo

	// Sections are the configured content namespaces.
	Sections []Section

	// Entries summarizes the pages the site will publish.
	Entries []EntrySummary
}

// Document is the search-document hook value: the identifier and fields
// handed to hex/search for one page.
type Document struct {
	// ID is the page slug the document indexes.
	ID string

	// Fields are the indexed field values, keyed by schema field name.
	Fields map[string]string
}
