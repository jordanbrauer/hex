---
id: TASK-267.1
title: 'hextest: add database migrate/seed test harness'
status: To Do
assignee: []
created_date: '2026-12-22T02:51:00Z'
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
- [ ] #1 Black-box tests use the harness to migrate and seed an isolated SQLite database and clean it up deterministically.
- [ ] #2 API is documented and does not require production globals; works with raw SQL migrations and the accepted seeder/factory placement once decided.
<!-- AC:END -->
