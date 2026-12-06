package repl_test

import (
	"reflect"
	"testing"

	glua "github.com/yuin/gopher-lua"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/lua/repl"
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
