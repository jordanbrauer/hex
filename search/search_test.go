package search_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/search"
)

func TestOpen_unknownDriverNamesTheRegisteredSet(t *testing.T) {
	_, err := search.Open(context.Background(), search.Config{Driver: "meilisearch"})
	if err == nil || !strings.Contains(err.Error(), "unknown driver") {
		t.Fatalf("Open(meilisearch) = %v, want unknown-driver error", err)
	}
}

func TestRegister_duplicateDriverPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("duplicate Register did not panic")
		}
	}()

	search.Register("dupe", nil)
	search.Register("dupe", nil)
}
