// Package render turns a built site.Site into HTML through a theme.
//
// It owns the view models, the parsed template set, and the
// /search-index.json payload — the seam between the handler-free engine core
// and any serving layer (site/provider, `hex gen docs`). It also
// owns the theme-visible page contract: which pages a theme supplies
// (HasPage), the provider-owned stats page (Stats, StatsPage, StatsSlug), the
// optional API docs page fed by the configured OpenAPI spec (API, APIPage,
// APISlug), and the link-graph payload extended with the non-content routes
// the theme can render (Graph, GraphJSON). A Renderer is immutable after New
// and safe for concurrent use.
package render

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/jordanbrauer/hex/asset"
	"github.com/jordanbrauer/hex/site"
	"github.com/jordanbrauer/hex/site/theme"
	"github.com/jordanbrauer/hex/view"
	"github.com/jordanbrauer/hex/view/jade"
	"github.com/jordanbrauer/hex/view/lua"
)

// StatsPage is the theme template that renders the provider-owned stats page.
const StatsPage = "stats"

// StatsSlug is the route the site provider mounts for the stats page and the
// path `hex gen docs` exports it under (StatsSlug without its leading slash,
// then /index.html).
const StatsSlug = "/stats"

// APIPage is the theme template that renders the optional API docs page when
// the site's [api] spec is configured.
const APIPage = "api"

// APISlug is the route the site provider mounts for the API docs page and the
// path `hex gen docs` exports it under (APISlug without its leading slash,
// then /index.html).
const APISlug = site.APISlug

// statsTitle is the stats page's display title (browser title and graph node).
const statsTitle = "Stats"

// apiTitle is the API page's display title (browser title and graph node).
const apiTitle = "API"

// freshnessBarWidth is the default freshness meter width, in cells.
const freshnessBarWidth = 24

// Options configures a Renderer.
type Options struct {
	// Theme supplies templates, assets, tokens, and funcs. Required.
	Theme theme.Theme

	// Asset resolves a template asset reference (e.g. "css/app.css") to a
	// URL. The application supplies it — typically hex/asset's URL method
	// over its built frontend and theme files. Nil resolves names through
	// asset.URLFunc(nil, AssetPrefix), so the asset package owns the URL
	// convention and default prefix.
	Asset func(string) string

	// AssetPrefix is the URL prefix used when Asset is nil. The resolved
	// asset set's prefix wins over AssetPrefix, which wins over
	// asset.DefaultPrefix. Empty uses asset.DefaultPrefix.
	AssetPrefix string

	// Now overrides the clock used for freshness pills; nil uses
	// time.Now.
	Now func() time.Time

	// StaticURLs makes the search index emit directory-style URLs
	// ("/guides/x/") matching hex gen docs output. Serve leaves it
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
	scripts     *lua.Loader
	api         site.API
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
		api:         s.API(),
	}

	if r.asset == nil {
		r.asset = asset.URLFunc(nil, opts.AssetPrefix)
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

// funcsBuild builds the site-level template function map. Jade/Pug runtime
// funcs form the baseline, renderer helpers sit above them, and theme funcs
// merge last so a theme may override any renderer helper. The asset resolver
// is injected through the view bundle's Asset field instead.
func (r *Renderer) funcsBuild() template.FuncMap {
	siteFuncs := template.FuncMap{
		"slugify":           site.Slugify,
		"verificationLabel": verificationLabel,
		"sectionURL": func(name string) string {
			if sec, ok := r.section[name]; ok {
				return sec.Prefix
			}

			return "/"
		},
	}

	return jade.MergeFuncs(siteFuncs, r.theme.Funcs())
}

// parseTemplates loads the theme's directory-scoped Lua/Teal/Fennel template
// scripts from its merged overlay template filesystem before parsing, then
// builds the view bundle through view.NewBundle, the framework's single
// template seam. Plain html/template files (.html/.gotmpl) and opt-in
// Jade/Pug sources (.jade/.pug) coexist; a theme overrides a page by shipping
// the same base name in either syntax. The Pug/Jade preprocessors are bound to
// an FS-aware compiler over the theme's merged overlay filesystem, so include
// and extends directives resolve through the same overlay as page templates.
func (r *Renderer) parseTemplates() error {
	scripts, err := lua.Load(r.theme.Templates())
	if err != nil {
		return fmt.Errorf("render: load template scripts: %w", err)
	}

	r.funcs = r.funcsBuild()

	bundle := theme.ViewBundle(r.theme)
	bundle.Funcs = r.funcs
	bundle.Asset = r.asset
	bundle.Scopes = scripts.Scopes()

	engine, err := view.NewBundle(bundle)
	if err != nil {
		_ = scripts.Close()

		return fmt.Errorf("render: parse templates: %w", err)
	}

	r.engine = engine
	r.scripts = scripts

	return nil
}

// Close releases the Lua states pooled by theme template scripts. It is safe
// to call more than once; render through the Renderer before closing it.
func (r *Renderer) Close() error {
	if r == nil || r.scripts == nil {
		return nil
	}

	return r.scripts.Close()
}

// --- view models ---------------------------------------------------------

// BaseView documents the root fields every theme page can access. The
// renderer passes an explicitly constructed map root with these keys (no
// reflection), so themes keep field access such as .Title/.Site while future
// script values can merge into the root map. API is zero unless an API spec is
// configured and the theme supplies the api page template; themes render the
// optional API nav tab with {{if .API.Enabled}}.
type BaseView struct {
	Title       string
	Site        site.SiteInfo
	Tokens      template.CSS
	NavSections []site.Section
	API         site.API
}

// data returns the explicit map root for the common view fields.
func (v BaseView) data() map[string]any {
	return map[string]any{
		"Title":       v.Title,
		"Site":        v.Site,
		"Tokens":      v.Tokens,
		"NavSections": v.NavSections,
		"API":         v.API,
	}
}

// IndexView renders the site landing page.
type IndexView struct {
	BaseView
	Stats    site.Stats
	Sections []SectionView
}

// data returns the explicit map root for the index page.
func (v IndexView) data() map[string]any {
	m := v.BaseView.data()
	m["Stats"] = v.Stats
	m["Sections"] = v.Sections

	return m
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

// data returns the explicit map root for an entry page.
func (v EntryView) data() map[string]any {
	m := v.BaseView.data()
	m["Entry"] = v.Entry
	m["Verification"] = v.Verification

	return m
}

// SectionPageView renders one section's page.
type SectionPageView struct {
	BaseView
	Section site.Section
	Entries []*site.Entry
}

// data returns the explicit map root for a section page.
func (v SectionPageView) data() map[string]any {
	m := v.BaseView.data()
	m["Section"] = v.Section
	m["Entries"] = v.Entries

	return m
}

// TagPageView renders one tag's page.
type TagPageView struct {
	BaseView
	Tag     site.Tag
	Entries []*site.Entry
}

// data returns the explicit map root for a tag page.
func (v TagPageView) data() map[string]any {
	m := v.BaseView.data()
	m["Tag"] = v.Tag
	m["Entries"] = v.Entries

	return m
}

// TagsPageView renders the tag cloud.
type TagsPageView struct {
	BaseView
	Tags []site.TagSummary
}

// data returns the explicit map root for the tag cloud page.
func (v TagsPageView) data() map[string]any {
	m := v.BaseView.data()
	m["Tags"] = v.Tags

	return m
}

// APIPageView renders the optional API docs page. The OpenAPI document is
// fetched client-side from API.SpecURL through the theme's site-owned renderer
// bundle; no CDN is assumed.
type APIPageView struct {
	BaseView
}

// data returns the explicit map root for the API page.
func (v APIPageView) data() map[string]any { return v.BaseView.data() }

// StatsPageView renders the provider-owned stats page. Stats is the complete
// site.Stats — freshness counts, expired entries with staleness, top owners,
// and wanted targets — and Freshness is its distribution bar, pre-rendered at
// the renderer's default width so themes need no width argument.
type StatsPageView struct {
	BaseView
	Stats     site.Stats
	Freshness site.FreshnessBar
}

// data returns the explicit map root for the stats page.
func (v StatsPageView) data() map[string]any {
	m := v.BaseView.data()
	m["Stats"] = v.Stats
	m["Freshness"] = v.Freshness

	return m
}

// LexiconPageView renders the A-Z index.
type LexiconPageView struct {
	BaseView
	Lexicon site.LexiconIndex
}

// data returns the explicit map root for the lexicon page.
func (v LexiconPageView) data() map[string]any {
	m := v.BaseView.data()
	m["Lexicon"] = v.Lexicon

	return m
}

// SearchPageView renders search results.
type SearchPageView struct {
	BaseView
	Query string
	Hits  []site.Hit
}

// data returns the explicit map root for search and its results fragment.
func (v SearchPageView) data() map[string]any {
	m := v.BaseView.data()
	m["Query"] = v.Query
	m["Hits"] = v.Hits

	return m
}

// ServerErrorView renders the themed 5xx page.
type ServerErrorView struct {
	BaseView
	Status int
}

// data returns the explicit map root for the themed server-error page.
func (v ServerErrorView) data() map[string]any {
	m := v.BaseView.data()
	m["Status"] = v.Status

	return m
}

// base assembles the common view state. API is exposed only when the theme
// supplies the api page template, so an API-aware header hides its tab cleanly
// for a theme that cannot render the page.
func (r *Renderer) base(title string) BaseView {
	api := r.api
	if !api.Enabled() || !r.HasPage(APIPage) {
		api = site.API{}
	}

	return BaseView{
		Title:       title,
		Site:        r.site.Info(),
		Tokens:      r.theme.Tokens().CSS(),
		NavSections: r.site.Sections(),
		API:         api,
	}
}

// --- page rendering ------------------------------------------------------

func (r *Renderer) execute(w io.Writer, name string, data map[string]any) error {
	if err := r.engine.Render(nil, w, name, data); err != nil {
		return fmt.Errorf("render: execute %s: %w", name, err)
	}

	return nil
}

// Index renders the landing page.
func (r *Renderer) Index(w io.Writer) error {
	vm := IndexView{BaseView: r.base(""), Stats: r.site.Stats()}

	for _, sec := range r.site.Sections() {
		vm.Sections = append(vm.Sections, SectionView{Section: sec, Entries: r.site.EntriesInSection(sec.Name)})
	}

	return r.execute(w, "index", vm.data())
}

// Entry renders one entry page.
func (r *Renderer) Entry(w io.Writer, e *site.Entry) error {
	vm := EntryView{
		BaseView:     r.base(e.Title),
		Entry:        e,
		Verification: r.site.EntryVerification(e, r.now()),
	}

	return r.execute(w, "entry", vm.data())
}

// Section renders one section page.
func (r *Renderer) Section(w io.Writer, sec site.Section) error {
	vm := SectionPageView{
		BaseView: r.base(sec.Title),
		Section:  sec,
		Entries:  r.site.EntriesInSection(sec.Name),
	}

	return r.execute(w, "section", vm.data())
}

// Tag renders one tag page.
func (r *Renderer) Tag(w io.Writer, t site.Tag) error {
	vm := TagPageView{BaseView: r.base("Tag: " + t.Display), Tag: t, Entries: r.site.TagEntries(t.Slug)}

	return r.execute(w, "tag", vm.data())
}

// Tags renders the tag cloud.
func (r *Renderer) Tags(w io.Writer) error {
	vm := TagsPageView{BaseView: r.base("Tags"), Tags: r.site.Tags()}

	return r.execute(w, "tags", vm.data())
}

// Lexicon renders the A-Z index.
func (r *Renderer) Lexicon(w io.Writer) error {
	vm := LexiconPageView{BaseView: r.base("All pages"), Lexicon: r.site.Lexicon()}

	return r.execute(w, "lexicon", vm.data())
}

// API renders the optional API docs page fed by the configured OpenAPI spec.
// The theme supplies the "api" template and its site-owned frontend renderer;
// an unconfigured site or a theme without the template makes this return an
// error and write nothing.
func (r *Renderer) API(w io.Writer) error {
	if !r.api.Enabled() {
		return fmt.Errorf("render: API page is not configured (set [api] spec in site.toml)")
	}

	vm := APIPageView{BaseView: r.base(apiTitle)}

	return r.execute(w, APIPage, vm.data())
}

// Stats renders the provider-owned stats page: the complete site.Stats with
// its freshness distribution. The theme supplies the "stats" template (the
// provider guards the route with HasPage); a theme without one makes this
// return an error and write nothing.
func (r *Renderer) Stats(w io.Writer) error {
	stats := r.site.Stats()

	vm := StatsPageView{
		BaseView:  r.base(statsTitle),
		Stats:     stats,
		Freshness: stats.MakeFreshnessBar(freshnessBarWidth),
	}

	return r.execute(w, StatsPage, vm.data())
}

// Search renders search results for query.
func (r *Renderer) Search(w io.Writer, query string, hits []site.Hit) error {
	vm := SearchPageView{BaseView: r.base("Search"), Query: query, Hits: hits}

	return r.execute(w, "search", vm.data())
}

// SearchFragment renders only the results list for an htmx request (the
// /search page's hx-get target).
func (r *Renderer) SearchFragment(w io.Writer, query string, hits []site.Hit) error {
	vm := SearchPageView{BaseView: r.base("Search"), Query: query, Hits: hits}

	return r.execute(w, "partials/search-results", vm.data())
}

// NotFound renders the 404 page.
func (r *Renderer) NotFound(w io.Writer) error {
	return r.execute(w, "notfound", r.base("Not found").data())
}

// ServerError renders the theme's "500" page for a server error, with the
// response status in the view. It is only meaningful when HasPage("500") is
// true; a theme without the page makes it return an error, and the serving
// layer should keep its default error handling instead.
func (r *Renderer) ServerError(w io.Writer, status int) error {
	vm := ServerErrorView{BaseView: r.base("Internal server error"), Status: status}

	return r.execute(w, "500", vm.data())
}

// HasPage reports whether the theme defines the named page template (index,
// entry, section, tag, tags, lexicon, stats, api, search, notfound, 500, …).
// Serving layers use it to decide whether a themed page is available before
// routing a response through it.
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
//
// Only content entries are indexed. Provider-owned routes such as /stats are
// not pages in the corpus and never get a document (they have no title,
// summary, or body to search, and surfacing them would send readers to a
// maintenance report from a content search).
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

// Graph returns the site's link graph extended with the non-content routes
// this renderer can render. The provider-owned stats page is a node when the
// theme supplies the stats template — the same guard that decides whether
// `hex gen docs` writes stats/index.html — so the graph never lists a page
// the site does not serve. The route adds no edges: nothing in the corpus
// links to it through a wikilink, and red links stay entry-only. A route slug
// that collides with an entry keeps the entry's node (WithNodes ignores the
// duplicate), the same shadowing /tags and /lexicon already have: the route
// owns the URL, the entry still owns its node and search document.
func (r *Renderer) Graph() site.Graph {
	graph := r.site.Graph()

	nodes := make([]site.GraphNode, 0, 2)
	if r.HasPage(StatsPage) {
		nodes = append(nodes, site.GraphNode{Slug: StatsSlug, Title: statsTitle})
	}

	if r.api.Enabled() && r.HasPage(APIPage) {
		nodes = append(nodes, site.GraphNode{Slug: APISlug, Title: apiTitle})
	}

	if len(nodes) == 0 {
		return graph
	}

	return graph.WithNodes(nodes...)
}

// GraphJSON encodes Graph as graph.json in a static build and GET /api/graph
// on a served site. Both paths call this one method, so the artifact and the
// route cannot drift.
func (r *Renderer) GraphJSON() ([]byte, error) {
	return r.Graph().JSON()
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
