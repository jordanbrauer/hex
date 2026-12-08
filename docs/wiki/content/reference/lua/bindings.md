---
title: Lua bindings
summary: "How a package exposes itself to Lua: module descriptors, snake_case names, the (value, err) tuple, typed table arguments, records, and generated Teal stubs."
aliases: [lua module, module descriptor, teal stubs]
tags: [reference, lua]
verified_until: 2027-06-08
infobox:
  package: "`hex/lua`"
  generators: "`hex make lua`, `hex gen lua`"
  related: "[[REPL]]"
---

# Lua bindings

Every Lua-visible piece of a hex application is a **module descriptor**: one
`New(bindings) *lua.Module` function per package, next to private handlers. The
descriptor is the single source of truth for runtime registration, Teal typing,
and the `hex(3)` manpage (ADR-0026 in `docs/adr/0026-lua-binding-descriptors.md`).

Scaffold one with:

```bash
hex make lua <package>            # module, docs, placeholder stub, test
hex make lua <package> --provider # ...and a provider wired into app/boot.go
```

`hex make lua` also creates the application catalogue in `app/lua/catalog.go` and
mounts a visible `<bin> gen lua` command, so the stub is regenerated from the
application binary rather than the hex CLI. The end-to-end flow is at the bottom
of this page.

## Module shape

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
  module without a live database, cache, or agent.
- **Docs are real embedded files.** `module.md` and `docs/<fn>.md` are
  `//go:embed`-ed, so they are diffable and syntax-highlighted instead of Go
  string literals.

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
tuple: `(value, nil)` on success, `(nil, message)` on failure.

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
	error(err)
end
```

Multiple logical return values travel in one table (`lua.Values`), and
`c.Errorf` prefixes a handler error with the module-qualified function name. Use
`lua.Raw` only when the tuple convention genuinely cannot express a function's
stack behaviour; a raw function must declare `Params`/`Returns` so the generator
can still describe it.

## Variadic arguments

A function can declare a trailing `...` argument with `hexlua.Variadic`. The type
is a Teal type string, like `Param.Type`, and defaults to `any`:

```go
m.Func("query", b.query,
	hexlua.Params(hexlua.Required("sql", "string")),
	hexlua.Variadic(),           // ...: any
	hexlua.Returns("table", "string"),
)

m.Func("sum", b.sum,
	hexlua.Params(hexlua.Required("base", "integer")),
	hexlua.Variadic("integer"),  // ...: integer
	hexlua.Returns("integer", "string"),
)
```

```teal
local record probe
    query: function(sql: string, ...: any): (table, string)
    sum: function(base: integer, ...: integer): (integer, string)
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

## Typed table arguments

A Lua table argument can be decoded into a typed Go struct, so options do not
arrive as a raw `*lua.LTable`. The `ai` module's optional third argument is a
complete example:

```go
// askOptions is the typed shape of ai.ask's optional third argument. Every
// field is a pointer so an absent key leaves the corresponding ai.Call field
// nil — the agent's own default applies — rather than zeroing it.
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
    current: function(): (string, string)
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
module description `hex(3)` reads; `hex(3)` lists the records under **TYPES**:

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
   just lua-check   # in the hex repo: fails if a <pkg>.d.tl is stale or untracked
   ```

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
the gate instead of slipping through. CI's `docs` job runs the same check
(`git status --porcelain --untracked-files=all -- '*.d.tl'`), so an untracked
stub fails the build too. `man-check` keeps its `git diff` form: the manpage
generator writes a fixed page set (`hex.1.md`, `hex.3.md`), so it has no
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
  nothing. `lua.Function.IsRaw` exposes that distinction; declare
  `Params`/`Returns` on the descriptor (as `db.transaction` does).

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
foundational modules — `config`, `env`, `events`, and `log` — are installed by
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

## Generated stubs carry the docs

A generated record repeats the descriptor metadata as comments: each function's
`docs/<fn>.md` markdown as `---` prose, followed by LuaDoc tags — `---@param
<name> <type>` per parameter, `---@vararg <type>` for a variadic tail, and
`---@return <type>` per return entry. Optional parameters get the same
`---@param` tag, because Teal has no optional-argument syntax to advertise.

The tags are documentation only. The Teal compiler ignores comments and `hex(3)`
renders signatures, so they add no type-checking behaviour; they keep the prose
and type surface next to each field in the generated file.

## End-to-end consumer flow

```bash
# 1. Scaffold the binding package, its provider, and the app catalogue entry;
#    mount the visible `gen lua` command.
hex make lua payment --provider

# 2. The catalogue imports hex/gen/framework, which references the framework's
#    binding packages; record them in this module's graph.
go mod tidy

# 3. The provider is registered above // hex:providers in app/boot.go, so the
#    shared Lua environment installs the module at boot.
myapp repl --mode teal
# > local payment = require("payment")
# > payment.greet("World")            --> "Hello, World!"

# 4. After changing the descriptor (module.go), regenerate this app's stubs.
#    Only app-owned stubs are written; framework stubs stay embedded in hex.
myapp gen lua                       # → payment/lua/payment.d.tl

# 5. Commit the regenerated stub. Teal callers type-check against it: the REPL's
#    Teal mode registers each installed stub on the environment.
myapp repl --mode teal
```

```teal
local payment = require("payment")

local greeting, err = payment.greet("World")
if err ~= nil then error(err) end
print(greeting) -- greeting: string
```

In the hex repository, cataloguing a binding and running `just lua` (or
`hex gen lua`) replaces its stub; `just lua-check` fails when a `<pkg>.d.tl` is
stale *or* untracked, and the `gen/framework` catalogue tests fail when a
descriptor-backed binding package has no catalogue entry. A scaffolded binding
starts with a placeholder stub that already carries the example function's
signature, so the package builds and Teal type-checks immediately; regenerating
it is what needs the catalogue entry, which `hex make lua` writes for you.

## REPL and scripts

A provider that installs a module on the shared `lua` environment makes it
available to `require()` in the [[REPL]] and in any script run through the same
environment. Generated Teal stubs are registered with `Environment.SetType`, so
Teal mode type-checks `require("<module>")` against the descriptor.
