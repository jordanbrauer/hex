package site_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/site"
	"github.com/jordanbrauer/hex/site/hooks"
)

// addFilter registers a typed filter, failing the test on a wiring mistake.
func addFilter[V, C any](
	t *testing.T,
	reg *hooks.Registry,
	name string,
	priority int,
	fn func(V, C) (V, error),
) {
	t.Helper()

	if err := hooks.AddFilter(reg, name, priority, fn); err != nil {
		t.Fatalf("AddFilter(%s): %v", name, err)
	}
}

// addAction registers a typed action, failing the test on a wiring mistake.
func addAction[C any](t *testing.T, reg *hooks.Registry, name string, priority int, fn func(C) error) {
	t.Helper()

	if err := hooks.AddAction(reg, name, priority, fn); err != nil {
		t.Fatalf("AddAction(%s): %v", name, err)
	}
}

func TestBuild_markdownHTMLFilterLeavesTOCAndPlainTextAlone(t *testing.T) {
	reg := hooks.New()

	addFilter(t, reg, hooks.MarkdownHTML, hooks.DefaultPriority, func(html string, page hooks.PageContext) (string, error) {
		if page.Slug != "/guides/getting-started" {
			return html, nil
		}

		// The filter sees rendered HTML, not markdown source.
		if !strings.Contains(html, "<h1") {
			t.Errorf("markdown.html filter received unrendered HTML: %.200q", html)
		}

		return html + `<h2 id="injected">Injected</h2>`, nil
	})

	s := buildSite(t, func(o *site.Options) { o.Hooks = reg })

	e := s.Entry("/guides/getting-started")
	if e == nil {
		t.Fatal("getting-started entry missing")
	}

	if !strings.Contains(string(e.HTML), "Injected") {
		t.Fatalf("HTML filter output missing: %.300q", e.HTML)
	}

	// TOC and plaintext derive from the AST before the HTML filter runs, so
	// the injected heading exists in none of them.
	for _, item := range e.TOC {
		if item.Text == "Injected" {
			t.Errorf("markdown.html leaked into the TOC: %+v", e.TOC)
		}
	}

	if strings.Contains(e.Text, "Injected") {
		t.Errorf("markdown.html leaked into plaintext: %.200q", e.Text)
	}

	if !strings.Contains(e.Text, "go install") {
		t.Errorf("plaintext lost its original body: %.200q", e.Text)
	}
}

func TestBuild_markdownSourceFilterRewritesBeforeParsing(t *testing.T) {
	reg := hooks.New()

	addFilter(t, reg, hooks.MarkdownSource, hooks.DefaultPriority, func(source string, page hooks.PageContext) (string, error) {
		if page.Slug != "/guides/getting-started" {
			return source, nil
		}

		if !strings.Contains(source, "Welcome") {
			t.Errorf("markdown.source filter received no source: %.200q", source)
		}

		return strings.ReplaceAll(source, "Welcome", "Howdy"), nil
	})

	s := buildSite(t, func(o *site.Options) { o.Hooks = reg })
	e := s.Entry("/guides/getting-started")

	if !strings.Contains(string(e.HTML), "Howdy") || strings.Contains(string(e.HTML), "Welcome") {
		t.Errorf("HTML not rendered from the filtered source: %.300q", e.HTML)
	}

	if !strings.Contains(e.Text, "Howdy") {
		t.Errorf("plaintext not derived from the filtered source: %.200q", e.Text)
	}
}

func TestBuild_entryIncludeFilterDropsPagesFromTheCorpus(t *testing.T) {
	reg := hooks.New()

	addFilter(t, reg, hooks.EntryInclude, hooks.DefaultPriority, func(include bool, page hooks.PageContext) (bool, error) {
		return include && page.Slug != "/entries/red-link", nil
	})

	s := buildSite(t, func(o *site.Options) { o.Hooks = reg })

	if got, want := len(s.Entries()), 3; got != want {
		t.Errorf("Entries() = %d, want %d after dropping red-link", got, want)
	}

	if s.Entry("/entries/red-link") != nil {
		t.Error("Entry(/entries/red-link) survived the include filter")
	}

	hits, err := s.Search(context.Background(), "Nowhere Land", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}

	for _, h := range hits {
		if h.Slug == "/entries/red-link" {
			t.Errorf("dropped page is still indexed: %+v", hits)
		}
	}
}

func TestBuild_entryFrontmatterFilterRunsBeforeTheIncludeGate(t *testing.T) {
	reg := hooks.New()

	addFilter(t, reg, hooks.EntryFrontmatter, 1, func(meta hooks.Frontmatter, page hooks.PageContext) (hooks.Frontmatter, error) {
		if meta.Extra == nil {
			meta.Extra = map[string]any{}
		}

		if page.Slug == "/entries/stale-notes" {
			meta.Extra["draft"] = true
		}

		if page.Slug == "/entries/connection-account" {
			meta.Summary = "Filtered summary."
		}

		return meta, nil
	})

	// The include filter decides from the flags derived after the
	// frontmatter filter replaced the meta.
	addFilter(t, reg, hooks.EntryInclude, 2, func(include bool, page hooks.PageContext) (bool, error) {
		if page.Slug == "/entries/stale-notes" && page.Meta.Summary != "" && !page.Flags.Draft {
			t.Errorf("include filter did not see the replacement meta: %+v", page.Page)
		}

		return include && !page.Flags.Draft, nil
	})

	s := buildSite(t, func(o *site.Options) { o.Hooks = reg })

	if s.Entry("/entries/stale-notes") != nil {
		t.Error("draft page survived the include filter")
	}

	account := s.Entry("/entries/connection-account")
	if account == nil {
		t.Fatal("connection-account entry missing")
	}

	if account.Meta.Summary != "Filtered summary." {
		t.Errorf("Summary = %q, want the frontmatter filter's replacement", account.Meta.Summary)
	}
}

func TestBuild_pageTOCAndPlainTextFiltersAreIndependentOfHTML(t *testing.T) {
	reg := hooks.New()

	addFilter(t, reg, hooks.PageTOC, hooks.DefaultPriority, func(toc []hooks.TOCItem, _ hooks.PageContext) ([]hooks.TOCItem, error) {
		for i := range toc {
			toc[i].Text = strings.ToUpper(toc[i].Text)
		}

		return toc, nil
	})

	addFilter(t, reg, hooks.PagePlainText, hooks.DefaultPriority, func(text string, _ hooks.PageContext) (string, error) {
		return text + " [hooked]", nil
	})

	s := buildSite(t, func(o *site.Options) { o.Hooks = reg })
	e := s.Entry("/guides/getting-started")

	sawUpper := false

	for _, item := range e.TOC {
		if item.Text == "INSTALL" {
			sawUpper = true
		}
	}

	if !sawUpper {
		t.Errorf("TOC filter did not apply: %+v", e.TOC)
	}

	if !strings.HasSuffix(e.Text, "[hooked]") {
		t.Errorf("plaintext filter did not apply: %.200q", e.Text)
	}

	if strings.Contains(string(e.HTML), "[hooked]") || strings.Contains(string(e.HTML), "INSTALL") {
		t.Errorf("TOC/plaintext filters leaked into HTML: %.300q", e.HTML)
	}
}

func TestBuild_entryFinalizedFilterReplacesIdentity(t *testing.T) {
	reg := hooks.New()

	var renderedDraft bool

	addFilter(t, reg, hooks.EntryFinalized, hooks.DefaultPriority, func(page hooks.Page, _ hooks.PageContext) (hooks.Page, error) {
		if page.Slug == "/entries/red-link" {
			page.Title = "Blue Link"
			page.Summary = "Finalized summary."
			page.Flags.Draft = true
		}

		return page, nil
	})

	// page.rendered observes the finalized flags, not the frontmatter-derived
	// ones.
	addAction(t, reg, hooks.PageRendered, hooks.DefaultPriority, func(page hooks.PageContext) error {
		if page.Slug == "/entries/red-link" {
			renderedDraft = page.Flags.Draft
		}

		return nil
	})

	s := buildSite(t, func(o *site.Options) { o.Hooks = reg })

	e := s.Entry("/entries/red-link")
	if e == nil {
		t.Fatal("red-link entry missing")
	}

	if e.Title != "Blue Link" || e.Summary != "Finalized summary." {
		t.Errorf("finalized identity = %q/%q, want Blue Link/Finalized summary.", e.Title, e.Summary)
	}

	if !e.Flags.Draft {
		t.Error("entry.finalized flags replacement lost")
	}

	if !renderedDraft {
		t.Error("page.rendered did not observe the finalized flags")
	}

	// A finalized title feeds the index, so search finds the new title.
	hits, err := s.Search(context.Background(), "Blue Link", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}

	if len(hits) == 0 || hits[0].Slug != "/entries/red-link" {
		t.Errorf("search on the finalized title = %+v, want red-link", hits)
	}
}

func TestBuild_entryFinalizedCannotChangeTheSlug(t *testing.T) {
	reg := hooks.New()

	addFilter(t, reg, hooks.EntryFinalized, hooks.DefaultPriority, func(page hooks.Page, _ hooks.PageContext) (hooks.Page, error) {
		page.Slug = "/elsewhere"

		return page, nil
	})

	_, err := site.Build(context.Background(), site.Options{
		Source: contentFS(t),
		Info:   site.SiteInfo{Title: "Test Docs"},
		Now:    func() time.Time { return buildNow },
		Hooks:  reg,
	})
	if err == nil || !strings.Contains(err.Error(), "entry.finalized changed the page slug") {
		t.Errorf("Build error = %v, want a slug-change rejection", err)
	}
}

func TestBuild_siteEntriesFilterReordersAndSuppresses(t *testing.T) {
	reg := hooks.New()

	addFilter(t, reg, hooks.SiteEntries, hooks.DefaultPriority, func(slugs []string, siteCtx hooks.SiteContext) ([]string, error) {
		if len(siteCtx.Entries) != len(slugs) {
			t.Errorf("site.entries context has %d summaries, want %d", len(siteCtx.Entries), len(slugs))
		}

		out := make([]string, 0, len(slugs))

		for i := len(slugs) - 1; i >= 0; i-- {
			if slugs[i] == "/entries/red-link" {
				continue
			}

			out = append(out, slugs[i])
		}

		return out, nil
	})

	s := buildSite(t, func(o *site.Options) { o.Hooks = reg })

	got := make([]string, 0, len(s.Entries()))
	for _, e := range s.Entries() {
		got = append(got, e.Slug)
	}

	want := []string{"/entries/stale-notes", "/guides/getting-started", "/entries/connection-account"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("Entries() order = %v, want %v", got, want)
	}

	if s.Entry("/entries/red-link") != nil {
		t.Error("suppressed page is still addressable")
	}

	if s.Stats().Entries != 3 {
		t.Errorf("Stats().Entries = %d, want 3 after suppression", s.Stats().Entries)
	}
}

func TestBuild_siteEntriesFilterRejectsUnknownAndDuplicateSlugs(t *testing.T) {
	cases := map[string]func([]string) []string{
		"unknown slug": func([]string) []string {
			return []string{"/nope"}
		},
		"duplicate slug": func(slugs []string) []string {
			return []string{slugs[0], slugs[0]}
		},
	}

	for name, order := range cases {
		t.Run(name, func(t *testing.T) {
			reg := hooks.New()

			addFilter(t, reg, hooks.SiteEntries, hooks.DefaultPriority, func(slugs []string, _ hooks.SiteContext) ([]string, error) {
				return order(slugs), nil
			})

			_, err := site.Build(context.Background(), site.Options{
				Source: contentFS(t),
				Info:   site.SiteInfo{Title: "Test Docs"},
				Now:    func() time.Time { return buildNow },
				Hooks:  reg,
			})
			if err == nil || !strings.Contains(err.Error(), "site.entries returned") {
				t.Errorf("Build error = %v, want a site.entries rejection", err)
			}
		})
	}
}

func TestBuild_searchDocumentFilterShapesTheIndex(t *testing.T) {
	reg := hooks.New()

	addFilter(t, reg, hooks.SearchDocument, hooks.DefaultPriority, func(doc hooks.Document, siteCtx hooks.SiteContext) (hooks.Document, error) {
		if len(siteCtx.Entries) != 4 {
			t.Errorf("search.document context has %d summaries, want 4", len(siteCtx.Entries))
		}

		doc.Fields["body"] += " zzmarker"

		return doc, nil
	})

	s := buildSite(t, func(o *site.Options) { o.Hooks = reg })

	hits, err := s.Search(context.Background(), "zzmarker", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}

	if len(hits) != 4 {
		t.Errorf("Search(zzmarker) = %d hits, want 4 filtered documents", len(hits))
	}

	// The document filter must not touch the rendered page.
	if strings.Contains(string(s.Entry("/guides/getting-started").HTML), "zzmarker") {
		t.Error("search.document leaked into page HTML")
	}
}

func TestBuild_searchDocumentCannotChangeTheDocumentID(t *testing.T) {
	reg := hooks.New()

	addFilter(t, reg, hooks.SearchDocument, hooks.DefaultPriority, func(doc hooks.Document, _ hooks.SiteContext) (hooks.Document, error) {
		doc.ID = "/rewritten"

		return doc, nil
	})

	_, err := site.Build(context.Background(), site.Options{
		Source: contentFS(t),
		Info:   site.SiteInfo{Title: "Test Docs"},
		Now:    func() time.Time { return buildNow },
		Hooks:  reg,
	})
	if err == nil || !strings.Contains(err.Error(), "search.document changed the document ID") {
		t.Errorf("Build error = %v, want a document-ID rejection", err)
	}
}

func TestBuild_strictFilterFailureFailsTheBuild(t *testing.T) {
	reg := hooks.New()

	addFilter(t, reg, hooks.MarkdownHTML, hooks.DefaultPriority, func(string, hooks.PageContext) (string, error) {
		return "", errors.New("filter boom")
	})

	built, err := site.Build(context.Background(), site.Options{
		Source: contentFS(t),
		Info:   site.SiteInfo{Title: "Test Docs"},
		Now:    func() time.Time { return buildNow },
		Hooks:  reg,
	})
	if built != nil {
		_ = built.Close()
	}

	if err == nil || !strings.Contains(err.Error(), hooks.MarkdownHTML) || !strings.Contains(err.Error(), "filter boom") {
		t.Errorf("Build error = %v, want the markdown.html failure", err)
	}
}

func TestBuild_tolerantActionFailureDoesNotFailTheBuild(t *testing.T) {
	reg := hooks.New()

	var ran []string

	addAction(t, reg, hooks.BuildBefore, hooks.DefaultPriority, func(hooks.SiteContext) error {
		ran = append(ran, "before-fails")

		return errors.New("action boom")
	})

	addAction(t, reg, hooks.BuildAfter, hooks.DefaultPriority, func(ctx hooks.SiteContext) error {
		ran = append(ran, "after")

		if len(ctx.Entries) != 4 {
			t.Errorf("build.after context has %d entries, want 4", len(ctx.Entries))
		}

		return nil
	})

	s := buildSite(t, func(o *site.Options) { o.Hooks = reg })

	if got, want := len(s.Entries()), 4; got != want {
		t.Errorf("Entries() = %d, want %d after a failing action", got, want)
	}

	if strings.Join(ran, ",") != "before-fails,after" {
		t.Errorf("actions run = %v, want the failure then the next action", ran)
	}
}

// registerCountingFilters registers one identity filter per filter hook,
// counting each invocation.
func registerCountingFilters(t *testing.T, reg *hooks.Registry, count func(string)) {
	t.Helper()

	addFilter(t, reg, hooks.EntryInclude, 1, func(include bool, _ hooks.PageContext) (bool, error) {
		count(hooks.EntryInclude)

		return include, nil
	})

	addFilter(t, reg, hooks.EntryFrontmatter, 1, func(meta hooks.Frontmatter, _ hooks.PageContext) (hooks.Frontmatter, error) {
		count(hooks.EntryFrontmatter)

		return meta, nil
	})

	addFilter(t, reg, hooks.MarkdownSource, 1, func(source string, _ hooks.PageContext) (string, error) {
		count(hooks.MarkdownSource)

		return source, nil
	})

	addFilter(t, reg, hooks.MarkdownHTML, 1, func(html string, _ hooks.PageContext) (string, error) {
		count(hooks.MarkdownHTML)

		return html, nil
	})

	addFilter(t, reg, hooks.PageTOC, 1, func(toc []hooks.TOCItem, _ hooks.PageContext) ([]hooks.TOCItem, error) {
		count(hooks.PageTOC)

		return toc, nil
	})

	addFilter(t, reg, hooks.PagePlainText, 1, func(text string, _ hooks.PageContext) (string, error) {
		count(hooks.PagePlainText)

		return text, nil
	})

	addFilter(t, reg, hooks.EntryFinalized, 1, func(page hooks.Page, _ hooks.PageContext) (hooks.Page, error) {
		count(hooks.EntryFinalized)

		return page, nil
	})

	addFilter(t, reg, hooks.SiteEntries, 1, func(slugs []string, _ hooks.SiteContext) ([]string, error) {
		count(hooks.SiteEntries)

		return slugs, nil
	})

	addFilter(t, reg, hooks.SearchDocument, 1, func(doc hooks.Document, _ hooks.SiteContext) (hooks.Document, error) {
		count(hooks.SearchDocument)

		return doc, nil
	})
}

// registerCountingActions registers one action per lifecycle hook, counting
// each invocation and checking the contexts it receives.
func registerCountingActions(t *testing.T, reg *hooks.Registry, count func(string)) {
	t.Helper()

	addAction(t, reg, hooks.BuildBefore, 1, func(ctx hooks.SiteContext) error {
		count(hooks.BuildBefore)

		if len(ctx.Entries) != 0 {
			t.Errorf("build.before context has %d entries, want 0", len(ctx.Entries))
		}

		return nil
	})

	addAction(t, reg, hooks.BuildAfter, 1, func(_ hooks.SiteContext) error {
		count(hooks.BuildAfter)

		return nil
	})

	addAction(t, reg, hooks.PageRendered, 1, func(page hooks.PageContext) error {
		count(hooks.PageRendered)

		if page.HTML == "" || page.PlainText == "" {
			t.Errorf("page.rendered context is missing the finished page: %+v", page.Page)
		}

		return nil
	})

	// Serve-lifecycle actions are provider-owned; a plain site.Build must
	// not fire them.
	addAction(t, reg, hooks.ServeStarted, 1, func(hooks.SiteContext) error {
		t.Error("serve.started fired during site.Build")

		return nil
	})

	addAction(t, reg, hooks.SiteReloaded, 1, func(hooks.SiteContext) error {
		t.Error("site.reloaded fired during site.Build")

		return nil
	})
}

func TestBuild_invokesEveryV1Hook(t *testing.T) {
	reg := hooks.New()
	seen := map[string]int{}

	count := func(name string) { seen[name]++ }

	registerCountingFilters(t, reg, count)
	registerCountingActions(t, reg, count)

	buildSite(t, func(o *site.Options) { o.Hooks = reg })

	want := map[string]int{
		hooks.EntryInclude:     4,
		hooks.EntryFrontmatter: 4,
		hooks.MarkdownSource:   4,
		hooks.MarkdownHTML:     4,
		hooks.PageTOC:          4,
		hooks.PagePlainText:    4,
		hooks.EntryFinalized:   4,
		hooks.SiteEntries:      1,
		hooks.SearchDocument:   4,
		hooks.BuildBefore:      1,
		hooks.BuildAfter:       1,
		hooks.PageRendered:     4,
	}

	for name, n := range want {
		if seen[name] != n {
			t.Errorf("%s ran %d times, want %d", name, seen[name], n)
		}
	}
}

func TestBuild_emptyRegistryLeavesTheCorpusUnchanged(t *testing.T) {
	plain := buildSite(t)
	hooked := buildSite(t, func(o *site.Options) { o.Hooks = hooks.New() })

	plainEntries := plain.Entries()
	hookedEntries := hooked.Entries()

	if len(plainEntries) != len(hookedEntries) {
		t.Fatalf("empty registry changed the entry count: %d vs %d", len(hookedEntries), len(plainEntries))
	}

	for i, want := range plainEntries {
		got := hookedEntries[i]

		if got.Slug != want.Slug || got.Title != want.Title || got.Text != want.Text || string(got.HTML) != string(want.HTML) {
			t.Errorf("empty registry changed entry %d (%s): %+v vs %+v", i, want.Slug, got, want)
		}
	}
}

func TestBuild_hooksRunOnTheUnifiedPageStagesInOrderedSequence(t *testing.T) {
	reg := hooks.New()

	var events []string

	record := func(event string) { events = append(events, event) }

	registerOrderedLifecycleHooks(t, reg, record)
	registerOrderedEntryHooks(t, reg, record)
	registerOrderedPageHooks(t, reg, record)
	registerOrderedSiteHooks(t, reg, record)

	s, err := site.Build(context.Background(), site.Options{
		Source:   sub(t, "order"),
		Sections: []site.Section{{Name: "guides", Prefix: "/guides/", Title: "Guides"}},
		Info:     site.SiteInfo{Title: "Order Docs"},
		Hooks:    reg,
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	t.Cleanup(func() { _ = s.Close() })

	// The resolver is seeded from the frontmatter filter's replacement title
	// and alias before bodies render, so the wikilink resolves.
	assertOrderedHookOutcome(t, s)
	assertOrderedHookSequence(t, events)
}

func registerOrderedLifecycleHooks(t *testing.T, reg *hooks.Registry, record func(string)) {
	t.Helper()

	addAction(t, reg, hooks.BuildBefore, 1, func(ctx hooks.SiteContext) error {
		record(hooks.BuildBefore)
		if len(ctx.Entries) != 0 {
			t.Errorf("build.before context has %d entries, want 0", len(ctx.Entries))
		}

		return nil
	})

	addAction(t, reg, hooks.BuildAfter, 1, func(ctx hooks.SiteContext) error {
		record(hooks.BuildAfter)
		if len(ctx.Entries) != 2 {
			t.Errorf("build.after context has %d entries, want 2", len(ctx.Entries))
		}

		return nil
	})
}

func registerOrderedEntryHooks(t *testing.T, reg *hooks.Registry, record func(string)) {
	t.Helper()

	addFilter(t, reg, hooks.EntryFrontmatter, 1, func(meta hooks.Frontmatter, page hooks.PageContext) (hooks.Frontmatter, error) {
		record(hooks.EntryFrontmatter + ":" + page.Slug)
		if page.Slug == "/guides/target" {
			meta.Title = "Zeta Target"
			meta.Aliases = append(meta.Aliases, "Fresh Alias")
		}

		return meta, nil
	})

	addFilter(t, reg, hooks.EntryInclude, 2, func(include bool, page hooks.PageContext) (bool, error) {
		record(hooks.EntryInclude + ":" + page.Slug)
		if page.Slug == "/guides/target" && page.Title != "Zeta Target" {
			t.Errorf("entry.include did not see the frontmatter replacement: %+v", page.Page)
		}

		return include, nil
	})

	addFilter(t, reg, hooks.EntryFinalized, 1, func(page hooks.Page, _ hooks.PageContext) (hooks.Page, error) {
		record(hooks.EntryFinalized + ":" + page.Slug)
		if page.Slug == "/guides/target" {
			page.Title = "Alpha Target"
		}

		return page, nil
	})
}

func registerOrderedPageHooks(t *testing.T, reg *hooks.Registry, record func(string)) {
	t.Helper()

	addFilter(t, reg, hooks.MarkdownSource, 1, func(source string, page hooks.PageContext) (string, error) {
		record(hooks.MarkdownSource + ":" + page.Slug)

		return source, nil
	})

	addFilter(t, reg, hooks.MarkdownHTML, 1, func(html string, page hooks.PageContext) (string, error) {
		record(hooks.MarkdownHTML + ":" + page.Slug)

		return html, nil
	})

	addFilter(t, reg, hooks.PageTOC, 1, func(items []hooks.TOCItem, page hooks.PageContext) ([]hooks.TOCItem, error) {
		record(hooks.PageTOC + ":" + page.Slug)

		return items, nil
	})

	addFilter(t, reg, hooks.PagePlainText, 1, func(text string, page hooks.PageContext) (string, error) {
		record(hooks.PagePlainText + ":" + page.Slug)

		return text, nil
	})

	addAction(t, reg, hooks.PageRendered, 1, func(page hooks.PageContext) error {
		record(hooks.PageRendered + ":" + page.Slug)

		return nil
	})
}

func registerOrderedSiteHooks(t *testing.T, reg *hooks.Registry, record func(string)) {
	t.Helper()

	addFilter(t, reg, hooks.SiteEntries, 1, func(slugs []string, _ hooks.SiteContext) ([]string, error) {
		record(hooks.SiteEntries)

		return slugs, nil
	})

	addFilter(t, reg, hooks.SearchDocument, 1, func(doc hooks.Document, _ hooks.SiteContext) (hooks.Document, error) {
		record(hooks.SearchDocument + ":" + doc.ID)

		return doc, nil
	})
}

func assertOrderedHookOutcome(t *testing.T, s *site.Site) {
	t.Helper()

	source := s.Entry("/guides/source")
	if source == nil {
		t.Fatal("/guides/source missing")
	}

	if len(source.Outgoing) != 1 || source.Outgoing[0] != "/guides/target" {
		t.Errorf("Outgoing = %v, want [/guides/target] resolved through the filtered alias", source.Outgoing)
	}

	if !strings.Contains(string(source.HTML), `href="/guides/target"`) {
		t.Errorf("source HTML missing resolved wikilink: %.300q", source.HTML)
	}

	target := s.Entry("/guides/target")
	if target == nil || target.Title != "Alpha Target" {
		t.Fatalf("target = %+v, want finalized title Alpha Target", target)
	}
}

func assertOrderedHookSequence(t *testing.T, events []string) {
	t.Helper()

	want := []string{
		hooks.BuildBefore,
		hooks.EntryFrontmatter + ":/guides/source",
		hooks.EntryInclude + ":/guides/source",
		hooks.EntryFrontmatter + ":/guides/target",
		hooks.EntryInclude + ":/guides/target",
		hooks.MarkdownSource + ":/guides/source",
		hooks.MarkdownHTML + ":/guides/source",
		hooks.PageTOC + ":/guides/source",
		hooks.PagePlainText + ":/guides/source",
		hooks.EntryFinalized + ":/guides/source",
		hooks.PageRendered + ":/guides/source",
		hooks.MarkdownSource + ":/guides/target",
		hooks.MarkdownHTML + ":/guides/target",
		hooks.PageTOC + ":/guides/target",
		hooks.PagePlainText + ":/guides/target",
		hooks.EntryFinalized + ":/guides/target",
		hooks.PageRendered + ":/guides/target",
		hooks.SiteEntries,
		hooks.SearchDocument + ":/guides/target",
		hooks.SearchDocument + ":/guides/source",
		hooks.BuildAfter,
	}

	if strings.Join(events, ",") != strings.Join(want, ",") {
		t.Errorf("hook sequence =\n%s\nwant\n%s", strings.Join(events, "\n"), strings.Join(want, "\n"))
	}
}
