---
id: TASK-193
title: 'model: add Lua/REPL projection and Teal stubs'
status: To Do
assignee: []
created_date: '2026-12-16T21:58:00Z'
updated_date: '2026-12-16T21:58:00Z'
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
- [ ] #1 Model metadata/actions are converted into existing lua.Module descriptors with records/fields, snake_case names, action params/returns, and (value, err) semantics; generated descriptors validate via lua.Module.Validate.
- [ ] #2 lua/provider installs model modules into the shared environment; REPL/run can invoke actions through the same Go action dispatcher; no duplicate action logic.
- [ ] #3 hex gen lua/app catalogue can render Teal stubs from model metadata without opening a database; manual framework/app Lua descriptors still coexist.
- [ ] #4 Error propagation identifies model/action; script values never expose internal repository/hook details; no route-specific or path-specific exceptions.
- [ ] #5 Black-box tests cover module shape, action calls from Lua/REPL, validation/errors, Teal stub output, and manual descriptor compatibility.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add model→lua.Module adapter in an optional package with no core lua import. 2. Wire lua/provider/REPL integration and app catalogue hooks. 3. Add Teal stub generation tests using shared gen machinery. 4. Test action invocation/errors and coexistence. 5. Verify lua-check/race.
<!-- SECTION:PLAN:END -->
