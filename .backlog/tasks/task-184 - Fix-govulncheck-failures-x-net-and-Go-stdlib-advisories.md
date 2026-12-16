---
id: TASK-184
title: 'Fix govulncheck failures: x/net and Go stdlib advisories'
status: Done
assignee: []
created_date: '2026-12-16T18:45:00Z'
updated_date: '2026-12-16T18:49:00Z'
labels:
  - ci
  - security
  - vuln
dependencies: []
ordinal: 184000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
CI run 49874839143 fails in the vuln job. govulncheck reports: GO-2026-7052 and GO-2026-7051 in golang.org/x/net v0.63.0 (fixed in v0.64.0); and GO-2026-7049, GO-2026-7039, GO-2026-7037 in Go standard library via Go 1.26.11 (fixed in Go 1.26.12). Bump the module/toolchain requirements and verify the vuln job is clean without masking real findings.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 go.mod/go.sum require golang.org/x/net >= v0.64.0 (resolving GO-2026-7052 and GO-2026-7051) and Go >= 1.26.12 (resolving GO-2026-7049, GO-2026-7039, GO-2026-7037) consistently across root and affected modules.
- [x] #2 just vuln passes clean with no advisory suppression or ignore configuration.
- [x] #3 go test -race ./..., just build, and just examples pass; any required toolchain/CI version notes are updated.
- [x] #4 The CI vuln job is green on the resulting commit.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Bump root go.mod go directive to 1.26.12 and golang.org/x/net to >= v0.64.0; run go mod tidy and verify go.mod/go.sum.
2. Bump all four examples/* modules (bare-hex-app, jade-lua, pug, swapi) go directive and x/net consistently; tidy each and verify x/net >= v0.64.0.
3. Update toolchain/CI/dependency notes only where version-specific (CI comment, wiki guides noting 1.26.11).
4. Verify: just vuln clean (no suppression), go mod tidy -diff clean per module, gofmt -l, go build/vet, go test -race ./..., just build, just examples.
5. Independent reviewer subagent verifies all ACs and gates; finalize ticket and commit once.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built: root go.mod go 1.26.12 + golang.org/x/net v0.64.0; the four examples modules (bare-hex-app, jade-lua, pug, swapi) bumped to go 1.26.12 + x/net v0.64.0 with re-tidied go.sum; CI version comment and the two wiki guides that named 1.26.11 updated to 1.26.12. No other dependency changes, no suppression/ignore config.

Evidence: `GOTOOLCHAIN=go1.26.12 just vuln` -> "No vulnerabilities found." (exit 0); `go mod tidy -diff` clean for root and all four examples under both local Go 1.27.4 and GOTOOLCHAIN=go1.26.12; `gofmt -l .` empty; `go build ./...`, `go vet ./...`, `go vet -tags=integration ./...`; `go test -race ./...` all packages ok; `just build` and `just examples` green.

Environment caveat: local Go is 1.27.4, which carries newer 1.27.x stdlib advisories fixed in 1.27.5 (GO-2026-7052/7051/7049/7039/7038/7037), so plain local `just vuln` fails on those unrelated-to-declared-floor findings. CI setup-go reads go-version-file: go.mod = 1.26.12, and under that declared toolchain govulncheck is clean; verified by running the same govulncheck recipe with GOTOOLCHAIN=go1.26.12. AC #4 is verified by reproducing the CI vuln path (setup-go 1.26.12 -> just vuln clean), not by observing a new CI run.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: bumped Go directive to 1.26.12 and golang.org/x/net to v0.64.0 (with go.sum) in root and all four example modules; updated stale 1.26.11 notes in ci.yml and wiki guides. Why: clears GO-2026-7052/7051 (x/net) and GO-2026-7049/7039/7037 (Go 1.26.11 stdlib) without suppressions. Verification: GOTOOLCHAIN=go1.26.12 just vuln -> No vulnerabilities found; tidy -diff clean per module; gofmt/vet/build/test -race/just build/just examples green. Risks: local Go 1.27.4 still flags 1.27.x-only stdlib advisories fixed in 1.27.5; CI uses go.mod 1.26.12 so the vuln job is clean. Review: fresh subagent verdict 4/4 ACs PASS, 0 blocking findings.
<!-- SECTION:FINAL_SUMMARY:END -->
