package lua_test

import (
	"testing"
	"testing/fstest"

	gopherlua "github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex/lua"
)

// probeDep is dereferenced by probeBindings.ping. A nil value makes the
// handler panic, which is how the schema-only test proves handlers do not
// run during construction.
type probeDep struct {
	value string
}

// probeBindings backs the test module. A zero value has a nil dep and a
// zero run counter.
type probeBindings struct {
	dep  *probeDep
	runs int
}

func (b *probeBindings) ping(*lua.Call) (lua.Value, error) {
	b.runs++

	return b.dep.value, nil
}

func (b *probeBindings) fail(c *lua.Call) (lua.Value, error) {
	return nil, c.Errorf("boom %d", 7)
}

func (b *probeBindings) pair(*lua.Call) (lua.Value, error) {
	return lua.Values{"a", int64(2)}, nil
}

func (b *probeBindings) echo(c *lua.Call) (lua.Value, error) {
	return c.String(1)
}

func (b *probeBindings) sum(c *lua.Call) (lua.Value, error) {
	a, err := c.Int(1)
	if err != nil {
		return nil, err
	}

	bb, err := c.Int(2)
	if err != nil {
		return nil, err
	}

	return a + bb, nil
}

func (b *probeBindings) flip(c *lua.Call) (lua.Value, error) {
	flag, err := c.Bool(1)
	if err != nil {
		return nil, err
	}

	return !flag, nil
}

func (b *probeBindings) count(c *lua.Call) (lua.Value, error) {
	tbl, err := c.Table(1)
	if err != nil {
		return nil, err
	}

	return int64(tbl.Len()), nil
}

func (b *probeBindings) hasFunc(c *lua.Call) (lua.Value, error) {
	fn, err := c.Function(1)
	if err != nil {
		return nil, err
	}

	return fn != nil, nil
}

func (b *probeBindings) opts(c *lua.Call) (lua.Value, error) {
	s, err := c.OptString(1, "dflt")
	if err != nil {
		return nil, err
	}

	n, err := c.OptInt(2, 7)
	if err != nil {
		return nil, err
	}

	flag, err := c.OptBool(3, true)
	if err != nil {
		return nil, err
	}

	f, err := c.OptNumber(4, 1.5)
	if err != nil {
		return nil, err
	}

	return lua.Values{s, n, flag, f}, nil
}

func (b *probeBindings) passthrough(c *lua.Call) (lua.Value, error) {
	return c.Value(1)
}

func (b *probeBindings) inspect(c *lua.Call) (lua.Value, error) {
	tbl, err := c.OptTable(1)
	if err != nil {
		return nil, err
	}

	fn, err := c.OptFunction(2)
	if err != nil {
		return nil, err
	}

	return lua.Values{c.Name(), int64(c.NumArgs()), tbl != nil, fn != nil, c.Arg(1).Type().String()}, nil
}

// newProbeModule is the test stand-in for a binding package's New(bindings).
func newProbeModule(b *probeBindings) *lua.Module {
	short, long := lua.ParseDoc("Probe module.\n\nExercises the builder.")

	m := lua.NewModule("probe")
	m.Short = short
	m.Long = long
	m.Stub = "local record probe\n    ping: function(): string\nend\n\nreturn probe\n"

	return m.
		Func("ping", b.ping,
			lua.Doc("Ping the backend."),
			lua.Returns("string", "string"),
		).
		Func("fail", b.fail,
			lua.Doc("Always fails."),
			lua.Returns("string", "string"),
		).
		Func("pair", b.pair,
			lua.Doc("Return two values in a table."),
			lua.Returns("table", "string"),
		).
		Func("echo", b.echo,
			lua.Doc("Echo a string."),
			lua.Params(lua.Required("value", "string")),
			lua.Returns("string", "string"),
		).
		Func("sum", b.sum,
			lua.Doc("Add two integers."),
			lua.Params(lua.Required("a", "integer"), lua.Required("b", "integer")),
			lua.Returns("integer", "string"),
		).
		Func("flip", b.flip,
			lua.Doc("Negate a boolean."),
			lua.Params(lua.Required("flag", "boolean")),
			lua.Returns("boolean", "string"),
		).
		Func("count", b.count,
			lua.Doc("Count a table's array part."),
			lua.Params(lua.Required("items", "{any}")),
			lua.Returns("integer", "string"),
		).
		Func("has_fn", b.hasFunc,
			lua.Doc("Report whether a function was passed."),
			lua.Params(lua.Required("fn", "function")),
			lua.Returns("boolean", "string"),
		).
		Func("opts", b.opts,
			lua.Doc("Return the optional arguments with their defaults."),
			lua.Params(
				lua.Optional("s", "string"),
				lua.Optional("n", "integer"),
				lua.Optional("flag", "boolean"),
				lua.Optional("f", "number"),
			),
			lua.Returns("table", "string"),
		).
		Func("passthrough", b.passthrough,
			lua.Doc("Convert one value and return it."),
			lua.Params(lua.Required("value", "any")),
			lua.Returns("any", "string"),
		).
		Func("inspect", b.inspect,
			lua.Doc("Report the call's shape."),
			lua.Returns("table", "string"),
		).
		Func("raw", nil,
			lua.Doc("Push two values without the tuple wrapper."),
			lua.Raw(func(L *gopherlua.LState) int {
				L.Push(gopherlua.LString("x"))
				L.Push(gopherlua.LString("y"))

				return 2
			}),
		)
}

func TestModule_schemaOnlyConstruction(t *testing.T) {
	bindings := &probeBindings{}
	module := newProbeModule(bindings)

	if bindings.runs != 0 {
		t.Errorf("handler ran during construction: runs=%d", bindings.runs)
	}

	if module.Name != "probe" {
		t.Errorf("Name = %q, want probe", module.Name)
	}

	if module.Short != "Probe module." {
		t.Errorf("Short = %q", module.Short)
	}

	if module.Long != "Exercises the builder." {
		t.Errorf("Long = %q", module.Long)
	}

	if module.Stub == "" {
		t.Error("Stub is empty")
	}

	funcs := module.Functions()
	if len(funcs) != 12 {
		t.Fatalf("got %d functions, want 12", len(funcs))
	}

	echo := funcs[3]
	if echo.Name != "echo" || echo.Doc != "Echo a string." {
		t.Errorf("echo metadata = %+v", echo)
	}

	if len(echo.Params) != 1 || echo.Params[0].Name != "value" || echo.Params[0].Type != "string" {
		t.Errorf("echo params = %+v", echo.Params)
	}

	if len(echo.Returns) != 2 || echo.Returns[0] != "string" {
		t.Errorf("echo returns = %v", echo.Returns)
	}

	opts := funcs[8]
	for i, param := range opts.Params {
		if !param.Optional {
			t.Errorf("opts param %d (%s) is not optional", i, param.Name)
		}
	}
}

func TestModule_exposesVariadicMetadata(t *testing.T) {
	module := lua.NewModule("probe").
		Func("tail_any", okHandler, lua.Variadic()).
		Func("tail_blank", okHandler, lua.Variadic("   ")).
		Func("tail_many", okHandler, lua.Variadic("integer", "string")).
		Func("tail_typed", okHandler, lua.Variadic("integer")).
		Func("fixed", okHandler, lua.Params(lua.Required("key", "string")))

	want := map[string]string{
		"tail_any":   "any",
		"tail_blank": "any",
		"tail_many":  "integer",
		"tail_typed": "integer",
		"fixed":      "",
	}

	for _, fn := range module.Functions() {
		if got := fn.VariadicType; got != want[fn.Name] {
			t.Errorf("%s VariadicType = %q, want %q", fn.Name, got, want[fn.Name])
		}
	}
}

func TestModule_recordsAreExposedInDeclarationOrder(t *testing.T) {
	module := lua.NewModule("probe").
		Record("document", "One item.", lua.RecordField{Name: "id", Type: "string"}).
		Record("results", "Outcome.", lua.RecordField{Name: "total", Type: "integer"})

	records := module.Records()
	if len(records) != 2 {
		t.Fatalf("got %d records, want 2", len(records))
	}

	if records[0].Name != "document" || records[0].Doc != "One item." {
		t.Errorf("record 0 = %+v, want document", records[0])
	}

	if len(records[0].Fields) != 1 || records[0].Fields[0].Name != "id" || records[0].Fields[0].Type != "string" {
		t.Errorf("document fields = %+v", records[0].Fields)
	}

	if records[1].Name != "results" {
		t.Errorf("record 1 = %q, want results", records[1].Name)
	}

	// Records() returns a copy: dropping an entry in it must not affect the
	// module's own declaration list.
	records[0] = nil

	if again := module.Records(); len(again) != 2 || again[0] == nil {
		t.Errorf("Records() handed out the module's own slice: %+v", again)
	}
}

func TestModule_fieldsAreExposedInDeclarationOrder(t *testing.T) {
	module := lua.NewModule("probe").
		Field("name", "string", "production").
		Field("retries", "integer", 3)

	fields := module.Fields()
	if len(fields) != 2 {
		t.Fatalf("got %d fields, want 2", len(fields))
	}

	if fields[0].Name != "name" || fields[0].Type != "string" || fields[0].Value != "production" {
		t.Errorf("field 0 = %+v", fields[0])
	}

	if fields[1].Name != "retries" || fields[1].Type != "integer" || fields[1].Value != 3 {
		t.Errorf("field 1 = %+v", fields[1])
	}

	// Fields() returns a copy: replacing an entry in it must not affect the
	// module's own declaration list.
	fields[0] = nil

	if again := module.Fields(); len(again) != 2 || again[0] == nil {
		t.Errorf("Fields() handed out the module's own slice: %+v", again)
	}
}

func TestModule_installSetsFieldsOnTheModuleTable(t *testing.T) {
	module := lua.NewModule("probe").
		Field("name", "string", "production").
		Field("limits", "table", map[string]any{"max": 10}).
		Func("echo", func(*lua.Call) (lua.Value, error) { return "ok", nil })

	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := module.Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	err := env.ExecString(`
		local probe = require("probe")

		if probe.name ~= "production" then error("name=" .. tostring(probe.name)) end
		if probe.limits.max ~= 10 then error("max=" .. tostring(probe.limits.max)) end

		local v, err = probe.echo()
		if err ~= nil then error(err) end
		if v ~= "ok" then error("v=" .. tostring(v)) end
	`, "probe_fields.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestModule_installReportsAnUnconvertibleField(t *testing.T) {
	// A channel has no Lua representation, so the loader raises a ScriptError
	// at require time naming the module and field.
	module := lua.NewModule("probe").
		Field("bad", "any", make(chan int)).
		Func("ping", func(*lua.Call) (lua.Value, error) { return "pong", nil })

	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := module.Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	// pcall keeps the raised error in the script rather than in the test.
	err := env.ExecString(`
		local ok, err = pcall(function() return require("probe") end)
		if ok then error("require accepted an unconvertible field") end
		if not string.find(tostring(err), "probe", 1, true) then error("unexpected message: " .. tostring(err)) end
	`, "probe_bad_field.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestModule_installRegistersFunctionsAndStub(t *testing.T) {
	bindings := &probeBindings{dep: &probeDep{value: "pong"}}
	module := newProbeModule(bindings)

	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := module.Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	if got := env.Types()["probe"]; got != module.Stub {
		t.Errorf("Types()[\"probe\"] = %q, want the module stub", got)
	}

	err := env.ExecString(`
		local probe = require("probe")
		local v, err = probe.ping()
		if err ~= nil then error(err) end
		if v ~= "pong" then error("v=" .. tostring(v)) end
	`, "probe_ping.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	if bindings.runs != 1 {
		t.Errorf("runs = %d, want 1", bindings.runs)
	}
}

func TestModule_installRejectsNilEnvironment(t *testing.T) {
	if err := newProbeModule(&probeBindings{}).Install(nil); err == nil {
		t.Error("Install(nil) returned nil error")
	}
}

func TestModule_errorBecomesNilMessageTuple(t *testing.T) {
	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := newProbeModule(&probeBindings{}).Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	err := env.ExecString(`
		local probe = require("probe")
		local v, err = probe.fail()
		if v ~= nil then error("value not nil: " .. tostring(v)) end
		if type(err) ~= "table" then error("err type=" .. type(err)) end
		if err.code ~= "internal" or err.kind ~= "internal" or err.visibility ~= "internal" then
			error("err metadata=" .. tostring(err.code) .. "," .. tostring(err.kind) .. "," .. tostring(err.visibility))
		end
		if err.message ~= "probe.fail: boom 7" or tostring(err) ~= "probe.fail: boom 7" then
			error("err=" .. tostring(err))
		end
	`, "probe_fail.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestModule_multiValueReturnBecomesTable(t *testing.T) {
	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := newProbeModule(&probeBindings{}).Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	err := env.ExecString(`
		local probe = require("probe")
		local t, err = probe.pair()
		if err ~= nil then error(err) end
		if type(t) ~= "table" then error("type=" .. type(t)) end
		if t[1] ~= "a" or t[2] ~= 2 then error("t[1]=" .. tostring(t[1])) end
	`, "probe_pair.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestModule_rawFunctionControlsTheStack(t *testing.T) {
	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := newProbeModule(&probeBindings{}).Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	err := env.ExecString(`
		local probe = require("probe")
		local a, b = probe.raw()
		if a ~= "x" or b ~= "y" then
			error("raw returned " .. tostring(a) .. ", " .. tostring(b))
		end
	`, "probe_raw.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestFunction_IsRaw_distinguishesRawAndTypedFunctions(t *testing.T) {
	module := lua.NewModule("probe").
		Func("typed", okHandler,
			lua.Params(lua.Required("key", "string")),
			lua.Returns("string", "string"),
		).
		Func("raw", nil, lua.Raw(func(*gopherlua.LState) int { return 0 }))

	functions := module.Functions()
	if len(functions) != 2 {
		t.Fatalf("module has %d functions, want 2", len(functions))
	}

	for _, fn := range functions {
		if want := fn.Name == "raw"; fn.IsRaw() != want {
			t.Errorf("%s IsRaw = %t, want %t", fn.Name, fn.IsRaw(), want)
		}
	}
}

func TestCall_typedArgumentsAndDefaults(t *testing.T) {
	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := newProbeModule(&probeBindings{}).Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	err := env.ExecString(`
		local probe = require("probe")

		local v = probe.echo("hi")
		if v ~= "hi" then error("echo=" .. tostring(v)) end

		if probe.sum(2, 3) ~= 5 then error("sum") end
		if probe.sum(2.9, 1) ~= 3 then error("sum truncation") end
		if probe.flip(true) ~= false then error("flip") end
		if probe.count({1, 2, 3}) ~= 3 then error("count") end
		if probe.has_fn(function() end) ~= true then error("has_fn") end

		local defaults = probe.opts()
		if defaults[1] ~= "dflt" or defaults[2] ~= 7 or defaults[3] ~= true or defaults[4] ~= 1.5 then
			error("defaults wrong")
		end

		local given = probe.opts("x", 1, false, 2.5)
		if given[1] ~= "x" or given[2] ~= 1 or given[3] ~= false or given[4] ~= 2.5 then
			error("given wrong")
		end

		local t = probe.passthrough({ name = "alice", n = 2 })
		if t.name ~= "alice" or t.n ~= 2 then error("passthrough wrong") end

		-- Lua's own string/number coercion is preserved: numbers are
		-- valid strings and numeric strings are valid numbers.
		if probe.echo(42) ~= "42" then error("echo number") end
		if probe.sum("2", "3") ~= 5 then error("sum numeric strings") end

		local coerced = probe.opts("x", "9")
		if coerced[2] ~= 9 then error("opts numeric string") end
	`, "probe_args.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestCall_inspectionAndOptionalTables(t *testing.T) {
	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := newProbeModule(&probeBindings{}).Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	err := env.ExecString(`
		local probe = require("probe")

		local empty = probe.inspect()
		if empty[1] ~= "probe.inspect" then error("name=" .. tostring(empty[1])) end
		if empty[2] ~= 0 then error("args=" .. tostring(empty[2])) end
		if empty[3] ~= false or empty[4] ~= false then error("absent values not nil") end
		if empty[5] ~= "nil" then error("type=" .. tostring(empty[5])) end

		local full = probe.inspect({ 1 }, function() end)
		if full[2] ~= 2 then error("args=" .. tostring(full[2])) end
		if full[3] ~= true or full[4] ~= true then error("present values lost") end
		if full[5] ~= "table" then error("type=" .. tostring(full[5])) end
	`, "probe_inspect.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestCall_argumentErrorsNameTheFunctionAndIndex(t *testing.T) {
	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := newProbeModule(&probeBindings{}).Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	err := env.ExecString(`
		local probe = require("probe")

		local _, err = probe.sum("nope", 1)
		if type(err) ~= "table" or err.message ~= "probe.sum: argument #1: expected integer, got string" then
			error("sum err=" .. tostring(err))
		end

		local _, err2 = probe.echo()
		if err2 == nil or err2.message ~= "probe.echo: argument #1: expected string, got nothing" then
			error("echo err=" .. tostring(err2))
		end

		local _, err3 = probe.count("nope")
		if err3 == nil or err3.message ~= "probe.count: argument #1: expected table, got string" then
			error("count err=" .. tostring(err3))
		end

		local _, err4 = probe.has_fn(1)
		if err4 == nil or err4.message ~= "probe.has_fn: argument #1: expected function, got number" then
			error("has_fn err=" .. tostring(err4))
		end
	`, "probe_arg_errors.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestFunc_withoutHandlerPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("Func with no handler or raw function did not panic")
		}
	}()

	lua.NewModule("bad").Func("nope", nil)
}

func TestParseDoc_splitsShortAndLong(t *testing.T) {
	tests := map[string]struct {
		source string
		short  string
		long   string
	}{
		"paragraphs": {"Short.\n\nLong body.", "Short.", "Long body."},
		"short only": {"Just short.", "Just short.", ""},
		"blank":      {"   ", "", ""},
		"multi-line": {"Short.\n\nLine one.\nLine two.", "Short.", "Line one.\nLine two."},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			short, long := lua.ParseDoc(tt.source)

			if short != tt.short || long != tt.long {
				t.Errorf("ParseDoc(%q) = (%q, %q), want (%q, %q)", tt.source, short, long, tt.short, tt.long)
			}
		})
	}
}

func TestFuncDoc_readsEmbeddedMarkdown(t *testing.T) {
	fsys := fstest.MapFS{
		"docs/get.md": &fstest.MapFile{Data: []byte("\n  Return a value.\n")},
	}

	if got := lua.FuncDoc(fsys, "get"); got != "Return a value." {
		t.Errorf("FuncDoc = %q", got)
	}
}

func TestFunc_withHandlerAndRawPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("Func with both a handler and a raw function did not panic")
		}
	}()

	lua.NewModule("bad").Func("nope", func(*lua.Call) (lua.Value, error) {
		return nil, nil
	}, lua.Raw(func(*gopherlua.LState) int { return 0 }))
}
