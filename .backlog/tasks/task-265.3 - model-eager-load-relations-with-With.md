---
id: TASK-265.3
title: 'model: eager-load relations with With'
status: To Do
assignee: []
created_date: '2026-12-22T02:51:00Z'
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
- [ ] #1 With loads belongs_to, has_many, and many_to_many fields in batches without per-row N+1 queries and populates ordinary model relation fields.
- [ ] #2 Dotted paths such as With("comments.user") work recursively; unknown or malformed relation paths fail at the terminal with a clear error.
- [ ] #3 Relation loading honors active transactions and is covered by SQLite fixture tests for all three relation kinds and nested loading; model relation docs updated.
<!-- AC:END -->
