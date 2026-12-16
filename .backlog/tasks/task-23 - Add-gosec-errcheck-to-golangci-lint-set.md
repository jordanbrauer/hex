---
id: TASK-23
title: Add gosec + errcheck to golangci-lint set
status: Done
assignee: []
created_date: '2026-12-04T20:53:00Z'
updated_date: '2026-12-07T04:09:00Z'
labels:
  - ci
milestone: m-6
dependencies: []
references:
  - .backlog/docs/doc-4 - Static-Analysis-Audit.md
ordinal: 23000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Static-analysis audit row 3: bug-pattern linters with low false-positive risk. Ratchet up per .golangci.yml's documented stance; document why each is included inline like the existing exclusions.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 .golangci.yml enables `gosec` and `errcheck` with settings/exclusions documented inline in the existing style (why each rule/setting is on, why any exclusion is narrow).
- [x] #2 Every finding is triaged: real issues fixed; intentional ones carry a line-scoped //nolint:<linter> // <reason>; no blanket path/module exclusions and no linter disabled wholesale.
- [x] #3 `golangci-lint run` (v2.12.2, built against the local toolchain) is clean locally on the default and -tags=integration trees; the CI qa job stays green.
- [x] #4 Behaviour is unchanged except for fixes the linters prove necessary; tests cover any changed behaviour; doc-4 row 3 is marked done.
- [x] #5 gofmt clean, go build/vet (incl. -tags=integration), go test -race ./..., just examples green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Build golangci-lint v2.12.2 against the local toolchain (temp GOBIN) and baseline the tree.
2. Enable gosec + errcheck in .golangci.yml with inline rationale; record per-rule finding counts.
3. Triage gosec findings: real fixes (perms, path traversal) or line-scoped nolints with reasons.
4. Triage errcheck findings: fix real ignored errors, nolint deliberate cleanup paths.
5. Verify: golangci-lint run (default + -tags=integration), gofmt, go build/vet (+integration), go test -race ./..., just examples, gen-man drift; mark doc-4 row 3 Done.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Written at pickup (2026-12-06) from doc-4 row 3. Local golangci-lint binary cannot decode the local Go export data; build the matching version instead: `go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.12.2 run` (or go install the same version) — that compiles against the local toolchain and reproduces CI qa. If the finding count is unmanageable, stop and report counts per rule rather than blanket-suppressing.

2026-12-07 wrap-up:
- Baseline with gosec+errcheck enabled: 328 findings (166 errcheck / 162 gosec; 232 in *_test.go). No G204/G404 appeared; the real noise was test cleanup Close calls and fixture file modes.
- Triage policy: fix what the linter proved (private fixture/dir modes, checked Close on writable files, missing rows.Err, unchecked renderer/CLI output writes, os.Exit skipping kernel.Shutdown in cmd/hex/main.go); otherwise explicit `_ =` discards (documented by errcheck.check-blank: false) or line-scoped //nolint:gosec with a concrete reason. No path/module/rule exclusions were added; no linter capabilities were disabled.
- gosec path findings were all "path is supplied by the caller/blueprint/script by design" except disk/local, which already validates containment in resolve() — reasons cite the guard.
- Test fixtures narrowed to 0600 files / 0750 dirs; tests passed unchanged (nothing asserts on-disk modes).
- Lint reproduction (local Homebrew binary cannot decode go1.27 export data, and the binary must be built against go1.26.5, the go.mod/CI toolchain): GOTOOLCHAIN=go1.26.5 /tmp/hex-lint-bin/golangci-lint run [--build-tags=integration] -> 0 issues each; --enable=nolintlint -> 0 (no dead directives).
- Two review rounds: round 1 flagged a dead nolint, missing tests for new error propagation, and an inaccurate G203 reason; round 2 proved the goldmark renderer test vacuous (goldmark buffers and Render returns Flush errors), so those renderers were reverted to direct writes with errcheck+gosec nolints and a true reason, plus G115/G304 reason corrections and Lua disk.write/append close-error handling.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: .golangci.yml now enables gosec + errcheck with inline rationale and no rule/path exclusions; errcheck.check-blank false is documented as the explicit-discard idiom. Triaged all 328 baseline findings: fixture/dir modes narrowed, unchecked writes/Close/rows.Err fixed, deliberate skips marked line-scoped with reasons. Behaviour fixes: cmd/hex now shuts the kernel down (os.Exit previously skipped the defer), search/sqlite checks rows.Err after schema inspection, generator.Report and the Lua disk.write/append helpers surface write/close errors, REPL history dir is private (0750), Console.Close returns the Teal session error. doc-4 rows/status updated; scaffolded golangci template cross-reference reworded.

Why: static-analysis audit row 3 — bug-pattern detection without style churn.

Verification: golangci-lint v2.12.2 built against go1.26.5 (the go.mod/CI toolchain) reports 0 issues on the default tree, with --build-tags=integration, and with --enable=nolintlint; gofmt -l . empty; go build ./...; go vet ./... and go vet -tags=integration ./...; go test -race ./... (all packages); just examples; go run ./cmd/hex gen-man leaves docs/man unchanged. Local `just lint`/`just check` still fail only because the Homebrew golangci-lint binary cannot decode this toolchain's export data.

Risks: the new tests cover Report writer errors; renderer error propagation is not covered because goldmark buffers writes and Convert already returned the Flush error, so those call sites stay intentionally suppressed. Console.Close and SaveHistory mode changes have no dedicated tests (only call-site test coverage).
<!-- SECTION:FINAL_SUMMARY:END -->
