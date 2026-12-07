---
id: TASK-102
title: 'lua: shared value conversion + Cobra-shaped Module/Function builder'
status: Done
assignee: []
created_date: '2026-12-07T01:14:00Z'
updated_date: '2026-12-07T16:54:00Z'
labels:
  - lua
  - core
milestone: m-8
dependencies: []
ordinal: 102000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Decision-18 foundation. Build the reusable layer every binding package will use.

1. lua/conv: one recursive Go<->Lua marshaller (lift and generalize lua/plugin/runtime.go's luaToGoValue + the five duplicated luaToGo switches in config/log/db/events); handles scalars, slices, maps, tables, nil, and returns errors for unsupported kinds; black-box tests.
2. lua.Module: Cobra-shaped descriptor — NewModule(name), Short/Long docs from embedded files, Func(name, handler, opts...) with Param/Return schema metadata for stub generation, Install(env) registering via SetFuncs and setting the type stub when present.
3. lua.Call: typed argument/return helpers (String/Int/Bool/Table/Function, Require/optional), one error convention: handler returns (lua.Value, error); error -> (nil, message); multi-values -> table.
4. Module constructors must be schema-safe: New(zeroBindings) builds the tree without dereferencing bindings or running handlers.
5. Migrate one module (cache) as the reference implementation, including tests proving the Lua-visible behaviour matches today except the deliberate tuple/error convention change; document the migration in the ticket notes.
No generated stubs yet (that lands with the gen-lua ticket).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 lua/conv replaces all duplicated luaToGo switches; one implementation with tests for scalars, tables, maps, slices, nil and unsupported types.
- [x] #2 lua.Module/lua.Function/lua.Call provide the Cobra-style New()/private-constructor shape, typed args, (Value, error) handlers, and Install(env) registration.
- [x] #3 New(zeroBindings) builds a complete module tree without panicking or touching bindings (schema-only construction proven by test).
- [x] #4 cache is migrated as the reference: existing Lua behaviour preserved except the documented tuple/error convention change; black-box tests cover each function and the error path.
- [x] #5 No new module dependencies; gofmt clean, go vet, go test -race ./... green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add lua/conv: ToGo (Lua→Go, recursive, errors on unsupported kinds) and ToLua (Go→Lua for scalars/slices/maps/tables/nil), with black-box tests.
2. Add lua.Module/Function/Param builder (Cobra-shaped: NewModule(name), exported Name/Short/Long/Stub fields, Func(name, handler, opts...), Loader/Install), lua.Call typed arg helpers, doc helpers (ParseDoc/FuncDoc), and black-box tests for schema-only construction, tuple/error convention, multi-value tables, raw LGFunction escape hatch, typed args.
3. Replace the five duplicated luaToGo switches (config, log, db, events, lua/plugin) and lua.SetGlobal's toLuaValue with lua/conv.
4. Migrate cache/lua to New(bindings) *lua.Module with private handlers, module.md + docs/<func>.md metadata, updated cache.d.tl stub and tuple convention; update cache/provider and rewrite tests.
5. Register lua/conv in README/doc-1; run gofmt, go vet, go test -race ./..., just examples, GOTOOLCHAIN=go1.26.11 just lint.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Migration (cache is the reference; TASK-104 ports the rest):
- cache.get(key): (value, hit, err) -> (value, err). Hit is (string, nil), miss is (nil, nil), failure is (nil, message).
- cache.set/delete/clear: success is (true, nil), failure (nil, message) — same as today, now via the shared tuple.
- cache.has: (bool, nil|message); cache.increment: (n, nil|message).
- Argument coercion is preserved: numbers are accepted where strings are expected and numeric strings where numbers are, matching gopher-lua CheckString/CheckNumber.
- Bindings.Loader removed; callers use New(bindings).Install(env) (or Module.Loader() for manual PreloadModule). Pre-1.0, sanctioned by decision-18 item 5.
- cache.d.tl updated to the tuple returns and an optional ttl_seconds; docs/man/hex.3.md regenerated from it.

Judgement calls:
- Builder shape: NewModule(name) plus exported Name/Short/Long/Stub fields (mirroring cobra.Command fields) and fluent Func(name, handler, opts...); FuncOption helpers are Doc/Params/Returns/Raw. Function.handler is unexported, so functions can only be built through Func. module.md first paragraph = Short, remainder = Long (lua.ParseDoc); docs/<func>.md via lua.FuncDoc.
- Schema metadata: Params are {Name, Type, Optional, Doc}; Returns is []string of Teal types for the (value, err) tuple. TASK-103 renders stubs from these.
- One convention: typed handlers push exactly (value, err); lua.Values (or any slice/map) becomes a table for multi-value results; Raw LGFunction opts out.
- lua/conv.ToGo errors on functions/channels/userdata. Until TASK-104, call sites choose their fallback: log attrs, db args and plugin dump fall back to v.String() (preserve old behaviour); config.set and events.emit surface (nil, message). conv.ToLua supports named scalar types, slices, arrays, maps, typed nils, and rejects unsupported structs/funcs.

Conversion deltas outside cache (inherent to unifying on conv; TASK-104 owns the full migration): whole numbers now reach Go as int64 (plugin dump prints 1 not 1.000000); an empty Lua table converts to map[string]any{} (events emit delivered []any(nil) before); a table passed as a db placeholder now converts to a map/slice instead of a "table: 0x..." string; a table containing a function falls back to its string form in dump/log/db and errors in config.set/events.emit. cache semantics are bit-for-bit otherwise, verified by a differential run against the pre-change module.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added lua/conv (ToGo/ToLua recursive marshaller with black-box tests), lua.Module/Function/Param + fluent Func with Doc/Params/Returns/Raw options and Install/Loader, lua.Call typed arg helpers with gopher-lua-compatible coercion, and docs helpers (ParseDoc/FuncDoc). Replaced the five duplicated luaToGo switches (config, log, db, events, lua/plugin) and lua.SetGlobal's toLuaValue with conv. Migrated cache/lua to New(bindings) *lua.Module + private handlers with embedded module.md and docs/<func>.md; updated cache.d.tl, regenerated docs/man/hex.3.md, and updated cache/provider to module.Install. Registered lua/conv in README, doc-1 and CONTEXT.md.

Why: decision-18 makes one module descriptor per binding package the source of truth for runtime registration and generated Teal stubs; the shared marshaller is the prerequisite for porting the remaining bindings in TASK-104 and generating stubs in TASK-103.

Verification: gofmt clean, go vet, go test -race ./... green, just examples green, GOTOOLCHAIN=go1.26.11 just lint green (man-check against regenerated docs/man, golangci-lint v2.15.0 0 issues). cache behaviour differentially compared with the pre-change module; only the documented get 3-tuple -> (value, err) change and tuple-style argument errors differ.

Risks: conv changes whole numbers to int64 and empty tables to map[string]any{} for the four not-yet-migrated modules (documented in the notes; full normalisation is TASK-104). Hand-written cache.d.tl stays until TASK-103 generates it.
<!-- SECTION:FINAL_SUMMARY:END -->
