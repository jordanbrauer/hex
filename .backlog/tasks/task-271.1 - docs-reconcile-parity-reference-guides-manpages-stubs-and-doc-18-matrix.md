---
id: TASK-271.1
title: 'docs: reconcile parity reference, guides, manpages, stubs, and doc-18 matrix'
status: Done
assignee: []
created_date: '2026-12-22T02:51:00Z'
updated_date: '2026-12-22T21:45:00Z'
labels: []
milestone: m-25
dependencies:
  - TASK-270.1
references:
  - docs
  - docs/wiki
documentation:
  - doc-18
parent_task_id: TASK-271
priority: medium
type: docs
ordinal: 286000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Finalize parity documentation after slices land: update reference and guides for persistence/web/testing/generators/contracts, regenerate manpages and Teal stubs, and update the doc-18 capability matrix with evidence.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 All parity reference/guides and generated manpages/Teal stubs match sources under just lint.
- [x] #2 doc-18 matrix records final Done/Excluded status with fixture-app or black-box test evidence; no parity slice has stale docs.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Reconciled parity docs: added reference/model/sql.md, linked examples/parity across docs/README, fixed stale guidance, updated doc-18 matrix to final Done/Excluded statuses with concrete fixture/test evidence.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: 15 docs files (reference/guides/README/doc-18 matrix, new modelsql reference). Why: TASK-271.1 parity docs completion. Verification: gofmt clean, go build, go vet, go test -race, just lint, just check, git diff --check, gen man/lua no drift. Risks/follow-ups: remaining m-25 non-parity docs tasks 250/251/252/253/255/258 untouched; minor doc nit fixed during review.
<!-- SECTION:FINAL_SUMMARY:END -->
