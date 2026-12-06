---
id: TASK-83
title: >-
  ADR consequence sweep: content disk source, web header-commit doc, gobdd fs
  source
status: Done
assignee: []
created_date: '2026-12-06T19:21:00Z'
updated_date: '2026-12-06T21:19:00Z'
labels:
  - docs
  - adr
milestone: m-0
dependencies: []
ordinal: 83000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Groom finding F28 — untracked open consequences. (1) ADR-0018: `hex/web` middleware docs must state the header-commit rule; `web/middleware.go` has no such note (TASK-38 shipped only code). (2) ADR-0019: a disk-backed `content` source is a natural later addition; nothing tracks it. (3) ADR-0015: `NewSuiteFS` materialises features into a temp dir until gobdd exposes an fs source — add a revisit note/ticket trigger. (decision-1's telemetry bridge stays with TASK-8; ADR-0013's OpenFeature deferral is needs-call.)
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 web/middleware.go documents the compression header-commit rule (and web package doc references it).
- [x] #2 A decision or ticket exists for the disk-backed content source.
- [x] #3 ADR-0015 carries a revisit trigger for the gobdd fs source.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add header-commit rule doc block to web/middleware.go and a reference from the web package doc (web/web.go), verified against web/compress.go and ADR-0018.
2. Create one Post-1.0 backlog ticket for a disk-backed content source and link it from ADR-0019 Consequences.
3. Add a revisit trigger line to ADR-0015 for gobdd exposing an fs source (no ticket unless a second open question exists).
4. Verify: gofmt -l ., go build ./..., go vet ./..., go test -race ./... (lint deferred to CI); independent reviewer subagent.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
AC#1: added a "header-commit rule for response middleware" block to web/middleware.go and a matching paragraph to the web package doc (web/web.go). Wording checked against web/compress.go: commit happens at the first body write, an explicit Flush, or a headers-only close(); compressWriter.WriteHeader is record-only, hence the "on a bare http.ResponseWriter, WriteHeader commits too" parenthetical. Comments only — `git diff -- web/` adds no executable line. ADR-0018's "middleware docs must state the rule" consequence now notes where it is stated.

AC#2: created TASK-92 "hex/content: disk-backed content source (icebox)" (m-1 Post-1.0 subsystems, labels icebox/content, 4 ACs, trigger = consumer needs content off a named hex/disk Disk without its own fs.FS bridge) and linked it from ADR-0019 Consequences. No source implemented; description verified against content/loader.go, content/provider/provider.go and disk/disk.go (no disk.Path; only disk/local exposes Root()).

AC#3: ADR-0015 gained a Revisit trigger. While verifying the premise, found gobdd v1.1.4 already exports WithFeaturesFS(fs fs.FS, patterns ...string), so the "until upstream exposes an fs source" rationale was stale — the remaining work is hex-side. Rewrote the Scope bullet accordingly and created TASK-93 (re-export the option, point NewSuiteFS at the fs.FS, drop the temp-dir materialisation, keep the no-match Fatalf because gobdd's fs source silently yields zero features, add the missing nested-glob test). No bdd code changed.

Review: round 1 flagged the stale gobdd premise, the fabricated os.DirFS(disk.Path()) example and a missing content label; all fixed. Round 2: 3/3 ACs pass, two mechanical blocking findings (dangling "until upstream exposes" quote in ADR-0015/TASK-93, missing content label) also fixed. Lint deferred to CI (golangci-lint unusable against the local toolchain).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: web/middleware.go + web/web.go (comment-only header-commit rule, ADR-0018 §2 reference); docs/adr/0018 (consequence now points at the implementation of the doc requirement); docs/adr/0019 (disk-source consequence links TASK-92); docs/adr/0015 (corrected stale gobdd rationale + Revisit trigger, links TASK-93); new TASK-92 and TASK-93; TASK-83 record.

Why: groom finding F28 — ADR consequences that nobody tracked. Two were real gaps (disk-backed content source, gobdd fs source) and one was a documentation promise ADR-0018 made but code comments never kept (the header-commit rule).

Verification: gofmt -l . clean; go build ./...; go vet ./...; go test -race ./... (84 packages ok, no FAIL). No runtime evidence needed — comments/docs only, no behaviour change. Lint (golangci-lint) deferred to CI: the local binary fails typecheck on untouched files against the local Go toolchain.

Risks: TASK-92/93 are icebox chores with explicit triggers, so nothing is silently committed; ADR-0015's correction asserts gobdd v1.1.4 behaviour, confirmed in the module cache (gobdd_go1_16.go) and `go doc`.
<!-- SECTION:FINAL_SUMMARY:END -->
