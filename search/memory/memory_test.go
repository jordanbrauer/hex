package memory_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/search"
	_ "github.com/jordanbrauer/hex/search/memory"
	"github.com/jordanbrauer/hex/search/searchtest"
)

func opener(t *testing.T) search.Opener {
	t.Helper()

	o, err := search.Open(context.Background(), search.Config{Driver: "memory"})
	if err != nil {
		t.Fatalf("Open(memory): %v", err)
	}

	return o
}

func TestMemory_satisfiesTheDriverContract(t *testing.T) {
	searchtest.Contract(t, func(t *testing.T) search.Opener { return opener(t) })
}

func TestMemory_tiesBreakByIDAscending(t *testing.T) {
	ix, err := opener(t).Open(context.Background(), search.Schema{
		Fields: []search.Field{{Name: "body"}},
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	defer func() { _ = ix.Close() }()

	// Identical content → identical scores; order must be ID-ascending
	// regardless of insertion order.
	err = ix.Add(context.Background(),
		search.Document{ID: "z", Fields: map[string]string{"body": "same words"}},
		search.Document{ID: "a", Fields: map[string]string{"body": "same words"}},
		search.Document{ID: "m", Fields: map[string]string{"body": "same words"}},
	)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}

	res, err := ix.Search(context.Background(), search.Query{Text: "words"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}

	got := []string{res.Hits[0].ID, res.Hits[1].ID, res.Hits[2].ID}
	if got[0] != "a" || got[1] != "m" || got[2] != "z" {
		t.Errorf("tie order = %v, want [a m z]", got)
	}
}

func TestMemory_rawQueriesAreRejected(t *testing.T) {
	ix, err := opener(t).Open(context.Background(), search.Schema{
		Fields: []search.Field{{Name: "body"}},
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	defer func() { _ = ix.Close() }()

	_, err = ix.Search(context.Background(), search.Query{Raw: "body:hex"})
	if err == nil || !strings.Contains(err.Error(), "Raw") {
		t.Errorf("Raw query = %v, want explicit unsupported error", err)
	}
}
