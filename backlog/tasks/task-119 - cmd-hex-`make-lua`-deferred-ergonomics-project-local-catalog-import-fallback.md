---
id: TASK-119
title: >-
  cmd/hex: `make lua` deferred ergonomics (project-local catalog + import
  fallback)
status: To Do
assignee: []
created_date: '2026-12-07T18:39:00Z'
updated_date: '2026-12-07T22:14:00Z'
labels:
  - lua
  - scaffolder
milestone: m-8
dependencies:
  - TASK-105
ordinal: 119000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Deferred notes from TASK-105. Two small generator follow-ups: (1) project-local gen-lua catalog injection — today adding a generated binding package to the hex framework catalog is a documented manual step; decide whether `make lua` can safely append/emit a catalog entry for consumer projects (and document the answer); (2) single-line `func Boot(...) error { ... }` style boot.go makes marker wiring fall back to an error after files are written — make the command detect the unsupported shape before writing, or handle it without leaving a partial scaffold.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 `hex make lua` scaffolds the app-local catalog/registration + stub-generation wiring (or an equivalent safe mechanism), and the generated project builds/tests with the module requiring correctly.
- [ ] #2 The single-line `app/boot.go` shape is either wired correctly or rejected before any files are written; no partial scaffold is left behind.
- [ ] #3 Harness tests cover consumer module registration, local stub generation, both boot.go shapes, and the dry-run path; docs show the end-to-end consumer flow.
- [ ] #4 No new dependencies; gofmt/vet/race green.
<!-- AC:END -->
