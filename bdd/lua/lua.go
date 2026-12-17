// Package lua adds Lua and Teal Gherkin step authoring to hex/bdd.
//
// Existing Go step definitions stay the primary, typed path: a [Suite]
// embeds [bdd.Suite], so AddStep, AddRegexStep, AddParameterTypes, and every
// hex/bdd option keep working next to Lua steps. Each suite environment
// installs the global step DSL — Given(pattern, fn, options?), When(...),
// Then(...), and Step(...) — so Lua, Teal, and Fennel step files register
// steps without require("bdd") and without tuple checks. Invalid global
// registrations raise an immediate Lua error carrying the script path and
// line, which the loader reports with the Lua traceback.
//
// The descriptor-backed require("bdd") module stays available as an advanced,
// programmatic authoring surface (given, when, then, step returning the
// standard (value, err) tuple), whose Teal stub and LuaDoc follow ADR-0026.
// Teal step files type-check against ambient global declarations for
// Given/When/Then/Step (and the step_options record), so they need no
// require("bdd") either.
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
// Step and step-file callbacks run through hex/lua's protected call plus a
// last-resort recover and fail the step with canonical error code/kind/message,
// structured fields and public attrs, local traceback, and step-expression
// context (raw Lua errors, Lua runtime errors, Go binding panics, and structured
// Lua error tables all map consistently; gobdd supplies scenario context).
// print/log output is captured into the active step's test log. Each suite owns
// a fresh single-goroutine Environment: scenarios never run in parallel and
// asynchronous event/actor handlers must not call a suite's Lua state directly.
// Lua is trusted per decision-6; recover cannot catch infinite loops, OOM, or
// fatal runtime errors, so suites rely on test budgets/process isolation rather
// than panic recovery for those.
//
// See decision-26 and ADR-0026 for the design.
package lua

import (
	"embed"
	"errors"
	"fmt"
	"strings"

	glua "github.com/yuin/gopher-lua"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/lua/conv"
)

// TypeStub is the Teal .d.tl source describing the `bdd` module. It is
// generated from the New descriptor by `hex gen lua`: edit the descriptor
// below, then run `just lua`, rather than editing the file by hand.
//
//go:embed bdd.d.tl
var TypeStub string

// GlobalTypeStub is the ambient Teal declaration prelude installed into every
// suite's Teal type-checking environment. It declares the global Given, When,
// Then, and Step functions plus the global step_options record, rendered from
// the same New descriptor as TypeStub so the module and global surfaces stay
// in sync.
var GlobalTypeStub = renderGlobalTypeStub(New(Bindings{}))

//go:embed module.md
var moduleMD string

//go:embed docs/*.md
var docsFS embed.FS

// stepGlobals maps each global DSL name to its require("bdd") module function.
var stepGlobals = []struct {
	global string
	member string
}{
	{global: "Given", member: "given"},
	{global: "When", member: "when"},
	{global: "Then", member: "then"},
	{global: "Step", member: "step"},
}

// Bindings wires the require("bdd") module and the global step DSL to a
// suite's step registry. The zero value builds the complete descriptor for
// stub generation and schema inspection; its functions report an unbound
// suite until a Suite installs them.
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
	m.StubDoc = "Type stub for the `bdd` Lua step-authoring module installed by hex/bdd/lua; suite environments also install the global Given/When/Then/Step DSL."
	m.Stub = TypeStub

	return m.
		Record("step_options", "Options declaring a step's trailing doc string and/or data table parameter.",
			hexlua.RecordField{Name: "docstring", Type: "boolean"},
			hexlua.RecordField{Name: "table", Type: "boolean"},
		).
		Func("given", b.given,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "given")),
			hexlua.Params(stepParams...),
			hexlua.Returns("boolean", "any"),
		).
		Func("when", b.when,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "when")),
			hexlua.Params(stepParams...),
			hexlua.Returns("boolean", "any"),
		).
		Func("then", b.then,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "then")),
			hexlua.Params(stepParams...),
			hexlua.Returns("boolean", "any"),
		).
		Func("step", b.step,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "step")),
			hexlua.Params(stepParams...),
			hexlua.Returns("boolean", "any"),
		)
}

// renderGlobalTypeStub builds the ambient Teal prelude from the module
// descriptor's records and function signatures. Global step functions raise
// Lua errors instead of returning the module's (value, err) tuple, so their
// declarations have no return type.
func renderGlobalTypeStub(m *hexlua.Module) string {
	var b strings.Builder

	b.WriteString("-- Ambient Teal declarations for the global Given/When/Then/Step step DSL\n")
	b.WriteString("-- installed by hex/bdd/lua in every suite environment.\n\n")

	for _, rec := range m.Records() {
		fmt.Fprintf(&b, "global record %s\n", rec.Name)

		for _, field := range rec.Fields {
			fmt.Fprintf(&b, "    %s: %s\n", field.Name, field.Type)
		}

		b.WriteString("end\n\n")
	}

	for _, g := range stepGlobals {
		fn := moduleFunction(m, g.member)
		if fn == nil {
			continue
		}

		params := make([]string, 0, len(fn.Params))
		for _, p := range fn.Params {
			params = append(params, p.Name+": "+p.Type)
		}

		fmt.Fprintf(&b, "global %s: function(%s)\n", g.global, strings.Join(params, ", "))
	}

	return b.String()
}

// moduleFunction finds one function descriptor by Lua name.
func moduleFunction(m *hexlua.Module, name string) *hexlua.Function {
	for _, fn := range m.Functions() {
		if fn.Name == name {
			return fn
		}
	}

	return nil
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
func (b Bindings) given(c *hexlua.Call) (hexlua.Value, error) { return b.registerL(c.L, c.Name()) }

// when: bdd.when(expr, fn, options?) -> (true, err)
func (b Bindings) when(c *hexlua.Call) (hexlua.Value, error) { return b.registerL(c.L, c.Name()) }

// then: bdd.then(expr, fn, options?) -> (true, err)
func (b Bindings) then(c *hexlua.Call) (hexlua.Value, error) { return b.registerL(c.L, c.Name()) }

// step: bdd.step(expr, fn, options?) -> (true, err)
func (b Bindings) step(c *hexlua.Call) (hexlua.Value, error) { return b.registerL(c.L, c.Name()) }

// InstallGlobals installs the global Given, When, Then, and Step functions
// into env. It is the global-DSL counterpart of the bdd module's Install: the
// suite loader calls it for every fresh suite environment, and the zero-value
// Bindings installs globals that report an unbound suite, matching New's
// zero-value descriptor behavior. Each global registers a step through the
// same path as its require("bdd") counterpart and raises an immediate Lua
// error with the calling script's path and line on failure; a successful call
// returns no values.
func (b Bindings) InstallGlobals(env *hexlua.Environment) error {
	if env == nil || env.L == nil {
		return errors.New("bdd/lua: install step globals: nil environment")
	}

	for _, g := range stepGlobals {
		name := g.global

		env.L.SetGlobal(name, env.L.NewFunction(func(L *glua.LState) int {
			if _, err := b.registerL(L, name); err != nil {
				L.RaiseError("%s", err)
			}

			return 0
		}))
	}

	return nil
}

// registerL decodes the common arguments and hands the step to the bound
// suite. All four authoring functions and all four globals share this path:
// the Gherkin keyword is matched by the expression, not the registration
// function. label prefixes argument errors (bdd.given or Given).
func (b Bindings) registerL(L *glua.LState, label string) (hexlua.Value, error) {
	if b.suite == nil {
		return nil, fmt.Errorf("%s: no suite is bound to this bdd module", label)
	}

	expr, err := stepStringArg(L, label, 1)
	if err != nil {
		return nil, err
	}

	fn, err := stepFunctionArg(L, label, 2)
	if err != nil {
		return nil, err
	}

	opts, err := decodeStepOptions(L, label, 3)
	if err != nil {
		return nil, err
	}

	if err := b.suite.registerLuaStep(expr, fn, opts); err != nil {
		return nil, err
	}

	return true, nil
}

// stepStringArg reads argument n as a string, accepting Lua's string coercible
// values with the same rules as hex/lua's Call.String.
func stepStringArg(L *glua.LState, label string, n int) (string, error) {
	v := L.Get(n)
	if v == glua.LNil {
		return "", fmt.Errorf("%s: argument #%d: expected string, got nothing", label, n)
	}

	if glua.LVCanConvToString(v) {
		return glua.LVAsString(v), nil
	}

	return "", fmt.Errorf("%s: argument #%d: expected string, got %s", label, n, v.Type())
}

// stepFunctionArg reads argument n as a Lua function.
func stepFunctionArg(L *glua.LState, label string, n int) (*glua.LFunction, error) {
	v := L.Get(n)
	if v == glua.LNil {
		return nil, fmt.Errorf("%s: argument #%d: expected function, got nothing", label, n)
	}

	fn, ok := v.(*glua.LFunction)
	if !ok {
		return nil, fmt.Errorf("%s: argument #%d: expected function, got %s", label, n, v.Type())
	}

	return fn, nil
}

// decodeStepOptions decodes the optional trailing options table, rejecting
// unknown keys and wrongly typed fields.
func decodeStepOptions(L *glua.LState, label string, n int) (stepOptions, error) {
	var opts stepOptions

	v := L.Get(n)
	if v == glua.LNil {
		return opts, nil
	}

	if _, ok := v.(*glua.LTable); !ok {
		return opts, fmt.Errorf("%s: argument #%d: expected table, got %s", label, n, v.Type())
	}

	if err := conv.DecodeWith(v, &opts); err != nil {
		return opts, fmt.Errorf("%s: argument #%d: %w", label, n, err)
	}

	return opts, nil
}
