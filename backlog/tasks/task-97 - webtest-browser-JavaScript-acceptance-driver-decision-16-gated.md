---
id: TASK-97
title: 'webtest/browser: JavaScript acceptance driver (decision-16 gated)'
status: To Do
assignee: []
created_date: '2026-12-06T23:35:00Z'
labels:
  - webtest
  - bdd
  - needs-decision
milestone: m-1
dependencies: []
ordinal: 97000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Blocked on decision-16 (proposed 2026-12-06): chromedp vs playwright-go vs rod vs HTTP-only. Do not start until that decision is accepted.

Once decided, implement the chosen driver behind a small webtest/browser interface (Go/Click/Fill/WaitFor/HTML/Screenshot/Close), add webtest/bdd/browser Gherkin steps mirroring the HTTP tier vocabulary, and make page objects targetable at both tiers. Include a docs/wiki smoke scenario (theme toggle, search palette, one htmx interaction) and a CI job policy (browser availability, retry/trace/screenshot upload). Follow the add-hex-package workflow: ADR if the dependency needs justifying, wrapped-libraries table, provider/Lua bindings only if they make sense.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Decision-16 accepted and the chosen driver recorded in an ADR or the decision record.
- [ ] #2 webtest/browser exposes an interface with the chosen driver and black-box tests that skip cleanly when no browser is available.
- [ ] #3 webtest/bdd/browser registers steps mirroring the HTTP tier; page objects work against either tier.
- [ ] #4 One docs/wiki smoke scenario runs in CI (or is documented as manual if decision-16 picks HTTP-only).
- [ ] #5 CI install/retry/screenshot policy documented; flake handling explicit.
<!-- AC:END -->
