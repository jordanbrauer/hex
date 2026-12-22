---
id: decision-35
title: Persistence reads use a chainable model query builder over repository ports
date: '2026-12-22T02:30:00Z'
status: accepted
---
## Context

Typical-app parity needs read querying across the model surfaces: filtering, sorting, pagination, and relation loading. The first model slice intentionally omitted query DSLs; `model.ListQuery` carries only `Limit` and `Offset`, relation tags define only metadata, and generated SQL adapters hand-roll goqu per model. `TASK-197` only experiments with a non-SQL adapter and records these as gaps.

Hex keeps repository ports in domain packages and SQL adapters in infrastructure packages. The read API must keep that hexagonal seam while providing Laravel-Go-style DX: one expressive chainable builder rather than a pile of request/filter/sort/include structs.

## Decision

Adopt a transport-neutral chainable `model.Query[T]` read builder plus `model.Page[T]` as the only public read-result type. `Query[T]` is repository/adapter/custom-handler DX only; it is never an action argument or a surface-exposed contract.

- Repository ports expose `Query(ctx) model.Query[T]` alongside write methods. Domain packages declare the port; infrastructure adapters implement it. `hex/model` core stays transport-free and imports only `errors`, `str`, and `validate`.
- **Action boundary:** action inputs stay primitive. Default `index` receives primitive `limit`/`offset`/filter/sort/include params; default `show` receives the primary ID plus optional include params; write actions receive model fields; custom actions keep typed inputs whose fields are primitives. HTTP query params/body, Lua tables, CLI flags/args, MCP arguments, and REPL Lua calls bind those primitives and invoke actions through the dispatcher. No surface accepts `Query[T]` or exposes `WhereEq`/`With` chains.
- **Default action construction:** `index`/`show` remain auto-created by `model.Define[T]` schema registration (no generated files). Their default read handlers are built through a generic `Define[T]` action path so they can type-assert `Query(ctx) model.Query[T]`, apply the primitive read params internally, and return `Page[T]`/`T`. Repository capability checks validate `Query(ctx) model.Query[T]` plus writes instead of the current reflected `List`/`Get` signatures.
- Builder methods follow Laravel Go naming and semantics: `WhereEq`, `WhereNe`, `WhereGt`, `WhereGe`, `WhereLt`, `WhereLe`, `WhereIn`, `WhereNotNull`, `WhereNull`, `OrderBy`, `OrderByDesc`, `Latest`, `With`, `Limit`, `Offset`; terminals `Get`, `First`, `Paginate`, `Count`. Column names are validated against the cached `ModelSchema`; invalid columns/relations fail at the terminal (no panic).
- `With("customer", "tags")` and dotted paths (e.g. `With("comments.user")`) eager-load relations declared by existing `belongs_to`/`has_many`/`many_to_many` tags using batched queries, populating the model's relation fields. Relation writes (`Attach`/`Sync`/`CreateRelated` equivalents) are a separate follow-up decision.
- `query` struct tags gate which columns generic HTTP/CLI/Lua/MCP request binding may filter/sort by, default deny. Code using the builder directly may query any persisted schema column and gets schema validation. Relation includes are allowed for declared relations.
- `Paginate(limit, offset)` returns `model.Page[T]{Items, Total, Limit, Offset}` with defaults `limit=20`, max `100`, `offset=0`; HTTP renders `{"items": [...], "total": N, "limit": N, "offset": N}`. Default index output becomes `Page[T]` across all model projections. This is a clean break from `Lister`/`Getter` and their array return; pre-1.0, no parallel legacy API. The non-generic primitive action input carrier stays internal action plumbing only; `Filter`/`Sort`/`GetQuery`/`LoadRelations` DTOs are not added.
- Show uses `Query(ctx).WhereEq(primary, id).With(...).First()`; no `GetQuery` or include-options type. Surfaces pass the primary ID and include strings as primitive inputs.
- The SQL implementation lives in `hex/model/sql` (package `modelsql`), matching `model/http` -> `modelhttp` and avoiding the `database/sql` name collision. `modelsql` imports `model`, goqu, and `database/sql`; it implements `model.Query[T]`, maps canonical field names through `db` tags, runs count/page queries, and batch-loads relations. Generated SQL adapters delegate `Query(ctx)` to it; custom domain queries can bypass it with raw SQL/goqu.

## Consequences

- Typical CRUD/read code becomes fluent and Laravel-like without Active Record magic; domains still depend only on repository ports and `model` types, and adapters remain replaceable.
- All existing `Lister`/`Getter`/`ListQuery` repository ports, generated model adapters, examples, projection binders, OpenAPI schema generation, and tests must migrate to the builder/`Page[T]` contract. Scope is small but breaking; do it once before 1.0.
- `modelsql` becomes the shared home for SQL read behavior (column mapping, paging, relation preloading), reducing generated-adapter duplication and SQL-whitelist mistakes.
- The query builder is a larger public surface than a simple struct; builder methods, allowed operators, `query` tag grammar, and relation loading need reference docs and black-box tests across surfaces.
- Non-SQL adapters implement the same `model.Query[T]` interface; `TASK-197` remains the experiment that validates storage-agnostic behavior.
- Relation writes and seeders/factories remain follow-up decisions; this record only settles reads.
- Default `index`/`show` handler construction and repository capability checks move into the generic `Define[T]` path; projections and action input metadata stay primitive and a single internal bound input value carries read params from surfaces to handlers.

## Alternatives considered

- **Exported `Filter`/`Sort`/`GetQuery`/`LoadRelations` DTOs + `ListQuery`** — rejected: too many auxiliary types, awkward cross-surface binding, not the clean Laravel-Go DX.
- **Expose `Query[T]` as an action input or surface method** — rejected: actions and surfaces stay primitive; `Query[T]` is repository/handler DX only.
- **Adapter-only query helper with custom domain filter structs** — rejected: per-app boilerplate and inconsistent HTTP/CLI/Lua/MCP behavior.
- **Status-quo goqu templates** — rejected: duplicated row mapping/pagination/relation code and weaker parity.
- **`hex/model/sqlrepo` or `hex/db/query`** — rejected: naming/placement mismatch; `model/sql` packages `modelsql` matches existing model projection conventions and keeps `hex/db` model-agnostic.

## Links

- [doc-18 Typical-app parity scope](../docs/specs/typical-app-parity/doc-18%20-%20Typical-app-parity-scope.md)
- [doc-13 Model and operation architecture](../docs/doc-13%20-%20Model%20and%20operation%20architecture.md) — §6 deferred query DSL and relation loading
- `TASK-197` — non-SQL repository port experiment
- ADR-0029 (model-first architecture), ADR-0030–ADR-0033 (model projections)
- [Laravel Go models](https://laravel.com/go/docs/models) and [relationships](https://laravel.com/go/docs/model-relationships)
