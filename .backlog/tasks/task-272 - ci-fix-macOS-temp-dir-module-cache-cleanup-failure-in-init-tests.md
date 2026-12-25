---
id: TASK-272
title: 'ci: fix macOS temp-dir module cache cleanup failure in init tests'
status: Done
assignee: []
created_date: '2026-12-25T20:43:00Z'
updated_date: '2026-12-25T20:48:00Z'
labels:
  - ci
  - bug
  - test
milestone: m-1
dependencies: []
references:
  - >-
    https://github.com/jordanbrauer/hex/actions/runs/51410127421/job/158856103242
  - https://github.com/jordanbrauer/hex/actions/runs/51410127421
priority: high
type: bug
ordinal: 287000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
GitHub Actions run 51410127421 (main, commit 3b6474e "Pin macOS CI runners to macos-15-intel") fails the `test (macos-15-intel)` job. Two tests in `cmd/hex/app/command/init` fail in `t.TempDir` cleanup:

```
--- FAIL: TestInit_justBuildReportsStampedMetadata (148.49s)
testing.go:1464: TempDir RemoveAll cleanup: unlinkat /var/folders/.../T/TestInit_justBuildReportsStampedMetadata393346224/002/go/pkg/mod/gopkg.in/yaml.v3@v3.0.1/decode_test.go: permission denied
--- FAIL: TestInit_generatedAppLoadsUserConfigOverride (115.06s)
testing.go:1464: TempDir RemoveAll cleanup: unlinkat /var/folders/.../T/TestInit_generatedAppLoadsUserConfigOverride746468132/002/go/pkg/mod/gopkg.in/yaml.v3@v3.0.1/decode_test.go: permission denied
FAIL github.com/jordanbrauer/hex/cmd/hex/app/command/init 290.783s
```

Root cause: `isolateGeneratedRuntimeEnv` (cmd/hex/app/command/init/cmd_test.go) overrides `HOME` to a `t.TempDir()` on darwin (so `os.UserConfigDir()` points into scratch space). Tests that subsequently invoke the `go` toolchain with that env (`TestInit_justBuildReportsStampedMetadata` runs the scaffold justfile `build` recipe; `TestInit_generatedAppLoadsUserConfigOverride` runs `go build`) then resolve an unset `GOPATH` to `$HOME/go`, placing `GOMODCACHE` (`go/pkg/mod`) inside the test temp dir. Go marks module-cache directory trees read-only (0555); `t.TempDir` cleanup on macOS cannot unlink entries beneath them and fails with permission denied after the assertions already passed. Linux does not hit this because the `default` branch of `isolateGeneratedRuntimeEnv` sets `XDG_STATE_HOME`/`XDG_CONFIG_HOME` and leaves `HOME` alone. Local runs with `GOPATH` exported also mask it because the repo toolchain inherits a real module cache.

Reproduction on macOS: `env -u GOPATH -u GOMODCACHE go test -count=1 -run '^TestInit_justBuildReportsStampedMetadata$' ./cmd/hex/app/command/init` (unset GOPATH so the test HOME override controls GOPATH). Observed: FAIL in 41.85s with the identical `TempDir RemoveAll cleanup: unlinkat .../go/pkg/mod/gopkg.in/yaml.v3@v3.0.1/decode_test.go: permission denied`. With GOPATH exported (`go test -race -count=1 -run ...`), test passes in 31.5s.

Fix is test-harness scoped: keep the generated app runtime isolation without capturing the Go module cache inside `t.TempDir` (e.g. carry a stable `GOMODCACHE`/`GOPATH` from the parent environment or outside the temp dir, or make the isolated cleanup able to handle read-only module cache trees). No production/template behavior change.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Both failing tests (and all cmd/hex/app/command/init tests) pass on macOS with GOPATH/GOMODCACHE unset so the isolated HOME cannot leak the Go module cache into t.TempDir.
- [x] #2 Regression coverage proves the isolated generated-app env does not place the Go module cache under t.TempDir (or that temp cleanup succeeds when it does), independent of the developer's GOPATH.
- [x] #3 Verified with env -u GOPATH -u GOMODCACHE go test -race -count=1 ./cmd/hex/app/command/init and gofmt/vet/lint gates; no production template or dependency changes.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Pin GOPATH/GOMODCACHE/GOCACHE from parent go env before isolateGeneratedRuntimeEnv overrides HOME/XDG/LOCALAPPDATA
2. Add regression test asserting isolated env Go caches stay outside t.TempDir with GOPATH/GOMODCACHE/GOCACHE unset
3. Verify env -u GOPATH -u GOMODCACHE go test -race -count=1 ./cmd/hex/app/command/init plus gofmt/build/vet/just check
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Pinned parent GOPATH/GOMODCACHE/GOCACHE into isolated env so generated-app builds never cache modules under temp HOME; added regression test with env vars unset.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: cmd/hex/app/command/init/cmd_test.go harness and regression test; ticket note. Verified with GOPATH/GOMODCACHE unset init suite, gofmt, build, vet, go test -race ./..., just check, git diff --check. Reviewer: 3/3 AC pass, no blocking findings.
<!-- SECTION:FINAL_SUMMARY:END -->
