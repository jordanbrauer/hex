---
id: TASK-165
title: 'site: resolve assets binding and union theme assets'
status: To Do
assignee: []
created_date: '2026-12-11T20:02:00Z'
updated_date: '2026-12-11T20:02:00Z'
labels:
  - site
  - frontend
milestone: m-11
dependencies:
  - TASK-158
  - TASK-159
type: feature
ordinal: 165000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
site/provider currently requires a complete asset set and does not resolve the shared binding. Make it resolve optional "assets", union theme assets with the project frontend, and apply one precedence rule in both serve and build. An explicit Assets field wins.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 site/provider resolves "assets" when no explicit Assets is supplied and leaves the provider usable when neither exists.
- [ ] #2 Theme assets and project frontend files are unioned with project frontend winning consistently in serve and build.
- [ ] #3 The existing CLI assets loader and site build copy path use the same precedence.
- [ ] #4 Tests cover explicit assets, shared binding, theme-only, frontend-over-theme and no-assets cases.
- [ ] #5 gofmt, vet, build, race tests, docs-site and example-site are green.
<!-- AC:END -->
