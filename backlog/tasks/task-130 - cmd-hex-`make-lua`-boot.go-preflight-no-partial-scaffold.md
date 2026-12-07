---
id: TASK-130
title: 'cmd/hex: `make lua` boot.go preflight (no partial scaffold)'
status: To Do
assignee: []
created_date: '2026-12-07T22:31:00Z'
updated_date: '2026-12-07T22:31:00Z'
labels:
  - lua
  - tooling
milestone: m-8
dependencies:
  - TASK-105
ordinal: 130000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Split from TASK-119 (2026-12-07). `make lua` can write files before discovering that `app/boot.go` uses a single-line `func Boot(...) error { ... }` shape, leaving a partial scaffold. Fix by wiring that shape correctly or detecting/rejecting it before any files are written. Add harness tests for the single-line shape, the multi-line marker shape, and `--dry-run`; no partial tree on failure. Depends on TASK-105. Small and independent of the hex/gen refactor.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A single-line `app/boot.go` is wired correctly or rejected before any files are written.
- [ ] #2 No partial scaffold remains on rejection; existing multi-line marker wiring is unchanged.
- [ ] #3 Harness tests cover both shapes plus --dry-run.
- [ ] #4 No new dependencies; gofmt/vet/race green.
<!-- AC:END -->
