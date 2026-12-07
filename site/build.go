package site

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/yuin/goldmark"

	"github.com/jordanbrauer/hex/content"
	"github.com/jordanbrauer/hex/search"

	// Default search driver for sites that do not inject one.
	_ "github.com/jordanbrauer/hex/search/memory"
)

// Build scans the source, renders every document, and assembles the
// indexes. It is two-phase — all frontmatter is scanned and the wikilink
// resolver seeded before any body renders — so cross-document
// [[wikilinks]] resolve correctly.
//
// The returned Site owns the search index it opened; call Close when done.
func Build(ctx context.Context, opts Options) (*Site, error) {
	if opts.Source == nil {
		return nil, errors.New("site: Options.Source is required")
	}

	now := time.Now
	if opts.Now != nil {
		now = opts.Now
	}

	resolver := NewResolver()
	recorder := &LinkRecorder{}

	// Relative .md links resolve against the scanned corpus; the map is
	// passed to the extension before Scan (which builds the pipeline) and
	// populated after it (the transformer reads it at render time).
	slugByPath := map[string]string{}

	loader := content.Loader{Source: opts.Source, Mark: opts.Mark}
	loader.Mark.Extensions = append(loader.Mark.Extensions, buildExtensions(resolver, recorder, slugByPath, opts.Extensions)...)

	// Phase 1: frontmatter only, so the resolver can be seeded before any
	// body renders (the window content's two-phase API provides).
	pages, err := loader.Scan(ctx)
	if err != nil {
		return nil, err
	}

	for _, p := range pages {
		slugByPath[p.Path] = p.Slug
	}

	entries, err := decodeEntries(pages, opts.Sections, resolver)
	if err != nil {
		return nil, err
	}

	// Phase 2: render each body individually so the recorder's wikilink
	// outcomes attribute to the right page.
	if err := renderEntries(ctx, &loader, pages, entries, recorder); err != nil {
		return nil, err
	}

	bySlug := make(map[string]*Entry, len(entries))
	for _, e := range entries {
		bySlug[e.Slug] = e
	}

	invertBacklinks(entries, bySlug)

	sort.SliceStable(entries, func(i, j int) bool {
		return strings.ToLower(entries[i].Title) < strings.ToLower(entries[j].Title)
	})

	tags, tagBySlug := buildTags(entries)
	lexicon := buildLexicon(entries)
	stats := buildStats(entries, tags, now())

	index, err := buildIndex(ctx, opts, entries)
	if err != nil {
		return nil, err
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
// resolver with every title, slug and alias.
func decodeEntries(pages []content.Page, sections []Section, resolver *Resolver) ([]*Entry, error) {
	entries := make([]*Entry, len(pages))

	for i, p := range pages {
		meta, err := decodeFrontmatter(p)
		if err != nil {
			return nil, fmt.Errorf("site: %s: %w", p.Path, err)
		}

		e := &Entry{
			Slug:       p.Slug,
			Title:      titleFor(meta, p.Slug),
			Summary:    meta.Summary,
			Section:    sectionFor(p.Slug, sections),
			Meta:       meta,
			SourcePath: p.Path,
		}

		entries[i] = e
		resolver.Add(e.Title, e.Slug, meta.Aliases)
	}

	return entries, nil
}

// renderEntries renders each body individually so the recorder's wikilink
// outcomes attribute to the right page, and fills the derived per-entry
// fields (text, TOC, word count, read time, infobox).
func renderEntries(
	ctx context.Context,
	loader *content.Loader,
	pages []content.Page,
	entries []*Entry,
	recorder *LinkRecorder,
) error {
	for i, e := range entries {
		recorder.Reset()

		rendered, err := loader.Render(ctx, []content.Page{pages[i]})
		if err != nil {
			return err
		}

		p := rendered[0]

		e.HTML = p.HTML
		e.Text = p.PlainText
		e.TOC = tocItems(p.TOC)
		e.Outgoing = append([]string(nil), recorder.Outgoing...)
		e.Missing = append([]string(nil), recorder.Missing...)
		e.WordCount = len(strings.Fields(p.PlainText))

		if e.WordCount > 0 {
			e.ReadMinutes = int(math.Ceil(float64(e.WordCount) / 225))
			if e.ReadMinutes < 1 {
				e.ReadMinutes = 1
			}
		}

		e.Infobox = infoboxFields(e.Meta.Infobox, loader)
	}

	return nil
}

// buildIndex opens the search index (memory driver by default) and adds
// every entry.
func buildIndex(ctx context.Context, opts Options, entries []*Entry) (search.Index, error) {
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
		docs = append(docs, search.Document{
			ID: e.Slug,
			Fields: map[string]string{
				"title":   e.Title,
				"aliases": strings.Join(e.Meta.Aliases, " "),
				"tags":    strings.Join(e.Meta.Tags, " "),
				"summary": e.Summary,
				"body":    e.Text,
			},
		})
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

// tocItems converts content headings into site TOC items.
func tocItems(headings []content.Heading) []TOCItem {
	if len(headings) == 0 {
		return nil
	}

	out := make([]TOCItem, len(headings))

	for i, h := range headings {
		out[i] = TOCItem{Level: h.Level, ID: h.ID, Text: h.Text}
	}

	return out
}

// infoboxFields renders the authored infobox rows, resolving wikilinks
// through the same pipeline as bodies.
func infoboxFields(rows []KV, loader *content.Loader) []InfoboxField {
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
