---
title: Model Lua projection
summary: "The package-only Lua/REPL projection over model actions: generated module descriptors named after collections, typed records, (value, err) functions, Teal stubs, and shared-environment wiring through hex/model/lua/provider."
aliases: [model lua, hex/model/lua, model lua adapter, model repl, model teal stubs, hex/model/lua/provider]
tags: [reference, model, lua]
verified_until: 2027-06-08
infobox:
  package: "`hex/model/lua`"
  provider: "`hex/model/lua/provider`"
  subpackages: "`hex/model/internal/luafield`"
  related: "[[Model]], [[Lua runtime]], [[Lua bindings]], [[REPL]], [[Model HTTP and OpenAPI]]"
---

# Model Lua projection

`hex/model/lua` (package `modellua`) projects model actions onto the existing
`hex/lua` module descriptor system. It reads the cached `ModelSchema` and
`Action` catalog and programmatically builds one `*lua.Module` per model —
named after the model's collection — with snake_case action functions, Teal
records for input/output/query/custom shapes, and the standard `(value, err)`
tuple. Every handler binds Lua arguments and calls the shared
`model.Dispatcher` directly (ADR-0032,
`docs/adr/0032-model-lua-adapter.md`).

Model core never imports Lua; this adapter imports only `hex/model`,
`hex/model/internal/luafield`, `hex/lua`, and `hex/str`. No action logic is
duplicated, so validation, policy, hooks, transactions, and typed errors run
exactly as on Go, HTTP, MCP, and CLI surfaces.

## When to use it

- You want `<app> repl` and `<app> run` to call model actions as typed Lua/Teal
  functions without writing a manual descriptor per model.
- You want Teal stubs for model actions rendered from the same metadata, without
  opening a database or running a handler.
- You have manual framework/application Lua module descriptors and want model
  modules to coexist beside them.

Do not use it as a second domain layer. A model Lua module is a projection of
the action dispatcher, not a place to put business logic. For wording on what
belongs in a model versus a template script or mixin, see [Models versus scripts
and mixins](#models-versus-scripts-and-mixins).

## Construction and options

```go
adapter, err := modellua.New(catalog, modellua.Options{
	Dispatcher: dispatcher, // optional; nil builds a default dispatcher
	Models:     []string{"Widget"},
	Actions:    map[string][]string{"Widget": {"index", "show", "store", "publish"}},
	Context:    auth.WithPrincipal(context.Background(), auth.System()),
})
if err != nil {
	return err
}

modules := adapter.Modules() // immutable descriptors in registration order
```

| Option | Default | Meaning |
|---|---|---|
| `Dispatcher` | default over the catalog | Shared `*model.Dispatcher` to call. |
| `Models` | every registered model | Restrict which model names are exposed. |
| `Actions` | every enabled action | Map of model name to whitelisted action names. |
| `Context` | `context.Background()` | Base context for dispatches; supply `auth.System()`/an `auth.Authorizer` for REPL/CLI authz instead of anonymous. |

`New` fails fast on a nil catalog, unknown or disabled model/action selections,
duplicate module names, unsupported field types, and invalid Lua descriptors.
`Adapter.Modules()` returns a fresh slice of descriptors; `Adapter.Module(name)`
looks one up by the registered Go model name. `Adapter.Install(env)` validates
every descriptor with `lua.Module.Validate` and installs the modules on the
environment.

## Module shape

Each model becomes one module named with `hex/str.SnakeCase(collection)` — for
`Widget`, the module is `widgets`. Functions use snake_case action names:

| Action | Lua function | Returns |
|---|---|---|
| `index` | `widgets.index(query?)` | `(WidgetPage, err)` — `query` is `{limit?, offset?, filters?, sorts?, include?}` |
| `show` | `widgets.show(primary, include?)` | `(Widget, err)` |
| `store` | `widgets.store(input)` | `(Widget, err)` |
| `update` | `widgets.update(primary, input)` | `(Widget, err)` |
| `destroy` | `widgets.destroy(primary)` | `({string:any}, err)` |
| custom action | `widgets.<action>(input)` / `(value)` / `()` | `(Out, err)` |

Custom action shapes follow the Go input type:

- A struct input becomes one record parameter `input`.
- An empty struct input takes no parameters.
- A scalar, slice, `time.Time`, or `[]byte` input becomes one required `value`
  parameter.
- A custom output struct becomes a Teal record; an empty output maps to
  `{string:any}`.

Records are declared with `lua.Module.Record`. The model output record uses
visible `lua` fields; the store input record includes the primary field, while
the update input record excludes it. Index query uses `list_query` with
`limit`, `offset`, `filters` (`{string:any}` keyed by allowlisted `query`
names), `sorts` (`{string}`, leading `-` descending), and `include` (`{string}`
declared relation paths); the index result is the `<model>_page` record with
`items`, `total`, `limit`, and `offset`. `show` accepts an optional include
array; omitting it skips eager loading. Relation targets become records recursively (cycle-safe), and
embedded structs are flattened. Output encoding honours `lua` surface names and
visibility — `lua:"-"` fields are omitted, and generic `json`/`yaml`/`toml` tags
are never consulted. `time.Time` maps to an RFC 3339 string and `[]byte` to a
base64 string. Successful results never carry repository, hook, or other
internal model metadata.

## Installation with the provider

`hex/model/lua/provider` installs the modules on the shared Lua environment. It
does no work in `Register`; in `Boot` it resolves the container's
`*lua.Environment` and `*model.Catalog`, builds the adapter, renders each
module's Teal stub with the existing `gen.RenderStub` machinery, sets
`Module.Stub`, and installs the modules.

```go
func Boot(kernel *hex.App) error {
	return kernel.Register(
		provider.Config(),
		provider.Lua(),
		provider.Models(),
		provider.Dispatcher(),
		modelLuaProvider(), // boots after the catalog and shared environment
		// hex:providers
	)
}
```

The provider fields are:

| Field | Default | Meaning |
|---|---|---|
| `Models` | all | Restrict exposed model names. |
| `Actions` | all enabled | Per-model action whitelist. |
| `Dispatcher` | default over catalog | Shared dispatcher to call. |
| `Context` | `context.Background()` | Base context passed to model dispatches (for example `auth.System()`). |
| `ModelBinding` | `"models"` | Container key for `*model.Catalog`. |
| `LuaBinding` | `"lua"` | Container key for `*lua.Environment`. |

A missing Lua environment is a silent no-op, so an app without
`hex/lua/provider` still boots. If another provider contributes models during
`Boot`, it must boot before this provider so the contribution is in the catalog
when modules are built. `provider.Install(env, catalog, opts)` exposes the same
build-render-install helper for applications wiring their own Boot hook.

The REPL and run commands then see model modules alongside framework and manual
modules:

```bash
cd examples/widgets
go run . repl --mode teal
```

```lua
local widgets = require("widgets")

local widget, err = widgets.store({
  id = "w1",
  name = "Sprocket",
  price_cents = 1200,
  status = "draft",
})
assert(err == nil, tostring(err))

local published, err = widgets.publish({
  widget_ids = {"w1"},
  channel = "email",
})
assert(err == nil, tostring(err))
```

In Teal mode each installed model module is already declared as a typed global
with its stub installed, so `require("widgets")` type-checks. Validation
failures and typed model errors return `(nil, err)` where `err` is a structured
Lua error table carrying the canonical `code`, `kind`, `message`, `fields`,
details, retryability, and public `attrs`; public model errors also carry
`model`/`action` in `attrs` when those keys are not already used by a safe
error attribute, and always carry the `model <Name> action <name>` context in
the rendered message; auth denials preserve their canonical `action` attr
(ability name) while model/action context stays in the message. Writes share the model
transaction pipeline, and the cross-projection suite in
`model/conformance_test.go` verifies the same canonical error metadata across
HTTP, Lua, MCP, and CLI.

## Teal stubs and the catalogue

The generated descriptors carry `StubDoc` and plug into the existing `gen.Entry`
catalogue. Because model definitions built with `model.Define[T]()` are
schema-only without a repository, a catalogue entry can render a model's Teal
stub without a database or running a handler:

```go
package applua

import (
	"github.com/jordanbrauer/hex/gen"
	"github.com/jordanbrauer/hex/gen/framework"
	"github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/lua"

	"example.com/app/domain/widget"
)

func modelEntries() ([]gen.Entry, error) {
	catalog, err := model.NewCatalog(model.Define[widget.Widget]())
	if err != nil {
		return nil, err
	}

	adapter, err := modellua.New(catalog, modellua.Options{})
	if err != nil {
		return nil, err
	}

	return append(framework.ReadOnly(),
		gen.Entry{
			Module: func() *lua.Module { return adapter.Modules()[0] },
			Target: "domain/widget/lua/widgets.d.tl",
		},
	), nil
}
```

The app's `gen lua` command then renders the model stub beside manual
descriptors. Manual framework and application descriptors remain compatible and
coexist on the shared environment in either installation order; installation
never replaces another module's name.

## Models versus scripts and mixins

Model modules, template scripts, and Pug mixins serve different layers:

- **Models** own the domain contract: identity, fields, validation, repository
  port, actions, hooks, and transactions. Lua, HTTP, CLI, MCP, and views are
  projections over the action dispatcher.
- **Lua scripts** (`<app> run`, REPL input, `.hex/command` plugins, and
  server-side template scripts) are code that calls the model projection or
  other modules. Application Lua modules and command plugins keep using manual
  `lua.Module` descriptors and coexist with model modules.
- **View template scripts and mixins** (`hex/view/lua`, `.pug` mixins) are
  rendering concerns with a scoped, pooled environment; they never become a
  model/domain layer and cannot `require` the app's Lua environment. See
  [[Lua template scripts]], [[Template scripts]], and [[Lua plugins]].

The docs pipeline (`hex/site`) is likewise separate: models and actions produce
data; controllers/adapters map it to view data; `hex/view` and `hex/site`
render pages. See [[Views]] and [[Site engine]].

## Failure modes

| Situation | Result |
|---|---|
| Nil catalog | `modellua: nil catalog` at construction. |
| Unknown/disabled model or action selection | Construction error naming the model/action. |
| Duplicate generated module name | Construction error naming both models. |
| Unsupported field/input type | Construction error naming the model/field. |
| Invalid descriptor (for example non-snake_case name) | `Module.Validate` error before installation. |
| Unknown input field | Bind error with `model <Name> action <name>` context; returns `(nil, err)`. |
| Validation / policy / handler / rollback error | `(nil, errTable)` with canonical code/kind/message/fields/attrs and model/action context; transaction rolled back. |
| Hidden field (`lua:"-"`) | Omitted from records, stubs, and results. |
| Missing Lua environment | Provider Boot is a silent no-op. |
| Missing catalog binding | Provider Boot returns `model/lua/provider: resolve catalog "models": …`. |
| Module name already installed | Installation error; no modules are replaced. |

## API summary

| Symbol | Signature | Notes |
|---|---|---|
| `New` | `func New(catalog *model.Catalog, opts Options) (*Adapter, error)` | Build immutable descriptors. |
| `Adapter.Modules` | `func (a *Adapter) Modules() []*lua.Module` | Descriptors in model registration order (fresh slice). |
| `Adapter.Module` | `func (a *Adapter) Module(modelName string) (*lua.Module, bool)` | Look up by registered Go model name. |
| `Adapter.Install` | `func (a *Adapter) Install(env *lua.Environment) error` | Validate and install all modules. |
| `provider.Install` | `func Install(env *lua.Environment, catalog *model.Catalog, opts modellua.Options) error` | Build, render stubs, and install in one helper. |
| `provider.Provider` | struct with `Models`, `Actions`, `Dispatcher`, `Context`, `ModelBinding`, `LuaBinding` | Boot-time provider wiring. |

## References

- GoDoc: [`hex/model/lua`](https://pkg.go.dev/github.com/jordanbrauer/hex/model/lua),
  [`hex/model/lua/provider`](https://pkg.go.dev/github.com/jordanbrauer/hex/model/lua/provider)
- ADR-0029 (`docs/adr/0029-model-and-operation-architecture.md`),
  ADR-0032 (`docs/adr/0032-model-lua-adapter.md`), ADR-0026
  (`docs/adr/0026-lua-binding-descriptors.md`)
- Tests: `model/lua/registration_test.go`, `model/lua/invocation_test.go`,
  `model/lua/catalogue_test.go`, `model/lua/provider/provider_test.go`
- Example: `examples/widgets/` (`lua_test.go`, `app/provider/lua.go`),
  `examples/parity/` (`lua_test.go`, `app/provider/projections.go`)
- Related: [[Model]], [[Model authorization]], [[Lua runtime]],
  [[Lua bindings]], [[REPL]], [[Model HTTP and OpenAPI]]
