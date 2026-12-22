---
id: TASK-258
title: 'db/postgres: resolve migrator connection lifecycle and contradictory comments'
status: To Do
assignee: []
created_date: '2026-12-21T19:55:00Z'
updated_date: '2026-12-22T02:51:00Z'
labels:
  - db
  - postgres
milestone: m-25
dependencies: []
type: bug
ordinal: 258000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
TASK-137 notes record that the Postgres migration driver leases one pooled connection per Migrate/MigrateDown/MigrateSteps and hex leaves the migrator unclosed because golang-migrate's Close also closes the caller's *sql.DB; db/postgres/postgres.go comments instead assert no cleanup is required.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Verify and fix the migrator lifecycle (wrap/decouple Close from the caller's *sql.DB, or prove no leak) and reconcile the source comments and TASK-137 documented limitation.
- [ ] #2 Covered by the //go:build integration suite (just test-integration green).
<!-- AC:END -->
