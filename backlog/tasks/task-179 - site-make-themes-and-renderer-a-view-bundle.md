---
id: TASK-179
title: 'site: make themes and renderer a view bundle'
status: To Do
assignee: []
created_date: '2026-12-15T17:43:00Z'
labels:
  - site
  - view
  - feature
milestone: m-13
dependencies:
  - TASK-177
type: feature
ordinal: 179000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Unify site/render, site/provider and theme handling around one view engine construction path. The theme is a view bundle (templates/assets/tokens/funcs) over the merged overlay FS; asset func/prefix ownership and map-vs-struct render data are defined once. Do not add directory-scoped Lua scripts here (m-12 TASK-171+); keep this task compatible with their future integration.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 site/render and view/provider share one engine/option construction seam instead of hard-coded duplicate view.New extension/preprocessor setups; asset() and asset prefix have one owner and precedence rule.
- [ ] #2 Theme templates/assets/tokens/funcs are consumed as a view template bundle over the merged overlay FS; page names (index, entry, section, tag, tags, lexicon, stats, search, notfound, 500, partials/search-results) and HasPage behavior remain compatible.
- [ ] #3 The settled map-root/struct data rule is implemented or explicitly deferred with no hidden reflection; site theme view models remain field-compatible.
- [ ] #4 Tests cover theme overlay, page dispatch, asset precedence, 404/500, search fragment and docs/examples themes.
- [ ] #5 gofmt, vet, build, race tests, docs-site and example-site pass.
<!-- AC:END -->
