---
id: TASK-128
title: 'lua: variadic function support in module descriptors and generated stubs'
status: To Do
assignee: []
created_date: '2026-12-07T20:15:00Z'
updated_date: '2026-12-07T20:15:00Z'
labels:
  - lua
  - core
milestone: m-8
dependencies:
  - TASK-102
ordinal: 128000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Owner decision (2026-12-07) on the db design: variadic arguments are a general descriptor feature, not a db-only workaround. Add variadic metadata to lua.Function (e.g. a Variadic(type) option, default type any) so a function can declare trailing varargs; genlua renders them as `...: <type>` in the Teal signature and LuaDoc, Module.Validate keeps rejecting non-snake visible names, and Install is unchanged (handlers read extra arguments via Call). Add a small Call helper for the variadic tail (e.g. Args(from int) []lua.LValue or Rest) to avoid hand-rolled loops. Tests: signature rendering, determinism, Teal check, runtime tail access, generated stub/hex.3, no new deps.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 lua.Function/lua.Module expose variadic metadata; genlua renders `...: <type>` (default any) plus a LuaDoc tag.
- [ ] #2 Call offers a documented helper for arguments after a fixed index; handlers can consume them without hand-rolled stack loops.
- [ ] #3 Generated stub + Teal type-check tests (positive/negative) and hex.3 updated; just lua-check clean.
- [ ] #4 No new dependencies; gofmt/vet/race/examples/lint green.
<!-- AC:END -->
