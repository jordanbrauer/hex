---
id: TASK-265.5
title: >-
  cmd/hex and examples: migrate model scaffolds and widgets to Query
  repositories
status: To Do
assignee: []
created_date: '2026-12-22T02:51:00Z'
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
Update the hex make model repository/adapter templates and the widgets example to the Query(ctx) repository port and modelsql adapter under the new primitive action/Page surface contract.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex make model scaffolds a domain Repository with Query(ctx) model.Query[T] plus writes and an infrastructure adapter delegating reads to modelsql while preserving transaction routing.
- [ ] #2 examples/widgets uses the new port/adapter and custom publish action uses repo.Query internally; all example tests pass.
- [ ] #3 Scaffolder tests, template docs, and example docs reflect Query/Page and primitive read inputs.
<!-- AC:END -->
