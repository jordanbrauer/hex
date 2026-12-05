// Package render turns a built wiki.Site into HTML through a theme.
//
// It owns the view models, the parsed template set, asset hashing, and the
// /search-index.json payload — the seam between the handler-free engine core
// and any serving layer (wiki/provider, the CLI's `hex wiki` commands). A
// Renderer is immutable after New and safe for concurrent use.
package render

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/jordanbrauer/hex/view"
	viewjade "github.com/jordanbrauer/hex/view/jade"
	"github.com/jordanbrauer/hex/wiki"
	"github.com/jordanbrauer/hex/wiki/theme"
)

// assetPrefix is the URL prefix theme assets are served under.
const assetPrefix = "/assets/"

// Options configures a Renderer.
type Options struct {
	// Theme supplies templates, assets, tokens, and funcs. Required.
	Theme theme.Theme

	// Dev disables asset hashing and serves no-cache (OPEN-8). Never use
	// in production.
	Dev bool

	// Now overrides the clock used for freshness pills; nil uses
	// time.Now.
	Now func() time.Time
}

// Renderer renders site pages through a theme.
type Renderer struct {
	site    *wiki.Site
	theme   theme.Theme
	engine  *view.Engine
	dev     bool
	now     func() time.Time
	assets  map[string]assetEntry // original path → entry
	served  map[string][]byte     // URL path → bytes
	funcs   template.FuncMap
	section map[string]wiki.Section
}

type assetEntry struct {
	url       string
	immutable bool
}

// New parses the theme and builds the asset manifest.
func New(s *wiki.Site, opts Options) (*Renderer, error) {
	if opts.Theme == nil {
		return nil, fmt.Errorf("render: Options.Theme is required")
	}

	r := &Renderer{
		site:    s,
		theme:   opts.Theme,
		dev:     opts.Dev,
		now:     opts.Now,
		assets:  map[string]assetEntry{},
		served:  map[string][]byte{},
		section: map[string]wiki.Section{},
	}

	if r.now == nil {
		r.now = time.Now
	}

	for _, sec := range s.Sections() {
		r.section[sec.Name] = sec
	}

	if err := r.indexAssets(); err != nil {
		return nil, err
	}

	if err := r.parseTemplates(); err != nil {
		return nil, err
	}

	return r, nil
}

// indexAssets walks the theme assets, hashing each file into its URL
// (production) or mapping it verbatim (dev).
func (r *Renderer) indexAssets() error {
	assets := r.theme.Assets()
	if assets == nil {
		return nil
	}

	return fs.WalkDir(assets, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			return nil
		}

		data, err := fs.ReadFile(assets, p)
		if err != nil {
			return fmt.Errorf("render: read asset %s: %w", p, err)
		}

		urlPath := assetPrefix + p

		if !r.dev {
			sum := sha256.Sum256(data)

			ext := path.Ext(p)
			urlPath = assetPrefix + strings.TrimSuffix(p, ext) + "." + hex.EncodeToString(sum[:])[:8] + ext
		}

		r.assets[p] = assetEntry{url: urlPath, immutable: !r.dev}
		r.served[urlPath] = data

		return nil
	})
}

// funcs builds the template function map (site- and theme-aware).
func (r *Renderer) funcsBuild() template.FuncMap {
	f := template.FuncMap{
		"asset":             r.AssetURL,
		"slugify":           wiki.Slugify,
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

// AssetURL returns the served URL for a theme asset path (e.g.
// "theme.css"). Unknown paths fall back to the unhashed form.
func (r *Renderer) AssetURL(p string) string {
	if a, ok := r.assets[p]; ok {
		return a.url
	}

	return assetPrefix + p
}

// AssetFiles returns the served asset URL paths and their bytes, for static
// export (hex wiki build).
func (r *Renderer) AssetFiles() map[string][]byte {
	out := make(map[string][]byte, len(r.served))

	for p, data := range r.served {
		out[p] = data
	}

	return out
}

// AssetHandler serves the theme's assets with cache headers: immutable for
// hashed production names, no-cache in dev.
func (r *Renderer) AssetHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		data, ok := r.served[req.URL.Path]
		if !ok {
			http.NotFound(w, req)

			return
		}

		if !r.dev {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}

		if ct := contentType(path.Ext(req.URL.Path)); ct != "" {
			w.Header().Set("Content-Type", ct)
		}

		w.WriteHeader(http.StatusOK)

		if req.Method != http.MethodHead {
			_, _ = w.Write(data)
		}
	})
}

// contentType maps common asset extensions to media types.
func contentType(ext string) string {
	switch ext {
	case ".css":
		return "text/css; charset=utf-8"
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".woff2":
		return "font/woff2"
	default:
		return ""
	}
}

// --- view models ---------------------------------------------------------

// BaseView is embedded in every page view.
type BaseView struct {
	Title       string
	Site        wiki.SiteInfo
	Tokens      template.CSS
	NavSections []wiki.Section
}

// IndexView renders the site landing page.
type IndexView struct {
	BaseView
	Stats    wiki.Stats
	Sections []SectionView
}

// SectionView is one section block on the index page.
type SectionView struct {
	Section wiki.Section
	Entries []*wiki.Entry
}

// EntryView renders one entry.
type EntryView struct {
	BaseView
	Entry        *wiki.Entry
	Verification wiki.Verification
}

// SectionPageView renders one section's page.
type SectionPageView struct {
	BaseView
	Section wiki.Section
	Entries []*wiki.Entry
}

// TagPageView renders one tag's page.
type TagPageView struct {
	BaseView
	Tag     wiki.Tag
	Entries []*wiki.Entry
}

// TagsPageView renders the tag cloud.
type TagsPageView struct {
	BaseView
	Tags []wiki.TagSummary
}

// LexiconPageView renders the A-Z index.
type LexiconPageView struct {
	BaseView
	Lexicon wiki.LexiconIndex
}

// SearchPageView renders search results.
type SearchPageView struct {
	BaseView
	Query string
	Hits  []wiki.Hit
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
func (r *Renderer) Entry(w io.Writer, e *wiki.Entry) error {
	view := EntryView{
		BaseView:     r.base(e.Title),
		Entry:        e,
		Verification: r.site.EntryVerification(e, r.now()),
	}

	return r.execute(w, "entry", view)
}

// Section renders one section page.
func (r *Renderer) Section(w io.Writer, sec wiki.Section) error {
	view := SectionPageView{
		BaseView: r.base(sec.Title),
		Section:  sec,
		Entries:  r.site.EntriesInSection(sec.Name),
	}

	return r.execute(w, "section", view)
}

// Tag renders one tag page.
func (r *Renderer) Tag(w io.Writer, t wiki.Tag) error {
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
func (r *Renderer) Search(w io.Writer, query string, hits []wiki.Hit) error {
	view := SearchPageView{BaseView: r.base("Search"), Query: query, Hits: hits}

	return r.execute(w, "search", view)
}

// NotFound renders the 404 page.
func (r *Renderer) NotFound(w io.Writer) error {
	return r.execute(w, "notfound", r.base("Not found"))
}

// --- search index --------------------------------------------------------

// searchIndexBudget is the /search-index.json body budget (OPEN-9).
const searchIndexBudget = 4000

type searchIndexDoc struct {
	Slug    string   `json:"s"`
	Title   string   `json:"t"`
	Summary string   `json:"d,omitempty"`
	Tags    []string `json:"g,omitempty"`
	Text    string   `json:"x,omitempty"`
}

// SearchIndexJSON builds the client-side search payload, truncated to the
// 4000-byte budget: body text is capped per entry, and entries are added in
// title order until the budget is reached.
func (r *Renderer) SearchIndexJSON() ([]byte, error) {
	const maxText = 400

	docs := make([]searchIndexDoc, 0, len(r.site.Entries()))

	encode := func() ([]byte, error) {
		return json.Marshal(struct {
			Docs []searchIndexDoc `json:"docs"`
		}{Docs: docs})
	}

	for _, e := range r.site.Entries() {
		text := e.Text
		if len(text) > maxText {
			text = strings.TrimSpace(text[:maxText])
		}

		docs = append(docs, searchIndexDoc{
			Slug:    e.Slug,
			Title:   e.Title,
			Summary: e.Summary,
			Tags:    e.Meta.Tags,
			Text:    text,
		})

		body, err := encode()
		if err != nil {
			return nil, fmt.Errorf("render: search index: %w", err)
		}

		if len(body) > searchIndexBudget {
			docs = docs[:len(docs)-1]

			break
		}
	}

	body, err := encode()
	if err != nil {
		return nil, fmt.Errorf("render: search index: %w", err)
	}

	return body, nil
}

// EntriesSortedByTitle exposes the render order (useful for static builds).
func (r *Renderer) EntriesSortedByTitle() []*wiki.Entry {
	entries := r.site.Entries()

	sort.SliceStable(entries, func(i, j int) bool {
		return strings.ToLower(entries[i].Title) < strings.ToLower(entries[j].Title)
	})

	return entries
}

// verificationLabel renders a verification pill label.
func verificationLabel(v wiki.Verification) string {
	switch v.State {
	case wiki.VerificationStateVerified:
		return "Verified " + v.Until.Format("Jan 2006")
	case wiki.VerificationStateExpired:
		return "Expired " + v.Until.Format("Jan 2006")
	default:
		return "Unverified"
	}
}
