package site_test

import (
	"context"
	"io/fs"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/site"
	"github.com/jordanbrauer/hex/site/hooks"
)

// redirectFS returns one redirect fixture tree from testdata/redirects.
func redirectFS(t *testing.T, name string) fs.FS {
	t.Helper()

	sub, err := fs.Sub(testdataFS, "testdata/redirects/"+name)
	if err != nil {
		t.Fatalf("sub testdata/redirects/%s: %v", name, err)
	}

	return sub
}

// buildRedirects builds a redirect fixture with the standard sections.
func buildRedirects(t *testing.T, name string, tweak ...func(*site.Options)) *site.Site {
	t.Helper()

	opts := site.Options{
		Source: redirectFS(t, name),
		Sections: []site.Section{
			{Name: "guides", Prefix: "/guides/", Title: "Guides"},
			{Name: "entries", Prefix: "/entries/", Title: "Entries"},
		},
		Info: site.SiteInfo{Title: "Redirect Docs"},
	}

	for _, fn := range tweak {
		fn(&opts)
	}

	built, err := site.Build(context.Background(), opts)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	t.Cleanup(func() { _ = built.Close() })

	return built
}

func TestBuild_redirectsAreNormalizedAndResolveTargetsToCanonicalRoutes(t *testing.T) {
	built := buildRedirects(t, "valid", func(opts *site.Options) {
		// A programmatic redirect may target a section landing page, which
		// no per-entry declaration can express.
		opts.Redirects = []site.Redirect{{From: "/legacy/", To: "/guides/"}}
	})

	want := []site.Redirect{
		{From: "/guides/legacy-install", To: "/guides/install"},
		{From: "/install", To: "/guides/install"},
		{From: "/install/quickstart", To: "/guides/install"},
		{From: "/legacy", To: "/guides/"},
	}

	got := built.Redirects()
	if len(got) != len(want) {
		t.Fatalf("Redirects() = %+v, want %+v", got, want)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Redirects()[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestSite_redirectLookupNormalizesTheRequestedRoute(t *testing.T) {
	built := buildRedirects(t, "valid")

	cases := []struct {
		from string
		ok   bool
	}{
		{"/install", true},
		{"/install/", true},
		{"install", true},
		{"  /install/quickstart  ", true},
		{"/INSTALL", false},
		{"/nope", false},
	}

	for _, tc := range cases {
		redirect, ok := built.Redirect(tc.from)
		if ok != tc.ok {
			t.Errorf("Redirect(%q) ok = %t, want %t", tc.from, ok, tc.ok)
			continue
		}

		if ok && redirect.To != "/guides/install" {
			t.Errorf("Redirect(%q).To = %q, want /guides/install", tc.from, redirect.To)
		}
	}
}

func TestBuild_redirectsStayOutOfContentCollections(t *testing.T) {
	built := buildRedirects(t, "valid")

	if got := len(built.Entries()); got != 3 {
		t.Fatalf("Entries() = %d, want 3 content entries only", got)
	}

	if built.Entry("/install") != nil {
		t.Error("Entry(/install) is a redirect, not a page")
	}

	if tags := built.Tags(); len(tags) != 1 || tags[0].Slug != "guides" {
		t.Errorf("Tags() = %+v, want just the content tag", tags)
	}

	inLexicon := 0

	for _, group := range built.Lexicon().Groups {
		inLexicon += len(group.Entries)
	}

	if inLexicon != 3 {
		t.Errorf("lexicon lists %d entries, want 3", inLexicon)
	}
}

func TestBuild_redirectsStayOutOfStats(t *testing.T) {
	built := buildRedirects(t, "valid")

	stats := built.Stats()
	if stats.Entries != 3 {
		t.Errorf("Stats.Entries = %d, want 3", stats.Entries)
	}

	// The redirect source is a URL, so [[/install]] stays a red link and
	// lands in the wanted targets — never a resolved edge.
	if stats.DeadLinks != 1 || len(stats.WantedTargets) != 1 || stats.WantedTargets[0] != "/install" {
		t.Errorf("Stats dead links = %d %v, want 1 [/install]", stats.DeadLinks, stats.WantedTargets)
	}
}

func TestBuild_redirectsStayOutOfSearch(t *testing.T) {
	built := buildRedirects(t, "valid")

	hits, err := built.Search(context.Background(), "install", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}

	if len(hits) == 0 {
		t.Fatal("Search(install) returned no content hits")
	}

	for _, hit := range hits {
		if hit.Slug == "/install" || hit.Slug == "/install/quickstart" {
			t.Errorf("Search(install) surfaced redirect source %q", hit.Slug)
		}
	}
}

func TestBuild_redirectsStayOutOfTheGraph(t *testing.T) {
	built := buildRedirects(t, "valid")

	graph := built.Graph()

	for _, node := range graph.Nodes {
		if _, isRedirect := built.Redirect(node.Slug); isRedirect {
			t.Errorf("graph contains redirect source node %q", node.Slug)
		}
	}

	if len(graph.Nodes) != 3 {
		t.Errorf("graph nodes = %d, want 3", len(graph.Nodes))
	}

	if len(graph.Links) != 2 {
		t.Fatalf("graph links = %+v, want the two resolved wikilinks", graph.Links)
	}

	for _, link := range graph.Links {
		if built.Entry(link.Source) == nil || built.Entry(link.Target) == nil {
			t.Errorf("graph link %+v is not an entry-to-entry edge", link)
		}
	}
}

func TestBuild_redirectSourcesDoNotResolveWikilinks(t *testing.T) {
	built := buildRedirects(t, "valid")

	start := built.Entry("/guides/getting-started")
	if start == nil {
		t.Fatal("Entry(/guides/getting-started) = nil")
	}

	if len(start.Outgoing) != 1 || start.Outgoing[0] != "/guides/install" {
		t.Errorf("Outgoing = %v, want the alias/title resolution only", start.Outgoing)
	}

	if len(start.Missing) != 1 || start.Missing[0] != "/install" {
		t.Errorf("Missing = %v, want the redirect source left unresolved", start.Missing)
	}

	if !strings.Contains(string(start.HTML), "wikilink--missing") {
		t.Errorf("redirect source rendered as a link: %.300q", start.HTML)
	}
}

func TestBuild_hookDeclaredRedirectsAreCollectedAndValidated(t *testing.T) {
	reg := hooks.New()

	// entry.finalized may replace a page's meta; a redirect it adds is
	// validated like any other declaration, and the authored ones survive the
	// round-trip.
	err := hooks.AddFilter(reg, hooks.EntryFinalized, 0, func(page hooks.Page, _ hooks.PageContext) (hooks.Page, error) {
		if page.Slug == "/guides/install" {
			page.Meta.RedirectFrom = append(page.Meta.RedirectFrom, "/legacy/")
		}

		return page, nil
	})
	if err != nil {
		t.Fatalf("AddFilter: %v", err)
	}

	built := buildRedirects(t, "valid", func(opts *site.Options) {
		opts.Hooks = reg
	})

	if got := len(built.Redirects()); got != 4 {
		t.Fatalf("Redirects() = %d after an entry.finalized round-trip, want 4", got)
	}

	redirect, ok := built.Redirect("/legacy")
	if !ok || redirect.To != "/guides/install" {
		t.Errorf("Redirect(/legacy) = %+v, %t, want the hook-added redirect", redirect, ok)
	}
}

func TestBuild_omittedEntriesDropTheirRedirects(t *testing.T) {
	reg := hooks.New()

	err := hooks.AddFilter(reg, hooks.EntryInclude, 0, func(include bool, page hooks.PageContext) (bool, error) {
		return page.Slug != "/guides/install", nil
	})
	if err != nil {
		t.Fatalf("AddFilter: %v", err)
	}

	built := buildRedirects(t, "valid", func(opts *site.Options) {
		opts.Hooks = reg
	})

	if got := len(built.Redirects()); got != 0 {
		t.Errorf("Redirects() = %d for an unpublished page, want 0", got)
	}
}

func TestBuild_redirectDeclarationsAreValidated(t *testing.T) {
	cases := []struct {
		name string
		want string
	}{
		{"duplicate", "already declared"},
		{"collision-entry", "is the slug of"},
		{"collision-section", "section landing"},
		{"reserved", "collides with the search page"},
		{"self", "self-redirect"},
		{"extension", "extensionless"},
		{"empty", "empty source"},
		{"root", "site root"},
		{"query", "no query or fragment"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := site.Build(context.Background(), site.Options{
				Source:   redirectFS(t, tc.name),
				Sections: []site.Section{{Name: "guides", Prefix: "/guides/", Title: "Guides"}},
			})
			if err == nil {
				t.Fatalf("Build(%s) accepted an invalid redirect", tc.name)
			}

			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Build(%s) error = %q, want %q", tc.name, err, tc.want)
			}

			if !strings.Contains(err.Error(), "guides/") {
				t.Errorf("Build(%s) error does not name the declaring file: %q", tc.name, err)
			}
		})
	}
}

func TestBuild_redirectValidationUsesTheConfiguredAssetPrefix(t *testing.T) {
	cases := []struct {
		name    string
		prefix  string
		from    string
		wantErr string
	}{
		{
			name:    "default prefix reserves the asset tree",
			from:    "/assets/legacy",
			wantErr: "collides with the asset tree",
		},
		{
			name: "default prefix leaves another prefix free",
			from: "/static/legacy",
		},
		{
			name:    "custom prefix reserves its route tree",
			prefix:  "/static/",
			from:    "/static/legacy",
			wantErr: "collides with the asset tree",
		},
		{
			name:    "custom prefix reserves its bare route",
			prefix:  "/static/",
			from:    "/static",
			wantErr: "collides with the asset tree",
		},
		{
			name:    "custom prefix is normalized",
			prefix:  "static",
			from:    "/static/legacy",
			wantErr: "collides with the asset tree",
		},
		{
			name:   "custom prefix leaves the default asset path free",
			prefix: "/static/",
			from:   "/assets/legacy",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			built, err := site.Build(context.Background(), site.Options{
				Source: redirectFS(t, "valid"),
				Sections: []site.Section{
					{Name: "guides", Prefix: "/guides/", Title: "Guides"},
					{Name: "entries", Prefix: "/entries/", Title: "Entries"},
				},
				AssetPrefix: tc.prefix,
				Redirects:   []site.Redirect{{From: tc.from, To: "/guides/install"}},
			})

			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("Build accepted redirect %q under asset prefix %q", tc.from, tc.prefix)
				}

				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("Build error = %q, want %q", err, tc.wantErr)
				}

				return
			}

			if err != nil {
				t.Fatalf("Build rejected redirect %q under asset prefix %q: %v", tc.from, tc.prefix, err)
			}

			t.Cleanup(func() { _ = built.Close() })

			if redirect, ok := built.Redirect(tc.from); !ok || redirect.To != "/guides/install" {
				t.Errorf("Redirect(%q) = %+v, %t, want the declared redirect", tc.from, redirect, ok)
			}
		})
	}
}

func TestBuild_redirectsMustTargetKnownRoutes(t *testing.T) {
	cases := []struct {
		name     string
		declared site.Redirect
		want     string
	}{
		{"unknown target", site.Redirect{From: "/gone", To: "/nowhere"}, "targets unknown route"},
		{"empty target", site.Redirect{From: "/gone", To: "   "}, "has an empty target"},
		{"duplicate with frontmatter", site.Redirect{From: "/install", To: "/entries/note"}, "already declared"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := site.Build(context.Background(), site.Options{
				Source:   redirectFS(t, "valid"),
				Sections: []site.Section{{Name: "guides", Prefix: "/guides/", Title: "Guides"}},
				Redirects: []site.Redirect{
					tc.declared,
				},
			})
			if err == nil {
				t.Fatalf("Build accepted %+v", tc.declared)
			}

			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Build error = %q, want %q", err, tc.want)
			}
		})
	}
}
