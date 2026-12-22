---
id: TASK-265
title: 'Epic: persistence completion'
status: Done
assignee: []
created_date: '2026-12-22T02:50:00Z'
updated_date: '2026-12-22T21:45:00Z'
labels: []
milestone: m-25
dependencies: []
documentation:
  - doc-18
  - decision-35
priority: high
type: feature
ordinal: 265000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Outcome epic for completing model persistence reads for typical apps: chainable repository query builder, SQL adapter helper, relation eager loading, primitive action/surface projection support, and seeder/factory ergonomics.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 All persistence child tasks are Done and the parity fixture app exercises CRUD filters, sorting, pagination, and relation loading end to end.
- [x] #2 No Query[T] type appears in action inputs or surface method signatures; action inputs remain primitive.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Parity fixture exercises CRUD filters/sort/pagination/relations end to end in examples/parity/http_test.go and app_test.go.
<!-- SECTION:NOTES:END -->

## Comments

<!-- COMMENTS:BEGIN -->
created: 2026-12-22T19:27:00Z

---

Persistence epic progress: TASK-265.1–265.7 Done (modelsql Query/Page, eager loading, projections, scaffold/widget migration, reference factories/seeders). AC1 parity-fixture leg remains blocked on TASK-270.1.

---
<!-- COMMENTS:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Persistence epic complete: Query/Page/modelsql, projections, scaffolds/widgets migration, factories/seeders, parity fixture evidence; AC1-2 checked.
<!-- SECTION:FINAL_SUMMARY:END -->
