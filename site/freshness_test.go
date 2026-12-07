package site_test

import (
	"testing"

	"github.com/jordanbrauer/hex/site"
)

func TestMakeFreshnessBar_apportionsCellsProportionally(t *testing.T) {
	bar := site.Stats{Verified: 2, Expired: 1, Unverified: 1, Entries: 4}.MakeFreshnessBar(8)

	if got, want := runs(bar.Verified), 4; got != want {
		t.Errorf("verified cells = %d, want %d", got, want)
	}

	if got, want := runs(bar.Expired), 2; got != want {
		t.Errorf("expired cells = %d, want %d", got, want)
	}

	if got, want := runs(bar.Unverified), 2; got != want {
		t.Errorf("unverified cells = %d, want %d", got, want)
	}
}

func TestMakeFreshnessBar_nonEmptyBucketRoundingToZeroGetsOneCell(t *testing.T) {
	// 100/1/0 over 10 cells apportions the single expired entry to zero
	// cells; it must take one back from the largest bucket so its colour
	// still shows.
	bar := site.Stats{Verified: 100, Expired: 1, Entries: 101}.MakeFreshnessBar(10)

	if got, want := runs(bar.Verified), 9; got != want {
		t.Errorf("verified cells = %d, want %d", got, want)
	}

	if got, want := runs(bar.Expired), 1; got != want {
		t.Errorf("expired cells = %d, want %d", got, want)
	}

	if bar.Unverified != "" {
		t.Errorf("unverified segment = %q, want empty", bar.Unverified)
	}

	if total := runs(bar.Verified) + runs(bar.Expired) + runs(bar.Unverified); total != 10 {
		t.Errorf("bar cells = %d, want 10", total)
	}
}

func TestMakeFreshnessBar_noEntriesOrWidthIsEmpty(t *testing.T) {
	for _, stats := range []site.Stats{
		{},
		{Verified: 1, Entries: 0},
		{Entries: 2}, // entries counted but no freshness buckets filled
	} {
		if bar := stats.MakeFreshnessBar(10); bar != (site.FreshnessBar{}) {
			t.Errorf("MakeFreshnessBar(10) on %+v = %+v, want empty", stats, bar)
		}
	}

	if bar := (site.Stats{Verified: 1, Entries: 1}).MakeFreshnessBar(0); bar != (site.FreshnessBar{}) {
		t.Errorf("MakeFreshnessBar(0) = %+v, want empty", bar)
	}
}

// runs returns the number of cells a freshness segment covers: one leading
// half-block plus one full block per remaining cell.
func runs(segment string) int {
	if segment == "" {
		return 0
	}

	return len([]rune(segment))
}
