---
id: TASK-120
title: 'disk: Lua multi-disk selection'
status: To Do
assignee: []
created_date: '2026-12-07T18:39:00Z'
updated_date: '2026-12-07T18:39:00Z'
labels:
  - lua
  - disk
  - feature
milestone: m-8
dependencies:
  - TASK-106
ordinal: 120000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Deferred from TASK-106. The disk Lua module exposes only the default disk. Add a way for scripts to reach named disks configured in the disk namespace (e.g. `disk.use(name)` or a `disk.<name>` module), without changing the default-disk API. Follow the decision-18 module shape and generated stubs; provider wiring must stay Register-only and soft no-op without a shared lua environment.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Scripts can reach every configured disk in addition to the default; the default API is unchanged.
- [ ] #2 The generated disk stub documents the selection mechanism; just lua-check clean.
- [ ] #3 Tests cover multiple disks, missing names, and the no-lua-environment no-op.
- [ ] #4 No new dependencies; gofmt/vet/race green.
<!-- AC:END -->
