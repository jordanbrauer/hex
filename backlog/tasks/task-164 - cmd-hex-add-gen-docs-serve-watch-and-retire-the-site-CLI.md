---
id: TASK-164
title: 'cmd/hex: add gen docs serve/watch and retire the site CLI'
status: To Do
assignee: []
created_date: '2026-12-11T20:02:00Z'
updated_date: '2026-12-11T20:02:00Z'
labels:
  - cli
  - docs
  - frontend
milestone: m-11
dependencies:
  - TASK-163
  - TASK-165
type: feature
ordinal: 164000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add gen docs --serve and --serve --watch for development parity, reusing the site library/provider. Retire the generic hex site serve and hex site build commands, then update manpages, CI, just recipes, docs and examples to use gen docs.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 gen docs --serve and --serve --watch serve and rebuild the docs site with the same behavior as the retired hex site commands.
- [ ] #2 hex site serve and hex site build are removed from the CLI; no alias is added; hex/site remains a library/provider.
- [ ] #3 Manpages, commands tests, just recipes, CI, docs and examples use gen docs.
- [ ] #4 Docs-site and example-site artifact checks still pass.
- [ ] #5 gofmt, vet, build, race tests and lint/man-check are green.
<!-- AC:END -->
