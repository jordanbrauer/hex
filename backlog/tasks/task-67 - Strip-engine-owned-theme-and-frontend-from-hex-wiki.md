---
id: TASK-67
title: Strip engine-owned theme and frontend from hex/wiki
status: To Do
assignee: []
created_date: '2026-12-05T18:09:00Z'
updated_date: '2026-12-05T18:09:00Z'
labels:
  - refactor
  - wiki
milestone: m-4
dependencies:
  - TASK-63
  - TASK-64
ordinal: 67000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
hex/wiki becomes mechanism only: keep Site build/indexes/search wiring, renderer (executing app-supplied templates), provider, Lua blocks, and the theme CONTRACT (Theme interface, Tokens, Overlay, FromDirectory). Remove: the embedded default theme (templates, chroma.css, tokens defaults), wiki/render/assets embedding (wiki.js/wiki.css plumbing, hashing, asset handler), and delete wiki/frontend/ entirely.

Renderer tests move to testdata/ fixture themes; provider requires an explicit Theme from the app; examples/wiki owns its theme files outright (copied from the former default theme) and uses hex/asset for resolution. Remove the frontend-skip test hacks and the npm-specific justfile recipes for wiki/frontend; decisions/docs annotated.
<!-- SECTION:DESCRIPTION:END -->
