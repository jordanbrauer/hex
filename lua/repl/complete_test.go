package repl_test

import (
	"reflect"
	"sort"
	"testing"

	glua "github.com/yuin/gopher-lua"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/lua/repl"
	hexrepl "github.com/jordanbrauer/hex/repl"
)

// seededEnv builds a Lua environment with the globals the completion
// cases below index into: a flat prefix, a member-access receiver, a
// chained receiver, and a scalar (non-table) receiver.
func seededEnv(t *testing.T) *hexlua.Environment {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	noop := func(*glua.LState) int { return 0 }

	env.L.SetGlobal("zquery", glua.LString("marker"))
	env.L.SetGlobal("zbar", glua.LString("marker"))
	env.L.SetGlobal("_private", glua.LString("marker"))
	env.L.SetGlobal("scalar", glua.LNumber(42))

	db := env.L.NewTable()
	env.L.SetField(db, "query", env.L.NewFunction(noop))
	env.L.SetField(db, "queryOne", env.L.NewFunction(noop))
	env.L.SetField(db, "exec", env.L.NewFunction(noop))
	env.L.SetGlobal("zdb", db)

	inner := env.L.NewTable()
	env.L.SetField(inner, "zc1", glua.LNumber(1))
	env.L.SetField(inner, "zc2", glua.LNumber(2))

	outer := env.L.NewTable()
	env.L.SetField(outer, "zb", inner)
	env.L.SetGlobal("za", outer)

	return env
}

// TestCompleter_walksCompletionContext proves the Completer resolves
// the identifier chain, prefix, and replacement offset across the
// cursor contexts that sit inside an identifier token: bare
// identifiers, member access, chained access, a trailing dot, and
// identifiers after a call parenthesis. Empty input and input whose
// last token is not an identifier have their own tests below.
func TestCompleter_walksCompletionContext(t *testing.T) {
	cases := []struct {
		name       string
		input      string
		cursor     int
		wantTexts  []string
		wantPrefix int
	}{
		{"bare identifier", "zq", 2, []string{"zquery"}, 0},
		{"member access", "zdb.q", 5, []string{"query", "queryOne"}, 4},
		{"chained member", "za.zb.zc", 8, []string{"zc1", "zc2"}, 6},
		{"just a dot", "zdb.", 4, []string{"exec", "query", "queryOne"}, 4},
		{"call arg identifier", "foo(zbar", 8, []string{"zbar"}, 4},
		{"call arg member", "foo(zdb.q", 9, []string{"query", "queryOne"}, 8},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := seededEnv(t)

			cands, prefixStart := repl.Completer(env)("teal", tc.input, tc.cursor)

			if prefixStart != tc.wantPrefix {
				t.Errorf("prefixStart = %d, want %d", prefixStart, tc.wantPrefix)
			}

			got := make([]string, 0, len(cands))
			for _, c := range cands {
				got = append(got, c.Text)
			}

			if !reflect.DeepEqual(got, tc.wantTexts) {
				t.Errorf("candidates = %v, want %v", got, tc.wantTexts)
			}
		})
	}
}

// TestCompleter_afterNonIdentifierOffersAllGlobals proves input whose
// last token is not an identifier at all ("foo(") still completes from
// the globals table, with the replacement range starting at the cursor
// and the prefix empty.
func TestCompleter_afterNonIdentifierOffersAllGlobals(t *testing.T) {
	env := seededEnv(t)

	cands, prefixStart := repl.Completer(env)("teal", "foo(", 4)

	if prefixStart != 4 {
		t.Errorf("prefixStart = %d, want 4", prefixStart)
	}

	if len(cands) == 0 {
		t.Fatal("expected global candidates, got none")
	}

	// The completion range is empty, so every non-private global is a
	// candidate — including the seeded flat ones.
	for _, want := range []string{"zquery", "zbar", "zdb", "za"} {
		found := false

		for _, c := range cands {
			if c.Text == want {
				found = true
			}
		}

		if !found {
			t.Errorf("candidates %v missing global %q", cands, want)
		}
	}
}

// TestCompleter_emptyInputOffersEveryGlobal proves the cursor at
// position zero completes from the globals table, with an empty prefix
// at offset zero.
func TestCompleter_emptyInputOffersEveryGlobal(t *testing.T) {
	env := seededEnv(t)

	cands, prefixStart := repl.Completer(env)("teal", "", 0)

	if prefixStart != 0 {
		t.Errorf("prefixStart = %d, want 0", prefixStart)
	}

	found := map[string]bool{}
	for _, c := range cands {
		found[c.Text] = true
	}

	for _, want := range []string{"zquery", "zbar", "zdb", "za"} {
		if !found[want] {
			t.Errorf("candidates %v missing global %q", cands, want)
		}
	}
}

// TestCompleter_filtersByGlobalPrefix proves a bare identifier prefix
// admits only globals that start with it — and hides underscore
// names, Lua's convention for private/meta entries.
func TestCompleter_filtersByGlobalPrefix(t *testing.T) {
	env := seededEnv(t)

	cands, _ := repl.Completer(env)("teal", "zq", 2)
	if len(cands) != 1 || cands[0].Text != "zquery" {
		t.Errorf("candidates = %v, want [zquery]", cands)
	}

	all, _ := repl.Completer(env)("teal", "", 0)
	for _, c := range all {
		if c.Text == "_private" {
			t.Errorf("underscore-prefixed name should be hidden: %s", c.Text)
		}
	}
}

// TestCompleter_memberCandidates proves member access lists only the
// receiver table's string keys that match the prefix, alphabetically.
func TestCompleter_memberCandidates(t *testing.T) {
	env := seededEnv(t)

	cands, _ := repl.Completer(env)("teal", "zdb.q", 5)

	want := []string{"query", "queryOne"}

	got := make([]string, 0, len(cands))
	for _, c := range cands {
		got = append(got, c.Text)
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("candidates = %v, want %v", got, want)
	}
}

// TestCompleter_unreachableReceiverYieldsNoCandidates proves a missing
// receiver and a non-table receiver both produce no completions rather
// than an error or a panic.
func TestCompleter_unreachableReceiverYieldsNoCandidates(t *testing.T) {
	cases := []struct {
		name  string
		input string
	}{
		{"missing receiver", "nonexistent."},
		{"scalar receiver", "scalar."},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := seededEnv(t)

			cands, _ := repl.Completer(env)("teal", tc.input, len(tc.input))
			if len(cands) != 0 {
				t.Errorf("expected no candidates, got %v", cands)
			}
		})
	}
}

// TestCompleter_endToEnd proves the completer wire format the tui
// component consumes — candidates plus the prefix range — for a
// member-access completion.
func TestCompleter_endToEnd(t *testing.T) {
	env := seededEnv(t)

	cands, prefixStart := repl.Completer(env)("teal", "zdb.q", 5)

	if prefixStart != 4 {
		t.Errorf("prefixStart = %d, want 4", prefixStart)
	}

	if len(cands) != 2 {
		t.Fatalf("cands = %d, want 2 (%v)", len(cands), cands)
	}

	if cands[0].Text != "query" || cands[1].Text != "queryOne" {
		t.Errorf("cands = %v, want [query queryOne]", cands)
	}
}

// fuzzyEnv builds an environment whose globals and nested tables exercise
// exact, prefix, middle-of-word, and non-contiguous subsequence matches.
func fuzzyEnv(t *testing.T) *hexlua.Environment {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	for _, name := range []string{
		"zneedle",
		"zneedle_extra",
		"xzneedlex",
		"z_n_e_e_d_l_e",
		"look",
		"lookup_alpha",
		"alpha_lookup",
		"lxoxok",
		"_look_hidden",
	} {
		env.L.SetGlobal(name, glua.LString("marker"))
	}

	db := env.L.NewTable()
	for _, name := range []string{"query_one", "run_query", "z_lookup", "exec", "_query_hidden"} {
		env.L.SetField(db, name, glua.LString("marker"))
	}

	env.L.SetGlobal("zdb", db)

	inner := env.L.NewTable()
	for _, name := range []string{"query_builder", "builder_query", "other"} {
		env.L.SetField(inner, name, glua.LString("marker"))
	}

	outer := env.L.NewTable()
	env.L.SetField(outer, "inner", inner)
	env.L.SetGlobal("zouter", outer)

	return env
}

// completionTexts extracts candidate text in result order.
func completionTexts(cands []hexrepl.Candidate) []string {
	out := make([]string, len(cands))
	for i, cand := range cands {
		out[i] = cand.Text
	}

	return out
}

// TestCompleter_fuzzyGlobalsRankExactPrefixSubstringAndSubsequence proves
// fzf-style matching ranks exact and prefix matches ahead of fuzzy matches.
func TestCompleter_fuzzyGlobalsRankExactPrefixSubstringAndSubsequence(t *testing.T) {
	env := fuzzyEnv(t)

	cands, prefixStart := repl.Completer(env)("teal", "zneedle", len("zneedle"))
	if prefixStart != 0 {
		t.Errorf("prefixStart = %d, want 0", prefixStart)
	}

	want := []string{"zneedle", "zneedle_extra", "xzneedlex", "z_n_e_e_d_l_e"}
	if got := completionTexts(cands); !reflect.DeepEqual(got, want) {
		t.Errorf("candidates = %v, want %v", got, want)
	}
}

// TestCompleter_fuzzyGlobalsMatchInteriorAndSubsequence proves middle-of-word
// substrings and non-contiguous subsequences match globals while hiding
// underscore-prefixed names.
func TestCompleter_fuzzyGlobalsMatchInteriorAndSubsequence(t *testing.T) {
	env := fuzzyEnv(t)

	cands, prefixStart := repl.Completer(env)("teal", "look", len("look"))
	if prefixStart != 0 {
		t.Errorf("prefixStart = %d, want 0", prefixStart)
	}

	want := []string{"look", "lookup_alpha", "alpha_lookup", "lxoxok"}
	if got := completionTexts(cands); !reflect.DeepEqual(got, want) {
		t.Errorf("candidates = %v, want %v", got, want)
	}

	cands, _ = repl.Completer(env)("teal", "kup", len("kup"))
	if got := completionTexts(cands); !reflect.DeepEqual(got, []string{"lookup_alpha", "alpha_lookup"}) {
		t.Errorf("middle-of-word candidates = %v, want [lookup_alpha alpha_lookup]", got)
	}
}

// TestCompleter_fuzzyMembersMatchInteriorAndSubsequence proves table members
// use the same fuzzy matching, ranking, and replacement range.
func TestCompleter_fuzzyMembersMatchInteriorAndSubsequence(t *testing.T) {
	env := fuzzyEnv(t)

	cands, prefixStart := repl.Completer(env)("teal", "zdb.ery", len("zdb.ery"))
	if prefixStart != 4 {
		t.Errorf("prefixStart = %d, want 4", prefixStart)
	}

	want := []string{"query_one", "run_query"}
	if got := completionTexts(cands); !reflect.DeepEqual(got, want) {
		t.Errorf("candidates = %v, want %v", got, want)
	}

	cands, prefixStart = repl.Completer(env)("teal", "zdb.uery", len("zdb.uery"))
	if prefixStart != 4 {
		t.Errorf("prefixStart = %d, want 4", prefixStart)
	}

	if got := completionTexts(cands); !reflect.DeepEqual(got, want) {
		t.Errorf("candidates = %v, want %v", got, want)
	}

	cands, _ = repl.Completer(env)("teal", "zdb.rq", len("zdb.rq"))
	if got := completionTexts(cands); !reflect.DeepEqual(got, []string{"run_query"}) {
		t.Errorf("subsequence candidates = %v, want [run_query]", got)
	}
}

// TestCompleter_fuzzyChainedMembers proves chained member completion shares
// fuzzy matching and the prefix replacement offset.
func TestCompleter_fuzzyChainedMembers(t *testing.T) {
	env := fuzzyEnv(t)

	input := "zouter.inner.ild"
	cands, prefixStart := repl.Completer(env)("teal", input, len(input))
	if prefixStart != len("zouter.inner.") {
		t.Errorf("prefixStart = %d, want %d", prefixStart, len("zouter.inner."))
	}

	want := []string{"builder_query", "query_builder"}
	if got := completionTexts(cands); !reflect.DeepEqual(got, want) {
		t.Errorf("candidates = %v, want %v", got, want)
	}
}

// TestCompleter_fuzzyMatchingPreservesCaseAndHidesInternals proves Lua
// identifier completion stays case-sensitive and never exposes underscore
// names through fuzzy matching.
func TestCompleter_fuzzyMatchingPreservesCaseAndHidesInternals(t *testing.T) {
	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	env.L.SetGlobal("ZCase", glua.LString("marker"))
	env.L.SetGlobal("zcase", glua.LString("marker"))
	env.L.SetGlobal("_zcase_private", glua.LString("marker"))

	table := env.L.NewTable()
	env.L.SetField(table, "ZCase", glua.LString("marker"))
	env.L.SetField(table, "zcase", glua.LString("marker"))
	env.L.SetField(table, "_zcase_private", glua.LString("marker"))
	env.L.SetGlobal("zdb", table)

	cands, _ := repl.Completer(env)("teal", "zcase", len("zcase"))
	if got := completionTexts(cands); !reflect.DeepEqual(got, []string{"zcase"}) {
		t.Errorf("lowercase global query = %v, want [zcase]", got)
	}

	cands, _ = repl.Completer(env)("teal", "ZCase", len("ZCase"))
	if got := completionTexts(cands); !reflect.DeepEqual(got, []string{"ZCase"}) {
		t.Errorf("uppercase global query = %v, want [ZCase]", got)
	}

	cands, _ = repl.Completer(env)("teal", "zdb.zcase", len("zdb.zcase"))
	if got := completionTexts(cands); !reflect.DeepEqual(got, []string{"zcase"}) {
		t.Errorf("lowercase member query = %v, want [zcase]", got)
	}

	cands, _ = repl.Completer(env)("teal", "zdb.ZCase", len("zdb.ZCase"))
	if got := completionTexts(cands); !reflect.DeepEqual(got, []string{"ZCase"}) {
		t.Errorf("uppercase member query = %v, want [ZCase]", got)
	}
}

// TestCompleter_fuzzyNoMatchReturnsNoCandidates proves unmatched queries yield
// no candidates while keeping the replacement offset for the current token.
func TestCompleter_fuzzyNoMatchReturnsNoCandidates(t *testing.T) {
	env := fuzzyEnv(t)

	cases := []struct {
		name       string
		input      string
		wantPrefix int
	}{
		{"global", "zzzznotfound", 0},
		{"member", "zdb.zzzznotfound", 4},
		{"call argument", "foo(zzzznotfound", 4},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cands, prefixStart := repl.Completer(env)("teal", tc.input, len(tc.input))
			if len(cands) != 0 {
				t.Errorf("expected no candidates, got %v", cands)
			}

			if prefixStart != tc.wantPrefix {
				t.Errorf("prefixStart = %d, want %d", prefixStart, tc.wantPrefix)
			}
		})
	}
}

// TestCompleter_emptyPrefixKeepsSortedAllCandidates proves an empty query
// returns every visible global in deterministic lexical order.
func TestCompleter_emptyPrefixKeepsSortedAllCandidates(t *testing.T) {
	env := fuzzyEnv(t)

	cands, prefixStart := repl.Completer(env)("teal", "", 0)
	if prefixStart != 0 {
		t.Errorf("prefixStart = %d, want 0", prefixStart)
	}

	texts := completionTexts(cands)
	if !sort.StringsAreSorted(texts) {
		t.Errorf("empty-prefix candidates are not sorted: %v", texts)
	}

	for _, text := range texts {
		if len(text) > 0 && text[0] == '_' {
			t.Errorf("underscore-prefixed candidate should be hidden: %q", text)
		}
	}

	for _, want := range []string{"look", "zneedle", "zouter", "zdb"} {
		found := false

		for _, text := range texts {
			if text == want {
				found = true
			}
		}

		if !found {
			t.Errorf("empty-prefix candidates %v missing global %q", texts, want)
		}
	}
}
