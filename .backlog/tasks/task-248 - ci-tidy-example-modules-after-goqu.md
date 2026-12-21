---
id: TASK-248
title: 'ci: tidy example modules after goqu'
status: To Do
assignee: []
created_date: '2026-12-21T16:05:00Z'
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
- [ ] #1 All nested example modules are tidy; just examples passes locally and in CI.
- [ ] #2 Only expected example go.mod/go.sum changes included; no production code/dependency additions.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Enumerate nested example modules. 2. Run go mod tidy in each stale module and inspect only expected go.mod/go.sum changes. 3. Run just examples and verify clean tree; one commit.
<!-- SECTION:PLAN:END -->
