---
id: TASK-104
title: >-
  lua: migrate the simple bindings to module descriptors (env, log, config,
  events, queue)
status: Done
assignee: []
created_date: '2026-12-07T01:14:00Z'
updated_date: '2026-12-07T19:45:00Z'
labels:
  - lua
  - breaking
milestone: m-8
dependencies:
  - TASK-102
  - TASK-103
  - TASK-115
  - TASK-123
ordinal: 104000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Split out of the original all-bindings migration (2026-12-07). Port only env, log, config, events and queue to the decision-18 Cobra-shaped New(bindings) *lua.Module descriptor, replacing their hand-written Bindings/Loader/TypeStub triples. db is TASK-124, ai (agent -> ai) is TASK-125, and site is TASK-112 - do not touch them here.

Normalise semantics to the uniform (value, err) tuple with a clean break (no shims; pre-1.0, no external users): errors become (nil, message), multi-values become a table. Record the old-to-new migration table in the ticket notes. Providers keep installing in Register and no-op cleanly without a shared lua environment. Add each module to the genlua catalog and commit generated stubs; no hand-written .d.tl. ADR-0026 (TASK-123) must exist first and is the design reference.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 env/log/config/events/queue expose New(bindings) *lua.Module; no hand-written Loader/TypeStub triples or duplicate luaToGo remain in these packages.
- [x] #2 Every function uses (value, err) with no shims; multi-values are tables; the old-to-new migration table is in the ticket notes.
- [x] #3 Each module is in the genlua catalog with a generated stub; just lua-check clean; Teal type-check tests pass; hex.3 regenerated.
- [x] #4 Providers install at Register and no-op cleanly without a shared lua environment; black-box Lua tests cover each function and the error path.
- [x] #5 ADR-0026 linked; docs updated; gofmt/vet/race/examples/lint green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add lua.Module.Field metadata (name, Teal type, runtime value) + Fields(), install fields in Loader, render them in genlua; test both.
2. Migrate env, log, config, events, queue to New(bindings) *lua.Module: embedded module.md + docs/*.md, private handlers, uniform (value, err); drop Loader and hand-written .d.tl.
3. Update lua/provider, queue/provider and lua/plugin runtime to module.Install; keep config soft no-op and the no-shared-env no-op.
4. Add the five constructors to the genlua catalog, regenerate stubs, hex.3 and docs/man.
5. Rewrite per-package black-box Lua tests (every function + error path), add stub freshness + Teal type-check tests, and provider install/no-op tests.
6. Docs: ADR-0026 citations in package docs, lua-bindings.md module fields, hex.3 intro tuple wording; record the migration table in notes.
7. Verify: gofmt, build, vet, test -race, just examples, just lua-check, gen-man, lint.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Catalog coverage (2026-12-07): as each remaining module moves to a descriptor, add it to the genlua catalog so its stub is generated. Raw-only functions cannot be stubbed from metadata; TASK-118 covers catalog-completeness checks, TASK-119 covers generator ergonomics, and TASK-121 covers deriving Teal records from Go structs.

## Migration: old → new (TASK-104)

Every function now returns the uniform `(value, err)` tuple (ADR-0026): the
result and `nil` on success, `nil` and a message on failure. Clean break, no
shims. Bindings structs keep their names and fields; providers construct them.

| Module.function | Before | After |
|---|---|---|
| `env.current` | single `string` | `(string, string)` |
| `env.is_development` / `is_test` / `is_production` | single `boolean` | `(boolean, string)` |
| `env.name` | module field string | kept: same field, now declared with `lua.Module.Field` and rendered in the stub |
| `log.debug` / `info` / `warn` / `error` | no return values | `(boolean, string)`: `(true, nil)` on success |
| `log.*` attrs argument | a non-table second argument was silently ignored | `(nil, message)` argument error naming `#2`; a table is still flattened to slog key/value pairs |
| `log.*` attr values | lua/conv, unrepresentable values as their Lua string form | unchanged (best-effort fallback) |
| `config.string` / `int` / `bool` / `float` / `duration` / `stringSlice` / `has` / `namespaces` | single value | `(value, string)`; a missing key is still the zero value, not an error |
| `config.set` | `(true, nil)` / `(nil, message)` | unchanged tuple; conversion failures now carry `argument #2` in the message |
| `events.emit` | `(true, nil)` / `(nil, message)` | unchanged tuple and messages; an absent payload still reaches subscribers as one nil vararg |
| `queue.publish` | `(id, nil)` / `(nil, message)` | unchanged tuple and messages |
| all argument type errors | gopher-lua `CheckString` raised a Lua error, aborting the call | `(nil, message)` tuple from the `Call` accessors (`argument #N: expected …`) |
| module installation | `Bindings.Loader` + `env.SetType` + `env.PreloadModule` | `New(Bindings).Install(env)` at the same Register point |
| config module bootstrap | installed whenever a `*config.Store` was bound | unchanged (silent no-op otherwise) |
| queue module bootstrap | installed when a shared lua env exists | unchanged (silent no-op otherwise) |
| plugin runtime `log` module | raw loader, no stub | the same `log` descriptor via `Install` (gains the tuple and the Teal stub) |

Conv-wide notes from TASK-102 carry through unchanged: whole Lua numbers reach
Go as `int64`, and an empty Lua table converts to `map[string]any{}`.

## Implementation evidence (2026-12-07)

- `lua.Module.Field(name, typ, value)` + `Fields()` added to `lua/module.go`; Loader sets fields on the module table and `gen-lua` renders them before functions. `env.name` is declared through it and appears in `env/lua/env.d.tl` and `hex(3)` as `string`.
- env/log/config/events/queue each expose `New(Bindings) *Module` with embedded `module.md` + `docs/<fn>.md`; the hand-written `Loader`/`SetType`/`PreloadModule` triples are gone.
- `lua/provider` and `queue/provider` call `module.Install(env)` in Register; config stays a soft no-op without a bound `*config.Store`, queue no-ops without a shared `lua` env. `lua/plugin` installs the same `log` descriptor.
- Catalog: all five constructors in `cmd/hex/app/command/genlua`; `just lua-check` clean; `hex.3` and `docs/man/hex.3.md` regenerated (intro now describes the tuple).
- Tests: black-box Lua suites per package (each function + error path), stub freshness in `genlua_test.go`, Teal validity/sample/rejection tests per package, provider install + no-op tests for `lua/provider` and `queue/provider`.
- Gates: `gofmt -l .` clean; `go build ./...`; `go vet ./...`; `go test -race ./...`; `just examples`; `just lua-check`; `go run ./cmd/hex gen-man`; `GOTOOLCHAIN=go1.26.11 just lint` (0 issues).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Migrated env, log, config, events and queue from hand-written Lua bindings to ADR-0026 module descriptors.

Changed: each package now exposes New(Bindings) *lua.Module with private handlers, embedded module.md + docs/<fn>.md, and the uniform (value, err) tuple; the duplicate Loader/SetType/PreloadModule triples and luaToGo switches are gone. Added lua.Module.Field metadata (name, Teal type, runtime value) rendered by gen-lua so env.name survives as a stub field. Providers install via module.Install in Register, keeping the config soft no-op and the queue no-shared-env no-op, and lua/plugin installs the same log descriptor. All five modules joined the genlua catalog; stubs, hex(3) and docs/man were regenerated and the wiki/CONTEXT docs updated.

Why: descriptor-backed modules make one source of truth for runtime registration, Teal stubs and hex(3), and finish the simple-binding half of the decision-18 migration.

Verification: gofmt clean; GOTOOLCHAIN=go1.26.11 go build/vet; go test -race ./... (all packages); just examples; just lua-check; go run ./cmd/hex gen-man (no docs/man diff); GOTOOLCHAIN=go1.26.11 just lint (0 issues). Independent subagent review: 5/5 ACs pass, 0 blocking findings.

Risks: deliberate pre-1.0 Lua-visible break (single-value getters become tuples; non-table log attrs now error) recorded in the ticket migration table, with no shims. db/ai/site migrations remain on TASK-124/TASK-125/TASK-112.
<!-- SECTION:FINAL_SUMMARY:END -->
