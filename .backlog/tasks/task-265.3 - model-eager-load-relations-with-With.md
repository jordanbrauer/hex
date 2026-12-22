---
id: TASK-265.3
title: 'model: eager-load relations with With'
status: Done
assignee: []
created_date: '2026-12-22T02:51:00Z'
updated_date: '2026-12-22T18:55:00Z'
labels: []
milestone: m-25
dependencies:
  - TASK-265.2
references:
  - model/fixtures_test.go
  - model/model.go
  - docs/wiki/content/reference/model.md
documentation:
  - decision-35
parent_task_id: TASK-265
priority: medium
type: feature
ordinal: 274000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Implement With relation eager loading for Query[T] using existing belongs_to, has_many, and many_to_many relation metadata, including dotted nested paths and batched queries.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 With loads belongs_to, has_many, and many_to_many fields in batches without per-row N+1 queries and populates ordinary model relation fields.
- [x] #2 Dotted paths such as With("comments.user") work recursively; unknown or malformed relation paths fail at the terminal with a clear error.
- [x] #3 Relation loading honors active transactions and is covered by SQLite fixture tests for all three relation kinds and nested loading; model relation docs updated.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Implement relation include tree + batched eager loaders (belongs_to, has_many, many_to_many, nested) in model/sql using existing ModelSchema relation metadata and shared context connection.
2. Validate include paths at terminals (unknown/malformed/non-relation/transient) with invalid_argument; remove CodeUnavailable stub.
3. Add SQLite relation fixtures/tests for all relation kinds, nested loading, embedded/pointer fields, batched query counts, and transaction participation.
4. Update model relation reference docs and run gofmt/build/vet/race/just check/git diff --check.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented eager loading in model/sql: batched belongs_to/has_many/many_to_many loaders, recursive dotted include trees, pointer/embedded field assignment, transaction-aware shared connection, clear invalid_argument validation; SQLite fixture tests with query-count assertions and reference docs.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added model/sql/relations.go with batched relation loading and include tree compilation; wired Get/First/Paginate to eager-load results over active transaction connection; clarified include validation errors; added SQLite relation fixtures/tests and docs. Why: decision-35 eager loading contract. Verification: gofmt clean, go build, go vet, go test -race, just check, git diff --check. Risks/follow-ups: custom table overrides not propagated to relation targets; relation ordering database-defined.
<!-- SECTION:FINAL_SUMMARY:END -->
