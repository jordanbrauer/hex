---
id: TASK-102
title: 'lua: shared value conversion + Cobra-shaped Module/Function builder'
status: To Do
assignee: []
created_date: '2026-12-07T01:14:00Z'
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
- [ ] #1 lua/conv replaces all duplicated luaToGo switches; one implementation with tests for scalars, tables, maps, slices, nil and unsupported types.
- [ ] #2 lua.Module/lua.Function/lua.Call provide the Cobra-style New()/private-constructor shape, typed args, (Value, error) handlers, and Install(env) registration.
- [ ] #3 New(zeroBindings) builds a complete module tree without panicking or touching bindings (schema-only construction proven by test).
- [ ] #4 cache is migrated as the reference: existing Lua behaviour preserved except the documented tuple/error convention change; black-box tests cover each function and the error path.
- [ ] #5 No new module dependencies; gofmt clean, go vet, go test -race ./... green.
<!-- AC:END -->
