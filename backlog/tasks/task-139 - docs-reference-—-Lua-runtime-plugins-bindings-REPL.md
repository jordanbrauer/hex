---
id: TASK-139
title: 'docs: reference — Lua runtime, plugins, bindings, REPL'
status: To Do
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T00:12:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 139000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Breadth-first reference batch for Lua. Pages: runtime/environment, plugin discovery (.hex/command), binding descriptors/ADR-0026 (module shape, Call/Decode, stubs, LuaDoc), and the REPL (modes, history, completion, Teal). Source of truth for module surfaces: lua.Module descriptors, generated .d.tl stubs and hex.3; pages are hand-written now, generated reference is later (decision-22). Document trust model/sandbox posture (decision-6) and require/error tuples.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Pages cover runtime/plugin/bindings/REPL accurately, including the descriptor and stub workflow and trust model.
- [ ] #2 Module reference tables/snippets are sourced from descriptors/stubs/hex.3 and current require names (ai, not agent).
- [ ] #3 Examples/Teal snippets are verified; links to ADRs/guides and cross-links correct; build/search clean.
- [ ] #4 Independent reviewer verifies claims against source.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Reference rendering (2026-12-07): hand-write these pages as static Markdown with fenced `lua`/`teal` snippets sourced from descriptors/stubs/hex.3. Do not build a custom Lua block for the first pass; generated API pages are decision-22 work. If live embedding is ever needed, it should be a Go block (descriptors are the source of truth), not a Lua block.
<!-- SECTION:NOTES:END -->
