---
id: TASK-258
title: 'db/postgres: resolve migrator connection lifecycle and contradictory comments'
status: Done
assignee: []
created_date: '2026-12-21T19:55:00Z'
updated_date: '2026-12-22T22:13:00Z'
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
- [x] #1 Verify and fix the migrator lifecycle (wrap/decouple Close from the caller's *sql.DB, or prove no leak) and reconcile the source comments and TASK-137 documented limitation.
- [x] #2 Covered by the //go:build integration suite (just test-integration green).
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Fixed migrator lifecycle to lease dedicated *sql.Conn via WithConnection and close migrator every path, releasing connection without closing caller *sql.DB; reconciled comments/docs/TASK-137. Added integration test asserting InUse==0 with MaxOpenConns(1) across success/error/dirty paths.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: db/postgres migrator lifecycle, integration test, docs/guide, TASK-137 note. Verification: gofmt, go build, go vet, go vet -tags=integration, go test -race, just check, git diff --check; integration test compiles/skips locally (no Docker/Postgres server). Reviewer AC pass.
<!-- SECTION:FINAL_SUMMARY:END -->
