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

// GraphJSON encodes the link graph as the one payload both `hex site build`
// (graph.json) and site/provider (GET /api/graph) serve, so the two cannot
// drift.
func (s *Site) GraphJSON() ([]byte, error) {
	body, err := json.Marshal(s.Graph())
	if err != nil {
		return nil, fmt.Errorf("site: encode graph: %w", err)
	}

	return body, nil
}
