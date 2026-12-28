---
id: TASK-275
title: 'Epic: Lua generator script stage and console module'
status: To Do
assignee: []
created_date: '2026-12-28T19:50:00Z'
updated_date: '2026-12-28T19:53:00Z'
labels:
  - lua
  - scaffolder
milestone: m-26
dependencies: []
references:
  - docs/adr/0038-cli-only-generators-and-unified-hex-discovery.md
  - lua/plugin
  - tui/console
  - gen/framework
  - lua/provider
documentation:
  - doc-19
  - decision-37
priority: high
type: feature
ordinal: 290000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Outcome epic for the optional Lua/Teal/Fennel generator script stage over the static plan and descriptor-backed generator/console modules with auto-preload, prompt/non-interactive semantics, stubs, and docs. Implements decision-37, ADR-0038, doc-19.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 All child tasks are Done: console module + interactive flag/stream plumbing, generator script stage over the plan, and docs/stubs/trust updates.
- [ ] #2 Generator scripts (lua/tl/fnl) mutate/add/skip plan entries with per-call table data, never write directly, and report actions in dry-run without partial output on failure.
- [ ] #3 Console and generator modules are descriptor-backed/catalogued with generated stubs/manpages; prompts route to stderr and honor --non-interactive/--yes semantics for generator and command invocations.
<!-- AC:END -->
