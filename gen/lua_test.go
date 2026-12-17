package gen_test

import (
	"embed"
	"strings"
	"testing"

	gopherlua "github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex/gen"
	"github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/lua/teal"
)

//go:embed testdata/*.tl
var variadicScripts embed.FS

// noop is the simplest handler a probe module function can carry; the
// renderer only reads descriptor metadata, never the handler.
func noop(*lua.Call) (lua.Value, error) { return nil, nil }

// probeModule builds a descriptor with the metadata shapes the renderer
// must handle: required and optional params, return tuples, and a function
// with no declared returns.
func probeModule() *lua.Module {
	m := lua.NewModule("probe")
	m.StubDoc = "Type stub for the `probe` Lua module installed by hex/probe/provider."

	return m.
		Func("ping", noop).
		Func("opt", noop,
			lua.Params(lua.Required("key", "string"), lua.Optional("ttl", "number")),
			lua.Returns("boolean", "string"),
		)
}

// documentedModule is probeModule plus the docs and tags the renderer emits:
// markdown prose (multi-line, with a paragraph break) and a function whose
// Doc is empty.
func documentedModule() *lua.Module {
	m := lua.NewModule("probe")
	m.StubDoc = "Type stub for the `probe` Lua module installed by hex/probe/provider."

	return m.
		Func("fetch", noop,
			lua.Doc("Fetch the value stored at `key`.\n\nReturns `(value, err)`: the value on a hit, or `(nil, message)` when the backend fails."),
			lua.Params(lua.Required("key", "string"), lua.Optional("ttl_seconds", "number")),
			lua.Returns("string", "string"),
		).
		Func("bare", noop)
}

// recordsModule declares an auxiliary Teal record that the module's own
// function signature references, so the renderer's record output is pinned.
func recordsModule() *lua.Module {
	m := lua.NewModule("probe")
	m.StubDoc = "Type stub for the `probe` Lua module installed by hex/probe/provider."
	m.Record("document", "One indexable item.\n\nCarries an id and a field map.",
		lua.RecordField{Name: "id", Type: "string"},
		lua.RecordField{Name: "fields", Type: "{string:string}"},
	)

	return m.Func("add", noop,
		lua.Params(lua.Required("documents", "{document}")),
		lua.Returns("integer", "string"),
	)
}

// variadicModule builds a descriptor with both variadic shapes the renderer
// must handle: a fixed parameter plus a typed tail, and a tail-only function
// whose type defaults to any.
func variadicModule() *lua.Module {
	m := lua.NewModule("probe")
	m.StubDoc = "Type stub for the `probe` Lua module installed by hex/probe/provider."

	return m.
		Func("sum", noop,
			lua.Doc("Add every trailing integer to `base`."),
			lua.Params(lua.Required("base", "integer")),
			lua.Variadic("integer"),
			lua.Returns("integer", "string"),
		).
		Func("collect", noop, lua.Variadic())
}

func TestRenderStub_emitsDeterministicTealStub(t *testing.T) {
	want := gen.GeneratedHeader + `

-- Type stub for the ` + "`probe`" + ` Lua module installed by hex/probe/provider.

local record probe
    ping: function()
    ---@param key string
    ---@param ttl number
    ---@return boolean
    ---@return string
    opt: function(key: string, ttl: number): (boolean, string)
end

return probe
`

	got, err := gen.RenderStub(probeModule())
	if err != nil {
		t.Fatalf("Render: %v", err)
	}

	if got != want {
		t.Errorf("Render output:\n%s\nwant:\n%s", got, want)
	}

	again, err := gen.RenderStub(probeModule())
	if err != nil {
		t.Fatalf("Render again: %v", err)
	}

	if again != got {
		t.Error("Render is not deterministic: two renders of the same descriptor differ")
	}
}

func TestRenderStub_emitsAuxiliaryRecordsAfterTheModuleRecord(t *testing.T) {
	want := gen.GeneratedHeader + `

-- Type stub for the ` + "`probe`" + ` Lua module installed by hex/probe/provider.

local record probe
    ---@param documents {document}
    ---@return integer
    ---@return string
    add: function(documents: {document}): (integer, string)
end

--- One indexable item.
---
--- Carries an id and a field map.
local record document
    id: string
    fields: {string:string}
end

return probe
`

	got, err := gen.RenderStub(recordsModule())
	if err != nil {
		t.Fatalf("Render: %v", err)
	}

	if got != want {
		t.Errorf("Render output:\n%s\nwant:\n%s", got, want)
	}
}

// fieldsModule declares a non-function module member (the env.name shape)
// next to a function, so the renderer's field output and ordering are pinned.
func fieldsModule() *lua.Module {
	m := lua.NewModule("probe")
	m.StubDoc = "Type stub for the `probe` Lua module installed by hex/probe/provider."

	return m.
		Field("name", "string", "production").
		Func("current", noop, lua.Returns("string", "string"))
}

func TestRenderStub_emitsFieldsBeforeFunctions(t *testing.T) {
	want := gen.GeneratedHeader + `

-- Type stub for the ` + "`probe`" + ` Lua module installed by hex/probe/provider.

local record probe
    name: string
    ---@return string
    ---@return string
    current: function(): (string, string)
end

return probe
`

	got, err := gen.RenderStub(fieldsModule())
	if err != nil {
		t.Fatalf("Render: %v", err)
	}

	if got != want {
		t.Errorf("Render output:\n%s\nwant:\n%s", got, want)
	}
}

func TestRenderStub_rejectsIncompleteFields(t *testing.T) {
	tests := []struct {
		name  string
		field *lua.Module
	}{
		{
			name: "field without a name",
			field: func() *lua.Module {
				m := lua.NewModule("probe")
				m.StubDoc = "Type stub for the `probe` Lua module."

				return m.Field("", "string", "x")
			}(),
		},
		{
			name: "field without a type",
			field: func() *lua.Module {
				m := lua.NewModule("probe")
				m.StubDoc = "Type stub for the `probe` Lua module."

				return m.Field("name", "", "x")
			}(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := gen.RenderStub(tt.field); err == nil {
				t.Error("Render returned nil error")
			}
		})
	}
}

func TestRenderStub_rejectsIncompleteRecords(t *testing.T) {
	t.Run("record without a name", func(t *testing.T) {
		m := lua.NewModule("probe")
		m.StubDoc = "Type stub for the `probe` Lua module."
		m.Record("", "Doc.", lua.RecordField{Name: "id", Type: "string"})

		if _, err := gen.RenderStub(m); err == nil {
			t.Error("Render accepted an auxiliary record with no name")
		}
	})

	t.Run("field without a type", func(t *testing.T) {
		m := lua.NewModule("probe")
		m.StubDoc = "Type stub for the `probe` Lua module."
		m.Record("document", "Doc.", lua.RecordField{Name: "id"})

		if _, err := gen.RenderStub(m); err == nil {
			t.Error("Render accepted an auxiliary record field with no type")
		}
	})
}

func TestRenderStub_emitsDocProseAndLuaDocTags(t *testing.T) {
	want := gen.GeneratedHeader + `

-- Type stub for the ` + "`probe`" + ` Lua module installed by hex/probe/provider.

local record probe
    --- Fetch the value stored at ` + "`key`" + `.
    ---
    --- Returns ` + "`(value, err)`" + `: the value on a hit, or ` + "`(nil, message)`" + ` when the backend fails.
    ---@param key string
    ---@param ttl_seconds number
    ---@return string
    ---@return string
    fetch: function(key: string, ttl_seconds: number): (string, string)
    bare: function()
end

return probe
`

	got, err := gen.RenderStub(documentedModule())
	if err != nil {
		t.Fatalf("Render: %v", err)
	}

	if got != want {
		t.Errorf("Render output:\n%s\nwant:\n%s", got, want)
	}
}

func TestRenderStub_emitsDeterministicVariadicSignatures(t *testing.T) {
	want := gen.GeneratedHeader + `

-- Type stub for the ` + "`probe`" + ` Lua module installed by hex/probe/provider.

local record probe
    --- Add every trailing integer to ` + "`base`" + `.
    ---@param base integer
    ---@vararg integer
    ---@return integer
    ---@return string
    sum: function(base: integer, ...: integer): (integer, string)
    ---@vararg any
    collect: function(...: any)
end

return probe
`

	got, err := gen.RenderStub(variadicModule())
	if err != nil {
		t.Fatalf("Render: %v", err)
	}

	if got != want {
		t.Errorf("Render output:\n%s\nwant:\n%s", got, want)
	}

	again, err := gen.RenderStub(variadicModule())
	if err != nil {
		t.Fatalf("Render again: %v", err)
	}

	if again != got {
		t.Error("Render is not deterministic: two renders of the same variadic descriptor differ")
	}
}

func TestRenderStub_variadicStubTypechecksCallers(t *testing.T) {
	stub, err := gen.RenderStub(variadicModule())
	if err != nil {
		t.Fatalf("Render: %v", err)
	}

	session := newTealSession(t, "probe", stub)

	t.Run("accepts a well-typed tail", func(t *testing.T) {
		if _, err := session.Compile(readScript(t, "variadic_accept.tl"), "variadic_accept.tl"); err != nil {
			t.Fatalf("Teal rejected a valid variadic call: %v", err)
		}
	})

	t.Run("rejects a mistyped tail", func(t *testing.T) {
		_, err := session.Compile(readScript(t, "variadic_reject.tl"), "variadic_reject.tl")
		if err == nil {
			t.Fatal("Teal accepted a string where the variadic tail is integer")
		}

		if !strings.Contains(err.Error(), "expected integer") {
			t.Errorf("error does not name the variadic type: %v", err)
		}
	})
}

// newTealSession returns a Teal session that resolves require(module) against
// stub, the way the REPL registers Environment.SetType stubs.
func newTealSession(t *testing.T, module, stub string) *teal.Session {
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

	if err := session.AddTypeStub(module, stub); err != nil {
		t.Fatalf("AddTypeStub: %v", err)
	}

	return session
}

// readScript reads one embedded Teal sample script.
func readScript(t *testing.T, name string) string {
	t.Helper()

	data, err := variadicScripts.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}

	return string(data)
}

func TestRenderStub_isByteStableWithDocs(t *testing.T) {
	module := documentedModule()

	first, err := gen.RenderStub(module)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}

	second, err := gen.RenderStub(module)
	if err != nil {
		t.Fatalf("Render again: %v", err)
	}

	if first != second {
		t.Error("Render is not byte-stable: two renders of the same documented descriptor differ")
	}
}

// TestRender_rejectsNonSnakeCaseNames proves the generator, not just the
// descriptor API, rejects camelCase Lua-visible names: Render calls
// Module.Validate, so a binding cannot commit a stub whose surface disagrees
// with the rest of the framework (ADR-0026).
func TestRenderStub_rejectsNonSnakeCaseNames(t *testing.T) {
	stubDoc := func(m *lua.Module) *lua.Module {
		m.StubDoc = "Type stub for the `probe` Lua module."

		return m
	}

	tests := map[string]struct {
		module *lua.Module
		want   string
	}{
		"module name": {
			module: stubDoc(lua.NewModule("stringUtils")),
			want:   `module name "stringUtils"`,
		},
		"function": {
			module: stubDoc(lua.NewModule("probe").Func("stringSlice", noop)),
			want:   `"stringSlice"`,
		},
		"parameter": {
			module: stubDoc(lua.NewModule("probe").Func("fetch", noop,
				lua.Params(lua.Required("ttlSeconds", "number")))),
			want: `"ttlSeconds"`,
		},
		"module field": {
			module: stubDoc(lua.NewModule("probe").Field("readOnly", "boolean", true)),
			want:   `"readOnly"`,
		},
		"record": {
			module: stubDoc(lua.NewModule("probe").Record("QueryResult", "Doc.",
				lua.RecordField{Name: "id", Type: "string"})),
			want: `"QueryResult"`,
		},
		"record field": {
			module: stubDoc(lua.NewModule("probe").Record("query_result", "Doc.",
				lua.RecordField{Name: "lastInsertId", Type: "integer"})),
			want: `"lastInsertId"`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := gen.RenderStub(tt.module)
			if err == nil {
				t.Fatalf("Render accepted a camelCase %s", name)
			}

			if !strings.Contains(err.Error(), "is not snake_case") {
				t.Errorf("error does not name the rule: %v", err)
			}

			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q does not identify %s", err, tt.want)
			}
		})
	}
}

func TestRenderStub_rejectsIncompleteDescriptors(t *testing.T) {
	noName := lua.NewModule("")
	noName.StubDoc = "Type stub."

	noDoc := lua.NewModule("nodoc")

	untypedParam := lua.NewModule("untyped")
	untypedParam.StubDoc = "Type stub."
	untypedParam.Func("broken", noop, lua.Params(lua.Required("key", "")))

	tests := []struct {
		name   string
		module *lua.Module
	}{
		{"nil module", nil},
		{"missing name", noName},
		{"missing StubDoc", noDoc},
		{"param without a type", untypedParam},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := gen.RenderStub(tt.module); err == nil {
				t.Error("Render returned nil error")
			}
		})
	}
}

func TestRenderStub_rejectsBlankVariadicType(t *testing.T) {
	m := lua.NewModule("probe")
	m.StubDoc = "Type stub for the `probe` Lua module."
	m.Func("collect", noop, func(f *lua.Function) { f.VariadicType = "   " })

	if _, err := gen.RenderStub(m); err == nil {
		t.Error("Render accepted a blank variadic type")
	}
}

func TestRenderStub_quotesReservedKeywordMembers(t *testing.T) {
	m := lua.NewModule("probe")
	m.StubDoc = "Type stub for the `probe` Lua module."
	m.Func("then", noop, lua.Params(lua.Required("expr", "string")))

	got, err := gen.RenderStub(m)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}

	if !strings.Contains(got, `["then"]: function(expr: string)`) {
		t.Errorf("stub does not quote reserved keyword member:\n%s", got)
	}

	L := gopherlua.NewState()
	t.Cleanup(L.Close)

	if err := teal.Load(L); err != nil {
		t.Fatalf("teal.Load: %v", err)
	}

	if err := teal.Check(L, got, "probe.d.tl"); err != nil {
		t.Fatalf("quoted stub is not valid Teal: %v", err)
	}
}
