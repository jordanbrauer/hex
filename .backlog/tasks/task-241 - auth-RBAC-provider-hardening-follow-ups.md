---
id: TASK-241
title: 'auth: RBAC provider hardening follow-ups'
status: To Do
assignee: []
created_date: '2026-12-19T17:33:00Z'
updated_date: '2026-12-19T17:33:00Z'
labels:
  - future
  - icebox
  - auth
  - rbac
dependencies: []
ordinal: 241000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Future hardening from m-21 audit: propagate RBAC provider Reload changes (Enricher/DB/dialect replacement or disable) to auth/provider guards; clean up generated-adapter dialect/config DX (avoid hidden global config coupling/silent sqlite dialect fallback); add live Postgres integration coverage for policy/sql (currently capture-driver SQL tests only). No new auth feature scope.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Reload/disable propagates or fails closed for auth guards with regression tests; generated adapters get one explicit dialect/query-builder source with no silent fallback; live Postgres policy/sql migration/adapter tests run in integration.
<!-- AC:END -->
