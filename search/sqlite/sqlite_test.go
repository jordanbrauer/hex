package sqlite_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/jordanbrauer/hex/search"
	"github.com/jordanbrauer/hex/search/searchtest"
	_ "github.com/jordanbrauer/hex/search/sqlite"
)

func opener(t *testing.T, path string) search.Opener {
	t.Helper()

	o, err := search.Open(context.Background(), search.Config{Driver: "sqlite", Path: path})
	if err != nil {
		t.Fatalf("Open(sqlite): %v", err)
	}

	return o
}

func TestSqlite_satisfiesTheDriverContract(t *testing.T) {
	searchtest.Contract(t, func(t *testing.T) search.Opener {
		return opener(t, ":memory:")
	})
}

func TestSqlite_fileIndexesPersistAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index.db")
	schema := search.Schema{Fields: []search.Field{{Name: "body"}}}

	ix, err := opener(t, path).Open(context.Background(), schema)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	if err := ix.Add(context.Background(), search.Document{ID: "a", Fields: map[string]string{"body": "durable words"}}); err != nil {
		t.Fatalf("Add: %v", err)
	}

	if err := ix.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	reopened, err := opener(t, path).Open(context.Background(), schema)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}

	defer func() { _ = reopened.Close() }()

	res, err := reopened.Search(context.Background(), search.Query{Text: "durable"})
	if err != nil {
		t.Fatalf("Search after reopen: %v", err)
	}

	if res.Total != 1 || res.Hits[0].ID != "a" {
		t.Errorf("hits after reopen = %+v, want the persisted document", res.Hits)
	}
}

func TestSqlite_reopeningWithADifferentSchemaIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index.db")

	ix, err := opener(t, path).Open(context.Background(), search.Schema{
		Fields: []search.Field{{Name: "title"}, {Name: "body"}},
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	_ = ix.Close()

	_, err = opener(t, path).Open(context.Background(), search.Schema{
		Fields: []search.Field{{Name: "title"}},
	})
	if err == nil {
		t.Error("reopen with changed schema = nil error, want rejection (schema is fixed at Open)")
	}
}

func TestSqlite_porterStemmingMatchesWordForms(t *testing.T) {
	ix, err := opener(t, ":memory:").Open(context.Background(), search.Schema{
		Fields: []search.Field{{Name: "body"}},
		Stem:   true,
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	defer func() { _ = ix.Close() }()

	if err := ix.Add(context.Background(), search.Document{ID: "a", Fields: map[string]string{"body": "running quickly"}}); err != nil {
		t.Fatalf("Add: %v", err)
	}

	res, err := ix.Search(context.Background(), search.Query{Text: "run"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}

	if res.Total != 1 {
		t.Errorf(`stemmed search for "run" against "running" Total = %d, want 1`, res.Total)
	}
}

func TestSqlite_rawQueriesPassThrough(t *testing.T) {
	ix, err := opener(t, ":memory:").Open(context.Background(), search.Schema{
		Fields: []search.Field{{Name: "title"}, {Name: "body"}},
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	defer func() { _ = ix.Close() }()

	err = ix.Add(context.Background(),
		search.Document{ID: "a", Fields: map[string]string{"title": "hex", "body": "framework"}},
		search.Document{ID: "b", Fields: map[string]string{"title": "other", "body": "hex"}},
	)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}

	// Driver-native column syntax: title only.
	res, err := ix.Search(context.Background(), search.Query{Raw: "title:hex"})
	if err != nil {
		t.Fatalf("Search(Raw): %v", err)
	}

	if res.Total != 1 || res.Hits[0].ID != "a" {
		t.Errorf("raw query hits = %+v, want only the title match", res.Hits)
	}
}
