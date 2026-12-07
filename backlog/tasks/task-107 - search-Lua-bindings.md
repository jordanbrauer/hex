---
id: TASK-107
title: 'search: Lua bindings'
status: To Do
assignee: []
created_date: '2026-12-07T01:14:00Z'
updated_date: '2026-12-07T18:43:00Z'
labels:
  - lua
  - feature
milestone: m-8
dependencies:
  - TASK-103
ordinal: 107000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Milestone "Lua API parity": add Lua bindings for hex/search in the decision-18 module-descriptor shape (Full-text search (memory/sqlite) — index/query/delete, hit tables.). Follow the (value, err) tuple convention and ship a generated Teal stub; register from the package's provider in Register (soft no-op when no shared lua env). Do not add a new binding implementation style — extend the descriptor/builder if something is missing.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex/search/lua exposes New(bindings) *lua.Module with documented functions and a generated stub.
- [ ] #2 Provider installs the module in Register and no-ops cleanly without a shared lua environment.
- [ ] #3 Black-box Lua tests cover each function and the error path; Teal type-check test passes.
- [ ] #4 wrapped-libraries/AGENTS/docs updated only if the surface changes them.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Design notes at pickup (2026-12-07): search/provider binds only a search.Opener (opening an index needs an app-specific Schema), so the Lua module cannot be installed by search/provider as originally worded. Use a dedicated search/lua/provider with a consumer-supplied Index (or Opener+Schema if simpler) that installs in Register and no-ops without a shared lua env; search/provider stays opener-only. Use Call.Decode for document/query tables and TASK-115 structs. Named Teal records (document/query/hit/results) require a small additive genlua/lua.Module extension for auxiliary record declarations — that is allowed here; do not hand-write the stub (TASK-121 covers deriving records from Go structs, which is different).
<!-- SECTION:NOTES:END -->
