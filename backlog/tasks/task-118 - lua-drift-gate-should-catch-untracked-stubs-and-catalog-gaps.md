---
id: TASK-118
title: 'lua: drift gate should catch untracked stubs and catalog gaps'
status: To Do
assignee: []
created_date: '2026-12-07T18:39:00Z'
updated_date: '2026-12-07T22:14:00Z'
labels:
  - lua
  - tooling
milestone: m-8
dependencies:
  - TASK-103
  - TASK-116
ordinal: 118000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Deferred notes from TASK-103/105. `just lua-check` regenerates and diffs, but like man-check it ignores untracked new stub files, and the genlua catalog is a manual list: a descriptor-backed module that is not in the catalog silently has no generated stub. Make the gate catch both: fail when a `*/lua/*.d.tl` stub is untracked, and add a catalog-completeness test/check (every descriptor-backed binding package is reachable from the catalog; raw-only functions are called out explicitly). Keep the check deterministic and CI-friendly.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 `just lua-check` (or an adjacent CI step) fails when a generated stub exists but is not tracked by git.
- [ ] #2 A catalog-completeness check fails when a descriptor-backed module is missing from genlua, or when a module has raw functions that cannot be stubbed without explicit metadata; the failure names the package.
- [ ] #3 Tests cover both failure modes and the clean case; docs mention the new checks.
- [ ] #4 No new dependencies; gofmt/vet/race green.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Scope note (2026-12-07): this check covers hex framework modules. Consumer apps get their own local catalog/stub path (TASK-119); do not assume every descriptor-backed package is in the framework catalog.
<!-- SECTION:NOTES:END -->
