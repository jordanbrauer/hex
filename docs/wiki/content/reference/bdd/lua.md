---
title: Lua acceptance steps
summary: "Author Gherkin steps in Lua, Teal, or Fennel with global Given/When/Then/Step, load a test-owned features/ tree from any fs.FS, and keep Go steps alongside them with hex/bdd/lua."
aliases: [bdd/lua, lua bdd, lua steps, teal steps, lua acceptance]
tags: [reference, testing, bdd, lua]
verified_until: 2027-06-08
infobox:
  package: "`hex/bdd/lua`"
  related: "[[Acceptance testing with Lua]], [[BDD suites]], [[Lua bindings]], [[Lua runtime]], [[Web acceptance steps]], [[Lua page objects]], [[Testing a hex app]]"
---

# Lua acceptance steps

`hex/bdd/lua` adds Lua, Teal, and Fennel step authoring to
[[BDD suites|hex/bdd]].
Every suite environment installs the global step DSL — `Given(pattern, fn,
options?)`, `When(...)`, `Then(...)`, and `Step(...)` — so step files need no
`require("bdd")` and no `(true, err)` checks. Teal step files type-check against
ambient declarations for the same globals plus the `step_options` record.
Existing Go `AddStep` definitions remain fully usable: a `bdd/lua.Suite` embeds
`*bdd.Suite`, so Go and Lua steps coexist in the same feature file.
decision-26 records the design; `require("bdd")` remains available as an
advanced, programmatic module under ADR-0026.

Framework loaders accept any caller-provided `fs.FS` and never embed
acceptance assets themselves. [[Acceptance testing with Lua]] walks through the
complete harness, feature, steps, pages, actions, and browser tier.

## Layout

Keep the one-time Go harness and its assets together under
`tests/acceptance/`. The embed directive lives only in `_test.go`, so a
production `go build` never includes acceptance files:

```text
tests/acceptance/
├── acceptance_test.go       // //go:embed features
└── features/
    ├── core.feature
    ├── steps/
    │   ├── core.lua
    │   └── typed.tl
    ├── pages/
    │   └── widgets.lua
    └── actions/
        └── auth.lua
```

`tests/acceptance/acceptance_test.go`:

```go
package acceptance_test

import (
	"embed"
	"testing"

	bddlua "github.com/jordanbrauer/hex/bdd/lua"
)

//go:embed features
var features embed.FS

func TestAcceptance(t *testing.T) {
	suites, err := bddlua.LoadFS(t, features)
	if err != nil {
		t.Fatal(err)
	}

	for _, suite := range suites {
		suite.Run()
	}
}
```

Once the harness exists, adding a `.feature`, Lua/Teal/Fennel step, page, or
action file needs no Go edit. Consumers are not required to use `testdata/`
for acceptance assets; `testdata/` remains the convention for framework
fixtures only.

A top-level `features/` directory is the supported alternative — the same call
with an OS-backed filesystem rooted where the tree lives. Go runs tests with
the package directory as the working directory, so `os.DirFS(".")` finds a
`features/` directory beside the test package (including a root-level package),
while a test in `tests/acceptance` targeting a repository-root `features/` tree
passes `os.DirFS("../..")`:

```go
// features/ beside this test package:
suites, err := bddlua.LoadFS(t, os.DirFS("."))

// or from tests/acceptance pointing at a repo-root features/ tree:
suites, err = bddlua.LoadFS(t, os.DirFS("../.."))
```

`LoadFS` detects a top-level `features/` directory inside the FS; if the FS is
already rooted at the features tree (for example `os.DirFS("features")`), it
uses the FS root. `WithRoot` overrides the detected root.

## Directory and suite rules

- A directory that directly contains `.feature` files is one suite. Nested
  directories containing features are separate suites with preserved
  slash-separated names; `Suite.Name()` returns the path relative to the
  features root (`""` for the root suite).
- Shared steps under `<root>/steps/` load into every suite. A nested suite also
  loads its own and its ancestors' `steps/` directories, in lexical path order.
- Step files are `*.lua`, `*.tl`, and `*.fnl`. Each suite gets a fresh
  `hex/lua` Environment closed in `t.Cleanup`, so identical step expressions
  in two suites never collide and module/global state cannot leak across
  suites.
- Script modules anywhere under the features root outside `steps/` resolve
  through dotted require names; `pages/` and `actions/` are the conventions:
  `features/pages/widgets.lua` is `require("pages.widgets")`,
  `features/actions/auth.lua` is `require("actions.auth")`, and nested paths
  map too (`features/pages/admin/list.lua` → `pages.admin.list`). A nested
  suite's own `pages/` and `actions/` also alias without the suite prefix, so
  suite-local modules shadow root ones.
- Pages and actions are plain Lua/Teal/Fennel modules, not framework Go→Lua
  descriptors. Install `hex/webtest/lua` with `WithModules` to drive them over
  `webtest.Client`, or `hex/webtest/browser/lua` over a browser driver, without
  rewriting the fixture; see [[Lua page objects]] for the `require("webtest")`
  surface, custom page methods, reusable actions, driver selection, and
  capability boundary.
- A `.d.tl` file beside a Lua page/action (for example
  `features/pages/widgets.d.tl`) supplies its Teal declaration; `.tl`
  page/action modules type-check directly. Teal step files type-check against
  the ambient `Given`/`When`/`Then`/`Step`/`step_options` declarations, the
  generated `bdd.d.tl` module stub, and the installed module stubs in-process,
  with no server or network.

## Authoring steps

Every suite environment has four global aliases: `Given`, `When`, `Then`, and
`Step`, each taking `(pattern, callback, options?)`. gobdd matches the
expression against the Gherkin step text without the keyword, so the four
functions are documentation for the reader rather than a filter. Using `Then`
as the global also avoids Lua and Teal's reserved `then` keyword.

```lua
-- features/steps/counter.lua
Given("^I start with (\\d+) items$", function(count)
  state.count = tonumber(count)
end)

When("^I add (\\d+) items$", function(delta)
  state.count = state.count + tonumber(delta)
end)

Then("^the item count is (\\d+)$", function(want)
  assert(state.count == tonumber(want),
    "item count = " .. tostring(state.count))
end)
```

Capture groups arrive as strings in expression order; Lua owns coercion. The
shim arity is derived from the expression's capture groups and bound from a
fixed table of `func(bdd.StepTest, bdd.Context, …string)` variants so gobdd's
strict signature checks pass without a generic `any` shim. In Teal the
callback parameter is declared `function(...: any)`, so fixed-arity typed
callbacks such as `function(count: string)` type-check unchanged for every
alias including `Step`.

Invalid registrations — a bad regular expression, missing or non-function
callback, unknown or mistyped options, too many captures, or an unbound suite —
raise an immediate Lua error carrying the calling script's path and line; the
suite loader fails with the Lua traceback.

### Doc strings and data tables

Declare optional trailing arguments at registration with `{ docstring = true }`
and/or `{ table = true }`. The order is captures, doc string, data table —
matching gobdd. The options record is `step_options` with fields `docstring:
boolean` and `table: boolean` (ambient in Teal, or declared on the
`require("bdd")` module stub).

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

A doc string arrives as a string. A data table arrives as an array of rows,
each row an array of cell strings in document order (including the header row
if the feature has one): `{ {"key", "value"}, {"name", "Ada"} }`.

Teal step files type-check against the ambient declarations plus any installed
module stubs, without requiring `bdd`. A `.tl` page/action module type-checks
directly; a Lua page/action can carry a sibling `.d.tl` declaration (for
example `pages/widgets.d.tl`) when Teal steps require it. Fennel step files
compile through the bundled Fennel compiler and use the same globals, but they
carry no Teal type information and are not type-checked; Fennel page/action
modules are requireable at runtime without Teal type resolution.

An undeclared doc string or data table fails pre-flight validation with a
message naming the missing option, instead of reaching gobdd's opaque arity
mismatch.

### Scenario state

The suite exposes a global `state` table and clears it (replacing it with a
fresh table) before every scenario via a `WithBeforeScenario` hook. Put
scenario state in `state`, not in upvalues or module globals: the Lua
environment and required page/action modules persist across scenarios, so only
`state` is guaranteed fresh. Strict Teal step files declare the global
themselves (`global state: {string:any}`), because Teal requires globals to be
declared before use.

### Errors, output, and print/log capture

Raise `error(message)` (or `assert`) to fail a step. Every Lua step invocation
runs through a protected call plus a last-resort recover: raw Lua errors, Lua
runtime errors, Go binding panics, and structured Lua error tables all become
canonical step failures with the step expression, local traceback, and
code/kind/message/fields/attrs diagnostics (gobdd supplies scenario context),
e.g. `features/steps/counter.lua:12: item count = 3, want 4 ... [code=lua.raw
kind=internal]`. The failure is also reported once through the canonical
boundary reporter (`bdd.step`; suite pre-flight validation uses `bdd.validate`)
with stable `error.*` log attributes and bounded telemetry. `WithErrorReporter`
replaces the default `log.ReportError` reporter; delegate once to keep default
reporting. A structured Lua error table keeps its application
code/kind/message, structured `fields`, public `attrs`/`details`, and model/action
context through the conversion seam. Each suite environment also installs the
foundational `require("errors")` module, so steps can build and raise structured
errors (or wrap a module's `(nil, errTable)` result with `errors.raise(err)`);
see [[Errors]]. A Go panic from a Lua binding is also converted into a canonical
step failure with its stack.

Each suite owns one fresh `hex/lua` Environment. Lua steps never run in
parallel (`WithRunInParallel` is rejected), and the shared state is owned by the
test goroutine; asynchronous event/actor handlers must not call it directly
without an owner loop or serialization. Lua step files are trusted per
decision-6, and recover cannot stop infinite loops, OOM, or fatal runtime
errors — those need test budgets or process isolation.

`print` and the framework `log` module (`require("log")`, installed by
default into each suite environment alongside `errors`) are routed into the
active step's `t.Log`, so script output appears in `go test` output without
polluting the terminal.

## Go API

| Symbol | Notes |
|---|---|
| `LoadFS(t, fsys, opts...) ([]*Suite, error)` | Discover and build every suite in `fsys`, in lexical path order. Each suite gets its own Environment with the global step DSL installed. |
| `NewSuiteFS(t, fsys, opts...) (*Suite, error)` | Build one explicit suite (root suite by default, or `WithSuite`). |
| `Suite` | Embeds `*bdd.Suite`: `AddStep`, `AddRegexStep`, `AddParameterTypes`, and all hex/bdd behaviour stay available. |
| `Suite.Run()` | Pre-flight validates every feature step, then runs gobdd. |
| `Suite.Validate() error` | Runs the pre-flight check alone; reports all unknown steps (including scenario-outline rows), undeclared doc string/data table arguments, and arity mismatches together. |
| `Suite.Name()` | Slash-separated suite path relative to the features root, or `""` for root. |
| `Suite.Close()` | Closes the suite's Environment and removes its Teal type directory; idempotent and registered in `t.Cleanup`. |

Options:

| Option | Effect |
|---|---|
| `WithRoot(root)` | Features tree path inside `fsys` (default: top-level `features/` if present, else `fsys` root). |
| `WithSuite(name)` | Select one nested suite directory for `NewSuiteFS`. |
| `WithFeatures(patterns...)` | Override feature glob patterns for `NewSuiteFS` (relative to `fsys` root). |
| `WithSteps(patterns...)` | Override step-file glob patterns for `NewSuiteFS` (relative to `fsys` root). |
| `WithEnvOptions(opts...)` | Pass `hex/lua` environment options to each fresh Environment. |
| `WithModules(modules...)` | Install descriptor-backed Lua modules before step files load (after `bdd`, the step globals, and `log`), such as [[Lua page objects|hex/webtest/lua]]. |
| `WithSetup(fn)` | Run arbitrary setup on each fresh Environment before step files load; return an error to fail suite creation. |
| `WithBeforeScenario` / `WithAfterScenario` / `WithBeforeStep` / `WithAfterStep` | Add Go lifecycle hooks; the Lua `state` reset always runs first. |
| `WithTags` / `WithIgnoredTags` | Mirror the corresponding [[BDD suites]] options; pre-flight validation honours the same skip rules. |
| `WithRunInParallel` | Rejected with an error: Lua steps in one suite share a single environment state and per-step output capture. |
| `WithBDDOptions(opts...)` | Forward raw `hex/bdd` options. |
| `WithErrorReporter(reporter)` | Replace the canonical reporter called once per failed step/validation (`bdd.step` / `bdd.validate`); nil keeps `log.ReportError`. |

`LoadFS` discovers the suite tree and rejects `WithSuite`, `WithFeatures`, and
`WithSteps`, which select or override patterns for a single `NewSuiteFS` suite.

Adding a Go step to a Lua suite uses the unchanged API:

```go
suite.AddStep(`^the Go step records (\d+)$`, func(t bdd.StepTest, ctx bdd.Context, n int) {
	ctx.Set("recorded", n)
})
```

Pre-flight validation covers both Go and Lua definitions: every feature step
(including expanded scenario-outline rows, which would otherwise panic gobdd)
is matched against the registered expressions before `Run` starts, and all
problems are reported together. A failed pre-flight fails the test before any
scenario executes. Scenarios skipped by `WithTags`/`WithIgnoredTags` are not
validated, matching gobdd's skip rules. Step-registering helpers that take a
`bdd.StepRegistrar` — such as `webtest/bdd.Register` — work directly on a
`bdd/lua.Suite`, so their expressions are tracked too.

## Module descriptor

`require("bdd")` remains available as an advanced, programmatic authoring
module. It exposes the same four registrations as `given`, `when`, `then`
(called with bracket syntax as `bdd["then"](...)`), and `step`, each returning
the module-wide `(value, err)` tuple: `true` and `nil` on success, `nil` and a
message for an invalid expression, non-function handler, unknown/mistyped
options, too many capture groups, or an unbound module. The globals delegate to
the same registration path and raise a Lua error instead of returning a tuple.

`hex/bdd/lua` exposes the standard ADR-0026 descriptor surface:
`New(Bindings{}) *lua.Module` names the module `bdd`, carries `Short`/`Long`
from `module.md`, function docs from `docs/*.md`, a `step_options` Teal
record, an embedded generated `bdd.d.tl` stub, and a `gen/framework` catalogue
entry. It also exports `TypeStub` (the module stub), `GlobalTypeStub` (the
ambient global declarations rendered from the same descriptor), and
`Bindings.InstallGlobals` (called by the suite loader; zero-value `Bindings`
installs globals that report an unbound suite). `just lua-check` and `just
man-check` keep the stub and the **hex**(3) module section in sync with the
descriptor.

## References

- decision-26 — Lua-authored Gherkin steps and page objects
- ADR: `docs/adr/0026-lua-binding-descriptors.md`,
  `docs/adr/0015-bdd-wraps-gobdd.md`
- Related: [[Acceptance testing with Lua]], [[BDD suites]], [[Lua bindings]],
  [[Lua runtime]], [[Web acceptance steps]], [[Lua page objects]],
  [[Testing a hex app]], [[Errors]], [[Handle and report errors]]
