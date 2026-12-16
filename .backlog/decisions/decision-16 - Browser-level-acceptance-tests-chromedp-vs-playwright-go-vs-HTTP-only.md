---
id: decision-16
title: 'Browser-level acceptance tests: chromedp vs playwright-go vs HTTP-only'
date: '2026-12-06T23:34:00Z'
status: proposed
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

**Pending — needs the owner.** Options:

1. **chromedp** (CDP, Chrome/Chromium). GitHub's `ubuntu-latest` runners
   ship Google Chrome, so CI needs no browser download; the dependency is
   Go-only. Cons: Chrome-specific, headless management and flake handling
   are ours.
2. **playwright-go**. Bundles browsers, cross-browser (Chromium/Firefox/
   WebKit), better waiting/tracing tooling, but a ~150 MB CI install and
   a heavier dependency tree; flake surface is larger.
3. **rod** — same CDP family as chromedp, smaller ecosystem.
4. **HTTP-only, permanently.** Document that JS behaviour is covered by
   unit tests of the JS (vitest) and manual smoke checks; no browser
   driver in hex.

## Open questions

- **Scope:** do browser tests ship for hex's own docs/wiki smoke paths
  (theme toggle, palette, htmx interaction), for consumer apps via a
  reusable interface, or both?
- **Interface:** should the driver sit behind a small `webtest/browser`
  interface so page objects can target both tiers, or is a concrete
  driver API enough?
- **CI cost/flake:** which job runs browser tests, is a retry allowed,
  and do screenshots/traces get uploaded on failure?
- **Dependency policy:** a browser driver is a heavy-ish dependency; the
  ADR needs the justification the wrapped-libraries table expects.
- **Headless only?** Any use for headed mode locally?

## Consequences

Until decided, the HTTP acceptance tier can be completed independently
(no new dependencies), and no browser dependency lands. The `webtest`
package doc's promise stays unfulfilled — either this decision picks a
driver or records HTTP-only deliberately.
