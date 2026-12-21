---
id: TASK-198
title: >-
  Icebox: investigate unifying TUI markup with the HTML/Markdown/web rendering
  pipeline
status: To Do
assignee: []
created_date: '2026-12-17T01:07:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - icebox
  - tui
  - markup
  - architecture
milestone: m-24
dependencies: []
ordinal: 198000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Future investigation only: hex/repl will extend the existing hex/tui/markup XML layout DSL for now. Later, evaluate whether TUI markup can share the same rendering/template pipeline/model as hex/view HTML, Pug/Jade, Markdown and site rendering (component nodes, data binding, preprocessors, asset/markup handling), or whether TUI layouts should remain a purpose-built DSL.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Spike compares the hex/tui/markup layout model with hex/view HTML/Pug/Markdown rendering and identifies what could share (parser/IR/bindings/preprocessors) vs what cannot (terminal layout/style semantics).
- [ ] #2 Document tradeoffs, migration/compatibility implications, and whether sharing is worth the coupling; no production code required unless a small prototype informs the decision.
- [ ] #3 Record a recommendation for a future milestone/task; current hex/repl work continues on the existing markup DSL.
<!-- AC:END -->
