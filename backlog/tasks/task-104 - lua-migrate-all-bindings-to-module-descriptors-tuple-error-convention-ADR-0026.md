---
id: TASK-104
title: >-
  lua: migrate the simple bindings to module descriptors (env, log, config,
  events, queue)
status: To Do
assignee: []
created_date: '2026-12-07T01:14:00Z'
updated_date: '2026-12-07T19:28:00Z'
labels:
  - lua
  - breaking
milestone: m-8
dependencies:
  - TASK-102
  - TASK-103
  - TASK-115
  - TASK-123
ordinal: 104000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Split out of the original all-bindings migration (2026-12-07). Port only env, log, config, events and queue to the decision-18 Cobra-shaped New(bindings) *lua.Module descriptor, replacing their hand-written Bindings/Loader/TypeStub triples. db is TASK-124, ai (agent -> ai) is TASK-125, and site is TASK-112 - do not touch them here.

Normalise semantics to the uniform (value, err) tuple with a clean break (no shims; pre-1.0, no external users): errors become (nil, message), multi-values become a table. Record the old-to-new migration table in the ticket notes. Providers keep installing in Register and no-op cleanly without a shared lua environment. Add each module to the genlua catalog and commit generated stubs; no hand-written .d.tl. ADR-0026 (TASK-123) must exist first and is the design reference.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 env/log/config/events/queue expose New(bindings) *lua.Module; no hand-written Loader/TypeStub triples or duplicate luaToGo remain in these packages.
- [ ] #2 Every function uses (value, err) with no shims; multi-values are tables; the old-to-new migration table is in the ticket notes.
- [ ] #3 Each module is in the genlua catalog with a generated stub; just lua-check clean; Teal type-check tests pass; hex.3 regenerated.
- [ ] #4 Providers install at Register and no-op cleanly without a shared lua environment; black-box Lua tests cover each function and the error path.
- [ ] #5 ADR-0026 linked; docs updated; gofmt/vet/race/examples/lint green.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Catalog coverage (2026-12-07): as each remaining module moves to a descriptor, add it to the genlua catalog so its stub is generated. Raw-only functions cannot be stubbed from metadata; TASK-118 covers catalog-completeness checks, TASK-119 covers generator ergonomics, and TASK-121 covers deriving Teal records from Go structs.
<!-- SECTION:NOTES:END -->
