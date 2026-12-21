---
id: TASK-241
title: 'auth: RBAC provider hardening follow-ups'
status: To Do
assignee: []
created_date: '2026-12-19T17:33:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - future
  - icebox
  - auth
  - rbac
milestone: m-24
dependencies: []
references:
  - decision-30
ordinal: 241000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Future hardening from m-21 audit: propagate RBAC provider Reload changes (Enricher/DB/dialect replacement or disable) to auth/provider guards; clean up generated-adapter dialect/config DX (avoid hidden global config coupling/silent sqlite dialect fallback); add live Postgres integration coverage for policy/sql (currently capture-driver SQL tests only). No new auth feature scope.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 RBAC provider Reload/Disable propagates or fails closed to auth/provider guards, with regression tests.
- [ ] #2 Generated adapters get one explicit dialect/query-builder source with no hidden global config coupling or silent sqlite fallback.
- [ ] #3 Live Postgres integration tests cover policy/sql migrations and adapter.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Groom 2026-12-21: split mega-AC into per-capability ACs.
<!-- SECTION:NOTES:END -->
