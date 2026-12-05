// Package render turns a built site.Site into HTML through a theme.
//
// It owns the view models, the parsed template set, asset hashing, and the
// /search-index.json payload — the seam between the handler-free engine core
// and any serving layer (site/provider, the CLI's `hex site` commands). A
// Renderer is immutable after New and safe for concurrent use.
package render

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/jordanbrauer/hex/site"
	"github.com/jordanbrauer/hex/site/theme"
	"github.com/jordanbrauer/hex/view"
	viewjade "github.com/jordanbrauer/hex/view/jade"
)

// assetPrefix is the URL prefix theme assets are served under.
const assetPrefix = "/assets/"

// Options configures a Renderer.
type Options struct {
	// Theme supplies templates, assets, tokens, and funcs. Required.
	Theme theme.Theme

	// Asset resolves a template asset reference (e.g. "wiki.css") to a
	// URL. The application supplies it — typically hex/asset's URL
	// method over its built frontend and theme files. Nil falls back to
	// "/assets/<name>".
	Asset func(string) string

	// Now overrides the clock used for freshness pills; nil uses
	// time.Now.
	Now func() time.Time

	// StaticURLs makes the search index emit directory-style URLs
	// ("/guides/x/") matching hex site build's output. Serve leaves it
	// false ("/guides/x").
	StaticURLs bool

	// IndexBudget caps the /search-index.json payload in bytes; 0 uses
	// the 256 KiB default. Docs are added in title order until the
	// budget is reached.
	IndexBudget int
}

// Renderer renders site pages through a theme.
type Renderer struct {
	site        *site.Site
	theme       theme.Theme
	engine      *view.Engine
	staticURLs  bool
	indexBudget int
	now         func() time.Time
	asset       func(string) string
	funcs       template.FuncMap
	section     map[string]site.Section
}

// New parses the theme and builds the asset manifest.
func New(s *site.Site, opts Options) (*Renderer, error) {
	if opts.Theme == nil {
		return nil, fmt.Errorf("render: Options.Theme is required")
	}

	r := &Renderer{
		site:        s,
		theme:       opts.Theme,
		staticURLs:  opts.StaticURLs,
		indexBudget: opts.IndexBudget,
		now:         opts.Now,
		asset:       opts.Asset,
		section:     map[string]site.Section{},
	}

	if r.asset == nil {
		r.asset = func(name string) string { return "/assets/" + strings.TrimPrefix(name, "/") }
	}

	if r.indexBudget <= 0 {
		r.indexBudget = defaultIndexBudget
	}

	if r.now == nil {
		r.now = time.Now
	}

	for _, sec := range s.Sections() {
		r.section[sec.Name] = sec
	}

	if err := r.parseTemplates(); err != nil {
		return nil, err
	}

	return r, nil
}

// funcs builds the template function map (site- and theme-aware).
func (r *Renderer) funcsBuild() template.FuncMap {
	f := template.FuncMap{
		"asset":             r.asset,
		"slugify":           site.Slugify,
		"verificationLabel": verificationLabel,
		"sectionURL": func(name string) string {
			if sec, ok := r.section[name]; ok {
				return sec.Prefix
			}

			return "/"
		},
	}

	for k, v := range r.theme.Funcs() {
		f[k] = v
	}

	return f
}

// parseTemplates loads every template in the theme through hex/view, the
// framework's template seam. Plain html/template files (.html/.gotmpl) and
// Jade/Pug sources (.jade/.pug, transpiled by hex/view/jade) coexist; a
// theme overrides a page by shipping the same base name in either syntax.
func (r *Renderer) parseTemplates() error {
	r.funcs = r.funcsBuild()

	engine, err := view.New(r.theme.Templates(),
		view.WithFuncs(r.funcs),
		view.WithExtension(".html"),
		view.WithExtension(".gotmpl"),
		view.WithPreprocessor(".jade", viewjade.Preprocess),
		view.WithPreprocessor(".pug", viewjade.Preprocess),
	)
	if err != nil {
		return fmt.Errorf("render: parse templates: %w", err)
	}

	r.engine = engine

	return nil
}

// --- view models ---------------------------------------------------------

// BaseView is embedded in every page view.
type BaseView struct {
	Title       string
	Site        site.SiteInfo
	Tokens      template.CSS
	NavSections []site.Section
}

// IndexView renders the site landing page.
type IndexView struct {
	BaseView
	Stats    site.Stats
	Sections []SectionView
}

// SectionView is one section block on the index page.
type SectionView struct {
	Section site.Section
	Entries []*site.Entry
}

// EntryView renders one entry.
type EntryView struct {
	BaseView
	Entry        *site.Entry
	Verification site.Verification
}

// SectionPageView renders one section's page.
type SectionPageView struct {
	BaseView
	Section site.Section
	Entries []*site.Entry
}

// TagPageView renders one tag's page.
type TagPageView struct {
	BaseView
	Tag     site.Tag
	Entries []*site.Entry
}

// TagsPageView renders the tag cloud.
type TagsPageView struct {
	BaseView
	Tags []site.TagSummary
}

// LexiconPageView renders the A-Z index.
type LexiconPageView struct {
	BaseView
	Lexicon site.LexiconIndex
}

// SearchPageView renders search results.
type SearchPageView struct {
	BaseView
	Query string
	Hits  []site.Hit
}

// ServerErrorView renders the themed 5xx page.
type ServerErrorView struct {
	BaseView
	Status int
}

// base assembles the common view state.
func (r *Renderer) base(title string) BaseView {
	return BaseView{
		Title:       title,
		Site:        r.site.Info(),
		Tokens:      r.theme.Tokens().CSS(),
		NavSections: r.site.Sections(),
	}
}

// --- page rendering ------------------------------------------------------

func (r *Renderer) execute(w io.Writer, name string, data any) error {
	if err := r.engine.Render(w, name, data, nil); err != nil {
		return fmt.Errorf("render: execute %s: %w", name, err)
	}

	return nil
}

// Index renders the landing page.
func (r *Renderer) Index(w io.Writer) error {
	view := IndexView{BaseView: r.base(""), Stats: r.site.Stats()}

	for _, sec := range r.site.Sections() {
		view.Sections = append(view.Sections, SectionView{Section: sec, Entries: r.site.EntriesInSection(sec.Name)})
	}

	return r.execute(w, "index", view)
}

// Entry renders one entry page.
func (r *Renderer) Entry(w io.Writer, e *site.Entry) error {
	view := EntryView{
		BaseView:     r.base(e.Title),
		Entry:        e,
		Verification: r.site.EntryVerification(e, r.now()),
	}

	return r.execute(w, "entry", view)
}

// Section renders one section page.
func (r *Renderer) Section(w io.Writer, sec site.Section) error {
	view := SectionPageView{
		BaseView: r.base(sec.Title),
		Section:  sec,
		Entries:  r.site.EntriesInSection(sec.Name),
	}

	return r.execute(w, "section", view)
}

// Tag renders one tag page.
func (r *Renderer) Tag(w io.Writer, t site.Tag) error {
	view := TagPageView{BaseView: r.base("Tag: " + t.Display), Tag: t, Entries: r.site.TagEntries(t.Slug)}

	return r.execute(w, "tag", view)
}

// Tags renders the tag cloud.
func (r *Renderer) Tags(w io.Writer) error {
	return r.execute(w, "tags", TagsPageView{BaseView: r.base("Tags"), Tags: r.site.Tags()})
}

// Lexicon renders the A-Z index.
func (r *Renderer) Lexicon(w io.Writer) error {
	return r.execute(w, "lexicon", LexiconPageView{BaseView: r.base("All pages"), Lexicon: r.site.Lexicon()})
}

// Search renders search results for query.
func (r *Renderer) Search(w io.Writer, query string, hits []site.Hit) error {
	view := SearchPageView{BaseView: r.base("Search"), Query: query, Hits: hits}

	return r.execute(w, "search", view)
}

// SearchFragment renders only the results list for an htmx request (the
// /search page's hx-get target).
func (r *Renderer) SearchFragment(w io.Writer, query string, hits []site.Hit) error {
	view := SearchPageView{BaseView: r.base("Search"), Query: query, Hits: hits}

	return r.execute(w, "partials/search-results", view)
}

// NotFound renders the 404 page.
func (r *Renderer) NotFound(w io.Writer) error {
	return r.execute(w, "notfound", r.base("Not found"))
}

// ServerError renders the theme's "500" page for a server error, with the
// response status in the view. It is only meaningful when HasPage("500") is
// true; a theme without the page makes it return an error, and the serving
// layer should keep its default error handling instead.
func (r *Renderer) ServerError(w io.Writer, status int) error {
	view := ServerErrorView{BaseView: r.base("Internal server error"), Status: status}

	return r.execute(w, "500", view)
}

// HasPage reports whether the theme defines the named page template (index,
// entry, section, tag, tags, lexicon, search, notfound, 500, …). Serving
// layers use it to decide whether a themed page is available before routing
// a response through it.
func (r *Renderer) HasPage(name string) bool {
	return r.engine != nil && r.engine.Lookup(name) != nil
}

// --- search index --------------------------------------------------------

// defaultIndexBudget is the /search-index.json payload budget when
// Options.IndexBudget is unset. Supersedes the plan's 4 KB OPEN-9 cap: the
// client-side palette needs the full corpus (body text included) to match
// ../site-quality search.
const defaultIndexBudget = 256 * 1024

// indexBodyCap bounds one document's body text in the index payload.
const indexBodyCap = 1200

type searchIndexDoc struct {
	ID      string `json:"id"`
	URL     string `json:"url"`
	Title   string `json:"title"`
	Summary string `json:"summary,omitempty"`
	Aliases string `json:"aliases,omitempty"`
	Tags    string `json:"tags,omitempty"`
	Infobox string `json:"infobox,omitempty"`
	Body    string `json:"body,omitempty"`
}

// SearchIndexJSON builds the client-side search payload: one document per
// page with the fields the palette indexes (title, aliases, summary, tags,
// infobox, body), URLs in the style the site serves or exports, and body
// text capped per document. Documents are added in title order until the
// byte budget is reached.
func (r *Renderer) SearchIndexJSON() ([]byte, error) {
	docs := make([]searchIndexDoc, 0, len(r.site.Entries()))

	encode := func() ([]byte, error) {
		return json.Marshal(struct {
			Docs []searchIndexDoc `json:"docs"`
		}{Docs: docs})
	}

	for _, e := range r.site.Entries() {
		body := e.Text
		if len(body) > indexBodyCap {
			body = strings.TrimSpace(body[:indexBodyCap])
		}

		docs = append(docs, searchIndexDoc{
			ID:      e.Slug,
			URL:     r.indexURL(e.Slug),
			Title:   e.Title,
			Summary: e.Summary,
			Aliases: strings.Join(e.Meta.Aliases, "|"),
			Tags:    strings.Join(e.Meta.Tags, "|"),
			Infobox: infoboxText(e),
			Body:    body,
		})

		payload, err := encode()
		if err != nil {
			return nil, fmt.Errorf("render: search index: %w", err)
		}

		if len(payload) > r.indexBudget {
			docs = docs[:len(docs)-1]

			break
		}
	}

	payload, err := encode()
	if err != nil {
		return nil, fmt.Errorf("render: search index: %w", err)
	}

	return payload, nil
}

// indexURL renders a page URL for the search index: directory-style in
// static builds, bare slugs when served.
func (r *Renderer) indexURL(slug string) string {
	if !r.staticURLs || slug == "/" {
		return slug
	}

	return strings.TrimSuffix(slug, "/") + "/"
}

// infoboxText flattens an entry's infobox into searchable text.
func infoboxText(e *site.Entry) string {
	if len(e.Meta.Infobox) == 0 {
		return ""
	}

	parts := make([]string, 0, len(e.Meta.Infobox))

	for _, kv := range e.Meta.Infobox {
		parts = append(parts, kv.Key+": "+valueText(kv.Value))
	}

	return strings.Join(parts, " · ")
}

// valueText flattens a frontmatter value for indexing.
func valueText(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case []any:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			parts = append(parts, valueText(item))
		}

		return strings.Join(parts, ", ")
	default:
		return fmt.Sprint(t)
	}
}

// EntriesSortedByTitle exposes the render order (useful for static builds).
func (r *Renderer) EntriesSortedByTitle() []*site.Entry {
	entries := r.site.Entries()

	sort.SliceStable(entries, func(i, j int) bool {
		return strings.ToLower(entries[i].Title) < strings.ToLower(entries[j].Title)
	})

	return entries
}

// verificationLabel renders a verification pill label.
func verificationLabel(v site.Verification) string {
	switch v.State {
	case site.VerificationStateVerified:
		return "Verified " + v.Until.Format("Jan 2006")
	case site.VerificationStateExpired:
		return "Expired " + v.Until.Format("Jan 2006")
	default:
		return "Unverified"
	}
}
