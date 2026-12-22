---
title: Lua bindings
summary: "How a package exposes itself to Lua: module descriptors, snake_case names, the (value, err) tuple, typed table arguments, generated Teal stubs, and the catalogue that keeps them honest."
aliases: [lua module, module descriptor, teal stubs, lua bindings, lua modules]
tags: [reference, lua]
verified_until: 2027-06-08
infobox:
  package: "`hex/lua`"
  generators: "`hex make lua`, `hex gen lua`"
  related: "[[Lua runtime]], [[Lua plugins]], [[REPL]], [[Model Lua projection]], [[Artifact generation]]"
---

# Lua bindings

Every Lua-visible piece of a hex application is a **module descriptor**: one
`New(bindings) *lua.Module` function per package, next to private handlers. The
descriptor is the single source of truth for runtime registration, Teal typing,
and, for framework modules, the module's section in **hex**(3) (ADR-0026 in
`docs/adr/0026-lua-binding-descriptors.md`).

The descriptor replaced three parallel lists — a `SetFuncs` map, a `.d.tl`
stub, and the provider's `SetType` call — with one Go value. The descriptor is
the one input the builder compiles into the runtime module and the generator
renders into LuaDoc, the Teal stub, and the manpage section.

Scaffold one with:

```bash
hex make lua <package>            # module, docs, placeholder stub, test
hex make lua <package> --provider # ...and a provider wired into app/boot.go
```

`hex make lua` also creates the application catalogue in `app/lua/catalog.go` and
mounts a visible `<bin> gen lua` command, so app-owned stubs are regenerated
from the application binary rather than from the hex CLI. The end-to-end flow
is at the bottom of this page; [[hex make]] and [[hex gen]] cover the command
surfaces.

## Package shape

A binding package lives under `hex/<pkg>/lua` in the framework (or `<pkg>/lua`
in an application):

```text
<pkg>/lua/
  module.go     # New(bindings) *lua.Module plus private handlers
  module.md     # module docs; first paragraph = short description
  docs/<fn>.md  # one markdown file per function
  <pkg>.d.tl    # generated Teal stub — never edit by hand
  lua_test.go   # black-box tests through the Lua stack
  provider/     # optional; installs the module (hex make lua --provider)
```

`module.go` follows the Cobra command package shape — a public `New` plus private
per-function handlers. The `cache` module's descriptor is a complete example (a
scaffold writes the same shape to `module.go`):

```go
//go:embed cache.d.tl
var TypeStub string

//go:embed module.md
var moduleMD string

//go:embed docs/*.md
var docsFS embed.FS

// New returns the module descriptor. It never dereferences Bindings, so
// New(Bindings{}) describes the module for stub generation.
func New(b Bindings) *hexlua.Module {
	short, long := hexlua.ParseDoc(moduleMD)

	m := hexlua.NewModule("cache")
	m.Short = short
	m.Long = long
	m.StubDoc = "Type stub for the `cache` Lua module installed by hex/cache/provider."
	m.Stub = TypeStub

	return m.Func("get", b.get,
		hexlua.Doc(hexlua.FuncDoc(docsFS, "get")),
		hexlua.Params(hexlua.Required("key", "string")),
		hexlua.Returns("string", "string"),
	)
}
```

Two rules keep generation safe:

- **Construction is schema-only.** `New(Bindings{})` must not touch the backend,
  open a connection, or run a handler. That is how `hex gen lua` describes a
  module without a live database, cache, or model.
- **Docs are real embedded files.** `module.md` and `docs/<fn>.md` are
  `//go:embed`-ed, so they are diffable and syntax-highlighted instead of Go
  string literals.

## The descriptor API

The symbols below use the package's Go name, `lua`, for `hex/lua`. The
framework's own code imports `hex/lua` as `hexlua` so that `lua` stays free for
gopher-lua; gopher-lua types keep their `lua.` prefix as they appear in the
source (`*lua.LTable`, `lua.LGFunction`). The snippets on this page follow the
`hexlua` convention.

| Symbol | Signature | Purpose |
|---|---|---|
| `lua.NewModule` | `func NewModule(name string) *Module` | Starts a descriptor. The name is the `require()` key. |
| `Module.Func` | `func (m *Module) Func(name string, handler Handler, opts ...FuncOption) *Module` | Adds a function and returns the module for chaining. Panics when neither a handler nor a `Raw` function is supplied, or both are. |
| `Module.Field` | `func (m *Module) Field(name, typ string, value any) *Module` | Declares a constant member such as `env.name`. |
| `Module.Record` | `func (m *Module) Record(name, doc string, fields ...RecordField) *Module` | Declares an auxiliary Teal record for a table shape. |
| `Module.Install` | `func (m *Module) Install(env *Environment) error` | Validates the descriptor, preloads the module, and registers its Teal stub with `SetType`. This is the call a provider makes. |
| `Module.Loader` | `func (m *Module) Loader() lua.LGFunction` | The raw preload loader, for a consumer that manages its own `Environment`. |
| `Module.Validate` | `func (m *Module) Validate() error` | Enforces the snake_case rule on every Lua-visible name. `Install` and the generator both call it. |
| `Module.Functions` | `func (m *Module) Functions() []*Function` | A copy of the function descriptors, in registration order. |
| `Module.Fields` | `func (m *Module) Fields() []*Field` | A copy of the field descriptors, in declaration order. |
| `Module.Records` | `func (m *Module) Records() []*Record` | A copy of the record descriptors, in declaration order. |

Module metadata is written on the struct: `Name`, `Short`, `Long`, `StubDoc`
(the opening comment of the generated stub and the **hex**(3) description), and
`Stub` (the embedded `.d.tl` source).

Function options:

| Symbol | Signature | Purpose |
|---|---|---|
| `lua.Doc` | `func Doc(text string) FuncOption` | The function's markdown documentation. |
| `lua.FuncDoc` | `func FuncDoc(fsys fs.FS, name string) string` | Reads `docs/<name>.md` from an embedded filesystem. A missing file panics — docs are build-time metadata. |
| `lua.ParseDoc` | `func ParseDoc(source string) (short, long string)` | Splits `module.md` into its first paragraph and the rest. |
| `lua.Params` | `func Params(params ...Param) FuncOption` | The argument schema, in Lua call order. |
| `lua.Required` | `func Required(name, typ string) Param` | A required argument. |
| `lua.Optional` | `func Optional(name, typ string) Param` | An optional argument. Stubs render it as a plain parameter; Teal has no optional-argument syntax. |
| `lua.Returns` | `func Returns(types ...string) FuncOption` | The Teal types of the `(value, err)` tuple. |
| `lua.Variadic` | `func Variadic(types ...string) FuncOption` | A trailing `...` tail, typed `any` by default. |
| `lua.Raw` | `func Raw(fn lua.LGFunction) FuncOption` | Installs a raw gopher-lua function instead of a typed handler. |

The descriptor types:

| Type | Shape |
|---|---|
| `lua.Value` | `any` — the Go value a handler returns; converted with `lua/conv`. |
| `lua.Values` | `[]any` — multiple logical return values; pushed as one Lua array table. |
| `lua.Handler` | `func(c *Call) (Value, error)` — the typed handler signature. |
| `lua.Param` | `{Name, Type, Optional, Doc}` — one argument's schema. |
| `lua.Function` | `{Name, Doc, Params, Returns, VariadicType}` plus private handler/raw fields. |
| `lua.Field` | `{Name, Type, Value}` — one constant module member. |
| `lua.Record` | `{Name, Doc, Fields}` — one auxiliary Teal record. |
| `lua.RecordField` | `{Name, Type}` — one field of a record. |

## Naming

Lua-visible identifiers are `snake_case`; Go names stay idiomatic. The rule covers
the module name, function names, module field names, parameter names, auxiliary
record names, and record field names — and `docs/<fn>.md` follows its function's
Lua name (`docs/string_slice.md`):

```go
m := hexlua.NewModule("config")

m.Func("string_slice", b.stringSlice, // Lua string_slice, Go stringSlice
	hexlua.Params(hexlua.Required("key", "string")),
	hexlua.Returns("{string}", "string"),
)
```

```lua
local mirrors, err = config.string_slice("app.mirrors")
```

The rule is part of the API (ADR-0026) and is enforced mechanically:
`lua.Module.Validate` rejects a non-snake_case name, `hex gen lua` fails instead
of writing a stub for a violating descriptor, and `Module.Install` returns the
same error when a provider installs one. There is no escape hatch: a camelCase or
PascalCase name is a descriptor bug, not a documented exception.

## The `(value, err)` convention

Handlers return `(hexlua.Value, error)`. The module builder turns that into Lua's
tuple: `(value, nil)` on success and `(nil, errTable)` on failure. The handler
runs inside a callback boundary: a panic is recovered and becomes a canonical
internal error (`lua.recovered_panic`) in the tuple rather than escaping, and a
canonical `*errors.Error` or custom `Coded`/`Kinded`/`Fielded` error is converted
through the `hex/lua` conversion seam (`ErrorInfoOf`/`ErrorToLua`/`ErrorFromLua`)
into an immutable structured Lua error table preserving `code`, `kind`,
`message`, `fields`, `attrs`, `details`, `retryability`, and `visibility`.
Plain Go errors become internal structured tables with their local message
for the trusted Lua caller; raw Lua errors map canonically with the traceback
kept local and never encoded in the table.

`err` moving from a string to a table is the deliberate **pre-1.0 ABI change**
(ADR-0036/doc-15): `err ~= nil` and `tostring(err)` keep working, while code
that used string operations must use `err.message` or `tostring(err)`.
`require("errors")` builds and inspects the same tables (`:with`, `:wrap`,
`errors.is`, `errors.raise`) — see [[Errors]].

```go
// get: cache.get(key) -> (value, err)
func (b Bindings) get(c *hexlua.Call) (hexlua.Value, error) {
	key, err := c.String(1)
	if err != nil {
		return nil, err
	}

	value, hit, getErr := b.Cache.Get(b.ctx(), key)
	if getErr != nil {
		return nil, c.Errorf("%v", getErr)
	}

	if !hit {
		return nil, nil // a miss is (nil, nil) — distinct from a broken backend
	}

	return string(value), nil
}
```

Lua callers always read two results:

```lua
local value, err = cache.get("greeting")
if err ~= nil then
	error(err) -- err is a structured table; tostring(err) and err.message render it
end
```

Multiple logical return values travel in one table (`lua.Values`), and
`c.Errorf` prefixes a handler error with the module-qualified function name. Use
`lua.Raw` only when the tuple convention genuinely cannot express a function's
stack behaviour (see [Raw functions](#raw-functions)); a raw function must
declare `Params`/`Returns` so the generator can still describe it.

## The `Call` API

`Call` is one invocation. Argument indexes follow Lua's convention: the first
argument is `1`. Missing and `nil` arguments are both treated as absent, and the
typed accessors return errors instead of raising Lua errors, so a handler can
pass them back through the tuple.

| Symbol | Signature | Notes |
|---|---|---|
| `Call.Name` | `func (c *Call) Name() string` | Module-qualified name, e.g. `cache.get`. |
| `Call.NumArgs` | `func (c *Call) NumArgs() int` | Number of arguments supplied. |
| `Call.Arg` | `func (c *Call) Arg(n int) lua.LValue` | The raw value; absent is `LNil`. |
| `Call.Args` | `func (c *Call) Args(from int) []lua.LValue` | The tail from `from` to the end, for variadic handlers. |
| `Call.ArgValues` | `func (c *Call) ArgValues(from int) ([]any, error)` | The tail converted with `lua/conv`; an error names the failing position. |
| `Call.String` | `func (c *Call) String(n int) (string, error)` | Lua strings and numbers (rendered with Lua's rules). |
| `Call.Int` | `func (c *Call) Int(n int) (int64, error)` | Truncates a fractional part; accepts numeric strings. |
| `Call.Number` | `func (c *Call) Number(n int) (float64, error)` | Accepts numeric strings. |
| `Call.Bool` | `func (c *Call) Bool(n int) (bool, error)` | Requires a Lua boolean. |
| `Call.Table` | `func (c *Call) Table(n int) (*lua.LTable, error)` | Requires a table. |
| `Call.Function` | `func (c *Call) Function(n int) (*lua.LFunction, error)` | Requires a function. |
| `Call.Value` | `func (c *Call) Value(n int) (any, error)` | Converts with `lua/conv`; a table becomes `map[string]any` or `[]any`. |
| `Call.OptString` | `func (c *Call) OptString(n int, def string) (string, error)` | The default when the argument is absent. |
| `Call.OptInt` | `func (c *Call) OptInt(n int, def int64) (int64, error)` | As above. |
| `Call.OptNumber` | `func (c *Call) OptNumber(n int, def float64) (float64, error)` | As above. |
| `Call.OptBool` | `func (c *Call) OptBool(n int, def bool) (bool, error)` | As above. |
| `Call.OptTable` | `func (c *Call) OptTable(n int) (*lua.LTable, error)` | `nil` when absent. |
| `Call.OptFunction` | `func (c *Call) OptFunction(n int) (*lua.LFunction, error)` | `nil` when absent. |
| `Call.Decode` | `func (c *Call) Decode(n int, out any) error` | Binds a table argument into a typed Go value. |
| `Call.DecodeWith` | `func (c *Call) DecodeWith(n int, out any, opts ...conv.DecodeOption) error` | `Decode` with options such as `conv.IgnoreUnknown()`. |
| `Call.OptDecode` | `func (c *Call) OptDecode(n int, out any) error` | Leaves `out` untouched when the argument is absent. |
| `Call.OptDecodeWith` | `func (c *Call) OptDecodeWith(n int, out any, opts ...conv.DecodeOption) error` | The combination of the two. |
| `Call.Errorf` | `func (c *Call) Errorf(format string, args ...any) error` | Formats an error prefixed with the module-qualified function name. |
| `Call.L` | `*lua.LState` | Escape hatch for handlers that need more than the accessors. |

Argument errors read like `cache.get: argument #1: expected string, got number`.
`Decode` errors add the field path; the conversion rules are on
[[Lua runtime]].

## Typed table arguments

A Lua table argument can be decoded into a typed Go struct, so options do not
arrive as a raw `*lua.LTable`. This is adapted from the `ai` module's descriptor
and handler, whose optional third argument is a complete example:

```go
// askOptions is the typed shape of ai.ask's optional third argument. Every
// field is a pointer so an absent key leaves the corresponding ai.Call field
// nil — the AI call's own default applies — rather than zeroing it.
type askOptions struct {
	Temperature *float64 `lua:"temperature"`
	TopP        *float64 `lua:"top_p"`
	MaxTokens   *int64   `lua:"max_tokens"`
	Tools       []string `lua:"tools"`
}

// Inside the handler: decode the optional table, then translate it.
var opts askOptions
if err := c.OptDecodeWith(3, &opts, conv.IgnoreUnknown()); err != nil {
	return nil, err
}

options := ai.Call{
	Temperature:     opts.Temperature,
	TopP:            opts.TopP,
	MaxOutputTokens: opts.MaxTokens,
	ActiveTools:     opts.Tools,
}
```

```lua
local reply, err = ai.ask("conversation-1", "Summarize RFC 9110", { max_tokens = 200 })
```

`Call.Decode` (and its `OptDecode`/`DecodeWith` variants) uses `lua` struct tags
with a case-insensitive field-name fallback, `lua:"-"` to skip a field, nested
structs, slices and maps, and pointers as absent. Two behaviours are deliberate:

- **Unknown keys are errors.** A typo in a script fails loudly. Pass
  `conv.IgnoreUnknown()` to `DecodeWith`/`OptDecodeWith` when a table may carry
  extra keys, as `ai.ask` does.
- **No string↔number coercion.** A Lua string never becomes an integer field and
  a number never becomes a string field; integer fields also reject fractional
  values. Errors carry the field path — for example
  `options: unknown field "timout"` or `options.timeout_ms: want integer, got string`
  — and the handler prefixes the function name and argument position.

Teal record types are not generated from Go structs: a descriptor's `Param.Type`
stays an explicit Teal type string (often `{string:any}`), and larger table
shapes are declared as auxiliary records (see below), while the Go side is fully
typed.

## Variadic arguments

A function can declare a trailing `...` argument with `hexlua.Variadic`. The type
is a Teal type string, like `Param.Type`, and defaults to `any`:

```go
m.Func("query", b.query,
	hexlua.Params(hexlua.Required("sql", "string")),
	hexlua.Variadic(),           // ...: any
	hexlua.Returns("table", "any"),
)

m.Func("sum", b.sum,
	hexlua.Params(hexlua.Required("base", "integer")),
	hexlua.Variadic("integer"),  // ...: integer
	hexlua.Returns("integer", "any"),
)
```

```teal
local record probe
    query: function(sql: string, ...: any): (table, any)
    sum: function(base: integer, ...: integer): (integer, any)
end
```

Handlers read the tail with `Call.Args(from)`, which returns the raw
`lua.LValue`s from `from` to the end, or `Call.ArgValues(from)`, which converts
the tail with `lua/conv` (tables become `map[string]any` or `[]any`) and names
the failing position on error:

```go
func (b Bindings) sum(c *hexlua.Call) (hexlua.Value, error) {
	base, err := c.Int(1)
	if err != nil {
		return nil, err
	}

	tail, err := c.ArgValues(2)
	if err != nil {
		return nil, err
	}

	for _, value := range tail {
		base += value.(int64)
	}

	return base, nil
}
```

An index below 1 is treated as 1, and a call with no tail yields an empty slice,
so no `GetTop`/`Get` loop or length guard is needed. The variadic type is a Teal
type string, not a Lua-visible identifier: the snake_case rule does not apply to
it. A generated stub renders it as `...: <type>` in the signature plus a
`---@vararg <type>` LuaDoc tag above it.

## Module fields

A module can expose a constant next to its functions with `lua.Module.Field` —
the Lua-visible counterpart of a Go struct field rather than a method. A field
carries its Lua-visible name, its Teal type, and the Go value the loader converts
with `lua/conv`:

```go
m := hexlua.NewModule("env")
m.Field("name", "string", string(b.Environment))
m.Func("current", b.current,
	hexlua.Params(),
	hexlua.Returns("string", "string"),
)
```

```teal
local record env
    name: string
    current: function(): (string, any)
end
```

Declared fields render **before** the functions, in declaration order, and
`Module.Loader` sets each one on the module table, so `env.name` needs no call.
The value is read from `Bindings` when `New` builds the descriptor — static
metadata, which is what keeps `New(Bindings{})` safe for `hex gen lua`. A value
`lua/conv` cannot represent is a descriptor bug: requiring the module raises a
Lua error naming the module and field.

Use a field for data (`env.name`); use a function when the value is computed,
fallible, or needs arguments.

## Auxiliary records

A function signature can name a table shape — `{ai_response}`, `query`,
`results` — by declaring that shape on the descriptor with
`lua.Module.Record`. The generator renders each record **after** the module's own
record, in declaration order, so the stub's leading comment block stays the
module description **hex**(3) reads; **hex**(3) lists the records under
**TYPES**:

```go
m.Record("ai_usage", hexlua.FuncDoc(docsFS, "ai_usage"),
	hexlua.RecordField{Name: "input_tokens", Type: "integer"},
	hexlua.RecordField{Name: "output_tokens", Type: "integer"},
	hexlua.RecordField{Name: "total_tokens", Type: "integer"},
).Record("ai_response", hexlua.FuncDoc(docsFS, "ai_response"),
	hexlua.RecordField{Name: "text", Type: "string"},
	hexlua.RecordField{Name: "usage", Type: "ai_usage"},
	hexlua.RecordField{Name: "steps", Type: "integer"},
)
```

```teal
local record ai_usage
    input_tokens: integer
    output_tokens: integer
    total_tokens: integer
end

local record ai_response
    text: string
    usage: ai_usage
    steps: integer
end
```

The record's markdown `Doc` (read from `docs/<record>.md`, like a function's)
becomes `---` prose above `local record`, and its field types participate in Teal
type-checking exactly like the function signatures: passing `{steps = "two"}` where
`{ai_response}` is expected fails to compile.

Records are hand-declared metadata, like `Param.Type`, and stay in sync with the
`lua:"…"` tags the handler decodes into. Deriving them from Go structs is not
implemented; a record is part of the descriptor the package author writes.

## Raw functions

`lua.Raw` installs a `lua.LGFunction` in place of a typed `Handler`. Use it when
the `(value, err)` tuple cannot express the function's stack behaviour — pushing
a variable number of results, or calling a Lua callback and consuming its return
value. `db.transaction` is the one framework case:

```go
m.Func("transaction", nil,
	hexlua.Raw(b.transaction),
	hexlua.Doc(hexlua.FuncDoc(docsFS, "transaction")),
	hexlua.Params(hexlua.Required("callback", "function(tx: db): any")),
	hexlua.Returns("any", "string"),
)
```

A raw function owns its own push count, error handling, and panic behavior: it
is invoked inside the caller's protected Lua call, but `Module.bind` does not add
tuple recovery around it, so it must not let a panic or stack imbalance escape.
It must still declare `Params` and `Returns`: those are the only way the
generator can describe its surface, and without them the stub would claim the
function takes no arguments and returns nothing. `Function.IsRaw` exposes the
distinction, and the framework catalogue test rejects a catalogued raw function
that declares no `Params`/`Returns`.

Raw is the exception, not a shortcut around the convention. If a typed handler
can express the behaviour, write one — the tuple, `Decode`, and the error
prefixes come for free.

## Adding a function

1. Write the handler as a method on `Bindings`. Read arguments through `Call`'s
   typed accessors (`String`, `Int`, `Number`, `Bool`, `Table`, `Function`,
   `Value`, `Decode`, and their `Opt*` siblings) and return `(value, err)`.
2. Add `docs/<fn>.md` describing the arguments, returns, and failure cases. Keep
   the first paragraph to one line — it becomes the function's short description.
3. Register it in `New` with its schema: `hexlua.Doc(hexlua.FuncDoc(docsFS,
   "<fn>"))`, `hexlua.Params(...)` and `hexlua.Returns(...)`. Parameter names,
   types, and return types are what the Teal stub renders, so they are part of
   the public API.
4. Test it through the Lua stack in `lua_test.go` (a black-box `lua_test`
   package): install the module on `hexlua.New()`, then call it from a
   `require`-ing script.
5. Regenerate the stub and run the drift gate. The command depends on which
   catalogue lists the module:

   ```bash
   myapp gen lua    # in an application: writes app-owned stubs from app/lua/catalog.go
   hex gen lua      # in the hex repo: writes every framework stub
   just lua-check   # in the hex repo: fails if a <pkg>.d.tl is stale, untracked, or has no catalogue Target
   ```

## Generated stubs carry the docs

An excerpt of a generated stub, which is a Teal record that repeats the
descriptor metadata:

```teal
local record config
    --- Read `key` as a string.
    ---
    --- A missing key yields the empty string, not an error.
    ---@param key string
    ---@return string
    ---@return any
    string: function(key: string): (string, any)
end

return config
```

Each function's `docs/<fn>.md` markdown becomes `---` prose, followed by LuaDoc
tags — `---@param <name> <type>` per parameter, `---@vararg <type>` for a
variadic tail, and `---@return <type>` per return entry. Optional parameters get
the same `---@param` tag, because Teal has no optional-argument syntax to
advertise.

The tags are documentation only. The Teal compiler ignores comments and
**hex**(3) renders signatures, so they add no type-checking behaviour; they keep
the prose and type surface next to each field in the generated file. The file
opens with a generated-code header and is never edited by hand.

The error slot in a `(value, err)` stub is typed `any` (a structured Lua error
table or `nil` at runtime). Teal auxiliary records are file-local, so the full
`error`, `field_error`, and `options` records live in the `errors` module stub
and are available when a script calls `local errors = require("errors")`; see
[[Errors]].

**hex**(3) is the installed-version reference for the framework surface: `man
hex 3` lists every module, function signature, module field, and auxiliary
record `framework.Catalog()` describes. An application's own modules are
catalogued for stub generation only; its `gen lua` command is `LuaOnly` and does
not render a manpage. Regenerating the framework stubs and the manpage from one
descriptor is what keeps the two from drifting.

## The stub catalogue

Every stub is produced from a generation catalogue — a `[]gen.Entry`, one entry
per module, pairing a descriptor constructor with the stub's path. An entry with
**no target is read-only**: it documents the module in the Lua reference but
`gen lua` never writes it, because the stub is committed and embedded somewhere
else.

Two catalogues exist:

- **Framework** — `hex/gen/framework`. `Catalog()` lists every framework module
  with the path its committed stub lives at, so the hex CLI can regenerate them;
  `ReadOnly()` returns the same modules with no targets, for applications that
  reference them without rewriting them.
- **Application** — `app/lua/catalog.go` (package `applua`), created by
  `hex make lua`. It starts from `framework.ReadOnly()` and appends the
  application's own modules, each with a target:

  ```go
  func Catalog() []gen.Entry {
      return append(framework.ReadOnly(),
          gen.Entry{
              Module: func() *lua.Module { return paymentlua.New(paymentlua.Bindings{}) },
              Target: "payment/lua/payment.d.tl",
          },
          // hex:lua-modules
      )
  }
  ```

  `hex make lua <package>` adds each new entry above the `hex:lua-modules`
  marker, so entries accumulate. Framework modules arrive from
  `framework.ReadOnly()` and carry no target, so running the application's
  generator never touches their embedded stubs; filter the slice to drop one
  this app does not script:

  ```go
  entries := slices.DeleteFunc(framework.ReadOnly(), func(e gen.Entry) bool {
      return e.Module().Name == "site"
  })
  ```

  The application's own entries are literal values in the file: comment one out
  or delete it to drop that module, the same comment/remove habit as the
  provider list in `app/boot.go`.

The app's `gen lua` command is scaffolded in `app/command/lua_gen.go` and mounted
above `// hex:commands` in `app/command/root.go`:

```go
func LuaGen(root *cobra.Command) *cobra.Command {
	return gen.New(gen.Options{
		Root:    root,
		LuaOnly: true,
		Lua:     gen.LuaOptions{Entries: applua.Catalog()},
	})
}
```

`just lua-check` compares `git status` for `*.d.tl` rather than `git diff`, so it
also fails when generation writes a stub that is not tracked yet: cataloguing a
new module creates `<pkg>/lua/<module>.d.tl`, and forgetting the `git add` fails
the gate instead of slipping through. It also runs
`go run ./gen/framework/cmd/luacheck`, which fails naming any tracked
`<pkg>/lua/*.d.tl` whose path has no `gen.Entry` Target — an orphan left after
a catalogue entry or Target changes, which regeneration leaves alone. CI's
`docs` job runs the same checks inline, so both an untracked stub and an orphan
fail the build. `man-check` keeps its `git diff` form: the manpage generator
writes a fixed page set (`hex.1.md`, `hex.3.md`), so it has no
untracked-new-page case.

For the framework catalogue, two tests in `gen/framework` keep it complete — they
run in `go test ./...`, so the CI `test` job covers them:

- `TestCatalog_coversEveryDescriptorBackedBindingPackage` scans the repository's
  top-level `<pkg>/lua` packages with `go/parser` and fails when one declares
  `func New(...) *lua.Module` (or `*hexlua.Module`) but has no entry in
  `gen/framework.Catalog()`. The module name is assumed to equal the package
  directory, which holds for every framework binding today.
- `TestCatalog_rawFunctionsDeclareStubMetadata` fails when a catalogued module
  declares a `lua.Raw` function with neither `Params` nor `Returns`: a raw
  function owns its Lua stack behaviour, so the generator has nothing to render
  and the stub would silently claim the function takes no arguments and returns
  nothing.

## Model-projected modules

Model actions do not require hand-written Lua descriptors. [[Model Lua projection|hex/model/lua]] programmatically builds `*lua.Module` descriptors
from the cached `ModelSchema` and `Action` catalog: one module per model named
after its collection (`widgets`), snake_case action functions, model/input/query
records, and `(value, err)` handlers that call the shared `model.Dispatcher`.
`hex/model/lua/provider` installs them on the shared environment during Boot
and sets each module's `Stub` via `gen.RenderStub`.

These generated descriptors use the same descriptor API and `gen.Entry`
catalogue as manual modules. An app can list model entries beside manual
application descriptors (and `framework.ReadOnly()`), render their Teal stubs
with `gen lua` without a database, and install manual and model modules on the
same environment in either order. Manual framework and application descriptors
remain fully compatible — the adapter never replaces another module's name.
See [[Model Lua projection]] for construction, records, and catalogue details.

Scripts and template mixins are not Models: scripts call modules, and view
template scripts/mixins are scoped rendering helpers, not domain/action
definitions. See [[Model Lua projection]] for that boundary.

## Provider wiring

`hex make lua <package> --provider` writes `<pkg>/lua/provider/provider.go`,
which installs the module in `Register`:

```go
func (p *Provider) Register(app provider.Application) error {
	env, err := container.Make[*hexlua.Environment](app, "lua")
	if err != nil || env == nil {
		return nil // no shared Lua environment: silent no-op
	}

	return <pkg>lua.New(<pkg>lua.Bindings{}).Install(env)
}
```

The soft no-op matters: a hex app that never uses Lua still boots. The
foundational modules — `config`, `env`, `errors`, `events`, and `log` — are installed by
`hex/lua/provider` (with `config` a silent no-op until a `*config.Store` is
bound); `queue` is installed by `hex/queue/provider`, and `policy` by
`hex/policy/provider`, when a shared environment exists. The `policy` module is
read-only: scripts enforce decisions and read roles, while policy and role
mutation stays Go-side on the enforcer.

The generator also registers the provider above the `// hex:providers` marker in
`app/boot.go` with an aliased import (its package is `provider`, which would
otherwise collide with the app's own `app/provider`). When the marker is missing,
the generator leaves `app/boot.go` untouched and prints the import and
registration snippet instead.

Wiring is preflighted before any file is written. An `app/boot.go` that carries
the marker but cannot hold the wiring — a single-line `import "x"` with no
import block, or the marker above a one-line `func Boot(...) error { ... }` —
makes `hex make lua --provider` fail up front with a message saying no files were
written, so a rejected run never leaves a partial scaffold. Reshape `Boot` into
the multi-line `Register(...)` form `hex init` scaffolds (or register the
provider by hand) and rerun; `--dry-run` reports the same rejection without
touching disk.

## End-to-end consumer flow

```bash
# 1. Scaffold the binding package, its provider, and the app catalogue entry;
#    mount the visible `gen lua` command.
hex make lua payment --provider

# 2. The catalogue imports hex/gen/framework, which references the framework's
#    binding packages; record them in this module's graph.
go mod tidy

# 3. The provider is registered above // hex:providers in app/boot.go, so the
#    shared Lua environment installs the module at boot. In Teal mode each
#    installed module is already a typed global.
myapp repl --mode teal
# > payment.greet("World")            --> "Hello, World!"

# 4. After changing the descriptor (module.go), regenerate this app's stubs.
#    Only app-owned stubs are written; framework stubs stay embedded in hex.
myapp gen lua                       # → payment/lua/payment.d.tl

# 5. Commit the regenerated stub. Teal callers type-check against it: the REPL's
#    Teal mode registers each installed stub on the environment.
myapp repl --mode teal
```

```text
myapp(tl)> payment.greet("World")
Hello, World!
myapp(tl)> global greeting, err = payment.greet("World")
myapp(tl)> print(greeting)
Hello, World!
```

`greet` returns `(value, err)`, so assigning both and checking `err` is the
idiomatic call. `global` keeps the values across lines; a `local` would die with
its chunk.

In the hex repository, cataloguing a binding and running `just lua` (or
`hex gen lua`) replaces its stub; `just lua-check` fails when a `<pkg>.d.tl` is
stale, untracked, *or* has no catalogue Target, and the `gen/framework`
catalogue tests fail when a
descriptor-backed binding package has no catalogue entry. A scaffolded binding
starts with a placeholder stub that already carries the example function's
signature, so the package builds and Teal type-checks immediately; regenerating
it is what needs the catalogue entry, which `hex make lua` writes for you.

## Failure modes and concurrency

| Situation | Result |
|---|---|
| A Lua-visible name is not snake_case | `Module.Validate` fails; `Install` returns the error and `gen lua` refuses to render the stub. |
| A handler returns an error | The caller sees `(nil, errTable)`: a structured Lua error table carrying code, kind, message, fields, attrs, details, retryability, and visibility through the conversion seam. |
| A handler panics | Recovered at the callback boundary and returned as a canonical internal `(nil, errTable)` tuple with the local message; traceback/stack stays local and never escapes or enters the table. |
| A raw function panics | Not tuple-wrapped (raw owns its stack); the outer protected Lua call reports `lua.callback_panic` or the last-resort recover reports `lua.recovered_panic`. |
| A handler's return value `lua/conv` cannot represent | The caller sees `(nil, errTable)` whose rendered message is `"<module>.<fn>: conv: …"`. |
| A module `Field` value `lua/conv` cannot represent | Requiring the module raises a Lua error naming the module and field. |
| `docs/<fn>.md` is missing | `FuncDoc` panics at startup or test time; docs are build-time metadata, not runtime fallbacks. |
| The committed stub is stale | `just lua-check` (and CI's `docs` job) fails on the `*.d.tl` status entry. |
| A tracked `<pkg>/lua/*.d.tl` has no catalogue Target | `luacheck` in `just lua-check` (and CI's `docs` job) fails naming the orphan file. |
| A descriptor-backed binding package is missing from the catalogue | The `gen/framework` completeness test fails in `go test ./...`. |
| A raw function has no `Params`/`Returns` | The catalogue test fails; the generated stub would describe the wrong surface. |

Handlers run on the calling goroutine, on the app's single `LState`. The state is
not safe for concurrent use, so an app that lets more than one goroutine call a
module must serialise those calls. `ai` and `db` expose a `Bindings.Mutex` for
exactly this: the module locks around each backend call while the surrounding
`Environment` stays shared. A module that does not expose such a guard inherits
the caller's obligation; asynchronous event/actor handlers must marshal calls to
an owner loop instead of touching Lua directly. Lua is trusted per decision-6,
and recover cannot stop infinite loops, OOM, fatal runtime errors, or
unsynchronized state access — use budgets, isolation, or serialization. The
runtime's threading rules and limits are on [[Lua runtime]].

## Runtime, REPL, and scripts

A provider that installs a module on the shared `lua` environment makes it
available to `require()` in the [[REPL]] and in any script run through the same
environment, including embedded `app/repl` hook scripts. Generated Teal stubs
are registered with `Environment.SetType`, and the REPL's Teal session writes
them onto its `package.path`, so Teal mode type-checks `require("<module>")` and
pre-declares each installed module as a typed global.

That is a session feature, not a property of every Teal file: a `.tl` script run
through `LoadString`/`ExecFile` (including `hex run`) does not load
`Environment.Types()`, so `require("db")` fails to type-check outside the REPL.
The conversion layer, session behaviour, and one-state-per-goroutine rules are on
[[Lua runtime]]. For a command that lives in its own script and environment rather than the
shared one, see [[Lua plugins]]. The `require("repl")` module is different from
a binding module: it is the UI-only hook surface installed by `hex/repl/lua`
(see [[REPL Lua hooks]]), not a framework binding descriptor.

## References

- GoDoc: [`hex/lua`](https://pkg.go.dev/github.com/jordanbrauer/hex/lua),
  [`hex/lua/conv`](https://pkg.go.dev/github.com/jordanbrauer/hex/lua/conv),
  [`hex/gen`](https://pkg.go.dev/github.com/jordanbrauer/hex/gen),
  [`hex/gen/framework`](https://pkg.go.dev/github.com/jordanbrauer/hex/gen/framework)
- ADR-0026 (`docs/adr/0026-lua-binding-descriptors.md`) — the descriptor model,
  the tuple convention, snake_case names, and generated stubs.
- Manpage: **hex**(3) for the framework module surface.
- Tests: `<pkg>/lua/lua_test.go` in each binding package,
  `gen/lua_test.go`, `gen/framework/catalog_test.go`,
  `gen/framework/completeness_test.go`
- Related: [[Artifact generation]], [[Lua runtime]], [[Lua plugins]], [[REPL]],
  [[Providers]], [[Model Lua projection]], [[Lua scripting and REPL]]
