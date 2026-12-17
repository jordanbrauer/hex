---
title: Acceptance testing with Lua
summary: "Build a test-owned Gherkin acceptance suite with global Lua/Teal steps, plain Lua page objects and actions, and the same features running over HTTP or a real browser."
aliases: [acceptance testing, acceptance testing guide, lua acceptance guide, page objects guide, browser acceptance guide]
tags: [guides, testing, bdd, lua]
owner: "@jordanbrauer"
verified_until: 2027-06-08
---

# Acceptance testing with Lua

Acceptance tests describe what a user does in Gherkin prose and drive the
application from the outside. hex splits that job into small pieces so QA,
frontend, and design contributors can add scenarios without editing Go:

| Piece | What it owns |
|---|---|
| `.feature` files | Gherkin scenarios written as Given/When/Then. |
| `features/steps/*.{lua,tl,fnl}` | Step definitions using the global `Given`/`When`/`Then`/`Step` DSL. |
| `features/pages/*` and `features/actions/*` | Plain Lua/Teal/Fennel modules: page objects, custom methods, and reusable actions. |
| `hex/bdd/lua` | Discovers the test-owned `fs.FS`, loads steps/pages/actions into one fresh Lua environment per suite, clears per-scenario `state`, and validates every step before running. |
| `hex/webtest/lua` / `hex/webtest/browser/lua` | Installs the same `require("webtest")` page/element module over the HTTP client or a real browser driver. |
| `hex/bdd` and `hex/webtest/bdd` | The Go step path; Go and Lua steps coexist in one suite. |

The complete API surface is in [[Lua acceptance steps]] and
[[Lua page objects]]; this guide is the task-oriented walkthrough. The
acceptance stack sits alongside the lower-level tests in [[Testing a hex app]]
and is not a replacement for hurl black-box suites.

## How the pieces fit

A test binary owns exactly one small harness per acceptance tree. The harness
embeds (or opens) a `features/` directory and hands it to `bddlua.LoadFS`; the
loader discovers every suite, every step file, and every page/action module
from that filesystem. Each suite gets its own `hex/lua` environment, so step
expressions and module state never collide between suites.

Two module installations choose the transport without touching the feature
files, steps, pages, or actions:

- **HTTP tier** — `webtest.New(t, hextest.NewApp(t, app.Providers()...))`
  wraps the app's Echo handler in an in-process `httptest.Server`; or
  `webtest.NewURL(t, baseURL)` targets an already-running server. Install
  `webtestlua.New(webtestlua.Bindings{Driver: client})`.
- **Browser tier** — `chromedp.New(t, chromedp.WithBaseURL(baseURL))` launches
  or attaches to an installed Chrome-family browser. Wrap it with
  `browserlua.NewAdapter(driver)` and install `adapter.Module()`.

Portable page/element methods work over both tiers. Browser-only methods are
capability-gated: over HTTP they return a clear unsupported-capability error,
and over the chromedp adapter they run in the browser. The capability list and
driver details live in [[Browser testing]].

The framework loaders accept any caller-provided `fs.FS`. They never embed
acceptance assets themselves, and a consumer app is **not** required to put
acceptance files under `testdata/`. Acceptance features, steps, pages, and
actions are test code.

## Layout the suite

Keep the one-time Go harness and its assets together under
`tests/acceptance/`. The `//go:embed` directive lives in `_test.go`, so a
production `go build` of the application never includes the features tree:

```text
tests/acceptance/
├── acceptance_test.go        // //go:embed features
└── features/
    ├── widgets.feature
    ├── steps/
    │   ├── widgets.lua
    │   ├── typed.tl
    │   └── fennel_steps.fnl
    ├── pages/
    │   └── widgets.lua
    └── actions/
        └── session.lua
```

Once the harness exists, adding a `.feature` file, step, page, or action is
only a file edit under `features/`. No Go source edit, registration call, or
manual rebuild is needed for new scripts.

A top-level `features/` tree is the supported alternative when you prefer the
tree outside `tests/acceptance/`. `LoadFS` detects a `features/` directory
inside the filesystem root, so the directory you hand it depends on the test
package's working directory (Go runs tests with the package directory as the
working directory):

```go
// features/ beside this test package (the FS root contains features/):
suites, err := bddlua.LoadFS(t, os.DirFS("."))

// or from tests/acceptance pointing at a repo-root features/ tree:
suites, err = bddlua.LoadFS(t, os.DirFS("../.."))
```

`os.DirFS("features")` also works: when the filesystem root is already the
features tree, `LoadFS` uses that root directly. Use `WithRoot` when the tree
lives somewhere other than a detected `features/` directory.

## Write the one-time Go harness

The harness boots the app, chooses the tier, installs the `webtest` Lua module,
and runs every discovered suite. This example assumes the app package exposes
`Providers()` as described in [[Testing a hex app]]:

`tests/acceptance/acceptance_test.go`:

```go
package acceptance_test

import (
	"embed"
	"errors"
	"os"
	"testing"

	"github.com/jordanbrauer/hex/bdd"
	bddlua "github.com/jordanbrauer/hex/bdd/lua"
	"github.com/jordanbrauer/hex/hextest"
	"github.com/jordanbrauer/hex/webtest"
	"github.com/jordanbrauer/hex/webtest/browser/chromedp"
	browserlua "github.com/jordanbrauer/hex/webtest/browser/lua"
	webtestlua "github.com/jordanbrauer/hex/webtest/lua"

	"example.com/widgets/app"
)

//go:embed features
var features embed.FS

func TestAcceptance_http(t *testing.T) {
	client := webtest.New(t, hextest.NewApp(t, app.Providers()...))

	suites, err := bddlua.LoadFS(t, features,
		bddlua.WithModules(webtestlua.New(webtestlua.Bindings{Driver: client})),
		bddlua.WithIgnoredTags("@browser"),
	)
	if err != nil {
		t.Fatal(err)
	}

	for _, suite := range suites {
		suite.AddStep(`^the Go step records (\d+)$`, func(t bdd.StepTest, _ bdd.Context, n int) {
			if n != 7 {
				t.Fatalf("Go step recorded %d, want 7", n)
			}
		})

		suite.Run()
	}
}

func TestAcceptance_browser(t *testing.T) {
	server := webtest.New(t, hextest.NewApp(t, app.Providers()...))

	driver, err := chromedp.New(t, chromedp.WithBaseURL(server.URL()))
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
		suite.AddStep(`^the Go step records (\d+)$`, func(t bdd.StepTest, _ bdd.Context, n int) {
			if n != 7 {
				t.Fatalf("Go step recorded %d, want 7", n)
			}
		})

		suite.Run()
	}
}
```

Three details in the harness are load-bearing:

- **Server lifecycle.** `webtest.New` creates an in-process `httptest.Server`
  around the app's `Echo()` handler and closes it in `t.Cleanup`; browser tests
  reuse `server.URL()` as the base URL. For a deployed or externally served
  app, replace the HTTP client with `webtest.NewURL(t, baseURL)` and pass that
  URL to `chromedp.WithBaseURL`.
- **Browser skip policy.** `chromedp.New` returns an error wrapping
  `chromedp.ErrBrowserUnavailable` when no Chrome-family browser is installed.
  Local runs skip on that sentinel. CI sets `HEX_REQUIRE_BROWSER=1` so a missing
  browser fails loudly instead of silently skipping.
- **Module installation.** `WithModules` installs the module into every suite's
  fresh environment before step files load. Use `WithSetup` instead when each
  suite needs custom environment setup (add `github.com/jordanbrauer/hex/lua`
  to the import block for `*lua.Environment`):

  ```go
  bddlua.WithSetup(func(env *lua.Environment) error {
  	return webtestlua.New(webtestlua.Bindings{Driver: client}).Install(env)
  })
  ```

The `@browser` tag keeps browser-only scenarios out of the HTTP run. The browser
run executes the whole feature file, which proves the same portable scenarios
and page objects work on both tiers.

## Write the feature

`tests/acceptance/features/widgets.feature`:

```gherkin
Feature: widgets

  Scenario: creates a widget through a page object
    Given I sign in
    When I create a widget named "Gear"
    Then the page shows "Saved Gear"
    And the widget list has 2 cards

  Scenario: Teal steps use the installed webtest stub
    Given the Teal step signs in and checks the widgets page

  Scenario: Fennel steps register with the same globals
    When the Fennel step records "fnl"
    Then the Fennel state is "fnl"

  Scenario: Go and Lua steps coexist in one suite
    Given I sign in
    And the Go step records 7

  @browser
  Scenario: toggles the panel with browser-only actions
    Given I open the widgets page
    When I run the browser-only flow
    Then the browser flow succeeded
```

The scenarios exercise the different authoring styles in one file: a portable
Lua page-object flow, a Teal-typed step, a Fennel step, a Go step, and a
browser-only flow. The keywords do not select a runner; gobdd matches the
expression against the step text after the keyword.

## Write steps, pages, and actions

Step files call the global `Given`, `When`, `Then`, or `Step` directly — no
`require("bdd")` and no `(true, err)` ceremony. `hex/bdd/lua` installs those
globals in every suite environment before step files load. Capture groups arrive
as strings in expression order, so Lua owns coercion (`tonumber(want)`); raise
`error(message)` to fail the step with a line-numbered Lua traceback.

Pages and actions are plain Lua tables loaded from the features tree, by
convention under `features/pages/` and `features/actions/`. Any script module
under the features root outside `steps/` is requireable by its dotted path:
`pages/widgets.lua` is `require("pages.widgets")`, `actions/session.lua` is
`require("actions.session")`. There is no page registry or class system — a page
module returns a table, adds custom methods with ordinary assignment, composes
action modules, and returns `self` for colon chaining. Scenario state belongs in
the global `state` table, which the suite replaces before every scenario.

`tests/acceptance/features/actions/session.lua`:

```lua
local webtest = require("webtest")

local session = {}

function session.sign_in(page)
  local ok, err = webtest.visit("/login")
  if ok ~= true or err ~= nil then
    error(tostring(err))
  end

  webtest.see("Signed in")

  return page
end

return session
```

`tests/acceptance/features/pages/widgets.lua`:

```lua
local webtest = require("webtest")
local session = require("actions.session")

local widgets = {}

function widgets.new()
  local page = webtest.page("/widgets", "main.widgets-page")

  function page:sign_in()
    session.sign_in(self)

    return self:visit()
  end

  function page:create(name)
    self:visit()
    self:fill("name", name)
    self:submit_form("form.widget-form")

    return self
  end

  function page:cards()
    return self:component("ul.widgets-list")
  end

  function page:run_browser_flow()
    local caps, err = webtest.capabilities()
    if err ~= nil then
      error(err)
    end

    if not (caps.wait_for and caps.interactions and caps.javascript and caps.screenshot and caps.html) then
      error("browser capabilities unavailable")
    end

    self:visit()

    local clicked, click_err = self:click("#toggle")
    if clicked ~= self or click_err ~= nil then
      error(tostring(click_err))
    end

    local waited, wait_err = self:wait_for("#panel.open")
    if waited ~= self or wait_err ~= nil then
      error(tostring(wait_err))
    end

    local open_panels, eval_err = self:evaluate("document.querySelectorAll('#panel.open').length")
    if eval_err ~= nil then
      error(eval_err)
    end

    if open_panels ~= 1 then
      error("open panels = " .. tostring(open_panels))
    end

    local html, html_err = self:html()
    if html_err ~= nil then
      error(html_err)
    end

    if not string.find(html, "Widgets", 1, true) then
      error("html missing Widgets")
    end

    local png, shot_err = self:screenshot()
    if shot_err ~= nil then
      error(shot_err)
    end

    if string.sub(png, 1, 4) ~= "\137PNG" then
      error("screenshot is not PNG")
    end

    local dump, dump_err = self:dump()
    if dump_err ~= nil then
      error(dump_err)
    end

    if not string.find(dump, "/widgets", 1, true) then
      error("dump missing /widgets: " .. dump)
    end

    return self
  end

  return page
end

return widgets
```

`tests/acceptance/features/steps/widgets.lua`:

```lua
local widgets = require("pages.widgets")

Given("^I sign in$", function()
  state.page = widgets.new():sign_in()
end)

Given("^I open the widgets page$", function()
  state.page = widgets.new()
end)

When("^I create a widget named \"([^\"]+)\"$", function(name)
  state.page:create(name)
end)

Then("^the page shows \"([^\"]+)\"$", function(text)
  state.page:find(".flash"):has_text(text)
end)

Then("^the widget list has (\\d+) cards$", function(want)
  state.page:cards():find(".widget-card"):count(tonumber(want))
end)

When("^I run the browser-only flow$", function()
  state.page:run_browser_flow()
end)

Then("^the browser flow succeeded$", function()
  state.browser_flow = true
end)
```

The browser-only method gates itself through `webtest.capabilities()`, which
returns the six capability names (`wait_for`, `interactions`, `javascript`,
`dialogs`, `screenshot`, `html`). Over HTTP every value is `false`, and calling a
browser-only page/element method without its capability returns a
`(nil, errTable)` error whose rendered message names the missing capability
rather than panicking.
With a partial browser driver, branch on `capabilities()` (or tag the scenario
and skip it in Go) instead of calling an unsupported method.

### Doc strings and data tables

Declare a trailing doc string or data table on the step registration:

```lua
When("^I submit the note:$", function(body)
  state.body = body
end, { docstring = true })

When("^I fill the profile from:$", function(rows)
  for _, row in ipairs(rows) do
    state[row[1]] = row[2]
  end
end, { table = true })
```

A doc string arrives as a string; a data table arrives as an array of rows, each
row an array of cell strings in document order, including the header row when
the feature has one. The declaration is required: an undeclared doc string or
data table fails pre-flight validation with a message naming the missing option.

## Teal and Fennel

Teal step files need no `require("bdd")`: the suite loader type-checks `.tl`
steps against ambient declarations for `Given`/`When`/`Then`/`Step` and the
`step_options` record, plus the generated stubs for installed modules such as
`webtest`. A type error fails suite creation before any scenario runs, in-process
with no server or network. Strict Teal declares its own `global state` in each
step file because Teal requires globals to be declared before use.

`tests/acceptance/features/steps/typed.tl`:

```teal
local webtest = require("webtest")

global state: {string:any}

Given("^the Teal step signs in and checks the widgets page$", function()
  local visited, visit_err = webtest.visit("/login")
  if visited ~= true or visit_err ~= nil then
    error(tostring(visit_err))
  end

  local page = webtest.page("/widgets", "main.widgets-page")
  local p = page:visit()
  local status: integer = p:status()
  if status ~= 200 then
    error("status = " .. tostring(status))
  end

  p:find("h1"):has_text("Widgets")
end)
```

Lua page and action modules can carry a sibling `.d.tl` declaration when Teal
steps require them. For example, `pages/greeting.lua` beside
`pages/greeting.d.tl`:

```teal
local record greeting
  label: function(name: string): string
end

return greeting
```

Fennel step files use the same globals and compile in-process through the
bundled Fennel compiler. Fennel has no Teal type information, so Fennel modules
are loaded at runtime without Teal type-checking; use Teal when you want the
type checker to guard a module's call sites.

`tests/acceptance/features/steps/fennel_steps.fnl`:

```fennel
(When "^the Fennel step records \"([^\"]+)\"$"
  (fn [value]
    (set state.fennel value)))

(Then "^the Fennel state is \"([^\"]+)\"$"
  (fn [want]
    (when (not= (tostring state.fennel) want)
      (error (.. "fennel state = " (tostring state.fennel) ", want " want)))))
```

Step files may be `.lua`, `.tl`, or `.fnl`; the loader discovers all three in
`features/steps/`. `require("bdd")` remains available as an advanced,
descriptor-backed module returning the `(value, err)` tuple (with a generated Teal
stub and a **hex**(3) section). Normal step files should use the globals.
`just lua-check` keeps the framework stubs (`bdd.d.tl`, `webtest.d.tl`) in sync
with their descriptors, and `just man-check` checks the generated manpage
against the command tree and those descriptors.

## Scenario state and isolation

Before every scenario the suite replaces the global `state` table with a fresh
one, so `state` is where per-scenario values belong. The Lua environment, loaded
step closures, and required page/action modules persist across scenarios in the
same suite — a value cached in a module global or an upvalue leaks to the next
scenario. Put it in `state`, not in a module.

The app and client also persist across scenarios in a suite. Reset application
state between scenarios with a `WithBeforeScenario` hook, or split features into
separate suites when they must not share a session or database. Go lifecycle
hooks can be added with `WithBeforeScenario`, `WithAfterScenario`,
`WithBeforeStep`, and `WithAfterStep`; the Lua `state` reset always runs before
them. Lua suites do not support `WithRunInParallel`: scenarios in a suite share
one Lua environment and per-step output capture.

```go
suites, err := bddlua.LoadFS(t, features,
	bddlua.WithModules(webtestlua.New(webtestlua.Bindings{Driver: client})),
	bddlua.WithBeforeScenario(func(bdd.Context) {
		store.Reset()
	}),
)
```

`print` and the framework `log` module (`require("log")`, installed by default)
route into the active step's test log, so script output is visible under
`go test -v` without writing to the terminal. Each suite environment also
installs `require("errors")` so steps can build and raise structured errors.
A Lua `error`, a runtime error, a Go binding panic, or a structured Lua error
table fails the step with the step expression, a line-numbered traceback, and
canonical code/kind diagnostics. Each suite owns a fresh single-goroutine Lua
environment; scenarios never run in parallel, and Lua is trusted per decision-6
(recover cannot stop infinite loops, OOM, or fatal runtime errors).

## Pre-flight validation

Before `Suite.Run` executes any scenario, `Suite.Validate` matches every feature
step against the registered Go and Lua expressions, including expanded scenario
outline rows. Unknown steps, undeclared doc strings/data tables, and arity
mismatches are reported together, and the test fails before the first scenario.
A broken step file fails suite creation rather than a later scenario.

For example, a feature with an unregistered step fails with:

```text
bdd/lua: 1 step validation error(s):
  features/broken.feature:5: unknown step "I do something unknown" (scenario "unknown and undeclared"): no registered expression matches
```

Adding a doc string to a step whose registration did not declare
`{ docstring = true }` reports the missing option instead:

```text
bdd/lua: 1 step validation error(s):
  features/broken.feature:5: step "I create a widget named \"Gear\"" has a doc string but its definition did not declare { docstring = true }
```

Invalid registrations (a bad regex, a missing or non-function callback, an
unknown or mistyped option, more than eight captures, or an unbound suite) raise
an immediate Lua error with the script path and line; the loader reports it with
the Lua traceback.

## Add scenarios without Go edits

Once the harness exists, the loop is entirely file-based:

1. Add or edit a `.feature` under `features/` and run `go test ./tests/acceptance`.
2. Add step definitions in `features/steps/*.lua`, `*.tl`, or `*.fnl`; add page
   objects in `features/pages/` and shared actions in `features/actions/`.
3. Tag browser-only scenarios `@browser` and keep the HTTP run ignoring that tag;
   run the browser test for the real-browser tier.

No Go file changes, no `testdata/` path, and no production embedding are
involved. If you need a Go step in the same suite, register it on the suite
before `Run()`; `WithModules`/`WithSetup` installs Lua modules, and `LoadFS`
discovers the rest. The built-in Go step vocabulary in [[Web acceptance steps]]
is a separate option: `webtestbdd.Register(suite, factory)` works on a
`*bdd/lua.Suite` too, so its expressions are pre-flight validated alongside
Lua steps.

## Where to go next

- [[Lua acceptance steps]] — `hex/bdd/lua` loader rules, options, global step
  API, Teal ambient declarations, and failure modes.
- [[Lua page objects]] — the full `require("webtest")` module, page/element
  methods, capability matrix, and browser adapter.
- [[Web testing]] — the Go `webtest.New`/`NewURL` client, `Page`/`Driver` seam,
  selections, and diagnostics.
- [[Web acceptance steps]] — the Go Gherkin vocabulary for `hex/webtest/bdd`.
- [[Browser testing]] — chromedp options, headed/remote runs, capabilities,
  diagnostics, and the CI browser policy.
- [[BDD suites]] — the underlying gobdd wrapper, expressions, tags, and hooks.
- [[Testing a hex app]] — unit, kernel, HTTP, database, and CI gates.
