---
id: TASK-21
title: Config source-prefix routing
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-22T02:51:00Z'
labels:
  - feature
  - config
milestone: m-25
dependencies: []
references:
  - .backlog/docs/doc-2 - Follow-ups-and-Ideas.md
ordinal: 21000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
config.String("hex:database.dsn") per-source reads — the most fleshed-out design sketch in .backlog/docs/doc-2 - Follow-ups-and-Ideas.md; deferred until the config-publish flow is proven.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 config.String("hex:database.dsn") per-source reads per the doc-2 sketch, implemented over the existing config loader without changing unprefixed keys.
- [ ] #2 Precedence rules (source prefix vs env overrides) documented; unknown source prefix returns a validation error instead of silently zero.
- [ ] #3 Tests plus reference/config docs update; doc-2 deferral note removed.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Groom 2026-12-21: ACs written and approved.
<!-- SECTION:NOTES:END -->
