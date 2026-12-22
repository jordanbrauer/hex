---
id: TASK-265.1
title: >-
  model: add Query[T], Page[T], primitive read actions and generic default
  handlers
status: Done
assignee: []
created_date: '2026-12-22T02:50:00Z'
updated_date: '2026-12-22T13:35:00Z'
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
Add the model-owned Query[T] read contract, Page[T], primitive default read action inputs, generic Define[T] default handlers/capability checks, and query-tag allowlisting. Generated model adapters and examples/widgets may carry only minimal compile-time shims during this task; full Query semantics, modelsql delegation, and scaffold/example migration belong to TASK-265.2 and TASK-265.5.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 model.Query[T] exposes the approved filter/sort/include/limit/offset/pagination builder and terminal methods; invalid columns or relations return an error at the terminal, not a panic.
- [x] #2 Default index/show actions are auto-created and accept primitive read inputs only; index returns Page[T], show returns T, and Query[T] never appears in Action.InputType, Action.OutputType, or surface signatures.
- [x] #3 Default read handlers and repository capability checks use the generic Define[T] path and accept Query(ctx) model.Query[T] plus write methods; missing capabilities fail model registration.
- [x] #4 query tag parsing and visibility are enforced for surface allowlisting; black-box tests cover builder validation, primitive action metadata, Page output, and capability failures; reference/model docs updated.
- [x] #5 Interim adapter shims in cmd/hex model templates and examples/widgets compile, support only the existing test operations (primary-key lookup and unfiltered pagination), and return an explicit error for every unsupported filter/sort/include/limit operation rather than silently ignoring it; full Query semantics and modelsql delegation stay in TASK-265.5.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add model.Query[T] interface, Page[T], page normalization, query schema validation, and query tag parsing/allowlist.
2. Refactor model.Define[T] through a generic schema/action path: primitive index/show inputs, Page[T]/T outputs, Query(ctx) capability checks, and write methods.
3. Adapt dispatcher coercion, existing model fixtures/tests, projection fixtures/binders, examples, and docs reference for the new contract.
4. Add black-box tests for builder contract, query tag allowlisting, primitive action metadata, Page output, and capability failures; run gofmt/build/vet/test -race/just check.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented model.Query[T]/Page[T] core, primitive index/show inputs with generic Define[T] read handlers and capability checks, query-tag default-deny allowlisting, Query input/output rejection, OpenAPI Page schema, and minimal validated adapter shims in cmd/hex templates and examples/widgets. Full SQL semantics and shim removal are split to TASK-265.2/265.5.
<!-- SECTION:NOTES:END -->

## Comments

<!-- COMMENTS:BEGIN -->
created: 2026-12-22T13:27:00Z

---

Scope split after review round 2: TASK-265.1 owns core Query/Page/action contracts plus minimal erroring shims only; TASK-265.2 owns full modelsql semantics; TASK-265.5 owns removing shims and delegating templates/examples to modelsql.

---
<!-- COMMENTS:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added model.Query[T] builder/terminals, Page[T], schema column/relation validation, and query-tag allowlist; switched Define[T] to generic read handlers with primitive index/show inputs and Page[T]/T outputs; added Query input/output rejection; updated OpenAPI/projection fixtures and reference/model docs; migrated model templates/examples to Query(ctx) ports with explicit-error shims. Why: decision-35 repository-port query contract while keeping actions and surfaces primitive. Verification: gofmt clean, go build, go vet, go test -race, just check, git diff --check, scaffold/widget tests green. Risks/follow-ups: real modelsql semantics TASK-265.2, With eager loading TASK-265.3, projection filter/sort/include binding TASK-265.4, template/example migration TASK-265.5; stale old-port docs outside ticket.
<!-- SECTION:FINAL_SUMMARY:END -->
