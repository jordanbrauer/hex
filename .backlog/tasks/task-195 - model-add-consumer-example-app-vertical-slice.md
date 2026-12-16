---
id: TASK-195
title: 'model: add consumer example app vertical slice'
status: To Do
assignee: []
created_date: '2026-12-16T21:58:00Z'
updated_date: '2026-12-16T21:58:00Z'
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
- [ ] #1 examples/<model-demo> is its own Go module using replace ../.. with domain/<model> struct/tags/repository port, infrastructure/<dialect> SQL adapter, raw SQL migration, app/provider/models.go registration, and generated-by-make-model source.
- [ ] #2 Default model actions work end-to-end: HTTP/OpenAPI routes and /openapi.json reflect model/action schemas, Lua/REPL invokes actions, and validation/error responses use the shared model contract.
- [ ] #3 Tests (webtest + model/Lua) boot the consumer app, exercise CRUD/custom action/validation/error paths against SQLite, and prove the framework contains no application Model type.
- [ ] #4 The example documents the hexagonal layout and relationships between domain, infrastructure, provider, migrations, model actions, and surface adapters; just examples passes.
- [ ] #5 No generated DTO/Go-codegen component is needed for Huma/OpenAPI (Huma removed); OpenAPI is generated programmatically from model metadata.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Create examples module and own Model/port/migration/provider using generated make model shapes. 2. Add SQLite adapter and seed/raw migration. 3. Wire HTTP/OpenAPI (TASK-99) and Lua/REPL (TASK-193) projections. 4. Add README/routes and black-box tests. 5. Verify examples/race/lint.
<!-- SECTION:PLAN:END -->
