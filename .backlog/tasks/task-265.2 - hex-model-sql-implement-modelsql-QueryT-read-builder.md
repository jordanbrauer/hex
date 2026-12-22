---
id: TASK-265.2
title: 'hex/model/sql: implement modelsql Query[T] read builder'
status: Done
assignee: []
created_date: '2026-12-22T02:51:00Z'
updated_date: '2026-12-22T18:45:00Z'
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
Add the model/sql package (modelsql) implementing model.Query[T] over goqu for SQL adapters, including schema/db-tag mapping, filters, sorting, pagination/count, relation includes, and transaction-aware connections.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 modelsql Query[T] implements the approved model.Query[T] contract with parameterized filters, sorting, limit/offset, Count, and Paginate Page totals.
- [x] #2 Column/table mapping uses cached ModelSchema and db tags; adapter connections resolve model.TransactionFromContext so reads join active transactions.
- [x] #3 SQLite and Postgres dialects are supported and covered by black-box tests for filters, sorting, pagination, counts, and invalid columns.
- [x] #4 No builder method silently ignores input: unknown columns, invalid sort/include/relation paths, and unsupported relation loading fail at the terminal; Count and Paginate totals are computed by SQL, not by loading all rows into memory.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented hex/model/sql (modelsql) over goqu: cached ModelSchema/db-tag mapping, parameterized filters/sorts/limit/offset, SQL COUNT/Paginate, transaction context bridge, SQLite/Postgres dialects, and terminal validation. With validates relation paths then returns CodeUnavailable until TASK-265.3.
<!-- SECTION:NOTES:END -->

## Comments

<!-- COMMENTS:BEGIN -->
created: 2026-12-22T13:27:00Z

---

Scope split after TASK-265.1 review round 2: this task owns the real SQL-backed Query semantics; TASK-265.1 leaves only minimal erroring shims in templates/examples.

---
<!-- COMMENTS:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added model/sql package with Builder[T]/Query(ctx), dialect support, schema-driven column mapping, transaction-aware reads, SQL-side Count/Paginate, and terminal validation; added black-box SQLite/Postgres-recording tests. Why: decision-35 shared SQL query helper for adapter ports. Verification: gofmt clean, go build, go vet, go test -race, just check, just arch, git diff --check. Risks/follow-ups: no live Postgres integration test; With relation loading lands in TASK-265.3; template/example migration TASK-265.5.
<!-- SECTION:FINAL_SUMMARY:END -->
