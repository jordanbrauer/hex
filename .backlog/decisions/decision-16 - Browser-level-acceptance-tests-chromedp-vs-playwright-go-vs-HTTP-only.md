---
id: decision-16
title: 'Browser-level acceptance tests: chromedp vs playwright-go vs HTTP-only'
date: '2026-12-06T23:34:00Z'
status: accepted
---

## Context

`hex/webtest` is an HTTP+DOM acceptance client: it boots an `httptest`
server around an app's Echo instance and asserts on the rendered HTML with
goquery. `hex/webtest/bdd` layers Gherkin steps on top via `hex/bdd`
(gobdd), and gobdd supports data tables and doc strings, so Codeception's
"PhpBrowser" style — page objects, navigation, form submissions, DOM
assertions — is reachable without new dependencies.

What it cannot do is execute JavaScript. The docs/wiki and example
frontends are server-rendered Go templates plus Alpine and htmx; theme
toggling, the search palette, htmx DOM swaps and client-side routing only
exist in a browser. The `webtest` package doc already promises "a
follow-up will add chromedp/rod bindings", but nothing tracks that work
or decides the driver.

Codeception's WebDriver tier is the reference: drive a real browser
(navigate, click, type, wait for selector, assert visible, screenshot),
with page objects shared across the HTTP and browser tiers.

## Decision

Accepted (2026-12-17): adopt a driver-agnostic `hex/webtest/browser` interface
with **chromedp first** as the initial CDP adapter
(`hex/webtest/browser/chromedp`). The shared page-object/step vocabulary stays
transport-independent so HTTP (`webtest`) and browser drivers can run the same
scenarios; browser-only capabilities are explicit and capability-gated.

Driver strategy:

1. **chromedp first** (CDP: Chrome/Chromium/Edge/Brave). Use an installed
   browser rather than bundling/downloading a browser runtime. This is the
   first adapter used to build out and validate `webtest/browser`.
2. **Additional adapters later** behind the same interface — Playwright-go if
   Firefox/WebKit coverage is needed, or a WebDriver adapter for Firefox/Safari
   (`safaridriver` is macOS-only and requires Remote Automation). No single
   library is assumed to cover every browser.
3. **HTTP-only remains the fast default tier** for server-rendered behavior;
   browser tier is opt-in for JavaScript/real-browser behavior.

Defaults and policy:

- Headless by default in CI; local headed mode via `--headed` or
  `HEX_BROWSER_HEADED=1` for watching a real browser.
- Options for `ExecutablePath` and `RemoteURL` (attach to an existing Chrome
  launched with remote debugging), plus timeout/debug options as needed.
- Tests skip cleanly when Chrome/Chromium is unavailable; CI browser
  availability, retry, and screenshot/trace policy are documented as part of
  TASK-97.
- No automatic browser download for v1; dependency justification and the
  wrapped-libraries entry accompany the TASK-97 implementation.
- Browser-only actions (`wait_for`, JS click semantics, dialogs, screenshots)
  are capability-gated; portable page actions use the common vocabulary and
  work across HTTP and browser tiers.

## Open questions

> **Resolved (2026-12-21):** TASK-97 shipped `webtest/browser` with the
> chromedp adapter (ADR-0035, TASK-214); the `browser` CI job wires it with a
> one-bounded-retry flake policy and clean skip when Chrome is unavailable,
> and chromedp is recorded in the wrapped-libraries table. The questions
> below are kept as the historical audit.

- **Scope:** TASK-97 covers both consumer-facing `webtest/browser` and a
  docs/wiki smoke scenario (theme toggle, search palette, one htmx interaction);
  exact CI job wiring and flake policy land with that ticket.
- **Interface:** `webtest/browser` owns the driver/page/element interfaces;
  the first adapter is chromedp. Page objects and Lua steps target the portable
  surface, with capability-gated browser-only extensions.
- **CI cost/flake:** CI uses preinstalled Chrome on browser-capable runners;
  retry/screenshot/trace behavior is documented in TASK-97.
- **Dependency policy:** chromedp is Go-only and justified by decision-16; add
  the wrapped-libraries/ADR record during TASK-97.

## Consequences

- TASK-97 is unblocked and can build `webtest/browser` + the chromedp adapter
  without deciding the future Playwright/WebDriver adapters.
- Local browser tests can be observed in a real Chrome window, and can attach
  to an existing remote-debug browser.
- The same Gherkin scenarios, Lua steps, and portable page objects can target
  HTTP now and the browser tier later; browser-only behavior remains explicit.
- Chrome-family is the initial browser target; Firefox/Safari require a later
  adapter and are not promised by the chromedp integration.
