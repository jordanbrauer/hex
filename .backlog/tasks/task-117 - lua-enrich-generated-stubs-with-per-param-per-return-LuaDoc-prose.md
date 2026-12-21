---
id: TASK-117
title: 'lua: enrich generated stubs with per-param/per-return LuaDoc prose'
status: To Do
assignee: []
created_date: '2026-12-07T18:39:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - lua
  - docs
  - icebox
milestone: m-24
dependencies:
  - TASK-116
ordinal: 117000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Follow-up to TASK-116. The generated stubs now carry function prose plus type-only `---@param`/`---@return` tags. This ticket adds the missing descriptions: per-parameter prose from Param.Doc, and return descriptions for the `(value, err)` tuple. That needs descriptor metadata for returns (e.g. ReturnDocs or a Return{Type,Doc}) without breaking existing Returns("string","string") call sites, plus filling Param.Doc on the reference modules (cache, disk) and documenting the convention. Keep prose optional: an empty doc still renders the tag line.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Param.Doc is rendered as the description after the type tag; empty docs render a bare tag line.
- [ ] #2 Return descriptions are supported without breaking existing Returns call sites, together with a documented convention for the (value, err) tuple.
- [ ] #3 cache and disk stubs are enriched as references; just lua-check clean; hex.3 unaffected.
- [ ] #4 Render/genlua tests cover prose, empty docs, multi-line descriptions and determinism.
- [ ] #5 No new dependencies; gofmt/vet/race and the pinned lint green.
<!-- AC:END -->
