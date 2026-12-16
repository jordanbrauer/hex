---
id: doc-13
title: Model and operation architecture
type: specification
created_date: '2026-12-16T20:42:00Z'
---
# Model and operation architecture

**Status:** agreed direction — planning/design. No model runtime or service
adapters are implemented by this document.

**Date:** 2026-12-16

**Related:** [doc-12](../architecture-coupling-and-capability/doc-12%20-%20Architecture-coupling-checks-and-capability-inventory.md),
[ADR-0029](../../../../docs/adr/0029-model-and-operation-architecture.md),
[ADR-0028](../../../../docs/adr/0028-unified-view-docs-pipeline.md),
`decision-28` (this design supersedes its open operation/controller framing).

---

## 1. Thesis

Hex adopts a **model-first** application model:

- A **Model** is an ordinary Go struct plus declarative tags in its own domain
  package.
- A **Model** owns identity, fields, relations, validation, lifecycle hooks, and
  a repository port.
- **Actions** are operations over a model. The conventional Laravel resource
  action names (`index`, `show`, `store`, `update`, `destroy`) are generated as
  defaults but are not enforced; models may omit, rename, or add custom actions.
- Providers install models, persistence adapters, and surface adapters.
  Surfaces (HTTP, Lua/REPL, CLI, MCP, TUI, views) are **projections** of the same
  model/action contract, not separate domain implementations.
- Code generation is Laravel/Rails/Phoenix-style: generated Go/SQL/Pug/Lua is
  readable, editable application source. No runtime descriptor manifest is
  required.
- Migrations remain raw SQL files, generated once and hand-editable. Executing
  migrations never imports application models or depends on runtime state.

The public term is **Model** (`hex/model`, `domain/<name>/`, `hex make model`).
“Resource” was the discussion term, but it collides with `web/resources/` and
asset/frontend vocabulary; it is not the public API name.

### 1.1 Framework vs application ownership

Models are **application code**; hex does not ship application models.

- **Framework infrastructure** (`hex`): `hex/model` runtime (tag/reflection
  schemas, model catalog, action dispatch, hooks/transactions, errors),
  `hex/model/provider`, projection adapters/builders (HTTP, Lua, Cobra, MCP),
  and `hex make model` generator templates.
- **Application/example** (consumer repo or `examples/<app>`): the concrete
  `domain/<name>/` struct/tags/hooks and repository port,
  `infrastructure/<dialect>/` adapters, raw SQL migrations,
  `app/provider/models.go` registration, controllers/views, and generated or
  hand-written surface commands.

A vertical slice therefore always has two halves: framework infrastructure
plus an example consumer app that owns its model. No `Widget` type becomes a
framework package.

## 2. Hexagonal layout

Models live in their own domain packages. The repository port lives with the
domain; persistence adapters live in `infrastructure/`.

```text
app/
├── provider/
│   ├── models.go                 # default model catalog provider
│   └── adapters.go               # optional adapter providers (sql, http, lua, ...)
├── controller/                   # generated/manual HTTP controllers (thin)
├── command/                      # Cobra tree + generated model commands
├── model/                        # optional model-level customization only
├── ...
domain/
└── widget/
    ├── widget.go                 # struct + tags (+ custom action methods/hooks)
    └── repository.go             # WidgetRepository port (hexagonal boundary)
infrastructure/
└── sqlite/
    └── widget_repository.go      # sqlite adapter implementing domain/widget.Repository
database/
└── migrations/
    ├── 20261216120000_create_widgets.up.sql
    └── 20261216120000_create_widgets.down.sql
```

Dependency direction:

```text
app/provider -> domain/widget + infrastructure/sqlite
infrastructure/sqlite -> domain/widget (port)
domain/widget -> hex/model only (no SQL, HTTP, Lua, CLI, or infra imports)
```

- `hex/model` is the framework's model runtime (`ModelSchema`,
  action dispatch, hooks, errors, validation integration). It imports only
  kernel utilities (`errors`, `validate`, etc.) — never `web`, `lua`, `cli`,
  `mcp`, or provider implementations.
- A model's persistence port (`Repository`) is declared in its domain package.
  A SQL adapter is generated/hand-written under `infrastructure/<dialect>/` and
  imports the domain package; the domain never imports the adapter.
- `app/provider/models.go` is the default app-level catalog provider; it
  registers reflective model definitions and repository bindings.
- Surface adapters are providers or provider-owned helpers (HTTP controllers,
  Lua modules, Cobra commands, MCP tools, TUI/views).

Existing `hex make domain` remains ordinary domain scaffolding. `hex make model`
is the opinionated model-aware generator that can be adopted incrementally.
Existing app code using `domain/` + `infrastructure/` stays valid.

## 3. Model definition, tags, and reflection

### 3.1 Tags

The struct is the source of field data; tags carry naming and metadata:

```go
type Widget struct {
    ID         string    `model:"id,primary" json:"id" lua:"id" db:"id"`
    Name       string    `model:"name" json:"name" lua:"name" db:"name" validate:"required,min=2"`
    PriceCents int       `model:"price_cents" json:"price_cents" lua:"price_cents" db:"price_cents" validate:"min=0"`
    Status     string    `model:"status" json:"status" lua:"status" db:"status" validate:"oneof=draft published"`
    CustomerID string    `model:"customer_id" json:"customer_id" lua:"customer_id" db:"customer_id"`
    Customer   *Customer `model:"customer,belongs_to=customer_id" json:"customer,omitempty" lua:"customer"`
    Items      []Item    `model:"items,has_many=widget_id" json:"items,omitempty" lua:"items"`
    CreatedAt  time.Time `model:"created_at,readonly" json:"created_at" lua:"created_at" db:"created_at"`
    UpdatedAt  time.Time `model:"updated_at,readonly" json:"updated_at" lua:"updated_at" db:"updated_at"`
}
```

Tag responsibilities:

- `model:"..."` — model semantics only: `primary`/`id`, `readonly`/`immutable`,
  relation kind and key mapping (`belongs_to=...`, `has_many=...`), skip
  (`model:"-"`), and minimal model flags such as defaults where unavoidable.
- Standard `json`, `lua`, `db` tags — per-surface names. Existing `lua/conv`
  already honors `lua:"name"` and `lua:"-"`; keep that contract. `db` maps to SQL
  columns; `json` maps to HTTP/JSON/OpenAPI.
- `validate:"..."` — validation rules, parsed into the existing
  `validate`/zog schema or custom validators. Validation runs before any write
  transaction opens.
- Optional `cli:"..."` (or `model:"-"`/`json:"-"`) can hide/rename CLI flags
  where the default snake_case flag name is not appropriate.
- Missing tags default to snake_case of the Go field name (shared naming helper
  backed by `github.com/jinzhu/inflection` for model plural/table/route names).
- `model:"-"` hides a field from the model layer; surface-specific `-` hides it
  only from that surface.

No required per-model descriptor file exists. The default definition comes from
reflection:

```go
// app/provider/models.go (generated)
func Models() *modelprovider.Provider {
    return &modelprovider.Provider{
        Models: []model.Definition{
            model.Define[Widget](),
            model.Define[Customer](),
        },
    }
}
```

`model.Define[T]()` reflects `T` once; options are only added when a model needs
customization not expressible through tags (custom actions, table/name
overrides, non-default hooks/policies). Generated model packages may include
optional customization stubs, but a plain struct + tags + provider registration
is enough for the default path.

### 3.2 Reflection rules (standard practices only)

Reflection is a boundary concern; it must stay boring and predictable:

- Use standard `reflect` (`reflect.Type`, `reflect.StructField`,
  `StructTag.Lookup`); no `unsafe`, no runtime code generation, no method
  rewriting, no global mutable state.
- Reflect exported fields only. Reject unsupported field kinds at registration
  with a clear type/field error; do not panic at request time.
- Flatten embedded structs; support pointers, slices, maps, and structs with
  cycle-safe schema walking. Preserve declaration order for deterministic
  schema/docs/CLI flags/OpenAPI.
- Parse tags once at registration/build into an immutable `ModelSchema` cached
  by `reflect.Type`; reject duplicate names, invalid relation keys, and invalid
  validation rules at startup. Do not retain sample/model values in the schema.
- Runtime conversion uses the cached schema and typed conversion helpers, not
  fresh reflection discovery per request. Existing `lua/conv` remains the Lua
  conversion path; model core does not import Lua or HTTP adapters.
- Adapter field metadata is shared; `model` semantics are not inferred from
  `json`/`lua` tags (and vice versa).
- Do not use reflection for view template data (ADR-0028’s map-root rule stays
  intact); model schemas feed adapters, not arbitrary template reflection.

## 4. Actions

Default action names follow Laravel’s resource vocabulary:

| Action | HTTP route (default) | Repository call |
|---|---|---|
| `index` | `GET /widgets` | `List(ctx, query)` |
| `show` | `GET /widgets/{id}` | `Get(ctx, id)` |
| `store` | `POST /widgets` | `Create(ctx, input)` |
| `update` | `PATCH /widgets/{id}` | `Update(ctx, id, input)` |
| `destroy` | `DELETE /widgets/{id}` | `Delete(ctx, id)` |

These are defaults, not a required interface: a model may omit, rename, or
replace any action, and custom actions are first-class. Go repository methods
stay idiomatic (`List/Get/Create/Update/Delete`); HTTP/Lua/CLI action names use
the conventional vocabulary unless overridden.

Each action has:

- input/output structs (or model fields) mapped by struct tags;
- validation before persistence;
- optional hooks/policy checks;
- an implementation: generated CRUD for defaults, Go methods/functions for
  custom actions;
- errors from the shared model error taxonomy.

Custom actions are Go-first. Lua-defined custom actions are a later extension;
Lua can call all Go actions first.

## 5. Hooks and transactions

Borrowing from Rails callbacks, Laravel model events, Ash transactional actions,
and Ecto’s explicit transactions, the default action pipeline is:

```text
validate
  -> begin transaction (write actions only)
  -> before_create / before_update / before_destroy (or before_action)
  -> repository persistence
  -> after_create / after_update / after_destroy (or after_action)
  -> commit
  -> after_commit (or after_rollback on failure)
```

- Validation runs before `BEGIN`; invalid input never opens a transaction.
- Write actions (`store`, `update`, `destroy`, custom writes) are transactional
  by default; reads (`index`, `show`) are not.
- Hooks inside the transaction must be fast and must not perform external I/O
  (HTTP calls, LLM/tool calls, queue waits, email sends). Side effects belong in
  `after_commit`, which runs outside the transaction. `after_rollback` handles
  compensating cleanup/logging.
- Custom actions can set `Transactional: false` for single-statement/idempotent
  writes or bulk operations; explicit repository transactions remain available
  for multi-step actions.
- Hooks live on the model/action layer, not in persistence adapters; repository
  implementations perform persistence only.

**Performance note:** per-write transactions are not generally a high-volume
problem when they are short, local, and contain only DB work. A single-row write
already has atomicity/autocommit overhead; `BEGIN`/`COMMIT` adds little compared
to statement/network cost, and bounded connection pools keep concurrency
predictable. Risks are long transactions (external calls/waits), lock contention
under hot writes, and pool exhaustion from slow hooks — hence the rules above,
per-action opt-out, and future benchmarking/load tests. The escape hatch exists
where benchmarks show a real bottleneck.

Hooks are available now; policy checks call an interface now, with principal/auth
enforcement deferred until the authz model is finalized.

## 6. Persistence and code generation

`hex make model widget` (working command) generates the basic Laravel-style set,
using the model’s own package and the existing hexagonal layout:

- `domain/widget/widget.go` — struct + tags (+ optional custom action/hook stubs)
- `domain/widget/repository.go` — repository port
- `database/migrations/<timestamp>_create_widgets.{up,down}.sql` — raw SQL,
  hand-editable, standalone
- `app/provider/models.go` — register `model.Define[Widget]()` in the model
  catalog (created or updated above a marker)

Persistence adapter code:

- `hex make model widget --adapter sqlite|postgres` (or the existing
  `hex make adapter widget --dialect ...`) emits
  `infrastructure/<dialect>/widget_repository.go` with basic CRUD queries.
- No SQL adapter lives in `domain/widget/` or `app/model/`; domain only owns the
  port. Basic generated queries map columns from `db` tags; no query DSL,
  filtering/pagination framework, or relation-loading DSL in the first slice.
- Migrations are raw SQL artifacts generated from the field/relation metadata at
  scaffold time; runtime never reflects models to run migrations.

Generator policy: code-over-configuration, Laravel/Rails/Phoenix style.
Generated files are first-class source, editable or removable; no runtime
manifest is required. Custom blueprints remain future work.

## 7. Providers and plugins

- **Default: one app-level model catalog provider** (`app/provider/models.go`)
  registers `model.Define[T]()` entries and repository bindings. Models are app
  domain packages, not providers.
- **Optional: provider contribution helper** for plugin/domain packages that own
  config, assets, adapters, or lifecycle; they call the same catalog
  registration seam.
- Persistence and surface adapters are providers/plugins and resolve the catalog
  from the container. This preserves provider lifecycle, config publishing,
  asset publishing, and hookability without per-model provider boilerplate.
- Plugins can contribute models/actions and adapters; manual provider wiring
  remains fully supported.

### 7.1 Reuse utilities; do not couple unnecessarily

The model infrastructure follows the existing utility/subsystem taxonomy
(decision-27 proposed) and doc-12’s coupling rules:

- Reuse existing hex utilities/wrappers where relevant rather than
  reimplementing them: `hex/errors` and `hex/validate` for errors/validation,
  `hex/events` for hooks/events, `hex/pool` for worker/bounded execution,
  `hex/queue` for deferred/after-commit jobs, `hex/retry`/`hex/clock` as
  needed by adapters, and `hex/lua/conv` for Lua conversion.
- Do not drag utility packages into `hex/model` core merely because they may
  be useful to an adapter. Core imports only what its own contract requires
  (kernel/errors/validate); queue/pool/events/Lua/HTTP/CLI dependencies belong
  in adapters/providers or opt-in helpers.
- Prefer interfaces at boundaries (repository port, policy hook, event sink,
  job publisher) so a consumer can substitute implementations without pulling
  adapters into the domain.
- Keep new utility packages flat and under the purity contract; no provider or
  container binding just to expose a utility helper.
- Verify with doc-12’s package roles/import-direction checks; adapter imports
  must not flow back into core.

## 8. Surface projections and infrastructure reuse

```text
                 domain/<model> (struct + tags, port)
                              │
                 model.Define[T]() reflection
                              │
                    Model catalog / dispatcher
          ┌──────────┬────────┼──────────┬──────────┐
       HTTP       Lua/REPL    CLI       MCP       TUI/views
       adapter     adapter   adapter   adapter     adapter
```

- All adapters call the same action dispatcher; none reimplement business logic.
- **Lua:** model schemas/actions programmatically build existing
  `lua.NewModule("widgets")` descriptors (`Func` for actions, `Record`/`Field`
  for input/output/model shapes, `(value, err)` tuples). `lua.Module.Install`
  + `lua/provider` + `lua/conv` install/convert them; `hex/gen` renders Teal
  stubs from the same metadata/catalogue. Existing manually written Lua module
  descriptors keep working and can coexist during migration.
- **CLI:** model actions programmatically build Cobra command trees and flags
  using the existing `cli`/`lua/plugin` command-building conventions; handlers
  call the same dispatcher and format results/errors. Users can still hand-write
  Cobra commands and Lua CLI plugins; generated and manual commands coexist.
- **HTTP/OpenAPI:** the HTTP projection is an adapter over model actions on
  Echo v5. The adapter binds path/query/header/body fields using `httpx` tags,
  validates through `hex/validate`, maps errors to RFC 9457 `problem+json`, and
  programmatically generates OpenAPI 3.1 from the cached model/action schema at
  a configurable `/openapi.json`. There is no external operation/DTO framework
  and no Go-codegen component in the model path. Raw Echo controllers remain the
  escape hatch/generated code-first option. The site API-docs tab consumes this
  spec.
- **MCP:** `hex/mcp` remains the general MCP server (`mcp-go` provider at
  `/mcp`, custom tools/resources supported). A model/MCP adapter registers
  selected model actions as MCP tools from the cached schema/action catalog and
  executes the same Go action dispatcher directly — no internal HTTP round trip
  and no external MCP bridge dependency. Existing site/custom tools coexist.
- **CLI/MCP/TUI sequencing:** CLI uses Cobra builders over the same dispatcher;
  MCP registers model actions on `hex/mcp`; TUI/views are later renderers.
- **Lua vs JS:** Lua is a server-side adapter/caller; Alpine/HTMX remain browser
  interaction layers. They do not compete in the model contract.

## 9. Architecture diagrams

### 9.1 Models, actions, providers, and surfaces

```text
                          app/provider/models.go
                     (catalog provider; contributions)
                                  │
  domain/widget/                  ▼
  ┌─────────────────────┐   ┌────────────────────┐
  │ Widget struct+tags  │──▶│ Model catalog      │
  │ hooks/custom actions│   │ Schema + dispatch  │
  │ Repository port     │   │ validate → hooks   │
  └─────────┬───────────┘   │ → repo → hooks     │
            │               │ → tx commit/rollback│
            │               └───────┬────────────┘
            │                       │
            ▼                       ├──▶ HTTP adapter/controllers ──▶ views
  infrastructure/sqlite/            ├──▶ Lua adapter → lua.Module ──▶ REPL
  ┌─────────────────────┐           │                 └▶ Teal stubs
  │ WidgetRepository    │◀──────────┤──▶ CLI adapter → Cobra tree
  │ (implements port)   │           ├──▶ MCP adapter → tools/resources
  └─────────────────────┘           └──▶ TUI/views adapter
            │
  database/migrations/*.sql (raw SQL, generated/hand-edited)
```

Providers own lifecycle/config/assets:
`config/provider`, `log/provider`, `db/provider`, `disk/provider`,
`web/provider`, `view/provider`, `lua/provider`, `mcp/provider`, model/adapters
— registered explicitly in `app/boot.go`.

### 9.2 View/rendering and engine components

```text
HTTP request / HTMX swap / direct render / CLI/REPL/MCP-driven output
                         │
                         ▼
              app/controller (map/props data)
                         │
                         ▼
                 hex/view (view Engine)
  ┌─────────────────────────────────────────────────────┐
  │ Bundle seam: templates, preprocessors, FuncMap/data │
  │  • .gotmpl / .pug (jordanbrauer/jade) / .md         │
  │  • directory template scopes + Lua/Teal/Fennel      │
  │  • mixins/includes/layouts; HTMX + Alpine markup    │
  │  • asset() resolver                                 │
  └───────────────┬─────────────────────┬───────────────┘
                  │                     │
                  ▼                     ▼
     web/provider (Echo v5)     asset/provider → /assets/
     + compression/auth/etc.     ↑
                                 │
               Vite/pnpm frontend (web/resources, web/public)
               → dist/web → hex/asset Source
                                 │
     docs profile (hex/site/content): ──▶ site/render ──▶ view
       content pages .md + frontmatter                    │
       theme overlay bundle (view/theme)                  │
       hooks registry + Lua blocks (site/lua)             │
       search/index/graph/redirects/stats                 ▼
       site/export + preview + gen docs ─────────────▶ dist/wiki
                                 │
                  support engines/providers:
        search (index/query), lua runtime/REPL, mcp,
        queue/pool/cron, events, telemetry/log, policy
```

The view pipeline never becomes a model domain layer: models/actions produce
data; controllers/adapters turn data into template maps; `hex/view` renders
HTML/fragments/assets. Docs/site is a view profile over pages, not a second
model system.

## 10. Implementation order and open follow-ups

Recommended order (the first two prerequisites are now implemented):

1. `hex/str` naming/inflection utility (TASK-187) and doc-12 architecture check
   (TASK-188) — done.
2. `hex/model` core: tags/reflection schema, provider/catalog, action dispatch,
   validation/errors, hooks/transactions.
3. `hex make model` generator templates + a consumer example app owning its
   model/port/SQLite adapter/raw migration/provider wiring.
4. HTTP/OpenAPI projection on Echo 5 with programmatic OpenAPI 3.1 (no Huma),
   and Lua/REPL projection via `lua.Module` + generated Teal stubs; CLI Cobra
   projection; MCP adapter on `hex/mcp`; TUI/views afterwards.
5. Non-SQL adapter / multiple backend experiment.

Open follow-ups:

- Finalize exact Go API for `model.Define[T]`/customization options and the
  `model`/surface tag parser (including validation tag integration). Inputs
  still needed from the owner: ID type/generation, supported Go field types,
  validation tag syntax/rules, relation tag syntax, surface hiding/CLI naming,
  and default table/plural overrides.
- Pick the first vertical slice as **framework infrastructure + consumer
  example**, not a framework-owned model: build the minimal `hex/model`
  runtime/provider/adapters/generator, then add an example app whose own
  `domain/<model>` + `infrastructure/<dialect>` + raw migration + provider
  registration prove HTTP `index/show/store/update/destroy`, Lua module + Teal
  stubs, and tests. No application model type ships in `hex`.
- Evaluate a non-SQL storage adapter later (in-memory/Redis/other) to prove the
  repository port keeps models storage-agnostic. SQL migrations are a SQL
  adapter concern and are not portable to non-SQL stores; a future adapter
  needs its own provisioning story. Multiple storage backends/connections per
  app are also a future design topic (model/provider binding must be able to
  select an adapter/connection per model or context).
- Define generated CRUD repository query fidelity by dialect (SQLite/Postgres)
  and relation loading API.
- Benchmark transaction-per-write behavior under load and document per-action
  opt-out guidance with real numbers.
- Decide how actions/errors/policies map into the future authz/principal model
  (decision-24).
- Update the old m-7 tickets to the model projection story: TASK-99 is the
  Echo HTTP/OpenAPI adapter over model actions (programmatic OpenAPI 3.1),
  TASK-100 is the API-docs tab consuming the spec, and TASK-101 is the model
  action → `hex/mcp` adapter (no external MCP bridge).
