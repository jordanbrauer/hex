---
id: TASK-19
title: 'Auth: JWT verification middleware wiring'
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-22T02:51:00Z'
labels:
  - feature
  - web
milestone: m-1
dependencies: []
references:
  - .backlog/docs/doc-2 - Follow-ups-and-Ideas.md
ordinal: 19000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
JWT verification middleware wiring for Echo routes, overlapping TASK-242 JWT/JWKS guard. Excludes generic rate-limit middleware, now tracked separately as TASK-266.1 under the parity milestone.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Groom 2026-12-21: narrowed scope — CSRF shipped in TASK-226 (de36525), vite bundling obsoleted by decision-11, JWT wiring overlaps TASK-242.

Split 2026-12-22: generic rate-limit middleware moved to TASK-266.1 (m-25); this ticket is JWT wiring only and stays in m-1 with the excluded auth-adapter track.
<!-- SECTION:NOTES:END -->
