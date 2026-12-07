---
id: TASK-126
title: 'lua: normalize Lua-visible names to snake_case'
status: To Do
assignee: []
created_date: '2026-12-07T19:46:00Z'
updated_date: '2026-12-07T19:46:00Z'
labels:
  - lua
  - breaking
milestone: m-8
dependencies:
  - TASK-104
ordinal: 126000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Owner direction (2026-12-07): Lua/Teal-visible identifiers are snake_case, not camelCase (Go names stay idiomatic). Current exceptions: config.stringSlice (migrated TASK-104) and db.queryOne (still old-style; TASK-124 must land it as query_one). Audit every Lua-visible function, module field, parameter and record field; rename to snake_case with a clean break (no shims). Extend the generator/tests to reject camelCase Lua-visible names so this cannot regress, and update docs/wiki plus the ADR-0026 naming rule.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Every Lua-visible function, module field, parameter and record field is snake_case; config.string_slice replaces stringSlice and the db migration uses query_one.
- [ ] #2 The generator or a test rejects camelCase Lua-visible names (with a documented escape only if a genuine exception exists).
- [ ] #3 Generated stubs + hex.3 + Teal samples updated; just lua-check clean.
- [ ] #4 Migration notes record the renames; no shims; docs/ADR naming rule updated.
- [ ] #5 No new dependencies; gofmt/vet/race/examples/lint green.
<!-- AC:END -->
