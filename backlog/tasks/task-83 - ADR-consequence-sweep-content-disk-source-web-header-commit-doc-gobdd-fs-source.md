---
id: TASK-83
title: >-
  ADR consequence sweep: content disk source, web header-commit doc, gobdd fs
  source
status: To Do
assignee: []
created_date: '2026-12-06T19:21:00Z'
labels:
  - docs
  - adr
milestone: m-0
dependencies: []
ordinal: 83000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Groom finding F28 — untracked open consequences. (1) ADR-0018: `hex/web` middleware docs must state the header-commit rule; `web/middleware.go` has no such note (TASK-38 shipped only code). (2) ADR-0019: a disk-backed `content` source is a natural later addition; nothing tracks it. (3) ADR-0015: `NewSuiteFS` materialises features into a temp dir until gobdd exposes an fs source — add a revisit note/ticket trigger. (decision-1's telemetry bridge stays with TASK-8; ADR-0013's OpenFeature deferral is needs-call.)
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 web/middleware.go documents the compression header-commit rule (and web package doc references it).
- [ ] #2 A decision or ticket exists for the disk-backed content source.
- [ ] #3 ADR-0015 carries a revisit trigger for the gobdd fs source.
<!-- AC:END -->
