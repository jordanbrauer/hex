---
id: TASK-265
title: 'Epic: persistence completion'
status: To Do
assignee: []
created_date: '2026-12-22T02:50:00Z'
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
- [ ] #1 All persistence child tasks are Done and the parity fixture app exercises CRUD filters, sorting, pagination, and relation loading end to end.
- [ ] #2 No Query[T] type appears in action inputs or surface method signatures; action inputs remain primitive.
<!-- AC:END -->
