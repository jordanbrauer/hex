---
id: TASK-170
title: 'docs: add moved-page redirects for published URLs'
status: To Do
assignee: []
created_date: '2026-12-12T00:05:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - docs
  - icebox
milestone: m-24
dependencies:
  - TASK-154
type: feature
ordinal: 170000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
TASK-154 provides redirect support, but the docs site has not added any real moved-page mappings because the docs are not published and old URLs intentionally 404. When docs URLs become stable, add redirect_from entries for renamed/moved pages and verify they are absent from indexes.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A concrete list of moved/renamed docs URLs is collected from the published URL history.
- [ ] #2 Each moved page declares redirect_from pointing at its replacement; static build emits redirect artifacts and serve returns 301.
- [ ] #3 Redirects are absent from search, graph, lexicon and stats, and do not shadow wikilinks.
- [ ] #4 docs-site artifact assertions and link/index checks remain green.
<!-- AC:END -->
