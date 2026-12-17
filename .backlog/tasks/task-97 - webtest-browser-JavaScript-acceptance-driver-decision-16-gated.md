---
id: TASK-97
title: 'webtest/browser: JavaScript acceptance driver (chromedp first)'
status: Done
assignee: []
created_date: '2026-12-06T23:35:00Z'
updated_date: '2026-12-17T17:02:00Z'
labels:
  - webtest
  - bdd
  - feature
milestone: m-18
dependencies:
  - TASK-96
ordinal: 97000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Build hex/webtest/browser behind a driver-agnostic interface with chromedp as the first adapter (decision-16 accepted): CDP for installed Chrome/Chromium/Edge/Brave, headed local watch and remote-debug attach, shared page/step vocabulary with HTTP tier, capability-gated browser-only actions, tests skip without Chrome, docs/wiki smoke scenario + CI policy, and wrapped-libraries/ADR justification. Design the page/element/driver interfaces as the portable contract later consumed by Lua page objects (TASK-214).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 decision-16 is accepted (done) and the chromedp-first architecture is recorded; add/update the wrapped-libraries entry and dependency justification with TASK-97.
- [x] #2 hex/webtest/browser defines driver-agnostic page/element/driver interfaces consumable by Go and future Lua adapters, with browser-only capabilities explicit; hex/webtest/browser/chromedp implements the first adapter using installed Chrome/Chromium (no bundled browser download), with headed, ExecutablePath, RemoteURL, and timeout/debug options as needed.
- [x] #3 webtest/bdd/browser registers steps mirroring the HTTP tier; portable page objects work against either HTTP or browser tier, and browser-only actions are capability-gated/skipped clearly.
- [x] #4 Black-box tests cover adapter/interface behavior, headed/headless/remote options where testable, cookies/navigation/form/JS/wait/assertion flows, and clean skips when Chrome is unavailable.
- [x] #5 One docs/wiki smoke scenario runs in CI, and CI browser availability/retry/screenshot-trace policy is documented with explicit flake handling.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Define webtest/browser portable Driver/Element/Page/Options/Capabilities contract and ADR-0035 + wrapped-libraries entry.
2. Implement webtest/browser/chromedp adapter over installed Chrome-family browser discovery, headless/headed, ExecutablePath, RemoteURL, timeout/debug, portable flow, browser-only capability-gated operations, diagnostics.
3. Add webtest/bdd/browser step registration mirroring portable HTTP vocabulary plus gated browser-only steps; verify shared page objects over HTTP and browser.
4. Add testdata-backed black-box tests for interfaces/options/flows/skips/diagnostics/BDD steps, docs/wiki smoke scenario, CI browser job with retry/screenshot policy, and docs/wiki/README/CONTEXT updates.
5. Run gofmt/build/vet/race/arch/lint/docs-site/man-check/examples, independent review, commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented browser acceptance tier: browser.Driver/Element/Page/Options/Capabilities in webtest/browser; chromedp first adapter with installed-browser discovery (Chrome/Chromium/Edge/Brave, no download), headless default + WithHeadless/HEX_BROWSER_HEADED=1, ExecutablePath, RemoteURL attach, timeout/debug, ErrBrowserUnavailable skip path, portable webtest.Driver/Element implementation, capability-gated WaitFor/Click/Fill/Evaluate/HandleDialog/Screenshot/HTML, bounded Dump diagnostics. Added webtest/bdd/browser mirroring portable HTTP steps plus gated browser-only steps with clear capability skips; shared page object test runs same struct over HTTP and browser. Added testdata-backed black-box tests (interface/options/flows/cookies/forms/JS/wait/assertions/diagnostics/BDD/capability skip; upstream tests skip on ErrBrowserUnavailable unless HEX_REQUIRE_BROWSER=1). Added docs/wiki smoke scenario (theme toggle, search palette, htmx swap) via site/preview, dedicated CI browser job with Chrome verification, frontend build, HEX_REQUIRE_BROWSER, one retry, screenshot+HTML artifacts. Recorded ADR-0035, wrapped-libraries entry/dependency justification, README/CONTEXT/doc-1 updates, and docs/wiki browser reference + webtest/bdd/testing/overview updates. Evidence: local Brave discovered and all browser tests + docs/wiki smoke pass; gates: gofmt clean, go build, go vet, go test -race -count=1 ./... all green, TestArchitecture pass, golangci-lint 0 issues, just docs-site pass, just man-check pass, just examples pass, go mod tidy clean. Browser-skip path verified via missing ExecutablePath ErrBrowserUnavailable unit test and capability-skip subprocess; no-browser host skip could not be exercised locally because Brave is installed. Review: two independent reviewer rounds; round 1 blocking CI artifact path bug fixed, round 2 verdict 5/5 ACs pass, 0 blocking findings, all gates green.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added hex/webtest/browser (portable Driver/Element/Page/Options/Capabilities contract), hex/webtest/browser/chromedp (installed Chrome-family CDP adapter with headless/headed/ExecutablePath/RemoteURL/timeout/debug options and capability-gated browser operations), and hex/webtest/bdd/browser Gherkin steps sharing the portable vocabulary with capability-gated browser-only steps and clear skips. Added docs/wiki smoke scenario (theme toggle, search palette, htmx swap), CI browser job with Chrome verification/one retry/screenshot+HTML artifacts, ADR-0035 + wrapped-libraries/dependency justification, and docs/wiki/README/CONTEXT updates. Verified with gofmt, go build, go vet, go test -race -count=1 ./..., architecture tests, golangci-lint (0 issues), just docs-site, just man-check, just examples, and real-browser runs via installed Brave; TASK-97 has 5/5 ACs checked and passed two reviewer rounds with 0 blocking findings. Risks: only Chrome-family CDP browsers supported (Firefox/Safari need future adapter); multi-browser interactive dialog flow not covered by in-repo test; browser tests add ~3-8s to CI browser job.
<!-- SECTION:FINAL_SUMMARY:END -->
