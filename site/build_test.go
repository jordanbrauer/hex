package site_test

import (
	"context"
	"embed"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/site"
)

//go:embed testdata
var testdataFS embed.FS

// buildNow is the injected clock for freshness stats in tests.
var buildNow = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

func contentFS(t *testing.T) fs.FS {
	t.Helper()

	s, err := fs.Sub(testdataFS, "testdata/content")
	if err != nil {
		t.Fatalf("sub testdata/content: %v", err)
	}

	return s
}

// buildSite builds the fixture corpus with the standard sections.
func buildSite(t *testing.T, tweak ...func(*site.Options)) *site.Site {
	t.Helper()

	opts := site.Options{
		Source: contentFS(t),
		Sections: []site.Section{
			{Name: "guides", Prefix: "/guides/", Title: "Guides"},
			{Name: "entries", Prefix: "/entries/", Title: "Entries"},
		},
		Info: site.SiteInfo{Title: "Test Docs"},
		Now:  func() time.Time { return buildNow },
	}

	for _, fn := range tweak {
		fn(&opts)
	}

	s, err := site.Build(context.Background(), opts)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	t.Cleanup(func() { _ = s.Close() })

	return s
}

func TestBuild_entriesCarryTitlesSectionsAndBodies(t *testing.T) {
	s := buildSite(t)

	if got, want := len(s.Entries()), 4; got != want {
		t.Fatalf("Entries() = %d, want %d", got, want)
	}

	// Entries are title-sorted: Connection Account, Getting Started, Red
	// Link, Stale Notes.
	titles := make([]string, 0, 4)
	for _, e := range s.Entries() {
		titles = append(titles, e.Title)
	}

	if strings.Join(titles, "|") != "Connection Account|Getting Started|Red Link|Stale Notes" {
		t.Errorf("titles = %v, want title-sorted", titles)
	}

	e := s.Entry("/guides/getting-started")
	if e == nil {
		t.Fatal("Entry(/guides/getting-started) = nil")
	}

	if e.Section.Name != "guides" {
		t.Errorf("Section = %q, want guides", e.Section.Name)
	}

	if !strings.Contains(string(e.HTML), "<strong>") && !strings.Contains(string(e.HTML), "<code>go install</code>") {
		t.Errorf("HTML not rendered: %.200q", e.HTML)
	}

	if e.WordCount == 0 || e.ReadMinutes < 1 {
		t.Errorf("WordCount/ReadMinutes not computed: %d/%d", e.WordCount, e.ReadMinutes)
	}

	if len(e.TOC) == 0 {
		t.Error("TOC not populated")
	}
}

func TestBuild_wikilinksResolveIntoOutgoingAndBacklinks(t *testing.T) {
	s := buildSite(t)

	gs := s.Entry("/guides/getting-started")
	ca := s.Entry("/entries/connection-account")

	if len(gs.Outgoing) != 1 || gs.Outgoing[0] != "/entries/connection-account" {
		t.Errorf("Getting Started Outgoing = %v, want [connection-account]", gs.Outgoing)
	}

	// Both Getting Started and Red Link link to connection-account /
	// getting-started respectively; check inversion.
	if len(ca.Backlinks) != 2 {
		t.Errorf("Connection Account Backlinks = %d, want 2 (getting-started + red-link via alias)", len(ca.Backlinks))
	}

	if len(gs.Backlinks) != 2 {
		t.Errorf("Getting Started Backlinks = %d, want 2 (connection-account + red-link)", len(gs.Backlinks))
	}

	// Red links surface on the entry and in stats.
	rl := s.Entry("/entries/red-link")
	if len(rl.Missing) != 1 || rl.Missing[0] != "Nowhere Land" {
		t.Errorf("Red Link Missing = %v, want [Nowhere Land]", rl.Missing)
	}

	// The [[Account]] alias resolves to connection-account.
	if len(rl.Outgoing) != 2 {
		t.Errorf("Red Link Outgoing = %v, want 2 resolved links (alias included)", rl.Outgoing)
	}

	st := s.Stats()
	if st.DeadLinks != 1 || len(st.WantedTargets) != 1 || st.WantedTargets[0] != "Nowhere Land" {
		t.Errorf("stats dead links = %d, wanted = %v; want 1 / [Nowhere Land]", st.DeadLinks, st.WantedTargets)
	}
}

func TestBuild_tagsAggregateAndIndex(t *testing.T) {
	s := buildSite(t)

	tags := s.Tags()
	if len(tags) != 3 {
		t.Fatalf("Tags() = %v, want 3 distinct tags", tags)
	}

	byDisplay := map[string]site.TagSummary{}
	for _, tg := range tags {
		byDisplay[tg.Display] = tg
	}

	if got := byDisplay["setup"].Count; got != 2 {
		t.Errorf("setup count = %d, want 2", got)
	}

	entries := s.TagEntries("internal-platform")
	if len(entries) != 2 {
		t.Errorf("TagEntries(internal-platform) = %d, want 2", len(entries))
	}

	// Slug form works too.
	if got := len(s.TagEntries("Internal Platform")); got != 2 {
		t.Errorf("TagEntries(display form) = %d, want 2", got)
	}
}

func TestBuild_lexiconGroupsByFirstLetter(t *testing.T) {
	s := buildSite(t)

	lex := s.Lexicon()

	if len(lex.Nav) != 26 {
		t.Errorf("Nav = %d letters, want 26", len(lex.Nav))
	}

	letters := map[string]bool{}
	for _, g := range lex.Groups {
		letters[g.Letter] = true
	}

	for _, want := range []string{"C", "G", "R", "S"} {
		if !letters[want] {
			t.Errorf("Lexicon missing group %q", want)
		}
	}
}

func TestBuild_statsComputeFreshness(t *testing.T) {
	s := buildSite(t)

	st := s.Stats()

	if st.Entries != 4 {
		t.Errorf("Entries = %d, want 4", st.Entries)
	}

	// getting-started verified (2030) > now(2026); stale-notes expired
	// (2020); the other two unverified.
	if st.Verified != 1 || st.Expired != 1 || st.Unverified != 2 {
		t.Errorf("verified/expired/unverified = %d/%d/%d, want 1/1/2", st.Verified, st.Expired, st.Unverified)
	}

	if len(st.ExpiredEntries) != 1 || st.ExpiredEntries[0].Slug != "/entries/stale-notes" {
		t.Errorf("ExpiredEntries = %v, want [stale-notes]", st.ExpiredEntries)
	}

	if st.AuthorCount != 2 {
		t.Errorf("AuthorCount = %d, want 2", st.AuthorCount)
	}

	bar := s.FreshnessBar(12)
	if len([]rune(bar.Verified+bar.Expired+bar.Unverified)) != 12 {
		t.Errorf("freshness bar width = %d, want 12", len([]rune(bar.Verified+bar.Expired+bar.Unverified)))
	}
}

func TestBuild_infoboxRendersWikilinksInline(t *testing.T) {
	s := buildSite(t)

	gs := s.Entry("/guides/getting-started")
	if len(gs.Infobox) != 1 {
		t.Fatalf("Infobox = %v, want 1 row", gs.Infobox)
	}

	row := gs.Infobox[0]
	if row.Label != "Related" {
		t.Errorf("Label = %q, want Related", row.Label)
	}

	if !strings.Contains(string(row.HTML), `href="/entries/connection-account"`) {
		t.Errorf("Infobox HTML = %q, want the resolved wikilink", row.HTML)
	}
}

func TestSite_searchEnrichesHitsAndMatchesBody(t *testing.T) {
	s := buildSite(t)
	ctx := context.Background()

	hits, err := s.Search(ctx, "internal platform", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}

	if len(hits) == 0 {
		t.Fatal("Search(internal platform) = no hits")
	}

	found := false

	for _, h := range hits {
		if h.Slug == "/entries/stale-notes" {
			found = true

			if h.Title != "Stale Notes" || len(h.Tags) == 0 {
				t.Errorf("hit not enriched: %+v", h)
			}
		}
	}

	if !found {
		t.Errorf("Search hits = %+v, want stale-notes (tag match)", hits)
	}

	// Body-text match.
	hits, err = s.Search(ctx, "services", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}

	if len(hits) == 0 || hits[0].Slug != "/entries/connection-account" {
		t.Errorf("Search(services) = %+v, want connection-account first", hits)
	}
}

func TestSite_entryLookupsAndSections(t *testing.T) {
	s := buildSite(t)

	if s.Info().Title != "Test Docs" {
		t.Errorf("Info().Title = %q", s.Info().Title)
	}

	if _, ok := s.Section("guides"); !ok {
		t.Error("Section(guides) missing")
	}

	if got := len(s.EntriesInSection("guides")); got != 1 {
		t.Errorf("EntriesInSection(guides) = %d, want 1", got)
	}

	if s.Entry("/nope") != nil {
		t.Error("Entry(unknown) != nil")
	}
}

func TestBuild_requiresSource(t *testing.T) {
	if _, err := site.Build(context.Background(), site.Options{}); err == nil ||
		!strings.Contains(err.Error(), "Source is required") {
		t.Fatalf("Build without Source = %v, want Source-required error", err)
	}
}

func TestSite_closeIsIdempotent(t *testing.T) {
	s, err := site.Build(context.Background(), site.Options{Source: contentFS(t)})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if err := s.Close(); err != nil {
		t.Errorf("second Close = %v, want nil", err)
	}
}

func TestBuild_rootFallbackSectionOwnsTopLevelPages(t *testing.T) {
	s, err := site.Build(context.Background(), site.Options{
		Source: sub(t, "links"),
		Sections: []site.Section{
			{Name: "guides", Prefix: "/guides/", Title: "Guides"},
			{Name: "reference", Prefix: "/", Title: "Reference"},
		},
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	defer func() { _ = s.Close() }()

	// Prefixed pages keep their specific section…
	if e := s.Entry("/guides/linking"); e.Section.Name != "guides" {
		t.Errorf("guides/linking section = %q, want guides", e.Section.Name)
	}

	// …while pages no prefix claims fall back to the root section.
	fallback := s.EntriesInSection("reference")
	if len(fallback) != 1 || fallback[0].Slug != "/entries/entry" {
		t.Errorf("reference fallback = %v, want [/entries/entry]", fallback)
	}
}

func TestBuild_strictFrontmatterErrorsNameTheSourceFile(t *testing.T) {
	for _, dir := range []string{"unterminated", "invalid-yaml", "non-mapping"} {
		t.Run(dir, func(t *testing.T) {
			_, err := site.Build(context.Background(), site.Options{
				Source: sub(t, "bad-frontmatter/"+dir),
				Info:   site.SiteInfo{Title: "Broken Docs"},
			})
			if err == nil {
				t.Fatal("Build = nil error, want a strict frontmatter error")
			}

			if !strings.Contains(err.Error(), "broken.md") {
				t.Errorf("Build error = %v, want it to name broken.md", err)
			}
		})
	}
}
