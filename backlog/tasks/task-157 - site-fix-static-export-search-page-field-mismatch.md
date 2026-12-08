---
id: TASK-157
title: 'site: fix static export search page field mismatch'
status: To Do
assignee: []
created_date: '2026-12-08T19:33:00Z'
labels:
  - site
  - bug
milestone: m-3
dependencies: []
ordinal: 157000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Follow-up from m-9 docs QA (TASK-149/TASK-152 notes). The static export’s built-in `/search/` page reads legacy `d.t`/`d.s` fields while `/search-index.json` emits `title`/`url`/`summary`/... so search returns nothing on exported sites. Fix the engine/theme glue (field names and escaping), add a black-box test that builds a site and asserts search finds a known term, and confirm the served palette and search index contract are unchanged. Docs guide already avoids claiming exported search works; update it if the fix changes the workflow.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A static site built with `hex site build` returns matching results from its `/search/` page for a known term.
- [ ] #2 The search-index contract (`title`/`url`/`summary`/...) is unchanged; the served palette still works.
- [ ] #3 Black-box test covers build + search behavior; no unrelated site changes.
- [ ] #4 gofmt/build/vet/test-race, just docs-site/lua-check/man-check/lint green.
<!-- AC:END -->
