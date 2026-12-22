---
id: TASK-265.5
title: >-
  cmd/hex and examples: migrate model scaffolds and widgets to Query
  repositories
status: Done
assignee: []
created_date: '2026-12-22T02:51:00Z'
updated_date: '2026-12-22T19:17:00Z'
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
- [x] #1 hex make model scaffolds a domain Repository with Query(ctx) model.Query[T] plus writes and an infrastructure adapter delegating reads to modelsql while preserving transaction routing; no hand-rolled query builder or interim shim remains in the template.
- [x] #2 examples/widgets uses the new port/adapter, deletes widget_query.go's interim shim, and its custom publish action uses repo.Query internally; all example tests pass.
- [x] #3 Scaffolder tests, template docs, and example docs reflect Query/Page and primitive read inputs.
- [x] #4 Interim shims from TASK-265.1 are deleted; filters, sorting, pagination/count, and includes work through modelsql with no silent no-op behavior.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Replace model adapter template with modelsql-backed Query(ctx), transaction-aware writes/Begin, and drop shim + dead scan metadata; update generator data/spec and scaffolder tests + generated compile fixture for filters/sort/page/count/includes.
2. Migrate examples/widgets repository to modelsql, delete widget_query.go shim, construct repo in Boot, add query tags and HTTP primitive read test; update example README.
3. Update template docs (long.md -> manpages) and model/guide/example docs for Query/Page primitive read inputs.
4. Run gofmt, go build, go vet, go test -race, just check, git diff --check.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Migrated cmd/hex model templates and examples/widgets to modelsql-backed Query(ctx) adapters; removed interim shims and widget_query.go; preserved transaction routing and --table override via modelsql Options.Table; generated fixtures cover filters/sort/count/page/includes/custom table; docs/manpages updated.
<!-- SECTION:NOTES:END -->

## Comments

<!-- COMMENTS:BEGIN -->
created: 2026-12-22T13:27:00Z

---

Scope split after TASK-265.1 review round 2: this task now owns deleting the minimal erroring shims and switching templates/examples to modelsql.

---
<!-- COMMENTS:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: generated model adapter delegates reads to modelsql with table override + transaction bridge, widgets example uses new port/adapter and deletes shim, tests/docs/manpage synced. Why: complete decision-35 adapter migration. Verification: gofmt clean, build, vet, go test -race, just examples, golangci-lint 0, lua-check, man-check content in sync, git diff --check. Risks/follow-ups: generated compile fixture still asserts default model.Define table separately from custom table runtime; docs/man generated file index behavior resolved on commit.
<!-- SECTION:FINAL_SUMMARY:END -->
