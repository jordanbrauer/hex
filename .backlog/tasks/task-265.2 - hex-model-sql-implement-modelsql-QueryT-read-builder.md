---
id: TASK-265.2
title: 'hex/model/sql: implement modelsql Query[T] read builder'
status: To Do
assignee: []
created_date: '2026-12-22T02:51:00Z'
labels: []
milestone: m-25
dependencies:
  - TASK-265.1
references:
  - model/sql
  - examples/widgets/infrastructure/sqlite/widget_repository.go
documentation:
  - decision-35
parent_task_id: TASK-265
priority: high
type: feature
ordinal: 273000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add the model/sql package (modelsql) implementing model.Query[T] over goqu for SQL adapters, including schema/db-tag mapping, filters, sorting, pagination/count, and transaction-aware connections.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 modelsql Query[T] implements the approved model.Query[T] contract with parameterized filters, sorting, limit/offset, Count, and Paginate Page totals.
- [ ] #2 Column/table mapping uses cached ModelSchema and db tags; adapter connections resolve model.TransactionFromContext so reads join active transactions.
- [ ] #3 SQLite and Postgres dialects are supported and covered by black-box tests for filters, sorting, pagination, counts, and invalid columns.
<!-- AC:END -->
