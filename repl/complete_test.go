package repl_test

import (
	"reflect"
	"testing"

	"github.com/jordanbrauer/hex/repl"
)

// rankedTexts extracts candidate text in ranking order.
func rankedTexts(cands []repl.Candidate) []string {
	out := make([]string, len(cands))
	for i, cand := range cands {
		out[i] = cand.Text
	}

	return out
}

// TestRankCandidates_ordersExactPrefixSubstringAndSubsequence proves the
// ranking helper favors exact matches first, then prefixes, then contiguous
// middle-of-word substrings, then non-contiguous subsequences.
func TestRankCandidates_ordersExactPrefixSubstringAndSubsequence(t *testing.T) {
	candidates := []repl.Candidate{
		{Text: "z_n_e_e_d_l_e"},
		{Text: "xzneedlex"},
		{Text: "zneedle_extra"},
		{Text: "zzz_unrelated"},
		{Text: "zneedle"},
	}

	got := rankedTexts(repl.RankCandidates("zneedle", candidates, false))
	want := []string{"zneedle", "zneedle_extra", "xzneedlex", "z_n_e_e_d_l_e"}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("ranked candidates = %v, want %v", got, want)
	}
}

// TestRankCandidates_ordersEarlierAndTighterFuzzyMatches proves substring and
// subsequence matches rank earlier match starts and tighter spans ahead of
// looser matches.
func TestRankCandidates_ordersEarlierAndTighterFuzzyMatches(t *testing.T) {
	candidates := []repl.Candidate{
		{Text: "t__i__e"},
		{Text: "a_tie"},
		{Text: "tie_longer"},
		{Text: "xtie"},
		{Text: "t_ie"},
		{Text: "tie"},
	}

	got := rankedTexts(repl.RankCandidates("tie", candidates, false))
	want := []string{"tie", "tie_longer", "xtie", "a_tie", "t_ie", "t__i__e"}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("ranked candidates = %v, want %v", got, want)
	}
}

// TestRankCandidates_preservesInputOrderOnTies proves equal-score candidates
// retain the caller's deterministic order.
func TestRankCandidates_preservesInputOrderOnTies(t *testing.T) {
	candidates := []repl.Candidate{
		{Text: "zz_tie_b"},
		{Text: "zz_tie_a"},
	}

	got := rankedTexts(repl.RankCandidates("tie", candidates, false))
	want := []string{"zz_tie_b", "zz_tie_a"}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("tie order = %v, want %v", got, want)
	}
}

// TestRankCandidates_emptyQueryReturnsCopyInInputOrder proves an empty query
// preserves all candidates and their order without aliasing the input slice.
func TestRankCandidates_emptyQueryReturnsCopyInInputOrder(t *testing.T) {
	candidates := []repl.Candidate{{Text: "z"}, {Text: "a"}}

	got := repl.RankCandidates("", candidates, false)
	if want := []string{"z", "a"}; !reflect.DeepEqual(rankedTexts(got), want) {
		t.Fatalf("empty query order = %v, want %v", rankedTexts(got), want)
	}

	candidates[0].Text = "changed"
	if got[0].Text != "z" {
		t.Errorf("RankCandidates result aliases input slice: got %q, want z", got[0].Text)
	}

	if got := repl.RankCandidates("query", nil, false); len(got) != 0 {
		t.Errorf("nil candidates = %v, want empty", got)
	}
}

// TestRankCandidates_foldCaseMatchesInsensitivelyWithoutRewritingText proves
// foldCase matches case-insensitively while leaving candidate text untouched.
func TestRankCandidates_foldCaseMatchesInsensitivelyWithoutRewritingText(t *testing.T) {
	candidates := []repl.Candidate{
		{Text: "WIDGET_EXTRA"},
		{Text: "Widget"},
		{Text: "widget"},
	}

	got := rankedTexts(repl.RankCandidates("widget", candidates, true))
	want := []string{"Widget", "widget", "WIDGET_EXTRA"}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("folded ranking = %v, want %v", got, want)
	}

	got = rankedTexts(repl.RankCandidates("widget", candidates, false))
	if want := []string{"widget"}; !reflect.DeepEqual(got, want) {
		t.Errorf("case-sensitive ranking = %v, want %v", got, want)
	}
}
