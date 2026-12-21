---
id: TASK-248
title: 'ci: tidy example modules after goqu'
status: Done
assignee: []
created_date: '2026-12-21T16:05:00Z'
updated_date: '2026-12-21T16:07:00Z'
labels:
  - ci
  - examples
milestone: m-23
dependencies: []
ordinal: 248000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
CI run 50835002679 examples job fails in examples/bare-hex-app with 'updates to go.mod needed; to update it: go mod tidy'. Root module added goqu and transitive updates; nested example modules have stale go.mod/go.sum. Run go mod tidy across every examples/* module that needs it, verify just examples, and commit the generated module-file updates only.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 All nested example modules are tidy; just examples passes locally and in CI.
- [x] #2 Only expected example go.mod/go.sum changes included; no production code/dependency additions.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Enumerate nested examples/* modules.
2. Run go mod tidy in each stale module and inspect only expected go.mod/go.sum changes.
3. Run just examples and commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Ran go mod tidy in all five nested examples/* modules (bare-hex-app, jade-lua, pug, swapi, widgets); only go.mod/go.sum changed for goqu/transitive graph. just examples passes locally.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Tidied all nested example module files after goqu root dependency change; just examples passes; one commit.
<!-- SECTION:FINAL_SUMMARY:END -->
