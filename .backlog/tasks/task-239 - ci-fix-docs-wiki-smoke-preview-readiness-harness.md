---
id: TASK-239
title: 'ci: fix docs/wiki smoke preview readiness harness'
status: To Do
assignee: []
created_date: '2026-12-19T04:05:00Z'
labels:
  - ci
  - bug
  - test
  - browser
milestone: m-22
dependencies: []
ordinal: 239000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
GitHub Actions run 50439679802 browser job fails docs/wiki TestBrowserSmoke_docsWiki after both attempts: smoke_test.go:35 'docs preview at http://127.0.0.1:<port> never became ready' (~10s). Port plumbing is correct: smoke_test.go reserveAddr passes preview.Options.Addr; site/preview writes server.toml via sitecfg.ServerConfig(opts.Addr) last; web/provider reads server.address; local preview ready ~0.34s and failing commit 53f4139 passes locally (also CI=true GITHUB_ACTIONS=true). No site code changed since prior passing run 0cbc313. Root cause is harness masking/readiness race: startDocsPreview sends preview.Serve errors to errCh but never reads it during polling, so immediate profile/boot/bind errors surface only as 10s timeout; reserveAddr close-then-rebind is TOCTOU and a lost port leaves web/provider Boot error trapped until Shutdown. Fix test/preview startup seam to fail fast with the actual Serve error and remove the port race (e.g. preview accepts a pre-bound net.Listener or exposes readiness/bound address, or bind-retry with fresh address), without simply hiding failures under a longer timeout. Add regression coverage for startup errors/port contention if feasible; verify docs/wiki smoke alongside browser packages under -race repeatedly and in CI-like env.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 startDocsPreview fails promptly with the actual preview.Serve/bind error; readiness polling watches Serve errors and never reports a generic 10s timeout when startup failed.
- [ ] #2 The reserveAddr close-then-rebind TOCTOU is eliminated (preview accepts pre-bound listener/returns readiness, or equivalent race-free startup) while preserving existing preview.Serve callers/behavior; no new dependencies.
- [ ] #3 Regression tests cover preview startup error propagation and port/readiness behavior; docs/wiki smoke passes repeatedly alongside ./webtest/browser/... and ./webtest/bdd/browser under -race and CI-like env without flaky timeouts.
- [ ] #4 No unrelated site behavior regressions; gofmt/vet/build/race/arch/lint/man-check/docs-site/examples checks pass; one commit with clean tree.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Reproduce and inspect startDocsPreview/errCh and reserveAddr TOCTOU; design minimal listener/startup readiness seam (prefer preview accepting an existing listener or returning actual bound addr/readiness error). 2. Make startDocsPreview fail fast on Serve/bind errors with diagnostics and remove reserve/rebind race; avoid merely lengthening timeout. 3. Add regression tests for error propagation/startup race; run docs/wiki + browser packages repeatedly with -race, architecture/docs gates, and report CI evidence.
<!-- SECTION:PLAN:END -->
