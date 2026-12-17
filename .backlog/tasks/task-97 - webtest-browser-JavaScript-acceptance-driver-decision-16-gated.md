---
id: TASK-97
title: 'webtest/browser: JavaScript acceptance driver (chromedp first)'
status: To Do
assignee: []
created_date: '2026-12-06T23:35:00Z'
updated_date: '2026-12-17T16:08:00Z'
labels:
  - webtest
  - bdd
  - feature
milestone: m-1
dependencies: []
ordinal: 97000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Build hex/webtest/browser behind a driver-agnostic interface with chromedp as the first adapter (decision-16 accepted): CDP for installed Chrome/Chromium/Edge/Brave, headed local watch and remote-debug attach, shared page/step vocabulary with HTTP tier, browser-only capabilities gated, tests skip without Chrome, docs/wiki smoke scenario + CI policy, and wrapped-libraries/ADR justification.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 decision-16 is accepted (done) and the chromedp-first architecture is recorded; add/update the wrapped-libraries entry and dependency justification with TASK-97.
- [ ] #2 hex/webtest/browser defines driver-agnostic page/element/driver interfaces with browser-only capabilities explicit; hex/webtest/browser/chromedp implements the first adapter using installed Chrome/Chromium (no bundled browser download), with headed, ExecutablePath, RemoteURL, and timeout/debug options as needed.
- [ ] #3 webtest/bdd/browser registers steps mirroring the HTTP tier; portable page objects work against either HTTP or browser tier, and browser-only actions are capability-gated/skipped clearly.
- [ ] #4 Black-box tests cover adapter/interface behavior, headed/headless/remote options where testable, cookies/navigation/form/JS/wait/assertion flows, and clean skips when Chrome is unavailable.
- [ ] #5 One docs/wiki smoke scenario (theme toggle, search palette, one htmx interaction) runs in CI, and CI browser availability/retry/screenshot-trace policy is documented with explicit flake handling.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Define webtest/browser interfaces/options and field capability boundaries for portable vs browser-only actions. 2. Implement chromedp adapter using installed Chrome/Chromium with headless default, headed local watch, ExecutablePath and RemoteURL attach, timeout/debug support. 3. Mirror HTTP Gherkin step vocabulary in webtest/bdd/browser and make page objects target either tier; add clean skip behavior. 4. Add docs/wiki smoke scenario, CI browser job/policy, dependency record/wrapped-libraries entry, and black-box tests. 5. Run gates, review, commit.
<!-- SECTION:PLAN:END -->
