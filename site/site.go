package site

import (
	"context"
	"time"

	"github.com/jordanbrauer/hex/search"
)

// Site is an immutable, in-memory site. Query methods never expose internal
// state; slices are copied on the way out. Safe to read concurrently.
type Site struct {
	info      SiteInfo
	entries   []*Entry
	bySlug    map[string]*Entry
	sections  []Section
	tags      []TagSummary
	tagBySlug map[string][]*Entry
	lexicon   LexiconIndex
	stats     Stats
	index     search.Index
	redirects []Redirect
	byFrom    map[string]Redirect
	api       API
}

// Info returns the site's branding/meta.
func (s *Site) Info() SiteInfo { return s.info }

// API returns the optional API docs configuration (a copy; the local spec
// bytes are read-only). The zero value means no API page is configured.
func (s *Site) API() API {
	out := s.api
	out.Spec = append([]byte(nil), s.api.Spec...)

	return out
}

// Entry returns the entry at slug, or nil.
func (s *Site) Entry(slug string) *Entry { return s.bySlug[slug] }

// Entries returns every entry, sorted by title (a copy).
func (s *Site) Entries() []*Entry {
	out := make([]*Entry, len(s.entries))
	copy(out, s.entries)

	return out
}

// Sections returns the configured sections (a copy).
func (s *Site) Sections() []Section {
	out := make([]Section, len(s.sections))
	copy(out, s.sections)

	return out
}

// Section returns the configured section with the given name.
func (s *Site) Section(name string) (Section, bool) {
	for _, sec := range s.sections {
		if sec.Name == name {
			return sec, true
		}
	}

	return Section{}, false
}

// EntriesInSection returns entries whose Section.Name matches, in title
// order.
func (s *Site) EntriesInSection(name string) []*Entry {
	out := []*Entry{}

	for _, e := range s.entries {
		if e.Section.Name == name {
			out = append(out, e)
		}
	}

	return out
}

// Tags returns every tag with its entry count (a copy).
func (s *Site) Tags() []TagSummary {
	out := make([]TagSummary, len(s.tags))
	copy(out, s.tags)

	return out
}

// TagEntries returns entries carrying the tag (display or slug form).
func (s *Site) TagEntries(tag string) []*Entry {
	list := s.tagBySlug[Slugify(tag)]

	out := make([]*Entry, len(list))
	copy(out, list)

	return out
}

// Redirects returns every configured redirect, sorted by source path (a copy).
func (s *Site) Redirects() []Redirect {
	out := make([]Redirect, len(s.redirects))
	copy(out, s.redirects)

	return out
}

// Redirect resolves a retired URL to the live page it points at. The source is
// normalized first (see NormalizeRedirectPath), so a trailing slash or a
// missing leading slash still matches; ok is false for every other route.
func (s *Site) Redirect(from string) (Redirect, bool) {
	r, ok := s.byFrom[NormalizeRedirectPath(from)]

	return r, ok
}

// Lexicon returns the A-Z index.
func (s *Site) Lexicon() LexiconIndex { return s.lexicon }

// Stats returns the corpus-shape summary.
func (s *Site) Stats() Stats { return s.stats }

// Search runs a fulltext query against the site's index, enriching hits
// with their entries' display data. Terms combine with ModeAny semantics.
// Limit <= 0 uses the driver default.
func (s *Site) Search(ctx context.Context, query string, limit int) ([]Hit, error) {
	res, err := s.index.Search(ctx, search.Query{Text: query, Mode: searchMode, Limit: limit})
	if err != nil {
		return nil, err
	}

	hits := make([]Hit, 0, len(res.Hits))

	for _, h := range res.Hits {
		e := s.bySlug[h.ID]
		if e == nil {
			continue
		}

		tags := make([]string, len(e.Meta.Tags))
		copy(tags, e.Meta.Tags)

		hits = append(hits, Hit{
			Slug:    e.Slug,
			Title:   e.Title,
			Summary: e.Summary,
			Tags:    tags,
			Snippet: h.Snippet,
			Score:   h.Score,
		})
	}

	return hits, nil
}

// Close releases the search index the site opened. The Site is unusable
// afterwards.
func (s *Site) Close() error {
	if s.index == nil {
		return nil
	}

	err := s.index.Close()
	s.index = nil

	return err
}

// FreshnessBar renders the stats' freshness meter at the given width.
func (s *Site) FreshnessBar(width int) FreshnessBar {
	return s.stats.MakeFreshnessBar(width)
}

// EntryVerification resolves an entry's verification state at time now.
func (s *Site) EntryVerification(e *Entry, now time.Time) Verification {
	return VerificationFor(e.Meta.VerifiedUntil, now)
}
