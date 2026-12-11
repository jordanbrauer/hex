---
id: TASK-162
title: 'site build: preserve dist/wiki assets with temp-and-swap'
status: To Do
assignee: []
created_date: '2026-12-11T20:02:00Z'
updated_date: '2026-12-11T20:02:00Z'
labels:
  - site
  - frontend
milestone: m-11
dependencies:
  - TASK-161
type: feature
ordinal: 162000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
hex site build currently wipes its output directory, which would destroy a docs frontend output already written to dist/wiki/assets. Change the exporter to build into a temporary tree, preserve/copy assets as needed, and atomically replace dist/wiki without leaving stale pages.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 site build preserves dist/wiki/assets and removes stale HTML/JSON from previous runs.
- [ ] #2 A failed build leaves the previous output tree intact; temporary output is cleaned up.
- [ ] #3 Tests cover first build, rebuild with stale pages, preserved assets and build failure.
- [ ] #4 No separate docs frontend output directory is required.
- [ ] #5 gofmt, vet, build, race tests, docs-site and example-site are green.
<!-- AC:END -->
