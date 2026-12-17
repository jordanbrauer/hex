package lua_test

import (
	"embed"
	"io/fs"
	"strings"
	"testing"

	bddlua "github.com/jordanbrauer/hex/bdd/lua"
	errorslua "github.com/jordanbrauer/hex/errors/lua"
	hexlua "github.com/jordanbrauer/hex/lua"
	luarepl "github.com/jordanbrauer/hex/lua/repl"
)

//go:embed testdata/bdd
var bddFixtures embed.FS

func TestBDD_stepsCanRequireErrorsModule(t *testing.T) {
	sub, err := fs.Sub(bddFixtures, "testdata/bdd")
	if err != nil {
		t.Fatal(err)
	}

	suites, err := bddlua.LoadFS(t, sub)
	if err != nil {
		t.Fatalf("LoadFS: %v", err)
	}

	for _, suite := range suites {
		suite.Run()
	}
}

func TestREPLConsole_tealSessionCanUseErrorsModule(t *testing.T) {
	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := errorslua.New(errorslua.Bindings{}).Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	console, err := luarepl.NewConsole(env, luarepl.ModeTeal)
	if err != nil {
		t.Fatalf("NewConsole: %v", err)
	}

	t.Cleanup(func() { _ = console.Close() })

	if _, _, err := console.Eval(`global def = errors.conflict("widget.out_of_stock", "insufficient stock for {sku}")`); err != nil {
		t.Fatalf("declare error: %v", err)
	}

	if _, _, err := console.Eval(`global updated = def:with({sku = "A-1"})`); err != nil {
		t.Fatalf("with eval: %v", err)
	}

	out, _, err := console.Eval(`updated.message`)
	if err != nil {
		t.Fatalf("message eval: %v", err)
	}

	if !strings.Contains(out, "insufficient stock for A-1") {
		t.Errorf("REPL output = %q, want rendered message", out)
	}

	_, _, err = console.Eval(`def:with(42)`)
	if err == nil {
		t.Error("Teal REPL accepted a non-table attrs argument")
	}
}
