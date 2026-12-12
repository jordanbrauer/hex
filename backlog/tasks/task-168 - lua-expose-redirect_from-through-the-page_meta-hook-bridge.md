---
id: TASK-168
title: 'lua: expose redirect_from through the page_meta hook bridge'
status: To Do
assignee: []
created_date: '2026-12-12T00:05:00Z'
labels:
  - lua
  - site
  - feature
milestone: m-8
dependencies:
  - TASK-154
type: feature
ordinal: 168000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
TASK-154 added redirect_from to frontmatter and site entries, but the Lua page_meta bridge cannot read or set it. Extend the hook metadata record/merge so Lua hooks can inspect and derive redirects while preserving authored redirect semantics.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The Lua page_meta bridge exposes redirect_from as a string list and accepts a replacement list from filters.
- [ ] #2 Authored redirect_from survives hooks that do not touch it; hook-set redirects are validated like frontmatter redirects.
- [ ] #3 Generated Lua/Teal stubs and LuaDoc include the field without hand-maintained stubs.
- [ ] #4 Tests cover read, set, clear, merge semantics and validation failures; docs updated.
<!-- AC:END -->
