---
id: TASK-175
title: 'docs: document Lua template scripts and directory scopes'
status: To Do
assignee: []
created_date: '2026-12-15T17:15:00Z'
labels:
  - docs
  - lua
  - view
milestone: m-12
dependencies:
  - TASK-174
type: feature
ordinal: 175000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Document the Lua/Teal/Fennel template script feature end-to-end: arbitrary files, global exports, local privacy, shared directory scopes, inheritance/shadowing/collision rules, map-first data, embedding, function bridges, and component conventions without a component registry.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Reference documentation covers script discovery, globals/local, scopes, map-first data, embedding, Lua/SafeHTML errors and RuntimeFuncMap merging.
- [ ] #2 A guide shows a colocated template + script helper/component-style directory and a clear migration note for data.lua-style files.
- [ ] #3 docs/wiki search/graph/index links and site build stay green; no stale data-file-only wording remains.
- [ ] #4 Examples cover .gotmpl and at least one preprocessor; docs-site/example-site and link checks pass.
<!-- AC:END -->
