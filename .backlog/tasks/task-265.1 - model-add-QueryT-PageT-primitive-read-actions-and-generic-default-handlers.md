---
id: TASK-265.1
title: >-
  model: add Query[T], Page[T], primitive read actions and generic default
  handlers
status: To Do
assignee: []
created_date: '2026-12-22T02:50:00Z'
labels: []
milestone: m-25
dependencies: []
references:
  - model/actions.go
  - model/repository.go
  - model/definition.go
  - model/reflect.go
  - model/tags.go
  - docs/wiki/content/reference/model.md
documentation:
  - doc-18
  - decision-35
parent_task_id: TASK-265
priority: high
type: feature
ordinal: 272000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Implement the accepted decision-35 read contract in model core: repository-only Query[T]/Page[T], primitive action read inputs, generic default action handlers and capability checks, and query tag allowlisting.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 model.Query[T] exposes the approved filter/sort/include/limit/offset/pagination builder and terminal methods; invalid columns or relations return an error at the terminal, not a panic.
- [ ] #2 Default index/show actions are auto-created and accept primitive read inputs only; index returns Page[T], show returns T, and Query[T] never appears in Action.InputType or surface signatures.
- [ ] #3 Default read handlers and repository capability checks use the generic Define[T] path and accept Query(ctx) model.Query[T] plus write methods; missing capabilities fail model registration.
- [ ] #4 query tag parsing and visibility are enforced for surface allowlisting; black-box tests cover builder validation, primitive action metadata, Page output, and capability failures; reference/model docs updated.
<!-- AC:END -->
