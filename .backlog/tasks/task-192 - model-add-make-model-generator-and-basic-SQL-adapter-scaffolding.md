---
id: TASK-192
title: 'model: add make model generator and basic SQL adapter scaffolding'
status: To Do
assignee: []
created_date: '2026-12-16T21:58:00Z'
updated_date: '2026-12-16T21:58:00Z'
labels:
  - model
  - cli
  - generator
  - feature
milestone: m-14
dependencies:
  - TASK-190
  - TASK-191
ordinal: 192000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add code-first hex make model generation matching Laravel/Rails/Phoenix conventions and the hexagonal layout: domain/<model> struct+tags/hooks and repository port, raw SQL up/down migrations, basic SQL adapter in infrastructure/<dialect> (via flag or make adapter integration), and app/provider/models.go catalog registration. Generated code is editable source; no query DSL/filtering/relations DSL; naming uses hex/str/inflection.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex make model <name> generates domain/<name>/<name>.go and repository.go, raw SQL migrations, and app/provider/models.go registration (idempotent marker-safe) using inflection naming and declarative primary tag.
- [ ] #2 Adapter generation (flag and/or existing make adapter integration) emits infrastructure/<dialect>/<name>_repository.go with basic CRUD mapping db tags; generated code compiles and uses repository port only (no adapter in domain).
- [ ] #3 Generated migrations are raw SQL files (create/drop table with columns/PK/timestamps/FK basics where relations exist), standalone and hand-editable; no runtime model introspection for migrations.
- [ ] #4 Generator supports basic options (fields/relations or clear prompts/flags, migration/table overrides, dry-run/format/force via existing generator conventions) and does not add a descriptor-only runtime; existing make domain/adapter behavior remains compatible.
- [ ] #5 Unit/golden tests cover generated files, compilation, marker wiring, rollback/force/dry-run, naming, and command help/manpages updated; just examples/race/lint gates pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Define model generator blueprint/templates for domain model/port, raw SQL migration, SQL adapter, and provider registration. 2. Wire hex make model flags/validation/preflight/markers. 3. Integrate adapter generation path and naming via hex/str inflection. 4. Add golden/fixture/compile tests and regenerate CLI docs/manpages. 5. Verify existing generators.
<!-- SECTION:PLAN:END -->
