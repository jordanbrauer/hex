---
id: TASK-193
title: 'model: add Lua/REPL projection and Teal stubs'
status: Done
assignee: []
created_date: '2026-12-16T21:58:00Z'
updated_date: '2026-12-16T23:46:00Z'
labels:
  - model
  - lua
  - feature
milestone: m-14
dependencies:
  - TASK-190
  - TASK-191
ordinal: 193000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Project model actions into the existing Lua runtime descriptors: build lua.Module programmatically from ModelSchema/actions (records/fields/params/returns, snake_case, (value, err)), install through lua/provider, expose actions in REPL, and generate Teal stubs via hex/gen without a database connection. Manual Lua modules remain compatible.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Model metadata/actions are converted into existing lua.Module descriptors with records/fields, snake_case names, action params/returns, and (value, err) semantics; generated descriptors validate via lua.Module.Validate.
- [x] #2 lua/provider installs model modules into the shared environment; REPL/run can invoke actions through the same Go action dispatcher; no duplicate action logic.
- [x] #3 hex gen lua/app catalogue can render Teal stubs from model metadata without opening a database; manual framework/app Lua descriptors still coexist.
- [x] #4 Error propagation identifies model/action; script values never expose internal repository/hook details; no route-specific or path-specific exceptions.
- [x] #5 Black-box tests cover module shape, action calls from Lua/REPL, validation/errors, Teal stub output, and manual descriptor compatibility.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add model/lua (modellua) descriptor adapter from cached ModelSchema/actions: snake_case module/functions/records, model input/output/query/custom records, (value, err) handlers through shared Dispatcher with validation/policy/hooks/transactions and lua-surface binding/encoding.
2. Add model/lua/provider Boot wiring that resolves the container lua env + model catalog without Register-time container.Make, renders Teal stubs via gen.RenderStub, and installs modules into the shared environment for REPL/run.
3. Add embedded testdata fixtures and black-box tests for module shape/records/Validate, action selection/disabled/custom actions, Lua invocation success, validation/typed/bind errors, hooks/transactions/policy/interceptors, provider REPL/run integration, Teal stub generation without DB + manual/framework descriptor coexistence, and architecture/no core lua import.
4. Add ADR-0032 and update ADR-0029 package roster; verify gofmt, build, vet, race, targeted tests, just lua-check, just lint, just arch; run independent review and commit once.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented optional package-only model Lua projection in hex/model/lua (package modellua) plus hex/model/lua/provider and shared internal luafield reflection helper, with ADR-0032 and ADR-0029 package roster update. Adapter.New builds one lua.Module per model collection from cached ModelSchema/Action metadata (snake_case functions, model/store/update/query/relation/custom records, Teal types, (value, err), Module.Validate) with Models/Actions selection, disabled action filtering, and custom action support (struct/scalar/empty inputs). Handlers bind strict Lua tables (lua/conv leaf values, time RFC3339, base64 bytes) and call the shared model.Dispatcher directly, preserving validation, policy, hooks, transactions, interceptors, model/action error context, and Lua-surface visibility without exposing internal metadata/repo/hook values. Provider resolves shared *lua.Environment and *model.Catalog during Boot (no Register-time container.Make; silent no-op without Lua env; helper provider.Install), renders Teal stubs via gen.RenderStub and installs modules so REPL/run see model actions. Descriptors plug into gen.Entry catalogues with framework.ReadOnly()/manual descriptors and render stubs from model.Define[T]() with no repository/DB; manual descriptors coexist on the shared environment. Black-box modellua_test/provider_test tests use embedded testdata Lua/Teal fixtures and cover module shape/records/Validate, selection/disabled/custom actions, Lua action calls, validation/typed/bind errors, hooks/transactions/policy/interceptors, provider REPL/run integration, Teal stub generation without DB, manual/framework catalogue coexistence, provider Boot selection/no-op/missing catalog, and architecture/no core Lua import.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added hex/model/lua (Adapter/Options/New/Modules/Module/Install, descriptor/record/bind/encode logic), hex/model/lua/provider (Boot wiring + Install helper + Teal stub registration), hex/model/internal/luafield, ADR-0032, ADR-0029 package roster, and black-box tests with embedded testdata fixtures. Why: project cached model schemas/actions into existing lua.Module descriptors and the shared Lua/REPL runtime through the same model.Dispatcher while keeping model core Lua-free and Teal stubs generatable without a database. Verification: gofmt -l . clean; go build ./...; go vet ./...; go test -race ./...; just lua-check; just lint (golangci-lint 0 issues); just arch; independent reviewer 5/5 ACs PASS, 0 blocking findings. Risks: models contributed by a model/provider.Contribution Boot running after model/lua/provider.Boot must be ordered before surface providers; update input records exclude the primary and receive it as the first argument; custom scalar inputs use a single value argument.
<!-- SECTION:FINAL_SUMMARY:END -->
