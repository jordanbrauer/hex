---
id: TASK-265.5
title: >-
  cmd/hex and examples: migrate model scaffolds and widgets to Query
  repositories
status: To Do
assignee: []
created_date: '2026-12-22T02:51:00Z'
updated_date: '2026-12-22T13:27:00Z'
labels: []
milestone: m-25
dependencies:
  - TASK-265.2
  - TASK-265.4
references:
  - cmd/hex/infrastructure/embedfs/templates/model
  - examples/widgets
documentation:
  - decision-35
parent_task_id: TASK-265
priority: medium
type: enhancement
ordinal: 276000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Replace the interim Query shims left by TASK-265.1 in the hex make model templates and examples/widgets with the Query(ctx) port and full modelsql-backed adapters under the primitive action/Page contract.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex make model scaffolds a domain Repository with Query(ctx) model.Query[T] plus writes and an infrastructure adapter delegating reads to modelsql while preserving transaction routing; no hand-rolled query builder or interim shim remains in the template.
- [ ] #2 examples/widgets uses the new port/adapter, deletes widget_query.go's interim shim, and its custom publish action uses repo.Query internally; all example tests pass.
- [ ] #3 Scaffolder tests, template docs, and example docs reflect Query/Page and primitive read inputs.
- [ ] #4 Interim shims from TASK-265.1 are deleted; filters, sorting, pagination/count, and includes work through modelsql with no silent no-op behavior.
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
created: 2026-12-22T13:27:00Z

---

Scope split after TASK-265.1 review round 2: this task now owns deleting the minimal erroring shims and switching templates/examples to modelsql.

---
<!-- COMMENTS:END -->
