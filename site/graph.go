package site

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Graph is the site's link graph in node-and-edge form: every page is a
// node and every resolved wikilink is a directed link from the page that
// authored it to the page it names. It is the payload of `graph.json` in a
// static build and of GET /api/graph on a served site.
type Graph struct {
	Nodes []GraphNode `json:"nodes"`
	Links []GraphLink `json:"links"`
}

// GraphNode is one page in the link graph.
type GraphNode struct {
	// Slug is the page's URL, e.g. "/guides/getting-started".
	Slug string `json:"slug"`

	// Title is the page's display title.
	Title string `json:"title"`

	// Section is the page's section name, empty for pages outside any
	// configured section (omitted from the payload then).
	Section string `json:"section,omitempty"`
}

// GraphLink is one directed edge of the link graph.
type GraphLink struct {
	// Source is the slug of the page that authored the wikilink.
	Source string `json:"source"`

	// Target is the slug of the page the wikilink resolved to.
	Target string `json:"target"`
}

// Graph builds the site's link graph. Nodes are every entry ordered by title
// (then slug, so titles shared by two pages stay deterministic); links come
// from each entry's Outgoing list with self-links dropped, duplicate
// source/target pairs collapsed, and the result sorted by source then target.
// Red links never appear: unresolved wikilinks land in Entry.Missing, not
// Entry.Outgoing. A target that is not an entry is skipped too, so every
// link endpoint is a node.
//
// Outgoing is contractually deduplicated and holds only resolved slugs, so
// the dedupe and dangling-target checks below are contract guards: the graph
// payload is the public artifact (graph.json, /api/graph), and it must stay
// self-consistent even if that upstream contract is ever relaxed. The node
// sort is the same kind of guard: it guarantees the exported ordering rather
// than borrowing Build's internal entry order.
func (s *Site) Graph() Graph {
	nodes := make([]GraphNode, 0, len(s.entries))
	for _, e := range s.entries {
		nodes = append(nodes, GraphNode{Slug: e.Slug, Title: e.Title, Section: e.Section.Name})
	}

	sort.SliceStable(nodes, func(i, j int) bool {
		left, right := strings.ToLower(nodes[i].Title), strings.ToLower(nodes[j].Title)
		if left != right {
			return left < right
		}

		return nodes[i].Slug < nodes[j].Slug
	})

	type edge struct{ source, target string }

	seen := make(map[edge]struct{}, len(s.entries))
	links := make([]GraphLink, 0, len(s.entries))

	for _, e := range s.entries {
		for _, target := range e.Outgoing {
			if target == e.Slug || s.bySlug[target] == nil {
				continue
			}

			key := edge{source: e.Slug, target: target}
			if _, ok := seen[key]; ok {
				continue
			}

			seen[key] = struct{}{}
			links = append(links, GraphLink{Source: e.Slug, Target: target})
		}
	}

	sort.SliceStable(links, func(i, j int) bool {
		if links[i].Source != links[j].Source {
			return links[i].Source < links[j].Source
		}

		return links[i].Target < links[j].Target
	})

	return Graph{Nodes: nodes, Links: links}
}

// WithNodes returns the graph with extra non-entry nodes merged in. Serving
// layers own pages the corpus does not — site/render adds the provider-owned
// /stats route when the theme renders it — and the graph payload must list
// every page a visitor can reach. Extra nodes never gain edges, and a node
// whose slug already exists (an entry or an earlier extra node) is ignored.
// The node order is restored: title, then slug.
func (g Graph) WithNodes(nodes ...GraphNode) Graph {
	out := Graph{
		Nodes: append([]GraphNode(nil), g.Nodes...),
		Links: g.Links,
	}

	seen := make(map[string]struct{}, len(out.Nodes))
	for _, n := range out.Nodes {
		seen[n.Slug] = struct{}{}
	}

	for _, n := range nodes {
		if n.Slug == "" {
			continue
		}

		if _, ok := seen[n.Slug]; ok {
			continue
		}

		seen[n.Slug] = struct{}{}
		out.Nodes = append(out.Nodes, n)
	}

	sort.SliceStable(out.Nodes, func(i, j int) bool {
		left, right := strings.ToLower(out.Nodes[i].Title), strings.ToLower(out.Nodes[j].Title)
		if left != right {
			return left < right
		}

		return out.Nodes[i].Slug < out.Nodes[j].Slug
	})

	return out
}

// JSON encodes the graph as the payload `hex site build` writes to graph.json
// and serving layers return from GET /api/graph. Every path that ships a graph
// payload calls this one encoder, so the artifact and the route cannot drift.
func (g Graph) JSON() ([]byte, error) {
	body, err := json.Marshal(g)
	if err != nil {
		return nil, fmt.Errorf("site: encode graph: %w", err)
	}

	return body, nil
}

// GraphJSON encodes the site's corpus link graph. It is the engine-level
// payload; serving layers encode through render.Renderer.GraphJSON, which
// extends it with the non-content routes a theme renders (the provider's
// /stats page) and calls Graph.JSON for the actual bytes.
func (s *Site) GraphJSON() ([]byte, error) {
	return s.Graph().JSON()
}
