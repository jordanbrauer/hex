package lua_test

import (
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/lua/conv"
)

// execOptions is the typed table argument used by the decode fixture.
type execOptions struct {
	Name    string   `lua:"name"`
	Timeout int      `lua:"timeout_ms"`
	Tags    []string `lua:"tags"`
}

// decodeBindings exercises Call.Decode and its variants.
type decodeBindings struct{}

func (b *decodeBindings) required(c *lua.Call) (lua.Value, error) {
	var opts execOptions
	if err := c.Decode(1, &opts); err != nil {
		return nil, err
	}

	return lua.Values{opts.Name, opts.Timeout, len(opts.Tags)}, nil
}

func (b *decodeBindings) optional(c *lua.Call) (lua.Value, error) {
	opts := execOptions{Name: "untouched"}

	if err := c.OptDecode(1, &opts); err != nil {
		return nil, err
	}

	return opts.Name, nil
}

func (b *decodeBindings) lenient(c *lua.Call) (lua.Value, error) {
	var opts execOptions
	if err := c.DecodeWith(1, &opts, conv.IgnoreUnknown()); err != nil {
		return nil, err
	}

	return opts.Name, nil
}

func (b *decodeBindings) optLenient(c *lua.Call) (lua.Value, error) {
	opts := execOptions{Name: "untouched"}

	if err := c.OptDecodeWith(1, &opts, conv.IgnoreUnknown()); err != nil {
		return nil, err
	}

	return opts.Name, nil
}

// recursiveOptions has a self-referential field, so a cyclic Lua table can
// reach conv.Decode through the Call helpers.
type recursiveOptions struct {
	Name string            `lua:"name"`
	Self *recursiveOptions `lua:"self"`
}

func (b *decodeBindings) recursive(c *lua.Call) (lua.Value, error) {
	var opts recursiveOptions
	if err := c.Decode(1, &opts); err != nil {
		return nil, err
	}

	return opts.Name, nil
}

// newDecodeModule is the stand-in binding package's New(bindings).
func newDecodeModule() *lua.Module {
	b := &decodeBindings{}

	return lua.NewModule("decode").
		Func("required", b.required,
			lua.Params(lua.Required("options", "{name:string, timeout_ms:integer, tags:{string}}")),
			lua.Returns("table", "string"),
		).
		Func("optional", b.optional,
			lua.Params(lua.Optional("options", "{name:string}")),
			lua.Returns("string", "string"),
		).
		Func("lenient", b.lenient,
			lua.Params(lua.Required("options", "{any}")),
			lua.Returns("string", "string"),
		).
		Func("opt_lenient", b.optLenient,
			lua.Params(lua.Optional("options", "{any}")),
			lua.Returns("string", "string"),
		).
		Func("recursive", b.recursive,
			lua.Params(lua.Required("options", "{name:string, self:{any}}")),
			lua.Returns("string", "string"),
		)
}

func TestCall_decodeBindsATableToAStruct(t *testing.T) {
	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := newDecodeModule().Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	err := env.ExecString(`
		local decode = require("decode")

		local v, err = decode.required({ name = "alice", timeout_ms = 300, tags = { "a", "b" } })
		if err ~= nil then error("err=" .. tostring(err)) end
		if v[1] ~= "alice" or v[2] ~= 300 or v[3] ~= 2 then
			error("decoded=" .. tostring(v[1]) .. "," .. tostring(v[2]) .. "," .. tostring(v[3]))
		end

		-- No tag: the Go field name is matched case-insensitively.
		local v2, err2 = decode.required({ NAME = "bob" })
		if err2 ~= nil then error("err2=" .. tostring(err2)) end
		if v2[1] ~= "bob" then error("name=" .. tostring(v2[1])) end
	`, "decode_required.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestCall_decodeErrorsNameFunctionArgumentAndPath(t *testing.T) {
	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := newDecodeModule().Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	err := env.ExecString(`
		local decode = require("decode")

		local function want(call, expected)
			local v, err = call()
			if v ~= nil then error("value not nil") end
			if type(err) ~= "table" then error("err type=" .. type(err)) end
			if err.code ~= "internal" or err.kind ~= "internal" then
				error("err metadata=" .. tostring(err.code) .. "," .. tostring(err.kind))
			end
			if err.message ~= expected or tostring(err) ~= expected then
				error("err=" .. tostring(err))
			end
		end

		want(function() return decode.required() end,
			"decode.required: argument #1: expected table, got nothing")

		want(function() return decode.required("nope") end,
			"decode.required: argument #1: expected table, got string")

		want(function() return decode.required({ timeout_ms = "300" }) end,
			"decode.required: argument #1: conv: decode: timeout_ms: want integer, got string")

		want(function() return decode.required({ surprise = 1 }) end,
			"decode.required: argument #1: conv: decode: unknown field \"surprise\"")
	`, "decode_errors.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestCall_optDecodeLeavesOutUntouchedWhenAbsent(t *testing.T) {
	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := newDecodeModule().Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	err := env.ExecString(`
		local decode = require("decode")

		local v = decode.optional()
		if v ~= "untouched" then error("absent changed out: " .. tostring(v)) end

		local given = decode.optional({ name = "alice" })
		if given ~= "alice" then error("given=" .. tostring(given)) end

		local _, err = decode.optional({ timeout_ms = "x" })
		if err == nil or err.message ~= "decode.optional: argument #1: conv: decode: timeout_ms: want integer, got string" then
			error("err=" .. tostring(err))
		end
	`, "decode_optional.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestCall_decodeWithIgnoreUnknown(t *testing.T) {
	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := newDecodeModule().Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	err := env.ExecString(`
		local decode = require("decode")

		local v, err = decode.lenient({ name = "alice", surprise = 1 })
		if err ~= nil then error("err=" .. tostring(err)) end
		if v ~= "alice" then error("v=" .. tostring(v)) end

		local absent = decode.opt_lenient()
		if absent ~= "untouched" then error("absent=" .. tostring(absent)) end

		local given, err2 = decode.opt_lenient({ name = "bob", surprise = 2 })
		if err2 ~= nil then error("err2=" .. tostring(err2)) end
		if given ~= "bob" then error("given=" .. tostring(given)) end
	`, "decode_lenient.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

// tailBindings exercises Call.Args and Call.ArgValues, the accessors a
// variadic handler uses to consume its trailing arguments.
type tailBindings struct{}

// join reads the fixed prefix, then every argument after it through Args.
func (b *tailBindings) join(c *lua.Call) (lua.Value, error) {
	prefix, err := c.String(1)
	if err != nil {
		return nil, err
	}

	parts := []string{prefix}

	for _, arg := range c.Args(2) {
		parts = append(parts, arg.String())
	}

	return strings.Join(parts, ","), nil
}

// count reports how many arguments the call supplied from index 1.
func (b *tailBindings) count(c *lua.Call) (lua.Value, error) {
	return int64(len(c.Args(1))), nil
}

// all reads from index 0, which Args clamps to 1.
func (b *tailBindings) all(c *lua.Call) (lua.Value, error) {
	return int64(len(c.Args(0))), nil
}

// convert turns the converted tail into one table result.
func (b *tailBindings) convert(c *lua.Call) (lua.Value, error) {
	args, err := c.ArgValues(1)
	if err != nil {
		return nil, err
	}

	return lua.Values(args), nil
}

// newTailModule is the stand-in binding package's New(bindings): each
// function declares a variadic tail so the metadata matches the runtime.
func newTailModule() *lua.Module {
	b := &tailBindings{}

	return lua.NewModule("tail").
		Func("join", b.join,
			lua.Params(lua.Required("prefix", "string")),
			lua.Variadic("string"),
			lua.Returns("string", "string"),
		).
		Func("count", b.count, lua.Variadic(), lua.Returns("integer", "string")).
		Func("all", b.all, lua.Variadic(), lua.Returns("integer", "string")).
		Func("convert", b.convert, lua.Variadic(), lua.Returns("table", "string"))
}

func TestCall_argsReadsTheVariadicTail(t *testing.T) {
	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := newTailModule().Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	err := env.ExecString(`
		local tail = require("tail")

		-- A fixed argument plus a tail: Args(2) starts after the prefix.
		local joined, err = tail.join("a", "b", "c")
		if err ~= nil then error("err=" .. tostring(err)) end
		if joined ~= "a,b,c" then error("joined=" .. tostring(joined)) end

		-- No tail at all is an empty slice, not an error.
		local alone, err2 = tail.join("a")
		if err2 ~= nil then error("err2=" .. tostring(err2)) end
		if alone ~= "a" then error("alone=" .. tostring(alone)) end

		-- An index below 1 is treated as 1.
		local clamped, err5 = tail.all("x", "y")
		if err5 ~= nil then error("err5=" .. tostring(err5)) end
		if clamped ~= 2 then error("clamped=" .. tostring(clamped)) end

		-- A caller-supplied nil is still an argument.
		local withNil, err4 = tail.count(nil)
		if err4 ~= nil then error("err4=" .. tostring(err4)) end
		if withNil ~= 1 then error("withNil=" .. tostring(withNil)) end
	`, "tail_args.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestCall_argValuesConvertsTheVariadicTail(t *testing.T) {
	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := newTailModule().Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	err := env.ExecString(`
		local tail = require("tail")

		local values, err = tail.convert(1, "two", true, { nested = { "x" } })
		if err ~= nil then error("err=" .. tostring(err)) end
		if values[1] ~= 1 or values[2] ~= "two" or values[3] ~= true then
			error("scalars=" .. tostring(values[1]) .. "," .. tostring(values[2]))
		end
		if values[4].nested[1] ~= "x" then error("table not converted") end

		-- A value lua/conv cannot represent names the failing position.
		local _, cerr = tail.convert(1, function() end)
		if cerr == nil or cerr.message ~= "tail.convert: argument #2: conv: unsupported Lua type function" then
			error("cerr=" .. tostring(cerr))
		end

		-- A caller-supplied nil converts to a nil entry, like Value(1).
		local nilTail, nerr = tail.convert(nil)
		if nerr ~= nil then error("nerr=" .. tostring(nerr)) end
		if nilTail[1] ~= nil then error("nil tail kept a value") end
	`, "tail_values.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestCall_decodeReportsCyclicTable(t *testing.T) {
	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := newDecodeModule().Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	err := env.ExecString(`
		local decode = require("decode")

		local cyclic = { name = "alice" }
		cyclic.self = cyclic

		local v, err = decode.recursive(cyclic)
		if v ~= nil then error("value not nil") end
		if err == nil or tostring(err) ~= "decode.recursive: argument #1: conv: decode: self: cyclic table" then
			error("err=" .. tostring(err))
		end
	`, "decode_cyclic.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}
