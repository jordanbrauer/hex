---
id: TASK-195
title: 'model: add consumer example app vertical slice'
status: Done
assignee: []
created_date: '2026-12-16T21:58:00Z'
updated_date: '2026-12-17T00:07:00Z'
labels:
  - model
  - examples
  - feature
milestone: m-14
dependencies:
  - TASK-99
  - TASK-192
  - TASK-193
ordinal: 195000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add an examples/<name> consumer application that owns its own Model (domain package with struct/tags/hooks and repository port), infrastructure SQLite adapter, raw SQL migration, and app/provider/models.go catalog registration, generated/validated via hex make model. Demonstrate the default index/show/store/update/destroy actions through HTTP/OpenAPI (TASK-99), Lua/REPL (TASK-193), and tests; no Model types ship in framework.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 examples/<model-demo> is its own Go module using replace ../.. with domain/<model> struct/tags/repository port, infrastructure/<dialect> SQL adapter, raw SQL migration, app/provider/models.go registration, and generated-by-make-model source.
- [x] #2 Default model actions work end-to-end: HTTP/OpenAPI routes and /openapi.json reflect model/action schemas, Lua/REPL invokes actions, and validation/error responses use the shared model contract.
- [x] #3 Tests (webtest + model/Lua) boot the consumer app, exercise CRUD/custom action/validation/error paths against SQLite, and prove the framework contains no application Model type.
- [x] #4 The example documents the hexagonal layout and relationships between domain, infrastructure, provider, migrations, model actions, and surface adapters; just examples passes.
- [x] #5 No generated DTO/Go-codegen component is needed for Huma/OpenAPI (Huma removed); OpenAPI is generated programmatically from model metadata.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Scaffold examples/widgets module skeleton and run hex make model widget with fields+rules+SQLite adapter/migration.
2. Complete domain model tags/hooks/custom publish action, SQLite adapter transaction support, provider catalog wiring, config, HTTP/OpenAPI mount, Lua/REPL provider, and main/commands.
3. Add embedded testdata fixtures and black-box tests for HTTP/OpenAPI/Lua/REPL/model/rollback/validation/no-framework-model.
4. Write example README documenting hexagonal flow, routes, surfaces, hooks/transactions.
5. Verify gofmt/vet/build/race/targeted tests/just examples/just lint/arch and review.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented examples/widgets as an independent Go module (replace ../..) owning domain/widget (struct tags, repository port, lifecycle hooks, custom transactional publish action), infrastructure/sqlite adapter with lazy DB binding + model.Transactor, generated raw SQL migrations, app/provider/models.go catalog wiring, shared dispatcher, HTTP/OpenAPI (/openapi.json, no Huma), Lua/Repl projection with Teal stub, and config/boot/main. Added embedded testdata fixtures and black-box HTTP/webtest, Lua/REPL/run, programmatic model, and framework-architecture tests proving CRUD, custom action, validation problem+json/Lua errors, conflict/rollback transactions, hooks events, and no framework application model types. README documents hexagonal boundaries, routes, surfaces, hooks/transactions, layout, and tests.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added examples/widgets consumer example module (domain/widget model + port + hooks + publish action, SQLite adapter + transaction support, raw SQL migration, provider catalog/dispatcher/HTTP/OpenAPI/Lua wiring, README, embedded fixtures and webtest/model/Lua/REPL tests). Why: proves the model runtime, make-model generator shapes, programmatic OpenAPI 3.1, Lua/REPL projection, validation/hooks/transactions, and no framework application model types end to end. Verification: gofmt clean; go build/vet ./...; root go test -race ./...; examples/widgets go test -race ./...; just examples; just arch; just lint (0 issues); independent subagent review 5/5 ACs pass with 0 blocking findings. Risks: example uses in-memory SQLite and full-representation PATCH semantics; generator SQLite adapter was extended in-place for Transactor support and to preserve created_at.
<!-- SECTION:FINAL_SUMMARY:END -->
