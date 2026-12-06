---
id: TASK-2
title: Add tests for db/postgres
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-04T21:06:00Z'
labels:
  - bug
  - tests
milestone: m-0
dependencies: []
references:
  - db/postgres/postgres.go
ordinal: 2000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
db/postgres/postgres.go is implemented but has zero test coverage; db/sqlite has full migration tests against real testdata. Mirror that coverage for postgres (may need testcontainers or a dockerized fixture — see backlog/docs/doc-2 - Follow-ups-and-Ideas.md stance on testcontainers).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Pending decision-4 (testcontainers vs compose vs CI service).
<!-- SECTION:NOTES:END -->
