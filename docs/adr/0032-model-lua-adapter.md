# ADR 0032 — Model Lua/REPL projection and Teal stubs

- **Status:** Accepted
- **Packages:** `hex/model/lua`, `hex/model/lua/provider`, `hex/model/internal/luafield`
- **Related:** ADR-0029, ADR-0026, doc-13

## Decision

Hex adopted a package-only Lua/REPL projection over model actions in
`hex/model/lua` (package `modellua`), with an optional `hex/model/lua/provider`
provider and a shared internal `luafield` reflection helper. It programmatically
builds existing `hex/lua` `Module` descriptors from the cached `ModelSchema` and
`Action` catalog and invokes the shared `model.Dispatcher` directly, so model
core stays Lua-free and no action logic is duplicated.

- **Construction and selection.** `modellua.New(catalog, Options)` builds
  immutable module descriptors in model registration order. Options cover an
  optional shared dispatcher and model/action selection (`Models`, `Actions`);
  unknown or disabled selections fail at construction. Each model becomes one
  module named after its collection (for example `widgets`); action functions
  use snake_case names. Every descriptor is validated with `lua.Module.Validate`
  at construction and installation.
- **Module shape and records.** The default actions map to `index(query?)`,
  `show(primary)`, `store(input)`, `update(primary, input)`,
  `destroy(primary)`, plus custom actions as `action(input)` / `action(value)` /
  `action()`. Model output, store input, update input, index query, custom
  action input/output, and relation target records are declared through
  `lua.Module.Record` with snake_case fields and Teal types. Records and output
  encoding honor the `lua` surface name and visibility tags (`lua:"-"` hidden,
  generic `json`/`yaml`/`toml` tags ignored), flatten embedded structs, and map
  `time.Time` to RFC 3339 strings and `[]byte` to base64 strings.
- **Binding, dispatch, and errors.** Module handlers bind Lua arguments from
  cached model/custom field metadata (with strict unknown-field errors and
  `lua/conv` value conversion), then call `model.Dispatcher.Invoke`. Validation,
  policy, hooks, transactions, and typed model errors therefore run exactly as
  on the Go/HTTP/MCP surfaces; `(value, err)` tuples follow ADR-0026. Bind errors
  carry model/action context, dispatcher errors keep their model/action and
  field context, and successful values contain only Lua-visible surface fields —
  never internal model metadata, repositories, or hooks.
- **Shared environment and REPL/run.** `hex/model/lua/provider` resolves the
  shared `*lua.Environment` and `*model.Catalog` during Boot (never Register),
  builds the adapter, renders each module's Teal stub with the existing
  `gen.RenderStub` machinery, sets `Module.Stub`, and installs the modules with
  `Module.Install`. A missing Lua environment is a silent no-op; the REPL and
  run commands then see model modules alongside framework and manual modules.
  `provider.Install` exposes the same helper for apps wiring their own Boot hook.
- **Teal stubs and catalogue coexistence.** The generated descriptors carry
  `StubDoc` and plug into the existing `gen.Entry` catalogue, so an application
  can combine `framework.ReadOnly()`, manual Lua module descriptors, and model
  modules and run `gen lua` to render Teal stubs without opening a database or
  running a handler. Model construction from `model.Define[T]()` without a
  repository is schema-only, matching the ADR-0026 descriptor rule. Manual
  framework and application descriptors remain compatible and coexist on the
  shared environment.

## Context

ADR-0029 and doc-13 made model actions the shared operation catalog and defined
Lua/REPL as another projection over the same dispatcher. The existing
`hex/lua` runtime already has a single descriptor source of truth for runtime
modules, Teal stubs, and docs (ADR-0026), plus `lua/provider` for the shared
environment and `gen` for stub generation. Building model modules from cached
metadata keeps the Lua surface aligned with tags, validation, and action
selection without adding a second action implementation or importing Lua into
model core. Provider wiring resolves container bindings during Boot because the
model catalog and Lua environment are bound during Register and model
contributions may append during Boot.

## Consequences

- Model CRUD and custom actions become Lua/REPL functions with typed Teal
  records and `(value, err)` semantics, executed through the shared dispatcher
  with consistent validation, hooks, transactions, policy, and error context.
- Hidden fields stay hidden on the Lua surface and generic serialization tags
  are never consulted; script results never carry internal repository or hook
  state.
- `hex/model` remains transport-free, and `hex/model/lua` imports only model,
  its `luafield` helper, `hex/lua`, and `hex/str` — no HTTP/MCP/web/CLI/provider
  or generator packages.
- Generated Teal stubs work through the existing app catalogue and `gen lua`
  without a live database; manual Lua module descriptors still install and
  coexist.
- The provider has no config namespace and owns no resources; `hex/lua/provider`
  continues to close the shared environment.
