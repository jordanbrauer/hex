---
id: TASK-119
title: >-
  cmd/hex: `make lua` deferred ergonomics (project-local catalog + import
  fallback)
status: To Do
assignee: []
created_date: '2026-12-07T18:39:00Z'
updated_date: '2026-12-07T22:14:00Z'
labels:
  - lua
  - scaffolder
milestone: m-8
dependencies:
  - TASK-105
ordinal: 119000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Owner clarification (2026-12-07): hex applications must be able to add their own Lua APIs to the shared environment - that is the reason `hex make lua` exists. The framework genlua catalog is for built-in modules; consumer apps need a first-class local path to register their own module descriptors and generate their own Teal stubs without editing hex internals.

Required: (1) `hex make lua` scaffolds the consumer wiring for a generated module - the binding package/provider already exists; add the app-local catalog/registration mechanism (e.g. a generated app/lua/modules.go catalog + go:generate hook, or a project-local `hex gen-lua --catalog` mode) so the app can install its module and generate its stub from its own descriptors; (2) `hex make lua` must not leave a partial scaffold when app/boot.go uses a single-line `func Boot(...) error { ... }`; either wire it correctly or reject before writing; (3) documentation shows the end-to-end consumer flow: make lua -> register provider -> require("mymodule") -> generate/check the app-local Teal stub -> Teal type-check; no framework catalog edits.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 `hex make lua` scaffolds the app-local catalog/registration + stub-generation wiring (or an equivalent safe mechanism), and the generated project builds/tests with the module requiring correctly.
- [ ] #2 The single-line `app/boot.go` shape is either wired correctly or rejected before any files are written; no partial scaffold is left behind.
- [ ] #3 Harness tests cover consumer module registration, local stub generation, both boot.go shapes, and the dry-run path; docs show the end-to-end consumer flow.
- [ ] #4 No new dependencies; gofmt/vet/race green.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Consumer-local catalog is required (owner, 2026-12-07): applications add their own Lua APIs, so `make lua` must scaffold the app-local catalog/registration and stub-generation path, not tell users to edit hex internal catalogs. The framework genlua catalog remains for built-ins; TASK-118 completeness applies to framework modules only.
<!-- SECTION:NOTES:END -->
