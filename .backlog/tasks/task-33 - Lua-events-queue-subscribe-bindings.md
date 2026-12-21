---
id: TASK-33
title: Lua events/queue subscribe bindings
status: To Do
assignee: []
created_date: '2026-12-04T21:06:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - feature
  - lua
milestone: m-1
dependencies: []
references:
  - docs/wiki/content/reference/repl.md
ordinal: 33000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
docs/wiki/content/repl.md limitation: Lua bindings are emit/publish-only; cross-goroutine callbacks into an LState need serialisation work.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 events and queue Lua modules expose subscribe/consumer bindings with safe cross-goroutine/LState serialisation (or a documented refusal with rationale).
- [ ] #2 Race-enabled tests prove callback ordering and no data races under -race.
- [ ] #3 Generated Teal stubs regenerated and just lua-check clean; reference/repl.md limitation updated.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Groom 2026-12-21: fixed dead reference path (docs/wiki/content/repl.md → reference/repl.md); added ACs.
<!-- SECTION:NOTES:END -->
