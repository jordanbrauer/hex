---
id: TASK-239
title: 'ci: fix docs/wiki smoke preview readiness harness'
status: Done
assignee: []
created_date: '2026-12-19T04:05:00Z'
updated_date: '2026-12-19T04:14:00Z'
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
- [x] #1 startDocsPreview fails promptly with the actual preview.Serve/bind error; readiness polling watches Serve errors and never reports a generic 10s timeout when startup failed.
- [x] #2 The reserveAddr close-then-rebind TOCTOU is eliminated (preview accepts pre-bound listener/returns readiness, or equivalent race-free startup) while preserving existing preview.Serve callers/behavior; no new dependencies.
- [x] #3 Regression tests cover preview startup error propagation and port/readiness behavior; docs/wiki smoke passes repeatedly alongside ./webtest/browser/... and ./webtest/bdd/browser under -race and CI-like env without flaky timeouts.
- [x] #4 No unrelated site behavior regressions; gofmt/vet/build/race/arch/lint/man-check/docs-site/examples checks pass; one commit with clean tree.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Inspect smoke startDocsPreview/errCh and reserveAddr TOCTOU; add pre-bound listener seam through preview/web so preview binds before boot and returns bind errors promptly.
2. Rework startDocsPreview to pass a bound listener and watch errCh (with bounded HTTP client) so startup failures surface immediately with actual error.
3. Add site/preview and docs/wiki regression tests for bind error propagation, pre-bound listener readiness and harness error watch; run race/docs/browser/arch/lint gates and record CI evidence.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Root cause confirmed: startDocsPreview never watched errCh during readiness polling and reserveAddr closed the port before Serve rebound it, so startup/bind errors surfaced only as the 10s timeout; preview.Serve also hid web/provider Boot bind failures until Shutdown.

Fix: preview.Options.Listener + web.Options.Listener (served by http.Server.Serve and closed by Serve), preview.Serve binds Addr itself when no Listener is supplied so bind failures return immediately with the actual error, and web/provider forwards ExtraOptions.Listener. docs/wiki startDocsPreview now binds 127.0.0.1:0 once, passes Listener, and waitForPreviewReady polls Serve errors before each bounded HTTP probe, returning the wrapped Serve/bind error promptly instead of a generic timeout. reserveAddr deleted.

Regression coverage: site/preview TestServe_returnsABindErrorPromptlyWhenAddressIsInUse, TestServe_servesOnAPreboundListener; docs/wiki TestWaitForPreviewReady_returnsServeErrorPromptly.

Evidence (CI run 50439679802): browser job failed docs/wiki TestBrowserSmoke_docsWiki after both attempts with smoke_test.go:35 generic 10s timeout; prior passing run 0cbc313 had no site changes, and 53f4139 reproduced diagnostics locally with readiness ~0.34s; harness masking/TOCTOU identified as root cause. Verification on this change: gofmt clean, go build, go vet, golangci-lint 0 issues, go test -race -count=1 ./... green, just arch, just fmt-check, just man-check, just lua-check, just docs-site, just example-site, just examples all green. CI-like browser runs (CI=true GITHUB_ACTIONS=true HEX_REQUIRE_BROWSER=1) passed repeated docs/wiki TestBrowserSmoke_docsWiki x3 and -count=2 alongside ./webtest/browser/... ./webtest/bdd/browser under -race, ready ~0.3s; no timeout.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added a pre-bound listener seam through hex/site/preview and hex/web (+ provider forwarding), made preview.Serve bind eagerly and return bind errors, and rewrote docs/wiki smoke preview startup/readiness to watch Serve errors with bounded HTTP probes and no reserve/rebind race.
Why: CI run 50439679802 timed out waiting for docs/wiki preview because startup errors were masked until the 10s deadline and reserveAddr had a close-then-rebind TOCTOU; lost ports surfaced only at Shutdown.
Verification: gofmt/build/vet/lint, full go test -race -count=1 ./..., arch/fmt/man/lua checks, docs-site/example-site/examples, repeated CI-like docs/wiki + browser package race runs; independent reviewer verdict AC1-AC3 PASS, 0 code findings.
Risks: preview.Serve now takes ownership of caller-provided Listener and closes it on return; existing Addr-only callers preserve behavior (empty Addr still defaults to :8080).
<!-- SECTION:FINAL_SUMMARY:END -->
