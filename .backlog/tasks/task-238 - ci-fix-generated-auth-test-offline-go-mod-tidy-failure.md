---
id: TASK-238
title: 'ci: fix generated-auth test offline go mod tidy failure'
status: To Do
assignee: []
created_date: '2026-12-19T03:08:00Z'
labels:
  - ci
  - bug
  - test
milestone: m-22
dependencies: []
ordinal: 238000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
CI run 50426754765 (commit 0cbc313) fails integration and test jobs on ubuntu/macos in cmd/hex/app/command/make TestMakeAuth_generatedAppsCompileBootAndRunFlows (all 6 subtests) at auth_test.go:484. Root cause: TASK-230's generated-app test calls the shared runGo helper (model_test.go:704-709), which forces GOPROXY=off, for go mod tidy; CI's module cache lacks unpruned transitive .mod entries (github.com/pborman/getopt, golang.org/x/sys, gopkg.in/check.v1) so tidy fails with 'module lookup disabled by GOPROXY=off'. Production templates/go.mod/go.sum/auth scaffold code are not implicated; warm local cache hides the issue. Fix the generated-app test harness to allow normal module resolution for go mod tidy (do not force GOPROXY=off for tidy; mirror init/cmd_test.go env handling, e.g. GOWORK=off/GOFLAGS=-mod=mod while preserving proxy; keep build/test offline where safe). Do not change production templates or dependencies. Verify generated-app test, race suite and integration gate, ideally under a restricted/cold module cache.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Generated-app auth tests run go mod tidy with normal module resolution (GOPROXY not forced off for tidy), preserving offline behavior for later build/test where appropriate and matching existing init test conventions.
- [ ] #2 TestMakeAuth_generatedAppsCompileBootAndRunFlows passes with a cold/restricted module cache or CI-like environment where the missing transitive .mod entries are not locally available offline; no production templates/go.mod/go.sum/auth behavior changes.
- [ ] #3 cmd/hex/app/command/make test suite, go test -race -count=1 ./..., architecture tests, and just test-integration pass; CI run 50426754765 root cause and reproduction evidence recorded in task notes.
- [ ] #4 No new dependencies; working tree clean after one commit.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Inspect runGo/mod-tidy environment in cmd/hex/app/command/make tests and existing init generated-app test helper. 2. Adjust tidy invocation to use normal proxy/module resolution without weakening offline build/test or changing production templates/deps. 3. Add/adjust regression coverage or cold-cache check; run generated-app test, go test -race ./..., architecture tests, just test-integration and report CI evidence.
<!-- SECTION:PLAN:END -->
