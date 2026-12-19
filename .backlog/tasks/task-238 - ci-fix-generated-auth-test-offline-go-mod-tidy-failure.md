---
id: TASK-238
title: 'ci: fix generated-auth test offline go mod tidy failure'
status: Done
assignee: []
created_date: '2026-12-19T03:08:00Z'
updated_date: '2026-12-19T03:29:00Z'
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
- [x] #1 Generated-app auth tests run go mod tidy with normal module resolution (GOPROXY not forced off for tidy), preserving offline behavior for later build/test where appropriate and matching existing init test conventions.
- [x] #2 TestMakeAuth_generatedAppsCompileBootAndRunFlows passes with a cold/restricted module cache or CI-like environment where the missing transitive .mod entries are not locally available offline; no production templates/go.mod/go.sum/auth behavior changes.
- [x] #3 cmd/hex/app/command/make test suite, go test -race -count=1 ./..., architecture tests, and just test-integration pass; CI run 50426754765 root cause and reproduction evidence recorded in task notes.
- [x] #4 No new dependencies; working tree clean after one commit.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Inspect runGo/mod-tidy environment in cmd/hex/app/command/make tests and init generated-app test env conventions.
2. Split the generated-app go helper so runGo stays offline (GOPROXY=off, GOFLAGS=-mod=mod) while runGoOnline sets GOWORK=off/GOFLAGS=-mod=mod and preserves GOPROXY; use runGoOnline only for go mod tidy in auth_test.go.
3. Add regression test covering runGoOnline proxy/workspace/flag env and runGo offline behavior.
4. Reproduce cold/restricted module cache failure, confirm fix under restricted cache, record evidence in TASK-238 notes.
5. Run generated-auth test, race suite, architecture tests, just test-integration, gofmt, go vet, golangci-lint, then independent review and one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Root cause and reproduction evidence (recorded during implementation):

- CI run 50426754765 (commit 0cbc313) failed integration and test jobs on ubuntu/macos on this exact test: cmd/hex/app/command/make TestMakeAuth_generatedAppsCompileBootAndRunFlows (all 6 subtests) at auth_test.go:484 (`go mod tidy`).
- The auth generated-app harness called the shared runGo helper (model_test.go), which forced GOPROXY=off and GOFLAGS=-mod=mod. On CI, the restored module cache lacked unpruned transitive .mod metadata (github.com/pborman/getopt, golang.org/x/sys, gopkg.in/check.v1), so tidy failed with `module lookup disabled by GOPROXY=off`; a warm local cache masks it. Production templates/go.mod/go.sum/auth scaffold code are not implicated.
- Manual restricted-cache reproduction (macOS APFS clone of local GOMODCACHE, then removed github.com/pborman/getopt/@v/*.mod to simulate the CI cache gap): ran the old forced-offline env `GOMODCACHE=/tmp/task238-modcache GOPROXY=off GOWORK=off GOFLAGS=-mod=mod go mod tidy` in a scaffolded `hex init demo --yes --module example.com/demo --auth` project with go.mod replaced to the checkout and repo go.sum copied; exit=1 with `go: github.com/oklog/ulid/v2@v2.1.1 requires github.com/pborman/getopt@v0.0.0-20170112200414-7148bc3a4c30: module lookup disabled by GOPROXY=off`.
- Same restricted cache with normal resolution simulated locally via a file proxy (`GOPROXY=file:///Users/jorb/go/pkg/mod/cache/download GOWORK=off GOFLAGS=-mod=mod`): `go mod tidy` exit=0, then `GOPROXY=off ... go build` and `go test ./...` both exit=0 offline.
- Ran the actual `TestMakeAuth_generatedAppsCompileBootAndRunFlows` against the restricted cache with `GOPROXY=file:///Users/jorb/go/pkg/mod/cache/download`: all 6 subtests passed, proving tidy now resolves the missing .mod then build/test stay offline.

Fix:
- Split the test go helper in model_test.go into runGo (unchanged offline build/test behavior: GOPROXY=off, GOFLAGS=-mod=mod) and runGoOnline (GOWORK=off, GOFLAGS=-mod=mod, preserves caller GOPROXY, matching init generated-app test conventions).
- auth_test.go now calls runGoOnline only for go mod tidy; generated build/test steps still use runGo.
- Added TestRunGoOnline_preservesModuleProxyForTidy asserting runGoOnline preserves GOPROXY and sets GOWORK=off/GOFLAGS=-mod=mod while runGo still forces GOPROXY=off.

Verification so far: targeted auth generated-app test + new helper test pass; gofmt -l . clean; go vet ./... clean; go test -race -count=1 ./... green; architecture tests (root/repl/lua/tui/markup) green; golangci-lint run ./... 0 issues; just fmt-check + just man-check clean. `just test-integration` ran; only db/postgres integration tests failed with connection refused because Docker is unavailable and no Postgres is listening on 127.0.0.1:5433; all other packages passed.

Independent review: fresh reviewer subagent ran targeted tests, restricted-cache repro, race suite, architecture tests, gofmt/vet/golangci-lint, and integration attempt. Verdict: 3/4 ACs fully passing pre-commit, AC#4 only awaiting the single commit/clean-tree check (no new deps, diff limited to auth_test.go/model_test.go/task note), 0 blocking findings. Commit leaves working tree clean with no production/dependency changes.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: split the generated-app Go test helper in cmd/hex/app/command/make/model_test.go into runGo (offline GOPROXY=off for builds/tests) and runGoOnline (GOWORK=off, GOFLAGS=-mod=mod, preserving the caller GOPROXY); auth_test.go now uses runGoOnline only for go mod tidy, and TestRunGoOnline_preservesModuleProxyForTidy pins both env contracts.

Why: CI run 50426754765 failed TestMakeAuth_generatedAppsCompileBootAndRunFlows because tidy ran with GOPROXY=off against a restored cache missing unpruned transitive .mod metadata (pborman/getopt, x/sys, check.v1). Normal module resolution for tidy fixes this; build/test stay offline. No production templates, go.mod/go.sum, auth behavior, or dependencies changed.

Verification: targeted generated-auth test and helper test pass; restricted-cache repro fails with old GOPROXY=off and passes with normal/file proxy plus offline build/test; go test -race -count=1 ./... green; architecture tests green; gofmt -l ., go vet ./..., golangci-lint run ./... (0 issues), just fmt-check/man-check clean; just test-integration only failed db/postgres connection refused because Docker/Postgres unavailable locally (127.0.0.1:5433 closed), all other packages passed; independent reviewer 0 blocking findings.

Risks: none known; test harness still requires a reachable GOPROXY (preserved from environment) for go mod tidy, matching init test conventions and CI default proxy.
<!-- SECTION:FINAL_SUMMARY:END -->
