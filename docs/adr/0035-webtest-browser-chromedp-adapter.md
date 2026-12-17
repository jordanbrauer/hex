# ADR 0035 — Browser acceptance tier wraps chromedp behind a driver-agnostic seam

- **Status:** Accepted
- **Packages:** `hex/webtest/browser`, `hex/webtest/browser/chromedp`, `hex/webtest/bdd/browser`
- **Relates to:** decision-16 (chromedp-first browser driver, accepted), TASK-97 (this implementation), TASK-214 (Lua browser capabilities)

## Decision

Hex adopted a real-browser acceptance tier in `hex/webtest/browser` with
`github.com/chromedp/chromedp` as the first adapter in
`hex/webtest/browser/chromedp`:

- **`hex/webtest/browser` owns the portable contract.** `Driver` embeds
  `webtest.Driver` and `Element` embeds `webtest.Element`, so page objects
  written against the HTTP tier (`webtest.NewPage`) run unchanged over a
  browser. Browser-only operations — `WaitFor`, click/fill interactions,
  `Evaluate`, dialogs, screenshots, and raw HTML — are explicit methods gated
  on `Capabilities`; a missing capability returns
  `browser.ErrUnsupportedCapability` so adapters and BDD steps can report or
  skip clearly. Future Lua bindings (decision-26 / TASK-214) consume this same
  contract.
- **chromedp is the first adapter and only browser dependency.** It drives an
  installed Chrome, Chromium, Edge, or Brave over CDP through the host
  executable; hex bundles and downloads no browser. `New` discovers installed
  browsers, launches an explicit `ExecutablePath`, or attaches to an existing
  remote-debug browser through `RemoteURL`. Headless is the default; local
  headed watching uses `WithHeadless(false)` or `HEX_BROWSER_HEADED=1`.
  Per-action timeouts and debug logging are options. When no browser is
  available, `New` returns an error wrapping `ErrBrowserUnavailable` so tests
  skip cleanly.
- **The Gherkin vocabulary is shared, browser-only steps are gated.**
  `hex/webtest/bdd/browser` mirrors the portable HTTP step phrases over
  `browser.Driver` and registers explicit browser-only steps (click, wait,
  fill, form submit, script evaluation, dialogs, screenshot, element HTML).
  Unsupported capabilities skip with the capability name in the message; real
  browser errors fail with the current path and a bounded HTML dump.
- **CI and flake policy are explicit.** The default test suite skips browser
  tests when no browser (or the docs/wiki frontend for the smoke scenario) is
  present. A dedicated CI `browser` job runs on `ubuntu-latest` with
  preinstalled Chrome, verifies the binary, builds the docs/wiki frontend, sets
  `HEX_REQUIRE_BROWSER=1`, runs one docs/wiki smoke scenario (theme toggle,
  search palette, htmx fragment swap) plus the adapter/step tests, retries the
  command once per documented flake policy, and uploads a failure screenshot
  and bounded HTML dump from `HEX_BROWSER_ARTIFACTS`.

## Context

Decision-16 accepted a driver-agnostic browser acceptance interface with
`chromedp` first: the docs/wiki and example frontends rely on Alpine and htmx
behaviour that the HTTP-only `hex/webtest` client cannot execute, while the
HTTP tier should remain the fast default. The package wraps a well-known Go
library, so dependency policy requires a recorded ADR and wrapped-libraries
entry. The dependency is Go-only (`chromedp`, its `cdproto` protocol bindings,
and the protocol's JSON helper); no cgo, browser runtime, or network download
is added to the framework.

## Consequences

- Apps and hex itself can test theme toggles, client-side palettes, htmx swaps,
  and JavaScript interactions without replacing the HTTP/BDD stack; the same
  page objects and portable step phrases target either tier.
- Tests that never need a browser skip instead of failing on contributors'
  machines without Chrome-family browsers; CI's dedicated job makes the smoke
  scenario mandatory on an ubuntu runner that ships Chrome.
- Only Chrome-family browsers are supported by the first adapter; Firefox and
  Safari require a future adapter behind the same interface and are not
  promised today.
- TASK-214 can expose the browser-only capabilities to Lua page objects
  without a new driver dependency or a second interface definition.
