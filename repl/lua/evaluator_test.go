package lua_test

import (
	"os"
	"reflect"
	"strings"
	"testing"

	glua "github.com/yuin/gopher-lua"

	hexlog "github.com/jordanbrauer/hex/log"
	loglua "github.com/jordanbrauer/hex/log/lua"
	hexlua "github.com/jordanbrauer/hex/lua"
	luarepl "github.com/jordanbrauer/hex/lua/repl"
	"github.com/jordanbrauer/hex/repl"
	repllua "github.com/jordanbrauer/hex/repl/lua"
)

func newTestAdapter(t *testing.T, opts repllua.AdapterOptions) (*repllua.Adapter, *hexlua.Environment) {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	adapter, err := repllua.NewAdapter(env, opts)
	if err != nil {
		t.Fatalf("NewAdapter: %v", err)
	}

	t.Cleanup(func() { _ = adapter.Close() })

	return adapter, env
}

func TestAdapter_evaluatesLuaTealAndFennel(t *testing.T) {
	adapter, _ := newTestAdapter(t, repllua.AdapterOptions{})

	cases := []struct {
		name string
		mode string
		line string
		want string
	}{
		{"lua expression", "lua", "1 + 41", "42"},
		{"lua print", "lua", `print("hello-lua")`, "hello-lua"},
		{"lua table tabulation", "lua", `{ alpha = 1, beta = "two" }`, "alpha"},
		{"teal expression", "teal", "1 + 2", "3"},
		{"fennel expression", "fennel", "(+ 1 2)", "3"},
		{"fennel print", "fennel", `(print "hello-fnl")`, "hello-fnl"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := adapter.Evaluate(tc.mode, tc.line)
			if result.Err != "" {
				t.Fatalf("Evaluate error: %s", result.Err)
			}

			if !strings.Contains(result.Output, tc.want) {
				t.Errorf("output = %q, want it to contain %q", result.Output, tc.want)
			}
		})
	}
}

func TestAdapter_luaTableOutputUsesTabulation(t *testing.T) {
	adapter, _ := newTestAdapter(t, repllua.AdapterOptions{})

	result := adapter.Evaluate("lua", `{ alpha = 1, beta = "two" }`)
	if result.Err != "" {
		t.Fatalf("Evaluate: %s", result.Err)
	}

	for _, want := range []string{"key", "value", "alpha", "beta", "two"} {
		if !strings.Contains(result.Output, want) {
			t.Errorf("tabulated output missing %q:\n%s", want, result.Output)
		}
	}
}

func TestAdapter_tealSessionPersistsAndResetClearsIt(t *testing.T) {
	adapter, _ := newTestAdapter(t, repllua.AdapterOptions{})

	if result := adapter.Evaluate("teal", "global count: integer = 41"); result.Err != "" {
		t.Fatalf("declare teal global: %s", result.Err)
	}

	if result := adapter.Evaluate("teal", "count + 1"); result.Err != "" || !strings.Contains(result.Output, "42") {
		t.Fatalf("persisted teal eval: output=%q err=%q", result.Output, result.Err)
	}

	if err := adapter.Reset(); err != nil {
		t.Fatalf("Reset: %v", err)
	}

	result := adapter.Evaluate("teal", "print(count)")
	if result.Err == "" || !strings.Contains(result.Err, "unknown variable") {
		t.Fatalf("after reset expected unknown variable error, got output=%q err=%q", result.Output, result.Err)
	}

	if !strings.Contains(result.Err, "hint:") {
		t.Errorf("teal error should include hint:\n%s", result.Err)
	}
}

func TestAdapter_fennelGlobalsPersistInSharedEnv(t *testing.T) {
	adapter, _ := newTestAdapter(t, repllua.AdapterOptions{Mode: luarepl.ModeFennel})

	if result := adapter.Evaluate("", `(global answer 41)`); result.Err != "" {
		t.Fatalf("declare fennel global: %s", result.Err)
	}

	result := adapter.Evaluate("", `(+ answer 1)`)
	if result.Err != "" || !strings.Contains(result.Output, "42") {
		t.Fatalf("persisted fennel eval: output=%q err=%q", result.Output, result.Err)
	}
}

func TestAdapter_reportsIncompleteErrorsAndExitDirectives(t *testing.T) {
	adapter, _ := newTestAdapter(t, repllua.AdapterOptions{})

	if result := adapter.Evaluate("lua", "function foo()"); !result.Incomplete || result.Err != "" {
		t.Errorf("incomplete result = %+v", result)
	}

	result := adapter.Evaluate("lua", `error("boom")`)
	if result.Err == "" || !strings.Contains(result.Err, "boom") || !strings.HasPrefix(result.Err, "error:") {
		t.Errorf("error result = %q, want prefixed error with boom", result.Err)
	}

	if strings.Contains(result.Err, "stack traceback") {
		t.Errorf("error leaked stack traceback: %q", result.Err)
	}

	for _, directive := range []string{"exit", "quit", ".exit", ".quit"} {
		if result := adapter.Evaluate("lua", directive); !result.Exit {
			t.Errorf("%q should exit, got %+v", directive, result)
		}
	}

	if result := adapter.Evaluate("bogus", "1"); result.Err == "" || !strings.Contains(result.Err, "unknown mode") {
		t.Errorf("unknown mode result = %+v", result)
	}
}

func TestAdapter_capturesLogOutputWithPrintOutput(t *testing.T) {
	prevLevel := hexlog.GetLevel()
	hexlog.Init(hexlog.WithLevel(hexlog.InfoLevel))
	t.Cleanup(func() {
		hexlog.Init(hexlog.WithLevel(prevLevel))
		hexlog.SetOutput(os.Stderr)
	})

	adapter, env := newTestAdapter(t, repllua.AdapterOptions{})
	if err := loglua.New(loglua.Bindings{}).Install(env); err != nil {
		t.Fatalf("install log module: %v", err)
	}

	result := adapter.Evaluate("lua", `print("first") require("log").info("from-log") print("last")`)
	if result.Err != "" {
		t.Fatalf("Evaluate: %s", result.Err)
	}

	for _, want := range []string{"first", "from-log", "last"} {
		if !strings.Contains(result.Output, want) {
			t.Errorf("output missing %q:\n%s", want, result.Output)
		}
	}
}

func TestAdapter_modesUseSharedDefinitions(t *testing.T) {
	adapter, _ := newTestAdapter(t, repllua.AdapterOptions{
		AppName: "shop",
		Mode:    luarepl.ModeFennel,
	})

	modes := adapter.Modes()
	if len(modes) != 3 {
		t.Fatalf("Modes len = %d, want 3", len(modes))
	}

	if modes[0].Name != "fennel" || modes[0].Prompt != "shop(fnl)> " {
		t.Errorf("default mode = %+v, want fennel first", modes[0])
	}

	if len(modes[0].Aliases) != 1 || modes[0].Aliases[0] != "fnl" {
		t.Errorf("fennel aliases = %v, want [fnl]", modes[0].Aliases)
	}

	for _, name := range []string{"teal", "lua", "fennel"} {
		found := false

		for _, mode := range modes {
			if mode.Name == name {
				found = true
			}
		}

		if !found {
			t.Errorf("Modes missing %q", name)
		}
	}
}

func TestAdapter_completerWalksSharedEnvGlobalsAndMembers(t *testing.T) {
	adapter, env := newTestAdapter(t, repllua.AdapterOptions{})

	env.L.SetGlobal("zquery", glua.LString("marker"))

	db := env.L.NewTable()
	env.L.SetField(db, "query", glua.LString("q"))
	env.L.SetField(db, "queryOne", glua.LString("q1"))
	env.L.SetField(db, "exec", glua.LString("e"))
	env.L.SetGlobal("zdb", db)

	complete := adapter.Completer()

	cands, start := complete("lua", "zq", 2)
	if start != 0 || !reflect.DeepEqual(candidateTexts(cands), []string{"zquery"}) {
		t.Errorf("global completion = %v start=%d", candidateTexts(cands), start)
	}

	cands, start = complete("lua", "zdb.q", 5)
	if start != 4 || !reflect.DeepEqual(candidateTexts(cands), []string{"query", "queryOne"}) {
		t.Errorf("member completion = %v start=%d", candidateTexts(cands), start)
	}
}

func candidateTexts(cands []repl.Candidate) []string {
	out := make([]string, len(cands))
	for i, c := range cands {
		out[i] = c.Text
	}

	return out
}

func TestAdapter_historySeamRoundTrips(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)

	adapter, _ := newTestAdapter(t, repllua.AdapterOptions{AppName: "history-test"})

	want := []string{"print(1)", "global x = 2"}
	if err := adapter.SaveHistory(want); err != nil {
		t.Fatalf("SaveHistory: %v", err)
	}

	if got := adapter.LoadHistory(); !reflect.DeepEqual(got, want) {
		t.Errorf("LoadHistory = %v, want %v", got, want)
	}
}

func TestAdapter_closeLeavesSharedEnvOpen(t *testing.T) {
	adapter, env := newTestAdapter(t, repllua.AdapterOptions{})

	if result := adapter.Evaluate("teal", "1 + 1"); result.Err != "" {
		t.Fatalf("Evaluate: %s", result.Err)
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if err := env.ExecString(`assert(1 + 1 == 2)`, "after-close"); err != nil {
		t.Errorf("shared env unusable after adapter Close: %v", err)
	}
}
