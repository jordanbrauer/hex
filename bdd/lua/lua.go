// Package lua adds Lua and Teal Gherkin step authoring to hex/bdd.
//
// Existing Go step definitions stay the primary, typed path: a [Suite]
// embeds [bdd.Suite], so AddStep, AddRegexStep, AddParameterTypes, and every
// hex/bdd option keep working next to Lua steps. Lua step files register
// through the descriptor-backed require("bdd") module (given, when, then,
// step), whose Teal stub and LuaDoc follow ADR-0026.
//
// A consumer keeps its one-time Go harness and acceptance assets together
// under tests/acceptance/, embedding the features directory only in the test
// file:
//
//	tests/acceptance/
//	├── acceptance_test.go   // //go:embed features
//	└── features/
//	    ├── *.feature
//	    ├── steps/*.{lua,tl,fnl}
//	    ├── pages/*.{lua,tl,fnl}
//	    └── actions/*.{lua,tl,fnl}
//
// Adding a feature or Lua/Teal/Fennel step, page, or action then needs no Go
// edit: [LoadFS] discovers the suites from the caller-provided fs.FS.
//
//	//go:embed features
//	var features embed.FS
//
//	func TestAcceptance(t *testing.T) {
//	    suites, err := bddlua.LoadFS(t, features)
//	    if err != nil {
//	        t.Fatal(err)
//	    }
//	    for _, suite := range suites {
//	        suite.Run()
//	    }
//	}
//
// LoadFS never embeds acceptance assets itself. A top-level features/
// directory is the same call with an OS-backed FS:
//
//	suites, err := bddlua.LoadFS(t, os.DirFS("."))
//
// [NewSuiteFS] is the explicit single-suite API: it runs the features in one
// directory (the root suite, or one selected with [WithSuite]) against the
// shared and suite-local step files. Use [WithSetup] to install additional
// Lua modules (for example webtest/lua) into each suite's fresh environment.
//
// Every suite gets its own hex/lua Environment, closed automatically when the
// test ends. A suite's Lua state table (global `state`) is cleared before
// every scenario, so scenario state never leaks through step closures. print
// and the framework log module write into the active step's test log. Lua
// errors and panics fail the step with a line-numbered traceback. Before
// running, the suite validates every feature step against the registered Go
// and Lua expressions and reports all unknown or mismatched steps together,
// avoiding gobdd's panic on undefined scenario-outline rows.
//
// See decision-26 and ADR-0026 for the design.
package lua

import (
	"embed"

	hexlua "github.com/jordanbrauer/hex/lua"
)

// TypeStub is the Teal .d.tl source describing the `bdd` module. It is
// generated from the New descriptor by `hex gen lua`: edit the descriptor
// below, then run `just lua`, rather than editing the file by hand.
//
//go:embed bdd.d.tl
var TypeStub string

//go:embed module.md
var moduleMD string

//go:embed docs/*.md
var docsFS embed.FS

// Bindings wires the require("bdd") module to a suite's step registry. The
// zero value builds the complete descriptor for stub generation and schema
// inspection; its functions return an error tuple until a Suite installs it.
type Bindings struct {
	suite *Suite
}

// stepOptions is the decoded options table accepted by every authoring
// function. Unknown keys are rejected so a typo like `datatable = true` fails
// loudly instead of silently registering a plain step.
type stepOptions struct {
	DocString bool `lua:"docstring"`
	Table     bool `lua:"table"`
}

// New returns the `bdd` module descriptor. It never dereferences Bindings or
// runs a handler, so New(Bindings{}) is safe and yields the complete module
// tree for schema and stub generation.
func New(b Bindings) *hexlua.Module {
	short, long := hexlua.ParseDoc(moduleMD)

	m := hexlua.NewModule("bdd")
	m.Short = short
	m.Long = long
	m.StubDoc = "Type stub for the `bdd` Lua step-authoring module installed by hex/bdd/lua."
	m.Stub = TypeStub

	return m.
		Record("step_options", "Options declaring a step's trailing doc string and/or data table parameter.",
			hexlua.RecordField{Name: "docstring", Type: "boolean"},
			hexlua.RecordField{Name: "table", Type: "boolean"},
		).
		Func("given", b.given,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "given")),
			hexlua.Params(stepParams...),
			hexlua.Returns("boolean", "string"),
		).
		Func("when", b.when,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "when")),
			hexlua.Params(stepParams...),
			hexlua.Returns("boolean", "string"),
		).
		Func("then", b.then,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "then")),
			hexlua.Params(stepParams...),
			hexlua.Returns("boolean", "string"),
		).
		Func("step", b.step,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "step")),
			hexlua.Params(stepParams...),
			hexlua.Returns("boolean", "string"),
		)
}

// stepParams is the schema every authoring function shares. The callback is
// typed as a no-return variadic function because captures, doc string, and
// data table arguments vary per expression and options.
var stepParams = []hexlua.Param{
	hexlua.Required("expr", "string"),
	hexlua.Required("fn", "(function(...: any))"),
	hexlua.Optional("options", "step_options"),
}

// given: bdd.given(expr, fn, options?) -> (true, err)
func (b Bindings) given(c *hexlua.Call) (hexlua.Value, error) { return b.register(c) }

// when: bdd.when(expr, fn, options?) -> (true, err)
func (b Bindings) when(c *hexlua.Call) (hexlua.Value, error) { return b.register(c) }

// then: bdd.then(expr, fn, options?) -> (true, err)
func (b Bindings) then(c *hexlua.Call) (hexlua.Value, error) { return b.register(c) }

// step: bdd.step(expr, fn, options?) -> (true, err)
func (b Bindings) step(c *hexlua.Call) (hexlua.Value, error) { return b.register(c) }

// register decodes the common arguments and hands the step to the bound
// suite. All four authoring functions share this path: the Gherkin keyword is
// matched by the expression, not the registration function.
func (b Bindings) register(c *hexlua.Call) (hexlua.Value, error) {
	if b.suite == nil {
		return nil, c.Errorf("no suite is bound to this bdd module")
	}

	expr, err := c.String(1)
	if err != nil {
		return nil, err
	}

	fn, err := c.Function(2)
	if err != nil {
		return nil, err
	}

	var opts stepOptions
	if err := c.OptDecode(3, &opts); err != nil {
		return nil, err
	}

	if err := b.suite.registerLuaStep(expr, fn, opts); err != nil {
		return nil, err
	}

	return true, nil
}
