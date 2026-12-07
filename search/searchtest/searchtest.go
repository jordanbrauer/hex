// Package searchtest exercises the hex/search driver contract (ADR-0020)
// against any Opener. Driver packages call Contract from their tests;
// custom third-party drivers can use it to verify conformance.
package searchtest

import (
	"context"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/search"
)

// indexFactory opens a fresh search index per call. The variant that seeds
// test documents is built on top of it inside Contract.
type indexFactory func(t *testing.T) search.Index

// searchFunc runs one query and fails the test when the driver errors.
type searchFunc func(t *testing.T, ix search.Index, q search.Query) *search.Results

// Contract runs the driver-independent guarantees every hex/search
// driver must uphold. newOpener must return a fresh, empty Opener per
// call.
func Contract(t *testing.T, newOpener func(t *testing.T) search.Opener) {
	t.Helper()

	schema := search.Schema{Fields: []search.Field{
		{Name: "title", Weight: 10},
		{Name: "body", Weight: 1},
	}}

	docs := []search.Document{
		{ID: "a", Fields: map[string]string{"title": "Installing hex", "body": "hex installs with go install."}},
		{ID: "b", Fields: map[string]string{"title": "Configuring apps", "body": "hex config layers TOML files. hex hex hex."}},
		{ID: "c", Fields: map[string]string{"title": "Search", "body": "hex fulltext search with sqlite."}},
	}

	open := func(t *testing.T) search.Index {
		t.Helper()

		ix, err := newOpener(t).Open(context.Background(), schema)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}

		t.Cleanup(func() { _ = ix.Close() })

		return ix
	}

	seeded := func(t *testing.T) search.Index {
		t.Helper()

		ix := open(t)
		if err := ix.Add(context.Background(), docs...); err != nil {
			t.Fatalf("Add: %v", err)
		}

		return ix
	}

	searchText := func(t *testing.T, ix search.Index, q search.Query) *search.Results {
		t.Helper()

		res, err := ix.Search(context.Background(), q)
		if err != nil {
			t.Fatalf("Search(%+v): %v", q, err)
		}

		return res
	}

	contractMatching(t, seeded, searchText)
	contractLifecycle(t, seeded, searchText)
	contractSchema(t, open, newOpener, schema)
	contractBoundaries(t, seeded, searchText)
}

// contractMatching covers the query modes and ranking weights.
func contractMatching(t *testing.T, seeded indexFactory, searchText searchFunc) {
	t.Run("no match is not an error", func(t *testing.T) {
		res := searchText(t, seeded(t), search.Query{Text: "zzzunfindable"})

		if res.Total != 0 || len(res.Hits) != 0 {
			t.Errorf("Results = %+v, want zero", res)
		}
	})

	t.Run("every term must match in ModeAll", func(t *testing.T) {
		res := searchText(t, seeded(t), search.Query{Text: "hex config"})

		if res.Total != 1 || res.Hits[0].ID != "b" {
			t.Errorf("hits = %+v, want only b", res.Hits)
		}
	})

	t.Run("any term matches in ModeAny", func(t *testing.T) {
		res := searchText(t, seeded(t), search.Query{Text: "installing sqlite", Mode: search.ModeAny})

		ids := hitIDs(res)
		if !ids["a"] || !ids["c"] {
			t.Errorf("hits = %v, want a and c", ids)
		}
	})

	t.Run("phrase mode requires adjacency", func(t *testing.T) {
		res := searchText(t, seeded(t), search.Query{Text: "go install", Mode: search.ModePhrase})

		if res.Total != 1 || res.Hits[0].ID != "a" {
			t.Errorf("hits = %+v, want only a", res.Hits)
		}
	})

	t.Run("weights bias ranking", func(t *testing.T) {
		// "search" appears in c's title (weight 10) and body (weight 1
		// appears in b's body zero times, a's zero) — c must lead.
		res := searchText(t, seeded(t), search.Query{Text: "search"})

		if len(res.Hits) == 0 || res.Hits[0].ID != "c" {
			t.Errorf("hits = %+v, want c first (title-weighted)", res.Hits)
		}
	})
}

// contractLifecycle covers document mutation: update, delete, and rejecting a
// duplicate add.
func contractLifecycle(t *testing.T, seeded indexFactory, searchText searchFunc) {
	t.Run("update replaces by ID", func(t *testing.T) {
		ix := seeded(t)

		if err := ix.Update(context.Background(), search.Document{
			ID:     "a",
			Fields: map[string]string{"title": "Replaced", "body": "nothing shared"},
		}); err != nil {
			t.Fatalf("Update: %v", err)
		}

		if res := searchText(t, ix, search.Query{Text: "installing"}); res.Total != 0 {
			t.Errorf("old content still matches after Update: %+v", res.Hits)
		}

		if res := searchText(t, ix, search.Query{Text: "replaced"}); res.Total != 1 {
			t.Errorf("new content not found after Update: %+v", res.Hits)
		}
	})

	t.Run("delete removes documents", func(t *testing.T) {
		ix := seeded(t)

		if err := ix.Delete(context.Background(), "a", "nonexistent"); err != nil {
			t.Fatalf("Delete: %v", err)
		}

		if res := searchText(t, ix, search.Query{Text: "installing"}); res.Total != 0 {
			t.Errorf("deleted document still matches: %+v", res.Hits)
		}
	})

	t.Run("duplicate Add is an error", func(t *testing.T) {
		ix := seeded(t)

		err := ix.Add(context.Background(), search.Document{ID: "a", Fields: map[string]string{"title": "again"}})
		if err == nil {
			t.Error("duplicate Add = nil error, want rejection (use Update)")
		}
	})
}

// contractSchema covers strict versus tolerated unknown fields.
func contractSchema(t *testing.T, open indexFactory, newOpener func(t *testing.T) search.Opener, schema search.Schema) {
	t.Run("unknown fields are ignored by default", func(t *testing.T) {
		ix := open(t)

		err := ix.Add(context.Background(), search.Document{
			ID:     "x",
			Fields: map[string]string{"title": "fine", "mystery": "ignored"},
		})
		if err != nil {
			t.Errorf("Add with unknown field = %v, want tolerated (non-strict)", err)
		}
	})

	t.Run("strict schemas reject unknown fields", func(t *testing.T) {
		strict := schema
		strict.Strict = true

		ix, err := newOpener(t).Open(context.Background(), strict)
		if err != nil {
			t.Fatalf("Open(strict): %v", err)
		}

		t.Cleanup(func() { _ = ix.Close() })

		err = ix.Add(context.Background(), search.Document{
			ID:     "x",
			Fields: map[string]string{"title": "nope", "mystery": "rejected"},
		})
		if err == nil {
			t.Error("Add with unknown field under Strict = nil error, want rejection")
		}
	})
}

// contractBoundaries covers pagination, field restriction, snippets, and the
// empty query.
func contractBoundaries(t *testing.T, seeded indexFactory, searchText searchFunc) {
	t.Run("limit offset and total", func(t *testing.T) {
		ix := seeded(t)

		res := searchText(t, ix, search.Query{Text: "hex", Limit: 1})
		if res.Total != 3 || len(res.Hits) != 1 {
			t.Errorf("Limit 1: Total=%d len(Hits)=%d, want 3 and 1", res.Total, len(res.Hits))
		}

		page2 := searchText(t, ix, search.Query{Text: "hex", Limit: 1, Offset: 1})
		if len(page2.Hits) != 1 || page2.Hits[0].ID == res.Hits[0].ID {
			t.Errorf("Offset 1: hits = %+v, want a different single hit", page2.Hits)
		}

		past := searchText(t, ix, search.Query{Text: "hex", Offset: 99})
		if len(past.Hits) != 0 || past.Total != 3 {
			t.Errorf("Offset past end: %+v, want no hits but Total 3", past)
		}
	})

	t.Run("field restriction narrows the search", func(t *testing.T) {
		// "install" appears in a's title and body; restrict to body
		// only via a term unique to a's title.
		res := searchText(t, seeded(t), search.Query{Text: "installing", Fields: []string{"body"}})

		if res.Total != 0 {
			t.Errorf("title-only term matched with Fields=[body]: %+v", res.Hits)
		}
	})

	t.Run("snippets are best effort but present for body hits", func(t *testing.T) {
		res := searchText(t, seeded(t), search.Query{Text: "layers"})

		if len(res.Hits) != 1 || !strings.Contains(res.Hits[0].Snippet, "layers") {
			t.Errorf("snippet = %+v, want a fragment containing the term", res.Hits)
		}
	})

	t.Run("empty query returns empty results", func(t *testing.T) {
		res := searchText(t, seeded(t), search.Query{Text: "  "})

		if res.Total != 0 {
			t.Errorf("empty query Total = %d, want 0", res.Total)
		}
	})
}

func hitIDs(r *search.Results) map[string]bool {
	ids := make(map[string]bool, len(r.Hits))
	for _, h := range r.Hits {
		ids[h.ID] = true
	}

	return ids
}
