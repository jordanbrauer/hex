---
id: decision-18
title: 'Lua bindings: Cobra-shaped module descriptors with generated Teal stubs'
date: '2026-12-07T01:14:00Z'
status: accepted
---

## Context

hex ships Go→Lua bindings for nine packages (`env`, `log`, `events`,
`queue`, `config`, `cache`, `db`, `ai` as `agent`, `site`), about 2.2k LOC.
An audit found three hand-maintained parallel lists per module:

1. the `L.SetFuncs` map in Go,
2. the `.d.tl` Teal stub (`//go:embed`-ed and passed to `Environment.SetType`),
3. the provider wiring that installs the module.

Nothing ties them together: there is no test comparing a stub to the
registered functions, `ai` and `site` ship no stubs at all, and the
`luaToGo` conversion switch is copy-pasted in five places (`config`, `log`,
`db`, `events`, `lua/plugin`). Error conventions disagree (`(nil, msg)`,
`(nil, nil, msg)`, bare error, `RaiseError`). `hex.3` is generated from the
stubs (`cmd/hex/app/command/genman/teal.go`), so stubs already feed docs but
not code. ADR-0007's "no bindings" claim is stale.

Precedents to reuse: `mcp.AddTool[I]` derives schemas from `jsonschema`
tags (reflection accepted narrowly), `cmd/hex/domain/generator` renders and
wires templates, and `lua/teal.Check` can type-check scripts against stubs
as a correctness oracle.

## Decision

**One Cobra-shaped module descriptor per package is the source of truth;
Teal stubs are generated from it.**

1. **Shape.** `lua.Module` mirrors `*cobra.Command`: a module has a name,
   short/long docs, and functions added through a fluent builder. Each
   `hex/<pkg>/lua` package exports `func New(bindings) *lua.Module` plus
   private per-function constructors, exactly like a Cobra command package's
   `New` + private `run`. Function docs and module metadata live in real
   files next to the code (`module.md`, `docs/<func>.md`, `//go:embed`),
   following the Cobra `long.md`/`example.sh` convention.
2. **Schema-only construction.** `New(zeroBindings)` must build the entire
   module tree without dereferencing bindings or executing handlers, so the
   generator can describe modules from a zero value.
3. **Stubs are the only generated artifact.** `hex gen-lua` walks a catalog
   of `func() *lua.Module` constructors and writes each package's
   `<module>.d.tl`; `hex.3` keeps flowing from those stubs unchanged.
   Generated files carry a code-generation header; CI gets a
   `just lua-check` regenerate-and-diff gate (like `man-check`). No manual
   `.d.tl` files remain.
4. **One return convention.** Handlers return `(lua.Value, error)`; the
   builder maps an error to the Lua tuple `(nil, message)`. Multiple logical
   return values become a table. This is a deliberate breaking change to the
   Lua-visible API (e.g. `cache.get`'s current 3-tuple, `db`'s
   `L.RaiseError`), acceptable pre-1.0 with migration notes.
5. **Per-provider registration stays.** Providers that own a package's Go
   surface still install its Lua module in `Register`
   (`module.Install(env)`), preserving today's wiring shape and the
   soft no-op when no shared `lua` environment is bound.
6. **Missing modules are tracked, not ignored.** A new milestone ("Lua API
   parity") carries the missing-bindings tickets and the foundation work.

## Open items

- ~~**Exact metadata layout:** `module.md` + `docs/<func>.md` per package, or
  a single `docs.md` with sections.~~ **Resolved:** `module.md` +
  `docs/<func>.md` per package, embedded and diff-friendly (TASK-103/116).
- ~~**Module naming:** keep `agent` for `ai` (documented) or rename it.~~
  **Resolved (2026-12-06): rename to `require("ai")`** to match the package,
  no compatibility alias (pre-1.0), with a migration note. Recorded on
  TASK-104.
- ~~**Generator catalog:** an explicit slice of constructors in
  `cmd/hex/app/command/genlua` vs a registration hook; keep it explicit and
  reviewable.~~ **Resolved:** the explicit catalogue lives in
  `gen/framework/catalog.go` (TASK-119); keep it explicit and reviewable.
- ~~**`site` shape:** it is an installer ... rather than special-casing it.~~
  **Resolved:** `site/lua` is not empty today (it exposes `site.block` and
  loads scripts); it migrates to the module shape in TASK-104 and gains its
  stub in TASK-103. The decision-14 `filter`/`action` surface is tracked
  separately: TASK-111 (Go registry) and TASK-112 (Lua bridge).
- **Shared marshaller:** `lua/conv` should also absorb the recursive
  `luaToGoValue`/`godump` path in `lua/plugin/runtime.go`.
- **ADR:** a new ADR supersedes ADR-0007's "no bindings" section (next free
  number 0026) and records the tuple migration.
- **Generated-file conventions:** this repo currently has no
  `go:generate`/`DO NOT EDIT` convention; `hex gen-lua` follows the
  `gen-man` model (in-binary generator, CI diff), with a header added.


## Addendum (2026-12-07)

Table/struct arguments are part of the binding layer, not a reason to adopt
an external mapper. `lua/conv` gains a dependency-free reflection decoder
(TASK-115) with `lua:"name"` tags, case-insensitive fallback, strict unknown
fields by default, pointers as absent, and path-aware errors. Callers use
`Call.Decode`/`OptDecode`; descriptors keep explicit `Param.Type` Teal
strings for now — deriving Teal records from Go structs remains a future
gen-lua decision (TASK-105 notes).

## Consequences

ADR-0026 (`docs/adr/0026-lua-binding-descriptors.md`) records this design as
accepted and supersedes ADR-0007's no-bindings clause.


- Binding code shrinks to domain logic plus a descriptor; stubs, `SetType`
  wiring and `hex.3` are derived.
- The Lua-visible API changes once (tuple unification, module naming) before
  1.0; consumers get a migration note, no compat shims by default.
- The milestone adds foundation tickets (conversion layer, module builder,
  generator, migration, scaffolding) and per-module parity tickets for
  packages that have no bindings yet.
