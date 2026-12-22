---
id: TASK-267.1
title: 'hextest: add database migrate/seed test harness'
status: Done
assignee: []
created_date: '2026-12-22T02:51:00Z'
updated_date: '2026-12-22T20:37:00Z'
labels: []
milestone: m-25
dependencies: []
references:
  - hextest
  - db
documentation:
  - doc-18
parent_task_id: TASK-267
priority: medium
type: feature
ordinal: 280000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add a test harness in or alongside hextest for typical app database tests: run migrations against a test database and seed deterministic data without external services.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Black-box tests use the harness to migrate and seed an isolated SQLite database and clean it up deterministically.
- [x] #2 API is documented and does not require production globals; works with raw SQL migrations and the accepted seeder/factory placement once decided.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Added hextest.NewSQLiteDB with SQLiteOptions.Seed, temp-dir isolated t.Cleanup harness, fs.FS migration widening in sqlite/postgres, black-box tests, widgets usage, and docs.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: hextest SQLite migrate/seed harness, dialect migration fs.FS widening, example test setup, reference/guide docs. Why: TASK-267.1 database testing helper. Verification: gofmt clean, go build, go vet, go test -race, just check, git diff --check. Risks/follow-ups: harness DSN omits production pragmas toggle; failure-mode tests not exhaustive.
<!-- SECTION:FINAL_SUMMARY:END -->
