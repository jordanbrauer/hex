---
id: TASK-199
title: 'Icebox: revisit scripted run command ownership after the REPL split'
status: To Do
assignee: []
created_date: '2026-12-17T01:11:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - icebox
  - repl
  - lua
  - architecture
milestone: m-24
dependencies: []
ordinal: 199000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Track the deferred organizational question: interactive repl moves to first-class hex/repl, while the scripted run command stays in lua/provider for now. Later decide whether run belongs with hex/repl/lua, lua/provider, or a shared console/runner package, without breaking app command wiring.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Compare keeping run in lua/provider vs moving it under hex/repl/lua or a shared runner package after the first repl slice lands.
- [ ] #2 Account for non-TUI/scripted usage, Cobra command ownership, shared Lua eval adapter, and generated app root wiring.
- [ ] #3 Record a recommendation/task only; no production code required for this icebox item.
<!-- AC:END -->
