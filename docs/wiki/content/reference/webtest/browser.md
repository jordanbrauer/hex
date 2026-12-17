---
title: Browser testing
summary: "Drive a real Chrome-family browser over CDP behind the driver-agnostic webtest/browser seam: chromedp options, headless/headed and remote attach, capability-gated browser actions, shared page objects and Gherkin steps, clean skips, diagnostics, and the CI smoke/flake policy."
aliases: [webtest/browser, webtestbrowser, webtest/browser/chromedp, webtest/browser/lua, webtestbrowserlua, webtestbddbrowser, chromedp, browser driver, browser acceptance, javascript acceptance]
tags: [reference, testing]
verified_until: 2027-06-08
infobox:
  package: "`hex/webtest/browser`"
  related: "[[Acceptance testing with Lua]], [[Web testing]], [[Web acceptance steps]], [[Lua page objects]], [[Testing a hex app]], [[BDD suites]]"
---

# Browser testing

`hex/webtest/browser` is the real-browser acceptance tier. It defines a
driver-agnostic contract — `Driver`, `Element`, `Page`, `Options`, and
`Capabilities` — that shares the portable vocabulary of [[Web testing]] while
adding explicit, capability-gated browser operations. The first adapter,
`hex/webtest/browser/chromedp`, drives an installed Chrome, Chromium, Edge, or
Brave browser over the Chrome DevTools Protocol through
[`chromedp`](https://github.com/chromedp/chromedp) (ADR-0035, decision-16).

No browser is bundled or downloaded. The browser tier is opt-in for JavaScript
and real-browser behaviour: Alpine state, the search palette, htmx DOM swaps,
and client-side routing. The in-process HTTP tier remains the fast default for
server-rendered contracts.

## When to use it

- A test must execute JavaScript: a theme toggle, an Alpine component, a
  client-side search palette, or an htmx request that swaps DOM.
- A page object or Gherkin scenario should run over either transport; portable
  steps and `webtest.Page` methods work over both tiers.
- A smoke script needs a real browser against an exported or served site.

Do not use it for the server half of a request; [[Web testing]] is faster and
has no browser requirement. Do not assume Firefox or Safari support: only
Chrome-family CDP browsers are implemented today, and a future WebDriver or
Playwright adapter would sit behind the same interface.

## Install and start

The adapter discovers an installed browser on the host (Chrome, Chromium,
Microsoft Edge, or Brave; standard macOS, Linux, PATH, and Windows locations).
When no browser can be found, `chromedp.New` returns an error wrapping
`chromedp.ErrBrowserUnavailable`, so a test can skip cleanly:

```go
ts := httptest.NewServer(handler)
t.Cleanup(ts.Close)

driver, err := chromedp.New(t, chromedp.WithBaseURL(ts.URL))
if errors.Is(err, chromedp.ErrBrowserUnavailable) {
	if os.Getenv("HEX_REQUIRE_BROWSER") == "1" {
		t.Fatalf("browser required but unavailable: %v", err)
	}

	t.Skip(err)
}
if err != nil {
	t.Fatal(err)
}
```

`New` launches (or attaches to) the browser, starts one tab, and registers
`t.Cleanup` to close it. To point a browser at a booted hex app, wrap the
app's Echo handler in a test server (or use `webtest.New` and its `URL()`)
and pass that base URL:

```go
client := webtest.New(t, hextest.NewApp(t, app.Providers()...))
driver, err := chromedp.New(t, chromedp.WithBaseURL(client.URL()))
```

Always check `ErrBrowserUnavailable` before treating another error as fatal;
that is the documented skip path on machines without a browser. CI's browser
job sets `HEX_REQUIRE_BROWSER=1` so a missing browser fails loudly instead of
silently skipping. [[Acceptance testing with Lua]] shows the same skip pattern
wrapped around a browser-tier Lua suite.

## Options

`chromedp.Options` embeds `browser.Options` and adds the executable and
remote-attach settings. `chromedp.DefaultOptions()` returns headless mode with
a 30-second per-action timeout; `HEX_BROWSER_HEADED=1` flips the default to a
visible window for local watching, while an explicit `WithHeadless` wins.

| Option | Default | Meaning |
|---|---|---|
| `chromedp.WithBaseURL(url)` | empty | Root URL relative `Visit` paths resolve against. Empty requires absolute URLs. Trailing slashes are trimmed; invalid HTTP(S) bases fail in `New`. |
| `chromedp.WithHeadless(bool)` | `true` | Run without a window (`true`) or show a visible browser (`false`, or `HEX_BROWSER_HEADED=1`). |
| `chromedp.WithExecutablePath(path)` | discovered | Launch an explicit Chrome-family binary. Missing paths return `ErrBrowserUnavailable`. |
| `chromedp.WithRemoteURL(url)` | empty | Attach to an existing browser launched with remote debugging, for example `http://127.0.0.1:9222`. No local executable is required. |
| `chromedp.WithTimeout(d)` | `30s` | Bound for one browser action. |
| `chromedp.WithDebug(bool)` | `false` | Log chromedp/browser debug output through the test logger. |

`Driver.Options()` returns the resolved driver-agnostic `browser.Options`;
`Driver.Config()` returns the full `chromedp.Options` including the executable
and remote URL. `Driver.Close()` shuts down or detaches and is idempotent.

Local headed watching:

```bash
HEX_BROWSER_HEADED=1 go test -v ./acceptance
# or pass chromedp.WithHeadless(false) in the test
```

Remote attach (start Chrome with `--remote-debugging-port=9222` yourself):

```go
driver, err := chromedp.New(t,
	chromedp.WithBaseURL(baseURL),
	chromedp.WithRemoteURL("http://127.0.0.1:9222"),
)
```

## The contract

`browser.Driver` embeds `webtest.Driver`, so every portable page-object
method — `Visit`, `Fill`, `Submit`, `SubmitForm`, `Find`, `See`, `NotSee`,
`Status`, `CurrentPath`, `Body`, and `Query` — works over a browser unchanged.
It adds browser-only methods with explicit capability gating:

| Method | Capability | Behaviour |
|---|---|---|
| `WaitFor(selector) error` | `wait_for` | Wait until the selector exists and is visible. |
| `Click(selector) error` | `interactions` | Click the first matching element through the browser (real mouse click). |
| `Fill(selector, value) error` | `interactions` | Set the value and dispatch `input`/`change` events. |
| `Evaluate(script) (any, error)` | `javascript` | Evaluate JavaScript (promises awaited) and return the JSON-decoded result. |
| `HandleDialog(accept) error` | `dialogs` | Accept or dismiss an open JavaScript dialog. |
| `Screenshot() ([]byte, error)` | `screenshot` | Capture a PNG of the viewport. |
| `HTML() (string, error)` | `html` | Return the rendered document's outer HTML. |

`browser.Element` embeds `webtest.Element` and adds `WaitFor`, `Click`,
`Fill(value)`, and `HTML()`. `QueryElement(selector)` returns a browser-capable
element; `Query(selector)` returns the same value as `webtest.Element` so
portable code keeps compiling. An element's `First`, `Nth`, and `Find` return
`webtest.Element`; call `browser.Page.Find`/`Click`/`WaitFor` or
`driver.QueryElement` when you need browser methods after narrowing.

`Capabilities` is a struct of booleans exposed through `Driver.Capabilities()`
and checked with `Supports(cap)`, `Require(cap)`, and `List()`. The capability
names are `wait_for`, `interactions`, `javascript`, `dialogs`, `screenshot`,
and `html`. Calling a browser-only method without its capability returns an
error wrapping `browser.ErrUnsupportedCapability`; callers can report or skip
instead of failing obscurely.

`browser.Page` embeds `*webtest.Page` and returns the browser tier from
`Component`, `Visit`, `Fill`, `Submit`, `SubmitForm`, `See`, `NotSee`, and
`Find`, while forwarding `WaitFor`, `Click`, `Evaluate`, `Screenshot`, `HTML`,
and `HandleDialog` to the driver. `Driver.Dump()` returns a bounded diagnostic
(path, status, first 2048 bytes of rendered HTML, never headers), also exposed
to Lua page objects as `page:dump()`.

## Page objects across tiers

A page object composes `*webtest.Page` over `webtest.Driver`; because
`browser.Driver` embeds that seam, the same struct runs against
`*webtest.Client` (HTTP) or a `*chromedp.Driver` (browser):

```go
type NotesPage struct {
	*webtest.Page
}

func NewNotesPage(driver webtest.Driver) *NotesPage {
	return &NotesPage{Page: webtest.NewPage(driver, "/notes", "main.notes-page")}
}

func (p *NotesPage) CreateNote(title, body string) *NotesPage {
	p.Visit().Fill("title", title).Fill("body", body).SubmitForm("form.note-form")

	return p
}
```

Depend on `webtest.Driver` in the constructor and the page works on both
tiers. For browser-only actions, construct `browser.NewPage(driver, path,
root)` instead; its portable methods behave the same and its `Find` returns a
browser `Element` with `Click`/`WaitFor`/`Fill`/`HTML`.

The same tier split is exposed to Lua page objects through `hex/webtest/lua`
and its `CapabilityDriver` seam, with `hex/webtest/browser/lua` as the browser
binding:

```go
driver, err := chromedp.New(t, chromedp.WithBaseURL(baseURL))
if errors.Is(err, chromedp.ErrBrowserUnavailable) {
	if os.Getenv("HEX_REQUIRE_BROWSER") == "1" {
		t.Fatalf("browser required but unavailable: %v", err)
	}

	t.Skip(err)
}
if err != nil {
	t.Fatal(err)
}

adapter := browserlua.NewAdapter(driver)
t.Cleanup(func() { _ = adapter.Close() })

suites, err := bddlua.LoadFS(t, features,
	bddlua.WithModules(adapter.Module()),
)
```

`adapter.Module()` installs the same `require("webtest")` page API as the HTTP
`hex/webtest/lua` binding. Put the same features, Lua global steps, pages, and
actions over either driver and choose the module installation per tier;
portable actions need no rewrite, while browser-only methods remain gated by
the driver's capabilities and return unsupported-capability errors on HTTP.
`adapter.Close()` is idempotent and closes the driver when it implements
`io.Closer`; failed browser interactions append the bounded `Dump` diagnostic.
See [[Lua page objects]] for the capability matrix and driver-selection
snippet, and [[Acceptance testing with Lua]] for the complete shared suite.

## Gherkin steps

`hex/webtest/bdd/browser` registers the portable [[Web acceptance steps]]
vocabulary against `browser.Driver` plus explicit browser-only phrases:

```go
suite := bdd.NewSuiteFS(t, features, "testdata/features/*.feature")
browserbdd.Register(suite, func() browser.Driver { return driver })
suite.Run()
```

| Step | Maps to |
|---|---|
| `When I visit "<path>"` / `When I get "<path>"` | Portable `Visit`. |
| `Then the response status should be <code>` | Portable `Status()` check with path/dump on failure. |
| `Then I should see "<text>"` / `Then I should not see "<text>"` | Portable `AssertSee`/`AssertNotSee`. |
| DOM steps (`"<selector>" should exist`, `have text`, `have class`, `have attribute`, element counts) | Portable `webtest.Element` assertions. |
| `When I click "<selector>"` | Browser-only `Click` (`interactions`). |
| `When I wait for "<selector>"` | Browser-only `WaitFor` (`wait_for`). |
| `When I fill "<selector>" with "<value>"` | Browser-only `Fill` (`interactions`). |
| `When I submit the form "<selector>"` / `with:` + data table | Portable `SubmitForm` with optional field values. |
| `When I evaluate script:` + doc string | Browser-only `Evaluate` (`javascript`). |
| `When I accept the browser dialog` / `I dismiss the browser dialog` | Browser-only `HandleDialog` (`dialogs`). |
| `When I take a screenshot` | Browser-only `Screenshot` (`screenshot`). |
| `Then "<selector>" should have HTML containing "<text>"` | Browser-only element `HTML()` (`html`). |

A browser-only step checks the driver's `Capabilities` first and calls
`t.Skipf` with the missing capability name, so a limited adapter skips clearly
rather than failing. A real browser error fails with the current path and a
bounded `Dump()`. HTTP-only phrases (raw request bodies, headers, `DELETE`)
stay in `hex/webtest/bdd`; a browser drives a page, not a raw HTTP client.

## Diagnostics

Browser assertions report through the `testing.TB` passed to `chromedp.New`
and include a bounded dump shaped like the HTTP tier's:

```text
/interactions: ".missing" not found in response
last browser page: /interactions -> 200
body:
<!DOCTYPE html>
<html>...
... (truncated, 48210 bytes total)
```

`Driver.Dump()` keeps the first 2048 bytes of the rendered document and appends
a truncation marker for larger pages. Headers, request headers, and cookies are
never included. Assertion methods use `t.Errorf` so a chain can report every
mismatch; fatal misuse errors (visiting a relative path with no `BaseURL`,
submitting a missing form, starting an unavailable browser) stop the test with
a clear message.

## The docs/wiki smoke scenario

`docs/wiki/smoke_test.go` runs the framework's own documentation site in a real
browser through `site/preview` and drives one smoke scenario:

1. **Theme toggle** — click `[data-theme-toggle]`, assert the light/dark label
   and `<html data-theme>`, and reload to verify `localStorage` persistence.
2. **Search palette** — open the palette, type `testing`, and assert result
   links render from `/search-index.json`.
3. **htmx interaction** — fill `#q` on `/search` and assert the htmx fragment
   swaps real search results into `#search-results`.

The scenario needs the built docs/wiki frontend (`just frontend`) and an
installed Chrome-family browser; without either it skips cleanly locally. In
CI the `browser` job builds the frontend, verifies Chrome, and sets
`HEX_REQUIRE_BROWSER=1`, so the smoke scenario cannot silently skip.

## CI, flake, and screenshot-trace policy

- **Browser availability.** GitHub's `ubuntu-latest` runner ships Google
  Chrome. The CI `browser` job verifies the binary (`google-chrome --version`
  or `chromium --version`) and fails if neither exists; it sets
  `HEX_REQUIRE_BROWSER=1` so the browser tests and the docs/wiki smoke scenario
  fail rather than skip if discovery breaks.
- **One bounded retry.** The CI browser job runs the browser test command
  (`./webtest/browser/... ./webtest/bdd/browser ./docs/wiki`) once, and if it
  fails retries the same command exactly once, emitting a GitHub warning. There
  is no loop: a second failure fails the job. Local runs never retry; a local
  failure should be investigated, not hidden.
- **Screenshot/trace on failure.** The docs/wiki smoke test reads
  `HEX_BROWSER_ARTIFACTS` (CI sets it to the repo-root `browser-artifacts`
  directory) and, when the test has failed, writes a viewport screenshot
  (`docs-wiki-smoke.png`) and the bounded HTML dump (`docs-wiki-smoke.html`)
  before cleanup. The CI job uploads that directory plus both run logs as
  `browser-failure-artifacts` whenever the job fails.
- **Deterministic waits.** Use `WaitFor`/explicit conditions, never
  `time.Sleep`, so a slow runner waits only as long as needed. Browser tests
  share one driver per test or suite (the browser BDD holder mirrors the HTTP
  client's once-per-suite lifecycle) and are not goroutine-safe.

Run the browser checks locally:

```bash
just frontend                                    # build docs/wiki Vite assets
go test -race -count=1 ./webtest/browser/... ./webtest/bdd/browser ./docs/wiki
HEX_BROWSER_HEADED=1 go test -v ./docs/wiki -run TestBrowserSmoke_docsWiki
```

To see the docs smoke scenario fail with artifacts, set
`HEX_BROWSER_ARTIFACTS=/tmp/hex-browser-artifacts`.

## Failure modes and limits

| Situation | Result |
|---|---|
| No Chrome/Chromium/Edge/Brave installed | `chromedp.New` returns an error wrapping `ErrBrowserUnavailable`; callers skip locally and fail when `HEX_REQUIRE_BROWSER=1`. |
| Explicit `ExecutablePath` missing | `ErrBrowserUnavailable` before launch. |
| Relative `Visit` path with no `BaseURL` | Fatal `webtest/browser/chromedp: visit … requires BaseURL`. |
| Unsupported browser capability | Error wrapping `browser.ErrUnsupportedCapability`; browser BDD steps skip. |
| Invalid or unreachable `RemoteURL` | `New` returns an attach error (no local fallback). |
| Selector matches nothing on an interaction | Browser action error or assertion failure with path and bounded dump. |
| Element chain narrowed with `First`/`Nth`/`Find` | Returns `webtest.Element`; call `browser.Page.Find`/`driver.Click` or `QueryElement` for browser methods. |
| Firefox or Safari | Not supported by this adapter; a future adapter behind the same interface is required. |
| Dialogs | `HandleDialog` acts on an already-open dialog; no implicit auto-dismiss policy is installed. |

## References

- ADR: [`docs/adr/0035-webtest-browser-chromedp-adapter.md`](https://github.com/jordanbrauer/hex/blob/main/docs/adr/0035-webtest-browser-chromedp-adapter.md)
- GoDoc: [`hex/webtest/browser`](https://pkg.go.dev/github.com/jordanbrauer/hex/webtest/browser),
  [`hex/webtest/browser/chromedp`](https://pkg.go.dev/github.com/jordanbrauer/hex/webtest/browser/chromedp),
  [`hex/webtest/browser/lua`](https://pkg.go.dev/github.com/jordanbrauer/hex/webtest/browser/lua),
  [`hex/webtest/bdd/browser`](https://pkg.go.dev/github.com/jordanbrauer/hex/webtest/bdd/browser),
  [`chromedp/chromedp`](https://pkg.go.dev/github.com/chromedp/chromedp)
- Tests: `webtest/browser/browser_test.go`,
  `webtest/browser/chromedp/chromedp_test.go`,
  `webtest/browser/lua/lua_test.go`, `webtest/browser/lua/bdd_test.go`,
  `webtest/browser/lua/stub_test.go`,
  `webtest/bdd/browser/browser_test.go`, `docs/wiki/smoke_test.go`
- Related: [[Acceptance testing with Lua]], [[Web testing]],
  [[Web acceptance steps]], [[Testing a hex app]], [[BDD suites]],
  [[App in tests]]
