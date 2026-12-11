---
id: TASK-166
title: 'cmd/hex: add make docs scaffold'
status: To Do
assignee: []
created_date: '2026-12-11T20:02:00Z'
labels:
  - cli
  - docs
  - scaffolder
milestone: m-11
dependencies:
  - TASK-161
type: feature
ordinal: 166000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Consumer apps need the collocated docs source shape without hand-copying it. Add a `hex make docs` generator that emits docs/wiki/{content,theme,resources,package.json} and wires the docs artifact workflow after the docs layout is established.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex make docs emits the docs/wiki source layout with content, theme, resources, frontend config and a starter page.
- [ ] #2 The generated docs source builds with the docs frontend and gen docs; no framework theme or assets are embedded.
- [ ] #3 Marker wiring/config is idempotent and covered by generator tests.
- [ ] #4 Help, examples and docs describe the command; gofmt/vet/build/race tests are green.
<!-- AC:END -->
