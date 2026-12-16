# ADR 0029 — Model-first domain and operation architecture

- **Status:** Accepted
- **Packages:** `hex/model`, `hex/model/provider`, `hex/model/http`, `hex/model/openapi`, `hex/model/mcp`, `hex/model/lua`, `hex/model/lua/provider`, `hex/model/cli`, `hex/view`, `hex/lua`, `hex/cli`, `hex/web`, `hex/mcp`, `hex/asset`, `cmd/hex`
- **Supersedes:** decision-17 (Huma adoption removed) and decision-28's open operation/controller framing (the operation catalog is now the model action catalog)
- **Design:** [`doc-13`](../../.backlog/docs/designs/model-and-operation-architecture/doc-13%20-%20Model-and-operation-architecture.md)
- **Tracker:** planning only — implementation is tracked separately

## Decision

Hex adopted a **model-first** application architecture:

- A **Model** is an ordinary Go struct with declarative tags in its own domain
  package (`domain/<name>/`). It owns identity, fields, relations, validation,
  hooks, and a repository port. The public term is **Model**; “resource” is not
  used to avoid colliding with frontend `web/resources/` vocabulary.
- **Actions** are operations over a model. Laravel resource names
  (`index`, `show`, `store`, `update`, `destroy`) are generated defaults by
  `model.Define[T]()` but are not enforced; options can whitelist/disable/rename
  defaults and add custom actions. Custom actions are Go-first; Lua-defined
  actions are deferred.
- **Struct tags and cached reflection** define the shared schema. `model` holds
  model semantics (`primary`, `readonly`, `transient`, relations), `httpx`
  holds HTTP/OpenAPI names/visibility, `lua`/`cli`/`db` hold surface mappings,
  and `validate` holds rules parsed into `hex/validate`/zog. Generic
  `json`/`yaml`/`toml` tags are left untouched and never read by models.
  Reflection follows standard `reflect` practices, runs once at registration
  into an immutable schema, and does not introduce runtime code generation or
  unsafe behavior. IDs are declarative via `model:"primary"`; naming follows
  Laravel plural/singular conventions via `hex/str`/inflection.
- **No required model descriptor**: `app/provider/models.go` registers
  `model.Define[T]()` definitions (reflected from the struct/tags). An optional
  definition/options value exists only for customization beyond tags.
- **Hexagonal persistence**: repository ports live in the domain package;
  SQL/persistence adapters live in `infrastructure/<dialect>/`. Raw SQL
  migrations remain standalone generated/hand-edited files. `hex make model`
  scaffolds a model/port/migration/provider entry; adapters are generated in
  `infrastructure/` (via model flags or `hex make adapter`).
- **Lifecycle and transactions**: validation runs before a transaction; write
  actions run in a transaction with before/after action and persistence hooks;
  `after_commit`/`after_rollback` run outside it. Side effects belong after
  commit; actions can opt out of transactions for documented cases. Hooks and
  policy seams exist now; principal/auth enforcement is deferred.
- **Providers/plugins**: an app-level model catalog provider is the default;
  plugin/domain packages may contribute models/adapters through the same
  registration seam. Surface adapters are providers and resolve the catalog.
- **Surfaces are projections**: HTTP, Lua/REPL, CLI, MCP, and TUI/views call the
  same action dispatcher. HTTP is an Echo v5 adapter over model actions that
  binds/validates input from `httpx` tags and programmatically generates
  OpenAPI 3.1 at `/openapi.json` (no external API/DTO framework, no Go-codegen
  component in the model path), with raw Echo controllers as the escape hatch.
  Lua model adapters programmatically build existing `lua.Module` descriptors
  and use `lua/provider`, `lua/conv`, and `hex/gen` Teal stubs; CLI adapters
  programmatically build Cobra commands using the existing `cli`/plugin command
  patterns. MCP registers selected model actions on `hex/mcp` directly
  alongside custom tools. Hand-written descriptors/commands remain supported
  alongside generated ones.
- **Code generation remains code-over-configuration** (Laravel/Rails/Phoenix
  style), with `github.com/jinzhu/inflection` backing pluralization/naming.
  Generated code is owned, editable application source.
- **Utilities and coupling**: use existing hex utilities/wrappers where relevant
  (`errors`, `validate`, `events`, `pool`, `queue`, `retry`, `clock`,
  `lua/conv`, etc.) without pulling them into the model core; core keeps only
  its own contract dependencies. Adapter dependencies stay at provider/helper
  boundaries, aligned with doc-12's architecture checks.
- **View/docs pipeline remains separate**: models/actions feed data to
  controllers/adapters; `hex/view` owns rendering (Pug/Go/Markdown, scopes,
  mixins, HTMX/Alpine, assets); `hex/site` is the docs profile. Rendering is
  not a model/domain layer.

## Context

`hex` already had strong provider/lifecycle, config, asset, Lua descriptor,
view, and site mechanisms, but no shared domain/operation opinion. Generated
`domain` packages were generic stubs and controllers, Lua modules, CLI commands,
MCP tools, and views had no shared contract. The owner selected a model-first,
code-first, hexagonal direction after reviewing Laravel, Rails, Phoenix/Ecto,
Ash, and the existing hex provider/plugin architecture. Doc-12 recorded the
coupling metrics and capability gaps; doc-13 records the concrete design and
architecture diagrams.

## Consequences

- Models become the primary application domain unit; default actions provide a
  consistent baseline without forcing controllers or repositories into a rigid
  interface.
- Reflection and tag parsing become startup concerns with strict validation and
  cached immutable schemas; bad model definitions fail boot, not requests.
- Codegen expands with model-aware scaffolding while preserving raw SQL
  migrations and infrastructure adapters in `infrastructure/`.
- Provider registration stays explicit; model packages are not providers by
  default, avoiding provider boilerplate while retaining plugin contribution.
- The first implementation is a vertical slice with two halves: framework
  `hex/model` infrastructure/generators plus an example consumer app owning its
  own model, port, SQL adapter, migration, provider registration, Echo
  HTTP/OpenAPI projection (programmatic OpenAPI 3.1) and Lua/REPL projections.
  No application model type ships in the framework; CLI/MCP/TUI/view projections
  follow. Transaction performance under load is to be benchmarked and documented
  with per-action opt-outs.
- A non-SQL storage adapter and multiple backend/connection support are future
  validation topics; raw SQL migrations remain a SQL-adapter concern and do not
  define the repository contract.
