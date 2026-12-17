---
id: TASK-205
title: >-
  docs: document REPL/TUI architecture, markup layout, Lua UI hooks, and
  provider wiring
status: To Do
assignee: []
created_date: '2026-12-17T01:26:00Z'
updated_date: '2026-12-17T01:26:00Z'
labels:
  - docs
  - repl
  - tui
milestone: m-15
dependencies:
  - TASK-201
  - TASK-202
  - TASK-203
  - TASK-204
ordinal: 205000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Update user-facing docs for the REPL/TUI surface: first-class react/embedded component API, standalone command/provider lifecycle/generated app wiring, tui/markup slot layout DSL, app/repl embedded scripts and require("repl") keymap/command/hud/on/colon-command API, HUD/full-screen keys, model/action panel, and architecture boundaries. Update CONTEXT/README/AGENTS/scaffold docs, examples if relevant, CLI reference/manpages; keep TASK-198/TASK-199 future notes accurate.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 docs/wiki includes REPL/TUI reference/guides covering embeddable component API, standalone surface/provider lifecycle, markup layout DSL/static slots, colon commands, HUD segments/full-screen toggle, Lua UI hooks/script loading, and model/action panel.
- [ ] #2 CONTEXT/README/AGENTS/scaffold docs describe hex/repl vs hex/tui vs tui/console boundaries and provider wiring; no stale lua/repl-as-owner or dot-command claims remain in active docs.
- [ ] #3 Lua hook examples show require("repl") keymap/command/hud/on + embedded app/repl scripts and shared-env trust/UI-only boundary; examples compile/render where docs claim.
- [ ] #4 CLI reference/manpages regenerated; docs-site/example-site/search/graph/link checks green; gofmt/vet/build/race/lint/arch pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Audit docs references/guides/current REPL docs. 2. Write REPL/TUI reference/guide and markup/hook docs. 3. Update CONTEXT/README/AGENTS/scaffolds/CLI docs/manpages. 4. Verify docs links/search/graph/site builds and gates.
<!-- SECTION:PLAN:END -->
