package site_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"testing"

	"github.com/jordanbrauer/hex/site"
)

// graphSite builds the link-graph fixture corpus: Home (duplicate links, a
// self-link, a red link), Alpha (duplicate links), the sectioned
// guides/beta, and the two Same Title orphans whose tie the node order must
// break by slug.
func graphSite(t *testing.T) *site.Site {
	t.Helper()

	source, err := fs.Sub(testdataFS, "testdata/graph")
	if err != nil {
		t.Fatalf("sub testdata/graph: %v", err)
	}

	s, err := site.Build(context.Background(), site.Options{
		Source:   source,
		Sections: []site.Section{{Name: "guides", Prefix: "/guides/", Title: "Guides"}},
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	t.Cleanup(func() { _ = s.Close() })

	return s
}

// graphPayload is the wire shape graph.json and GET /api/graph must carry.
// It is declared here, not decoded into site.Graph, so the test pins the JSON
// contract independently of the production types.
type graphPayload struct {
	Nodes []struct {
		Slug    string  `json:"slug"`
		Title   string  `json:"title"`
		Section *string `json:"section"`
	} `json:"nodes"`
	Links []struct {
		Source string `json:"source"`
		Target string `json:"target"`
	} `json:"links"`
}

func graphJSON(t *testing.T, s *site.Site) []byte {
	t.Helper()

	body, err := s.GraphJSON()
	if err != nil {
		t.Fatalf("GraphJSON: %v", err)
	}

	return body
}

func decodeGraph(t *testing.T, body []byte) graphPayload {
	t.Helper()

	var payload graphPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("graph payload is not valid JSON: %v\n%s", err, body)
	}

	return payload
}

func TestGraph_listsEveryPageAsANode(t *testing.T) {
	payload := decodeGraph(t, graphJSON(t, graphSite(t)))

	// Nodes are title-ordered (Alpha, Beta, Home, Same Title, Same Title) so
	// the payload is stable regardless of scan order; the title tie breaks
	// on slug. Only the sectioned page carries a section.
	want := []struct {
		slug    string
		title   string
		section string
	}{
		{"/alpha", "Alpha", ""},
		{"/guides/beta", "Beta", "guides"},
		{"/home", "Home", ""},
		{"/dupes/one", "Same Title", ""},
		{"/dupes/two", "Same Title", ""},
	}

	if len(payload.Nodes) != len(want) {
		t.Fatalf("nodes = %d, want %d: %+v", len(payload.Nodes), len(want), payload.Nodes)
	}

	for i, w := range want {
		got := payload.Nodes[i]
		if got.Slug != w.slug || got.Title != w.title {
			t.Errorf("node[%d] = %s %q, want %s %q", i, got.Slug, got.Title, w.slug, w.title)
		}

		switch {
		case w.section == "" && got.Section != nil:
			t.Errorf("node[%d] (%s) section = %q, want the key omitted", i, w.slug, *got.Section)
		case w.section != "" && got.Section == nil:
			t.Errorf("node[%d] (%s) section missing, want %q", i, w.slug, w.section)
		case w.section != "" && *got.Section != w.section:
			t.Errorf("node[%d] (%s) section = %q, want %q", i, w.slug, *got.Section, w.section)
		}
	}
}

func TestGraph_linksResolvedWikilinksAsSourceTargetPairs(t *testing.T) {
	payload := decodeGraph(t, graphJSON(t, graphSite(t)))

	// Links are ordered by source then target; both directions exist, and
	// Home's two wikilinks to Alpha plus Alpha's two to Beta collapse into
	// one edge each.
	want := []struct{ source, target string }{
		{"/alpha", "/guides/beta"},
		{"/guides/beta", "/home"},
		{"/home", "/alpha"},
		{"/home", "/guides/beta"},
	}

	if len(payload.Links) != len(want) {
		t.Fatalf("links = %d, want %d: %+v", len(payload.Links), len(want), payload.Links)
	}

	for i, w := range want {
		got := payload.Links[i]
		if got.Source != w.source || got.Target != w.target {
			t.Errorf("link[%d] = %s -> %s, want %s -> %s", i, got.Source, got.Target, w.source, w.target)
		}
	}
}

func TestGraph_excludesRedLinksAndSelfLinks(t *testing.T) {
	s := graphSite(t)

	// Guard the fixture: Home must actually author a red link and a
	// self-link, otherwise this test proves nothing.
	home := s.Entry("/home")
	if home == nil {
		t.Fatal("Entry(/home) = nil")
	}

	if len(home.Missing) == 0 {
		t.Fatal("fixture Home authors no red link")
	}

	selfLink := false
	for _, target := range home.Outgoing {
		if target == home.Slug {
			selfLink = true
		}
	}

	if !selfLink {
		t.Fatal("fixture Home authors no self-link")
	}

	payload := decodeGraph(t, graphJSON(t, s))

	nodes := make(map[string]bool, len(payload.Nodes))
	for _, n := range payload.Nodes {
		nodes[n.Slug] = true
	}

	for _, link := range payload.Links {
		if link.Source == link.Target {
			t.Errorf("self-link %s -> %s survived", link.Source, link.Target)
		}

		// Every endpoint is a page: red links resolve to nothing, so a
		// dangling target would leave the adjacency list inconsistent.
		if !nodes[link.Source] {
			t.Errorf("link source %q is not a node", link.Source)
		}

		if !nodes[link.Target] {
			t.Errorf("link target %q is not a node (red link leaked)", link.Target)
		}
	}

	// The red link's literal is nowhere in the payload.
	if bytes.Contains(graphJSON(t, s), []byte("Nowhere")) {
		t.Error("graph payload mentions the unresolved wikilink literal")
	}
}

func TestGraph_dedupesRepeatedLinks(t *testing.T) {
	payload := decodeGraph(t, graphJSON(t, graphSite(t)))

	counts := make(map[string]int, len(payload.Links))
	for _, link := range payload.Links {
		counts[link.Source+" -> "+link.Target]++
	}

	if got := counts["/home -> /alpha"]; got != 1 {
		t.Errorf("Home -> Alpha appears %d times, want 1 (duplicate wikilinks must collapse)", got)
	}

	if got := counts["/alpha -> /guides/beta"]; got != 1 {
		t.Errorf("Alpha -> Beta appears %d times, want 1", got)
	}
}

func TestGraph_isDeterministic(t *testing.T) {
	s := graphSite(t)
	first := graphJSON(t, s)

	if second := graphJSON(t, s); !bytes.Equal(first, second) {
		t.Errorf("two GraphJSON calls differ:\n%s\n%s", first, second)
	}

	// A fresh build of the same content produces byte-identical output, so
	// the build artifact and the served route cannot disagree.
	again := graphJSON(t, graphSite(t))
	if !bytes.Equal(first, again) {
		t.Errorf("rebuild changed the payload:\n%s\n%s", first, again)
	}
}

func TestGraph_withNodesMergesNonEntryPages(t *testing.T) {
	s := graphSite(t)
	base := s.Graph()

	// Serving layers own routes the corpus does not. They become nodes in
	// title order, never edges; duplicate and empty slugs are ignored so the
	// merge is idempotent.
	extended := base.WithNodes(
		site.GraphNode{Slug: "/stats", Title: "Stats"},
		site.GraphNode{Slug: "/alpha", Title: "Duplicate"},
		site.GraphNode{Slug: "", Title: "Empty"},
	)

	want := []string{"/alpha", "/guides/beta", "/home", "/dupes/one", "/dupes/two", "/stats"}
	if len(extended.Nodes) != len(want) {
		t.Fatalf("nodes = %+v, want %d", extended.Nodes, len(want))
	}

	for i, slug := range want {
		if extended.Nodes[i].Slug != slug {
			t.Errorf("node[%d] = %s, want %s", i, extended.Nodes[i].Slug, slug)
		}
	}

	if len(extended.Links) != len(base.Links) {
		t.Errorf("WithNodes changed the links: %d, want %d", len(extended.Links), len(base.Links))
	}

	if len(base.Nodes) != len(want)-1 {
		t.Errorf("WithNodes mutated the receiver: %d base nodes, want %d", len(base.Nodes), len(want)-1)
	}

	twice := extended.WithNodes(site.GraphNode{Slug: "/stats", Title: "Stats"})
	if len(twice.Nodes) != len(extended.Nodes) {
		t.Errorf("re-adding a node changed the graph: %d nodes, want %d", len(twice.Nodes), len(extended.Nodes))
	}
}

func TestGraph_JSONMatchesGraphJSON(t *testing.T) {
	s := graphSite(t)

	body, err := s.Graph().JSON()
	if err != nil {
		t.Fatalf("Graph.JSON: %v", err)
	}

	if want := graphJSON(t, s); !bytes.Equal(body, want) {
		t.Errorf("Graph.JSON = %s, want GraphJSON's payload %s", body, want)
	}
}
