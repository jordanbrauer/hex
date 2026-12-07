---
id: TASK-124
title: 'lua: migrate the db bindings to a module descriptor'
status: To Do
assignee: []
created_date: '2026-12-07T19:28:00Z'
updated_date: '2026-12-07T19:46:00Z'
labels:
  - lua
  - breaking
milestone: m-8
dependencies:
  - TASK-102
  - TASK-103
  - TASK-115
  - TASK-123
  - TASK-126
ordinal: 124000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Split out of TASK-104 (2026-12-07). Migrate hex/db/lua to the decision-18 descriptor: New(bindings) *lua.Module with query/queryOne/exec/transaction, keeping the executor/transaction semantics (transaction receives a callback and a transaction-scoped module table). Use Call.Decode for table args; uniform (value, err) tuple, clean break (no shims); no LSP/Loader/TypeStub triples; generated stub + catalog entry. Where the typed Func metadata cannot express a shape (transaction callback/table), use lua.Raw with explicit Params/Returns metadata, and explain why in the ticket notes. Preserve db/provider's lazy connection resolution and soft no-op without a shared lua environment; no RaiseError. Look at github.com/tengattack/gluasql for inspiration when designing the Lua surface, but keep hex's thin-wrapper style. Existing db/lua tests move to the new shape; add Teal type-check tests; update hex.3.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 db/lua exposes New(bindings) *lua.Module with query/queryOne/exec/transaction; executor semantics preserved.
- [ ] #2 All functions use the (value, err) tuple; no RaiseError; migration table in the notes; no shims.
- [ ] #3 Table args use Call.Decode; any Raw escape hatch has explicit stub metadata and a documented reason.
- [ ] #4 Generated db stub (catalog + just lua-check), provider install soft no-op, Teal check, black-box tests.
- [ ] #5 gofmt/vet/race/examples/lint green; docs updated.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Naming (2026-12-07): use query_one, not queryOne; TASK-126 normalizes all Lua-visible identifiers to snake_case.
<!-- SECTION:NOTES:END -->
