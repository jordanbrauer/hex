package site

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/yuin/goldmark"

	"github.com/jordanbrauer/hex/search"
	"github.com/jordanbrauer/hex/site/hooks"
	"github.com/jordanbrauer/hex/view"

	// Default search driver for sites that do not inject one.
	_ "github.com/jordanbrauer/hex/search/memory"
)

// Build scans the source, renders every document, and assembles the
// indexes. It is two-phase — all frontmatter is scanned and the wikilink
// resolver seeded before any body renders — so cross-document
// [[wikilinks]] resolve correctly.
//
// The returned Site owns the search index it opened; call Close when done.
//
// When Options.Hooks carries registered hooks, Build invokes them at the
// catalogue's documented points (decision-14): build.before, the per-page
// render/finalize hooks, site.entries, search.document, and build.after. An
// empty or nil registry leaves every invocation point on its fast path.
//
// Redirect declarations — an entry's redirect_from frontmatter and
// Options.Redirects — are validated against the final published corpus and the
// routes the site serves itself. A collision with a page, section, or reserved
// route, a duplicate source, or an unknown target fails the build rather than
// shadowing content.
func Build(ctx context.Context, opts Options) (*Site, error) {
	if opts.Source == nil {
		return nil, errors.New("site: Options.Source is required")
	}

	reg := opts.Hooks

	now := time.Now
	if opts.Now != nil {
		now = opts.Now
	}

	resolver := NewResolver()
	recorder := &LinkRecorder{}

	if reg.HasActions(hooks.BuildBefore) {
		hooks.Perform(reg, hooks.BuildBefore, hookSiteContext(opts.Info, opts.Sections, nil))
	}

	// Relative .md links resolve against the scanned corpus; the map is
	// passed to the extension before Scan (which builds the pipeline) and
	// populated after it (the transformer reads it at render time).
	slugByPath := map[string]string{}

	loader := view.Loader{Source: opts.Source, Mark: opts.Mark}
	loader.Mark.Extensions = append(loader.Mark.Extensions, buildExtensions(resolver, recorder, slugByPath, opts.Extensions)...)

	// Phase 1: frontmatter only, so the resolver can be seeded before any
	// body renders (the window view's two-phase API provides).
	pages, err := loader.Scan(ctx)
	if err != nil {
		return nil, err
	}

	entries, pages, err := decodeEntries(ctx, pages, opts.Sections, resolver, reg)
	if err != nil {
		return nil, err
	}

	for _, p := range pages {
		slugByPath[p.Path] = p.Slug
	}

	// Phase 2: render each body individually so the recorder's wikilink
	// outcomes attribute to the right page.
	if err := renderEntries(ctx, &loader, pages, entries, recorder, reg); err != nil {
		return nil, err
	}

	sort.SliceStable(entries, func(i, j int) bool {
		return strings.ToLower(entries[i].Title) < strings.ToLower(entries[j].Title)
	})

	entries, err = applySiteEntries(reg, opts, entries)
	if err != nil {
		return nil, err
	}

	bySlug := make(map[string]*Entry, len(entries))
	for _, e := range entries {
		bySlug[e.Slug] = e
	}

	// Redirects resolve against the final published corpus, so a page a
	// hook suppressed cannot leave a dangling redirect behind.
	redirects, err := collectRedirects(entries, opts.Sections, opts.Redirects, opts.AssetPrefix)
	if err != nil {
		return nil, err
	}

	byFrom := make(map[string]Redirect, len(redirects))
	for _, r := range redirects {
		byFrom[r.From] = r
	}

	invertBacklinks(entries, bySlug)

	// The site-scoped context is only built when a site-scoped hook needs
	// it, keeping the no-hooks build allocation-free.
	var siteCtx hooks.SiteContext

	if reg.HasFilters(hooks.SearchDocument) || reg.HasActions(hooks.BuildAfter) {
		siteCtx = hookSiteContext(opts.Info, opts.Sections, entries)
	}

	tags, tagBySlug := buildTags(entries)
	lexicon := buildLexicon(entries)
	stats := buildStats(entries, tags, now())

	index, err := buildIndex(ctx, opts, entries, reg, siteCtx)
	if err != nil {
		return nil, err
	}

	if reg.HasActions(hooks.BuildAfter) {
		hooks.Perform(reg, hooks.BuildAfter, siteCtx)
	}

	return &Site{
		info:      opts.Info,
		entries:   entries,
		bySlug:    bySlug,
		sections:  opts.Sections,
		tags:      tags,
		tagBySlug: tagBySlug,
		lexicon:   lexicon,
		stats:     stats,
		index:     index,
		redirects: redirects,
		byFrom:    byFrom,
		api:       opts.API,
	}, nil
}

// buildExtensions returns the markdown extensions that resolve wikilinks,
// callouts and relative .md links against the scanned corpus.
func buildExtensions(
	resolver *Resolver,
	recorder *LinkRecorder,
	slugByPath map[string]string,
	extra []goldmark.Extender,
) []goldmark.Extender {
	exts := make([]goldmark.Extender, 0, 3+len(extra))
	exts = append(exts, Wikilinks(resolver, recorder), Callouts(), MDLinkRewrite(slugByPath))

	return append(exts, extra...)
}

// decodeEntries turns scanned pages into entries and seeds the wikilink
// resolver with every title, slug and alias. It runs the frontmatter filter
// (which may replace a page's decoded meta) before the include filter decides
// whether the page publishes, and drops excluded pages from both returned
// slices in lockstep.
func decodeEntries(
	ctx context.Context,
	pages []view.Page,
	sections []Section,
	resolver *Resolver,
	reg *hooks.Registry,
) ([]*Entry, []view.Page, error) {
	entries := make([]*Entry, 0, len(pages))
	kept := make([]view.Page, 0, len(pages))

	for _, p := range pages {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}

		meta, err := decodeFrontmatter(p)
		if err != nil {
			return nil, nil, fmt.Errorf("site: %s: %w", p.Path, err)
		}

		section := sectionFor(p.Slug, sections)
		title := titleFor(meta, p.Slug)

		var pageCtx hooks.PageContext

		if reg.HasFilters(hooks.EntryFrontmatter) || reg.HasFilters(hooks.EntryInclude) {
			pageCtx = hooks.PageContext{Page: hooks.Page{
				Slug:       p.Slug,
				Title:      title,
				Summary:    meta.Summary,
				SourcePath: p.Path,
				Section:    hookSection(section),
				Meta:       hookFrontmatter(meta),
				Flags:      hookFlags(meta),
			}}
		}

		if reg.HasFilters(hooks.EntryFrontmatter) {
			replacement, applyErr := hooks.Apply[hooks.Frontmatter](reg, hooks.EntryFrontmatter, pageCtx.Meta, pageCtx)
			if applyErr != nil {
				return nil, nil, applyErr
			}

			meta = frontmatterFromHook(replacement)
			title = titleFor(meta, p.Slug)
			pageCtx.Meta = replacement
			pageCtx.Title = title
			pageCtx.Summary = meta.Summary
			pageCtx.Flags = hookFlags(meta)
		}

		include := true

		if reg.HasFilters(hooks.EntryInclude) {
			include, err = hooks.Apply[bool](reg, hooks.EntryInclude, true, pageCtx)
			if err != nil {
				return nil, nil, err
			}
		}

		if !include {
			continue
		}

		e := &Entry{
			Slug:       p.Slug,
			Title:      title,
			Summary:    meta.Summary,
			Section:    section,
			Meta:       meta,
			Flags:      flagsFor(meta),
			SourcePath: p.Path,
		}

		entries = append(entries, e)
		kept = append(kept, p)
		resolver.Add(e.Title, e.Slug, meta.Aliases)
	}

	return entries, kept, nil
}

// renderEntries renders each body individually so the recorder's wikilink
// outcomes attribute to the right page, and maps the site hook catalogue onto
// the unified view page stages: markdown.source rewrites the body before
// goldmark parses it, markdown.html / page.toc / page.plaintext filter the
// three independent artifacts, entry.finalized may replace a page's identity,
// and page.rendered observes the finished page.
func renderEntries(
	ctx context.Context,
	loader *view.Loader,
	pages []view.Page,
	entries []*Entry,
	recorder *LinkRecorder,
	reg *hooks.Registry,
) error {
	for i, e := range entries {
		recorder.Reset()
		installPageStageHooks(loader, e, reg, recorder)

		rendered, err := loader.Render(ctx, []view.Page{pages[i]})
		if err != nil {
			return err
		}

		p := rendered[0]

		copyRenderedFields(e, p, recorder)
		e.Infobox = infoboxFields(e.Meta.Infobox, loader)
	}

	return nil
}

// installPageStageHooks maps the site hook catalogue onto the loader's
// per-page transforms and callbacks for one entry.
func installPageStageHooks(
	loader *view.Loader,
	e *Entry,
	reg *hooks.Registry,
	recorder *LinkRecorder,
) {
	installMarkdownSourceTransform(loader, e, reg)
	installMarkdownHTMLTransform(loader, e, reg)
	installTOCTransform(loader, e, reg)
	installPlainTextTransform(loader, e, reg)
	installFinalizeHook(loader, e, reg, recorder)
	installPageRenderedAction(loader, e, reg)
}

// installMarkdownSourceTransform wires markdown.source, which runs inside
// view's render before the shared goldmark builder parses the body (and before
// TOC/plaintext extraction).
func installMarkdownSourceTransform(loader *view.Loader, e *Entry, reg *hooks.Registry) {
	if !reg.HasFilters(hooks.MarkdownSource) {
		loader.BodyTransform = nil
		return
	}

	pageCtx := hookPageContext(e)
	loader.BodyTransform = func(_ view.Page, body []byte) ([]byte, error) {
		out, applyErr := hooks.Apply[string](reg, hooks.MarkdownSource, string(body), pageCtx)
		if applyErr != nil {
			return nil, applyErr
		}

		return []byte(out), nil
	}
}

// installMarkdownHTMLTransform wires markdown.html around the rendered HTML.
func installMarkdownHTMLTransform(loader *view.Loader, e *Entry, reg *hooks.Registry) {
	if !reg.HasFilters(hooks.MarkdownHTML) {
		loader.HTMLTransform = nil
		return
	}

	pageCtx := hookPageContext(e)
	loader.HTMLTransform = func(_ view.Page, html template.HTML) (template.HTML, error) {
		pageCtx.HTML = string(html)

		out, applyErr := hooks.Apply[string](reg, hooks.MarkdownHTML, string(html), pageCtx)
		if applyErr != nil {
			return "", applyErr
		}

		return template.HTML(out), nil //nolint:gosec // G203: hooks are trusted plugin code (decision-6/14), like the markdown pipeline itself
	}
}

// installTOCTransform wires page.toc around the extracted headings.
func installTOCTransform(loader *view.Loader, e *Entry, reg *hooks.Registry) {
	if !reg.HasFilters(hooks.PageTOC) {
		loader.TOCTransform = nil
		return
	}

	pageCtx := hookPageContext(e)
	loader.TOCTransform = func(_ view.Page, headings []view.Heading) ([]view.Heading, error) {
		pageCtx.TOC = hookTOC(tocItems(headings))

		items, applyErr := hooks.Apply[[]hooks.TOCItem](reg, hooks.PageTOC, pageCtx.TOC, pageCtx)
		if applyErr != nil {
			return nil, applyErr
		}

		return headingsFromHook(items), nil
	}
}

// installPlainTextTransform wires page.plaintext around the extracted text.
func installPlainTextTransform(loader *view.Loader, e *Entry, reg *hooks.Registry) {
	if !reg.HasFilters(hooks.PagePlainText) {
		loader.PlainTextTransform = nil
		return
	}

	pageCtx := hookPageContext(e)
	loader.PlainTextTransform = func(_ view.Page, text string) (string, error) {
		pageCtx.PlainText = text

		out, applyErr := hooks.Apply[string](reg, hooks.PagePlainText, text, pageCtx)
		if applyErr != nil {
			return "", applyErr
		}

		return out, nil
	}
}

// installFinalizeHook wires the per-entry finalize callback that copies the
// rendered artifacts, fills word counts, and runs entry.finalized.
func installFinalizeHook(
	loader *view.Loader,
	e *Entry,
	reg *hooks.Registry,
	recorder *LinkRecorder,
) {
	loader.Finalize = func(p view.Page) (view.Page, error) {
		copyRenderedFields(e, p, recorder)
		setWordCounts(e)

		if err := applyFinalized(reg, e); err != nil {
			return view.Page{}, err
		}

		return p, nil
	}
}

// installPageRenderedAction wires the page.rendered action after finalization.
func installPageRenderedAction(loader *view.Loader, e *Entry, reg *hooks.Registry) {
	if !reg.HasActions(hooks.PageRendered) {
		loader.Rendered = nil
		return
	}

	loader.Rendered = func(view.Page) error {
		pageCtx := hookPageContext(e)
		pageCtx.HTML = string(e.HTML)
		pageCtx.PlainText = e.Text
		pageCtx.TOC = hookTOC(e.TOC)

		hooks.Perform(reg, hooks.PageRendered, pageCtx)

		return nil
	}
}

// copyRenderedFields copies the rendered artifacts and link outcomes onto the
// entry.
func copyRenderedFields(e *Entry, p view.Page, recorder *LinkRecorder) {
	e.HTML = p.HTML
	e.Text = p.PlainText
	e.TOC = tocItems(p.TOC)
	e.Outgoing = append([]string(nil), recorder.Outgoing...)
	e.Missing = append([]string(nil), recorder.Missing...)
}

// setWordCounts derives the entry's reading time from its plaintext.
func setWordCounts(e *Entry) {
	e.WordCount = len(strings.Fields(e.Text))

	if e.WordCount > 0 {
		e.ReadMinutes = int(math.Ceil(float64(e.WordCount) / 225))
		if e.ReadMinutes < 1 {
			e.ReadMinutes = 1
		}
	}
}

// applyFinalized runs entry.finalized and copies the replacement identity back
// onto the entry. The slug is not replaceable: it is the page's URL identity
// and the corpus' link/backlink key, so a filter that changes it fails the
// build rather than silently orphaning links.
func applyFinalized(reg *hooks.Registry, e *Entry) error {
	if !reg.HasFilters(hooks.EntryFinalized) {
		return nil
	}

	page, err := hooks.Apply[hooks.Page](reg, hooks.EntryFinalized, hookPage(e), hookPageContext(e))
	if err != nil {
		return err
	}

	if page.Slug != e.Slug {
		return fmt.Errorf("site: entry.finalized changed the page slug %q to %q", e.Slug, page.Slug)
	}

	e.Title = page.Title
	e.Summary = page.Summary
	e.Meta = frontmatterFromHook(page.Meta)
	e.Flags = flagsFromHook(page.Flags)

	return nil
}

// applySiteEntries runs the site.entries filter, which returns the published
// slug order (reorder and omit are allowed). Unknown or duplicate slugs fail
// the build: an ordering hook can drop a page but cannot invent one.
func applySiteEntries(reg *hooks.Registry, opts Options, entries []*Entry) ([]*Entry, error) {
	if !reg.HasFilters(hooks.SiteEntries) {
		return entries, nil
	}

	bySlug := make(map[string]*Entry, len(entries))
	slugs := make([]string, len(entries))

	for i, e := range entries {
		bySlug[e.Slug] = e
		slugs[i] = e.Slug
	}

	order, err := hooks.Apply[[]string](reg, hooks.SiteEntries, slugs, hookSiteContext(opts.Info, opts.Sections, entries))
	if err != nil {
		return nil, err
	}

	published := make([]*Entry, 0, len(order))
	seen := make(map[string]struct{}, len(order))

	for _, slug := range order {
		e := bySlug[slug]
		if e == nil {
			return nil, fmt.Errorf("site: site.entries returned unknown slug %q", slug)
		}

		if _, dup := seen[slug]; dup {
			return nil, fmt.Errorf("site: site.entries returned duplicate slug %q", slug)
		}

		seen[slug] = struct{}{}
		published = append(published, e)
	}

	return published, nil
}

// buildIndex opens the search index (memory driver by default), runs the
// search.document filter for every entry, and adds the resulting documents.
func buildIndex(ctx context.Context, opts Options, entries []*Entry, reg *hooks.Registry, siteCtx hooks.SiteContext) (search.Index, error) {
	opener := opts.Search
	if opener == nil {
		var err error

		opener, err = search.Open(ctx, search.Config{Driver: "memory"})
		if err != nil {
			return nil, fmt.Errorf("site: open default search driver: %w", err)
		}
	}

	index, err := opener.Open(ctx, searchSchema())
	if err != nil {
		return nil, fmt.Errorf("site: open search index: %w", err)
	}

	docs := make([]search.Document, 0, len(entries))

	for _, e := range entries {
		doc := hooks.Document{
			ID: e.Slug,
			Fields: map[string]string{
				"title":   e.Title,
				"aliases": strings.Join(e.Meta.Aliases, " "),
				"tags":    strings.Join(e.Meta.Tags, " "),
				"summary": e.Summary,
				"body":    e.Text,
			},
		}

		if reg.HasFilters(hooks.SearchDocument) {
			doc, err = hooks.Apply[hooks.Document](reg, hooks.SearchDocument, doc, siteCtx)
			if err != nil {
				_ = index.Close()

				return nil, err
			}

			// The document ID is the entry slug Search uses to enrich
			// a hit; changing it would silently drop results.
			if doc.ID != e.Slug {
				_ = index.Close()

				return nil, fmt.Errorf("site: search.document changed the document ID %q to %q", e.Slug, doc.ID)
			}
		}

		docs = append(docs, search.Document{ID: doc.ID, Fields: doc.Fields})
	}

	if len(docs) > 0 {
		if err := index.Add(ctx, docs...); err != nil {
			_ = index.Close()

			return nil, fmt.Errorf("site: index entries: %w", err)
		}
	}

	return index, nil
}

// titleFor prefers the frontmatter title and falls back to a humanized
// slug tail.
func titleFor(meta Frontmatter, slug string) string {
	if meta.Title != "" {
		return meta.Title
	}

	tail := slug
	if i := strings.LastIndexByte(tail, '/'); i >= 0 {
		tail = tail[i+1:]
	}

	return humanize(tail)
}

// sectionFor picks the section whose prefix best matches the slug. A
// section with Prefix "/" is the root fallback: it owns top-level pages
// that no more specific prefix claims.
func sectionFor(slug string, sections []Section) Section {
	var best, root Section

	for _, s := range sections {
		if s.Prefix == "/" {
			root = s

			continue
		}

		if s.Prefix != "" && strings.HasPrefix(slug, s.Prefix) && len(s.Prefix) > len(best.Prefix) {
			best = s
		}
	}

	if best.Prefix == "" {
		return root
	}

	return best
}

// tocItems converts view headings into site TOC items.
func tocItems(headings []view.Heading) []TOCItem {
	if len(headings) == 0 {
		return nil
	}

	out := make([]TOCItem, len(headings))

	for i, h := range headings {
		out[i] = TOCItem{Level: h.Level, ID: h.ID, Text: h.Text}
	}

	return out
}

// headingsFromHook converts a page.toc filter's replacement back into view
// headings for the shared loader stages.
func headingsFromHook(items []hooks.TOCItem) []view.Heading {
	if len(items) == 0 {
		return nil
	}

	out := make([]view.Heading, len(items))

	for i, item := range items {
		out[i] = view.Heading{Level: item.Level, ID: item.ID, Text: item.Text}
	}

	return out
}

// infoboxFields renders the authored infobox rows, resolving wikilinks
// through the same pipeline as bodies.
func infoboxFields(rows []KV, loader *view.Loader) []InfoboxField {
	if len(rows) == 0 {
		return nil
	}

	out := make([]InfoboxField, 0, len(rows))

	for _, kv := range rows {
		html, err := loader.RenderInline(kvString(kv.Value))
		if err != nil {
			html = ""
		}

		out = append(out, InfoboxField{Label: humanize(kv.Key), HTML: html})
	}

	return out
}

// invertBacklinks fills every entry's Backlinks from everyone's Outgoing.
func invertBacklinks(entries []*Entry, bySlug map[string]*Entry) {
	for _, e := range entries {
		for _, out := range e.Outgoing {
			t := bySlug[out]
			if t == nil || t == e {
				continue
			}

			t.Backlinks = append(t.Backlinks, e)
		}
	}

	for _, e := range entries {
		sort.SliceStable(e.Backlinks, func(i, j int) bool {
			return strings.ToLower(e.Backlinks[i].Title) < strings.ToLower(e.Backlinks[j].Title)
		})
	}
}

type tagAgg struct {
	display string
	slug    string
	count   int
}

// buildTags aggregates tags across entries, returning summaries plus the
// entries-per-tag index.
func buildTags(entries []*Entry) ([]TagSummary, map[string][]*Entry) {
	agg := make(map[string]*tagAgg)
	bySlug := make(map[string][]*Entry)

	for _, e := range entries {
		seen := make(map[string]struct{})

		for _, t := range e.Meta.Tags {
			slug := Slugify(t)
			if slug == "" {
				continue
			}

			if _, dup := seen[slug]; dup {
				continue
			}

			seen[slug] = struct{}{}

			if a, ok := agg[slug]; ok {
				a.count++
			} else {
				agg[slug] = &tagAgg{display: t, slug: slug, count: 1}
			}

			bySlug[slug] = append(bySlug[slug], e)
		}
	}

	summaries := make([]TagSummary, 0, len(agg))
	for _, a := range agg {
		summaries = append(summaries, TagSummary{Tag: Tag{Display: a.display, Slug: a.slug}, Count: a.count})
	}

	sort.SliceStable(summaries, func(i, j int) bool { return summaries[i].Display < summaries[j].Display })

	return summaries, bySlug
}

// buildLexicon groups entries by first letter and builds the A-Z nav.
func buildLexicon(entries []*Entry) LexiconIndex {
	groups := make(map[string][]*Entry)

	for _, e := range entries {
		r := []rune(e.Title)

		letter := "#"
		if len(r) > 0 {
			c := strings.ToUpper(string(r[0]))
			if c >= "A" && c <= "Z" {
				letter = c
			}
		}

		groups[letter] = append(groups[letter], e)
	}

	var index LexiconIndex

	for c := 'A'; c <= 'Z'; c++ {
		letter := string(c)

		list := groups[letter]
		index.Nav = append(index.Nav, LetterNav{Letter: letter, Present: len(list) > 0})

		if len(list) > 0 {
			index.Groups = append(index.Groups, LetterGroup{Letter: letter, Entries: list})
		}
	}

	if list := groups["#"]; len(list) > 0 {
		index.Nav = append(index.Nav, LetterNav{Letter: "#", Present: true})
		index.Groups = append(index.Groups, LetterGroup{Letter: "#", Entries: list})
	}

	return index
}

// buildStats computes the corpus-shape summary at build time.
func buildStats(entries []*Entry, tags []TagSummary, now time.Time) Stats {
	var st Stats

	st.Entries = len(entries)
	st.Tags = len(tags)

	owners := make(map[string]int)
	wanted := make(map[string]struct{})

	for _, e := range entries {
		st.CrossLinks += len(e.Outgoing)
		st.DeadLinks += len(e.Missing)

		for _, m := range e.Missing {
			wanted[m] = struct{}{}
		}

		if e.Meta.Owner != "" {
			owners[e.Meta.Owner]++
		}

		switch VerificationFor(e.Meta.VerifiedUntil, now).State {
		case VerificationStateVerified:
			st.Verified++
		case VerificationStateExpired:
			st.Expired++
			st.ExpiredEntries = append(st.ExpiredEntries, ExpiredEntry{
				Slug:       e.Slug,
				SourcePath: e.SourcePath,
				Title:      e.Title,
				ExpiredOn:  e.Meta.VerifiedUntil,
				DaysStale:  daysBetween(e.Meta.VerifiedUntil, now),
			})
		default:
			st.Unverified++
		}
	}

	st.AuthorCount = len(owners)

	for h, c := range owners {
		st.TopOwners = append(st.TopOwners, OwnerCount{Handle: h, Count: c})
	}

	sort.SliceStable(st.TopOwners, func(i, j int) bool {
		if st.TopOwners[i].Count != st.TopOwners[j].Count {
			return st.TopOwners[i].Count > st.TopOwners[j].Count
		}

		return st.TopOwners[i].Handle < st.TopOwners[j].Handle
	})

	if len(st.TopOwners) > 5 {
		st.TopOwners = st.TopOwners[:5]
	}

	for w := range wanted {
		st.WantedTargets = append(st.WantedTargets, w)
	}

	sort.Strings(st.WantedTargets)

	sort.SliceStable(st.ExpiredEntries, func(i, j int) bool {
		return st.ExpiredEntries[i].ExpiredOn.After(st.ExpiredEntries[j].ExpiredOn)
	})

	return st
}

func daysBetween(a, b time.Time) int {
	d := int(b.Sub(a).Hours() / 24)
	if d < 1 {
		d = 1
	}

	return d
}
