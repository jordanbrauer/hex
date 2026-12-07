package lua_test

import (
	"embed"
	"strings"
	"testing"

	gopherlua "github.com/yuin/gopher-lua"

	dblua "github.com/jordanbrauer/hex/db/lua"
	"github.com/jordanbrauer/hex/lua/teal"
)

//go:embed testdata/*.tl
var sampleScripts embed.FS

// stub returns the generated Teal source from the db module descriptor.
func stub(t *testing.T) string {
	t.Helper()

	source := dblua.New(dblua.Bindings{}).Stub
	if source == "" {
		t.Fatal("db module descriptor carries no Teal stub")
	}

	return source
}

// newTealSession returns a Teal session with the generated db stub installed
// under the module's require key, the same way hex/lua/repl propagates
// Environment.SetType stubs.
func newTealSession(t *testing.T) *teal.Session {
	t.Helper()

	L := gopherlua.NewState()
	t.Cleanup(L.Close)

	if err := teal.Load(L); err != nil {
		t.Fatalf("teal.Load: %v", err)
	}

	session, err := teal.NewSession(L)
	if err != nil {
		t.Fatalf("teal.NewSession: %v", err)
	}

	t.Cleanup(func() { _ = session.Close() })

	if err := session.AddTypeStub("db", stub(t)); err != nil {
		t.Fatalf("AddTypeStub: %v", err)
	}

	return session
}

// readSample returns one embedded Teal sample script.
func readSample(t *testing.T, name string) string {
	t.Helper()

	data, err := sampleScripts.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}

	return string(data)
}

func TestTypeStub_isValidTeal(t *testing.T) {
	L := gopherlua.NewState()
	t.Cleanup(L.Close)

	if err := teal.Load(L); err != nil {
		t.Fatalf("teal.Load: %v", err)
	}

	if err := teal.Check(L, stub(t), "db.d.tl"); err != nil {
		t.Fatalf("generated db stub is not valid Teal: %v", err)
	}
}

func TestTypeStub_typechecksSampleScript(t *testing.T) {
	session := newTealSession(t)

	out, err := session.Compile(readSample(t, "db_sample.tl"), "db_sample.tl")
	if err != nil {
		t.Fatalf("Compile sample against the generated db stub: %v", err)
	}

	if !strings.Contains(out, `require("db")`) && !strings.Contains(out, `require('db')`) {
		t.Errorf("compiled output does not require the db module:\n%s", out)
	}
}

func TestTypeStub_rejectsMistypedArgument(t *testing.T) {
	session := newTealSession(t)

	_, err := session.Compile(readSample(t, "db_type_error.tl"), "db_type_error.tl")
	if err == nil {
		t.Fatal("Compile accepted a number where the stub declares db.exec's sql argument as string")
	}

	if !strings.Contains(err.Error(), "string") {
		t.Errorf("Compile error does not mention the expected type: %v", err)
	}
}

func TestTypeStub_rejectsTheCamelCaseName(t *testing.T) {
	session := newTealSession(t)

	_, err := session.Compile(readSample(t, "db_camel_case.tl"), "db_camel_case.tl")
	if err == nil {
		t.Fatal("Compile accepted db.queryOne; the stub must only declare query_one")
	}

	if !strings.Contains(err.Error(), "queryOne") {
		t.Errorf("Compile error does not name the rejected member: %v", err)
	}
}
