---
title: Lua page objects
summary: "Expose hex/webtest to Lua and Teal as the descriptor-backed webtest module: portable page and element methods over HTTP or browser drivers, plain Lua page/action modules loaded from a test-owned fs.FS, and capability-gated browser operations."
aliases: [webtest/lua, webtest/browser/lua, browser lua, lua webtest, lua page objects, page objects lua, lua acceptance testing]
tags: [reference, testing, lua, webtest]
verified_until: 2027-06-08
infobox:
  package: "`hex/webtest/lua`"
  related: "[[Acceptance testing with Lua]], [[Web testing]], [[Web acceptance steps]], [[Lua acceptance steps]], [[Browser testing]]"
---

# Lua page objects

`hex/webtest/lua` installs a descriptor-backed `webtest` module into a
`hex/lua` environment, exposing the portable page, element, and driver
vocabulary of [[Web testing]] to Lua and Teal acceptance tests. Bind it to a
`*webtest.Client` from `webtest.New` (the in-process HTTP tier) or
`webtest.NewURL` (an already-running server) and the client's cookie jar,
default headers, and last-response state stay intact across every call. The
module carries a generated Teal stub, LuaDoc, and a **hex**(3) section under
ADR-0026.

Pages and actions are plain Lua modules returned from a test-owned
`features/` tree — there is no class system or registry. A page table adds
custom methods with ordinary Lua assignment, composes shared action modules,
and returns `self` so actions and assertions chain. The same page API is the
seam the [[Browser testing|browser tier]] plugs into through
`Bindings.Browser`: browser-only operations are capability-gated and report a
clear unsupported-capability error on HTTP instead of panicking. The
`hex/webtest/browser/lua` binding supplies that seam for a `browser.Driver`
without changing the `webtest` module or page API.

## When to use it

- Acceptance scenarios are authored in Lua/Fennel/Teal through
  [[Lua acceptance steps]] and want reusable page objects and shared actions
  without adding Go step definitions.
- One set of pages and features should run over HTTP now and a driven browser
  later by changing the bound driver, not rewriting scenarios.
- Teal steps need type-checked `webtest` functions, page methods, and element
  assertions through the generated stub.

Do not use it to replace typed Go steps or Go page structs; both remain
first-class. For JavaScript-only behaviour use the real browser tier through
the browser capability seam. [[Acceptance testing with Lua]] is the complete
worked example with a one-time harness and shared features across both tiers.

## Install into a suite

`bdd/lua` loads `features/pages/*` and `features/actions/*` from the same
caller-provided `fs.FS` it uses for features and steps. Install the `webtest`
module into every fresh suite environment with `WithModules` (or `WithSetup`
when each suite needs its own client):

```go
package acceptance_test

import (
	"embed"
	"testing"

	bddlua "github.com/jordanbrauer/hex/bdd/lua"
	"github.com/jordanbrauer/hex/webtest"
	webtestlua "github.com/jordanbrauer/hex/webtest/lua"
)

//go:embed features
var features embed.FS

func TestAcceptance(t *testing.T) {
	client := webtest.NewURL(t, baseURL) // or webtest.New(t, hextest.NewApp(t, app.Providers()...))

	suites, err := bddlua.LoadFS(t, features,
		bddlua.WithModules(webtestlua.New(webtestlua.Bindings{Driver: client})),
	)
	if err != nil {
		t.Fatal(err)
	}

	for _, suite := range suites {
		suite.Run()
	}
}
```

The default consumer layout keeps acceptance assets under
`tests/acceptance/features` embedded only in `_test.go`; a top-level
`features/` tree loaded with `os.DirFS(".")` is the supported alternative.
Framework loaders never embed acceptance assets and no `testdata/` path is
required. Every suite still gets a fresh Lua environment closed in
`t.Cleanup`, and the global `state` table clears before each scenario.

For a suite over a booted hex app, pass `webtest.New(t, app)` as the driver
instead. `Bindings{Driver: ...}` accepts any `webtest.Driver`.

### Choose the HTTP or browser driver

Keep one features tree — the same `.feature` files, Lua/Teal steps, pages, and
actions — and choose the module installation per tier. Portable actions run
unchanged on both; browser-only methods fail clearly over HTTP and work on the
browser driver.

HTTP (`hex/webtest/lua` + `*webtest.Client`):

```go
suites, err := bddlua.LoadFS(t, features,
	bddlua.WithModules(webtestlua.New(webtestlua.Bindings{Driver: client})),
)
```

Browser (`hex/webtest/browser/lua` + `browser.Driver`):

```go
import (
	"errors"
	"os"
	"testing"

	bddlua "github.com/jordanbrauer/hex/bdd/lua"
	browserlua "github.com/jordanbrauer/hex/webtest/browser/lua"
	"github.com/jordanbrauer/hex/webtest/browser/chromedp"
)

func TestAcceptanceBrowser(t *testing.T) {
	driver, err := chromedp.New(t, chromedp.WithBaseURL(baseURL))
	if errors.Is(err, chromedp.ErrBrowserUnavailable) {
		if os.Getenv("HEX_REQUIRE_BROWSER") == "1" {
			t.Fatalf("browser required but unavailable: %v", err)
		}
		t.Skipf("browser unavailable: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}

	adapter := browserlua.NewAdapter(driver)
	t.Cleanup(func() { _ = adapter.Close() })

	suites, err := bddlua.LoadFS(t, features,
		bddlua.WithModules(adapter.Module()),
	)
	if err != nil {
		t.Fatal(err)
	}

	for _, suite := range suites {
		suite.Run()
	}
}
```

`browserlua.New(browserlua.Bindings{Driver: driver})` is the one-shot spelling
when `chromedp.New`'s `t.Cleanup` already owns the driver lifecycle.
`browserlua.NewAdapter(driver)` exposes `Module()`, `Close()` (idempotent;
closes the driver when it implements `io.Closer`), `Dump()`, `Capabilities()`,
and `Driver()`. The adapter wraps browser driver queries so narrowed elements
keep browser operations, bounds `Dump` to 2048 bytes plus a truncation marker,
and appends that bounded diagnostic to failed browser interactions.

Both tiers load the same test-owned `fs.FS`: the default consumer layout embeds
`tests/acceptance/features` only in `_test.go`, while a top-level `features/`
tree uses `os.DirFS`. Framework loaders never embed acceptance assets and no
`testdata/` path is required for consumer assets. Tag browser-only scenarios
`@browser` and ignore that tag on the HTTP run (or keep them in a browser-only
suite). A missing browser skips cleanly on `chromedp.ErrBrowserUnavailable`;
CI sets `HEX_REQUIRE_BROWSER=1` so it fails loudly instead.

## Page objects and reusable actions

A page module returns a factory that builds a page with `webtest.page(path,
root?)` and adds custom methods to the plain table. Shared actions live under
`features/actions` and are required by dotted name:

```lua
-- features/actions/auth.lua
local webtest = require("webtest")

local auth = {}

function auth.sign_in(page, token)
  local ok, err = webtest.header("X-Token", token)
  if err ~= nil then
    error(err)
  end

  webtest.visit("/login")
  webtest.see("Signed in")

  return page
end

return auth
```

```lua
-- features/pages/widgets.lua
local webtest = require("webtest")
local auth = require("actions.auth")

local widgets = {}

function widgets.new()
  local page = webtest.page("/widgets", "main.widgets-page")

  function page:sign_in_and_create(token, name)
    auth.sign_in(self, token)
    return self:visit():fill("name", name):submit_form("form.widget-form")
  end

  function page:cards()
    return self:component("ul.widgets-list")
  end

  return page
end

return widgets
```

```lua
-- features/steps/widgets.lua (global Given/When/Then DSL)
local widgets = require("pages.widgets")

Given("^I open the widgets page$", function()
  state.page = widgets.new()
end)

When("^I create a widget named \"([^\"]+)\"$", function(name)
  state.page:sign_in_and_create("abc", name)
    :find(".flash"):has_text("Saved " .. name)
end)
```

Pages, actions, and steps are cached per suite environment; scenario state
belongs in `state`, which the suite replaces before every scenario. Teal steps
can require `webtest` directly and type-check against the installed stub:

```teal
local webtest = require("webtest")

global state: {string:any}

Given("^I open the widgets page in Teal$", function()
  local visited, err = webtest.visit("/login")
  if err ~= nil then
    error(err)
  end

  local page = webtest.page("/widgets", "main.widgets-page")
  local p = page:visit()
  local status: integer = p:status()
  p:find("h1"):has_text("Widgets")
  local caps, cap_err = webtest.capabilities()
  if cap_err ~= nil then
    error(cap_err)
  end
end)
```

## Module reference

Every module function returns the standard `(value, err)` tuple: the result
and `nil` on success, `nil` and a message on failure. Page and element methods
follow the same tuple shape; assertions return the page/element table so colon
calls chain, and reads return the value.

| Function | Returns | Notes |
|---|---|---|
| `webtest.page(path, root?)` | `(page, err)` | Builds a page table bound to the driver; `root` scopes `find` and browser selectors. |
| `webtest.visit(path)` | `(boolean, err)` | Driver-level navigation; replaces the last response. |
| `webtest.current_path()` | `(string, err)` | Path of the most recent request, not a redirect target. |
| `webtest.status()` | `(integer, err)` | Last response status code. |
| `webtest.body()` | `(string, err)` | Last response body. |
| `webtest.find(selector)` | `(element, err)` | Portable element query over the last response document. |
| `webtest.see(text)` | `(boolean, err)` | Asserts the raw body contains `text`. |
| `webtest.not_see(text)` | `(boolean, err)` | Asserts the raw body excludes `text`. |
| `webtest.header(name, value)` | `(boolean, err)` | Adds a default header on the HTTP `*webtest.Client`; unsupported on other drivers. |
| `webtest.capabilities()` | `({string:boolean}, err)` | Reports the six browser capability names; all false on HTTP. |

### Page methods

Page methods are called with colon syntax. Actions and assertions return the
page table (and `nil` error) so calls chain; reads return `(value, nil)`.

| Method | Behaviour |
|---|---|
| `page:path()` / `page:root()` | Read the configured path and root selector. |
| `page:visit()` | Navigate to the page's path and reset pending form fields. |
| `page:component(root)` | Return a new page over the same driver/path scoped to `root`. |
| `page:find(selector)` | Query under the page root, returning an `element` table. |
| `page:fill(field, value)` | Record a form value keyed by the input `name`. |
| `page:submit()` | POST the filled values to the last request path (the page path after `page:visit()`). |
| `page:submit_form(selector?)` | Submit through the matched form, resolving its action, method, and default fields on HTTP. |
| `page:see(text)` / `page:not_see(text)` | Body assertions returning the page. |
| `page:current_path()` / `page:status()` / `page:body()` | Driver reads for the last response. |
| `page:header(name, value)` | HTTP default request header, returning the page. |
| `page:wait_for(selector)` | Browser-only `wait_for` capability. |
| `page:click(selector)` | Browser-only `interactions` capability. |
| `page:evaluate(script)` | Browser-only `javascript` capability; returns the JSON-decoded result. |
| `page:handle_dialog(accept)` | Browser-only `dialogs` capability. |
| `page:screenshot()` | Browser-only `screenshot` capability; returns PNG bytes as a Lua string. |
| `page:html()` | Browser-only `html` capability; returns rendered outer HTML. |
| `page:dump()` | Browser-only bounded diagnostic from `browser.Driver.Dump`; unsupported on HTTP. |

### Element methods

| Method | Behaviour |
|---|---|
| `element:exists()` / `does_not_exist()` | Assert presence or absence. |
| `element:count(n)` | Assert the match count. |
| `element:has_text(sub)` / `has_exact_text(want)` | Assert combined text contains or equals the trimmed text. |
| `element:has_class(class)` / `has_attribute(name)` / `has_attribute_value(name, want)` | Assert class and attributes. |
| `element:attr(name)` / `element:text()` | Read an attribute or combined text. |
| `element:find(selector)` / `first()` / `nth(n)` | Narrow to a new element table. |
| `element:wait_for()` / `click()` / `fill(value)` / `html()` | Browser-only element operations gated by capabilities. |

Assertions report through the driver's `testing.TB`; on HTTP a failure includes
the last request, status, and a bounded body dump with no request or response
headers. Argument and capability errors return `(nil, errTable)` — a structured
Lua error table whose rendered message or `err.message` carries the method name
and expected type or missing capability.

## Capability boundary

`webtest.capabilities()` returns a map keyed by the shared capability names:
`wait_for`, `interactions`, `javascript`, `dialogs`, `screenshot`, and `html`.
On HTTP every key is `false`, and calling a browser-only page or element method
returns an error wrapping `browser.ErrUnsupportedCapability`, for example:

```text
webtest.page.wait_for: webtest/browser: unsupported capability: wait_for
```

| Capability | Page / element methods | HTTP | Browser (`chromedp`) |
|---|---|---|---|
| `wait_for` | `page:wait_for`, `element:wait_for` | Unsupported error | Waits until visible |
| `interactions` | `page:click`, `element:click`, `element:fill` | Unsupported error | Real browser click/fill |
| `javascript` | `page:evaluate` | Unsupported error | Evaluates JavaScript (awaiting promises) |
| `dialogs` | `page:handle_dialog` | Unsupported error | Accepts/dismisses the open dialog |
| `screenshot` | `page:screenshot` | Unsupported error | PNG viewport bytes |
| `html` | `page:html`, `element:html` | Unsupported error | Rendered outer HTML |
| diagnostics | `page:dump` | Unsupported error | Bounded `Dump()` (not a map key) |

A browser-tier binding sets `Bindings.Browser` to a
`webtestlua.CapabilityDriver` — an interface matching the browser-only half of
`browser.Driver` (`Capabilities`, `WaitFor`, `Click`, `Evaluate`,
`HandleDialog`, `Screenshot`, `HTML`) — and optionally a
`webtestlua.DiagnosticsDriver` (`Dump() string`) for `page:dump`. When that seam
reports a capability, the same page objects and features drive the browser; no
page method changes. `hex/webtest/browser/lua` implements both interfaces over
`browser.Driver` and appends its bounded dump to failed browser interactions.

## Go API

| Symbol | Notes |
|---|---|
| `New(Bindings{}) *lua.Module` | Builds the descriptor; safe with zero bindings for stub generation. |
| `Bindings{Driver, Browser}` | `Driver` is the `webtest.Driver` transport; `Browser` is the optional `CapabilityDriver` seam. |
| `CapabilityDriver` | Browser-only capability interface (`Capabilities`, `WaitFor`, `Click`, `Evaluate`, `HandleDialog`, `Screenshot`, `HTML`). |
| `DiagnosticsDriver` | Optional `Dump() string` extension for `page:dump`; `browser.Driver` satisfies it. |
| `TypeStub` | Embedded generated Teal stub for `require("webtest")`. |
| `browserlua.New(Bindings{Driver})` | Browser binding returning the same `webtest` module descriptor over a `browser.Driver`. |
| `browserlua.NewAdapter(Driver)` | Browser binding with `Module()`, idempotent `Close()`, `Dump()`, `Capabilities()`, `Driver()`. |

## Failure modes

| Situation | Result |
|---|---|
| Module called with no driver bound | `(nil, "webtest.<fn>: no driver configured")`. |
| Wrong argument type | `(nil, "webtest.<fn>: <name>: expected <type>, got <type>")`. |
| `header` on a non-HTTP driver | `(nil, "webtest...: request headers require the HTTP webtest.Client driver")`. |
| Browser-only method on HTTP | `(nil, "... webtest/browser: unsupported capability: <name>")`; no panic. |
| `page:dump` on HTTP or a seam without `Dump` | `(nil, "... webtest/browser: unsupported capability: browser diagnostics")`. |
| Browser interaction fails | Error preserves the driver error and appends the bounded browser dump (no headers). |
| No Chrome-family browser installed | `chromedp.ErrBrowserUnavailable`; skip cleanly locally, fail when `HEX_REQUIRE_BROWSER=1`. |
| Assertion failure on HTTP | Driver reports the last request, status, and bounded body dump; no headers. |
| Teal step uses the wrong argument type | Compile/load fails against `webtest.d.tl` in-process before scenarios run. |
| Page/action module missing from the suite FS | `require` fails with the suite loader's path/name message. |

## References

- decision-26 — Lua-authored Gherkin steps and page objects
- ADR: `docs/adr/0026-lua-binding-descriptors.md`
- GoDoc: [`hex/webtest/lua`](https://pkg.go.dev/github.com/jordanbrauer/hex/webtest/lua),
  [`hex/webtest/browser/lua`](https://pkg.go.dev/github.com/jordanbrauer/hex/webtest/browser/lua)
- Tests: `webtest/lua/lua_test.go`, `webtest/lua/bdd_test.go`,
  `webtest/lua/stub_test.go`, `webtest/browser/lua/lua_test.go`,
  `webtest/browser/lua/bdd_test.go`, `webtest/browser/lua/stub_test.go`,
  fixtures in `webtest/lua/testdata/` and `webtest/browser/lua/testdata/`
- Related: [[Acceptance testing with Lua]], [[Web testing]],
  [[Web acceptance steps]], [[Lua acceptance steps]], [[Browser testing]],
  [[BDD suites]], [[Lua bindings]]
