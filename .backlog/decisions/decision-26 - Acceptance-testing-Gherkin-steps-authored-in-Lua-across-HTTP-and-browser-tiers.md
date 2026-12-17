---
id: decision-26
title: >-
  Acceptance testing: Lua-authored steps and page objects across HTTP and browser
  tiers
date: '2026-12-08T16:20:00Z'
status: accepted
---
## Context

hex ships an acceptance-testing stack that only a Go programmer can extend:

- `hex/bdd` wraps gobdd: `.feature` files, with step definitions registered
  from Go via `suite.AddStep(expr, fn)`.
- `hex/webtest` is the HTTP+DOM client (18 standard steps in
  `hex/webtest/bdd`), in-process over `httptest`.
- `hex/hextest` boots the app for the test binary.

Two things stop this from becoming the Codeception-style acceptance stack
`decision-16` describes (an HTTP "PhpBrowser" tier plus a real-browser
"WebDriver" tier, sharing page objects): every new step is a Go function
plus a recompile; the browser tier is now settled by accepted `decision-16`
(chromedp-first driver-agnostic `webtest/browser` interface).

Meanwhile hex already carries a complete scripting runtime —
`hex/lua` (gopher-lua), module descriptors with generated Teal stubs
(ADR-0026), and `lua/plugin.NewRuntimeExecutor` as the precedent for
building a fresh `Environment` per invocation. Step bodies are ordinary
functions with a string key; nothing about them needs to be Go.

gobdd's step runner bounds the design. It requires, exactly:

```go
// gobdd.go, stepDef.run
if len(params)+2 != d.Type().NumIn() { t.Fatalf(…) }
// params = def.expr.FindSubmatch(text)[1:], plus DocString, plus DataTable
```

with `paramType` accepting only `string`, `int`, `float32/64`, `[]byte` and
`msgs.DataTable` — no `any`, no variadics, no interface kinds. So a Lua step
cannot be reached through one generic shim.

## Decision

Accepted (2026-12-17). Step definitions may be written in Lua (and Teal)
instead of Go, against a tier-agnostic vocabulary, so the same Gherkin features
can run over the in-process HTTP client today and a driven browser later.
Page objects and reusable actions are also authored as plain Lua modules/tables
over the same portable page/driver API (Codeception-style), with custom methods
and composable action modules. Go steps and Lua steps coexist.

This is **not** positioned as a replacement for the hurl black-box suite in
`decision-25`. The two answer different questions — hurl runs declarative
entries against a deployed service it does not control; this runs Gherkin
in-process and, via `decision-16`'s browser driver, against a real browser.
Whether they overlap enough for one to win is explicitly left open.

1. **Lua steps are an option, not a replacement.** `AddStep` with a Go
   function stays the primary, fully-typed path. Lua steps exist so
   acceptance tests can be written, read and extended without a Go
   recompile — for QA, frontend and design contributors, not as a
   migration target.

2. **Step files use global Given/When/Then/Step; modules stay descriptor-backed.**
   `hex/bdd/lua` installs global `Given(pattern, fn, options?)`,
   `When(...)`, `Then(...)`, and `Step(...)` in each suite environment so step
   files need no `require("bdd")` and no `(true, err)` checks; invalid
   registrations raise immediately with script path/line. `require("bdd")`
   remains available as an advanced descriptor-backed module (subject to
   ADR-0026: `Params`/`Returns` metadata, `gen/framework` catalogue entry,
   generated `.d.tl` stub, `just lua-check` drift gate). Teal step files get
   ambient global declarations. The tier vocabulary stays with its package
   (`hex/webtest/lua` for HTTP, `hex/webtest/browser/lua` later for browser
   capabilities). The step API is a documented public surface, not a test-only
   backdoor.

3. **Arity dispatch is the mechanism.** At registration, the capture count
   is derived from the expression (`regexp.Compile(expr).NumSubexp()`) and a
   shim of matching arity is bound from a small table of
   `func(bdd.StepTest, bdd.Context, …string)` variants. All captures are
   declared `string` — submatches are `[]byte`, which `shouldBeString`
   accepts — so Lua owns coercion and the Go side never guesses types.

4. **Doc strings and data tables are declared, not inferred.** A definition's
   arity is fixed while a step's params vary by usage, so the author declares
   `{docstring = true}` / `{table = true}` at registration; those shims take
   a `string` and a Lua table (built from `msgs.DataTable`). An undeclared
   doc string then fails with a clear message instead of gobdd's arity
   mismatch.

5. **The vocabulary is tier-agnostic.** Steps bind to a small Go interface
   (navigate, see, find, status, form submit) that `webtest.Client` satisfies
   today and a browser driver satisfies later. That is what makes
   Codeception's shared-page-object model possible: one `.feature` file, one
   step vocabulary, either transport. This decision does not choose a
   driver — `decision-16` owns that.

6. **Directory convention: test-owned `features/` tree, never production
   embedding.** The default consumer layout keeps the one-time Go test harness
   and its assets together:

   ```text
   tests/acceptance/
   ├── acceptance_test.go       // //go:embed features
   └── features/
       ├── *.feature
       ├── steps/*.{lua,tl,fnl}
       ├── pages/*.{lua,tl,fnl}
       └── actions/*.{lua,tl,fnl}
   ```

   `//go:embed features` lives in `_test.go` so it is compiled only into the
   test binary; `go build` of the application never includes acceptance assets.
   Consumers are not required to use `testdata/` for acceptance features/steps/
   pages/actions. Adding a feature or Lua/Teal step/page/action requires only
   adding files under `features/` once the harness exists — no Go edits or step
   registration. A top-level `features/` tree loaded via `os.DirFS(...)` is the
   supported alternative when a repo-root Codeception-style layout is preferred.
   Framework loaders (`hex/bdd/lua`, `hex/webtest/lua`) accept any caller-provided
   `fs.FS` and never embed acceptance assets themselves; framework-only unit
   fixtures may still use the repo's `testdata/` convention. Per-suite
   registration means identical expressions in two suites cannot collide.
   Explicit suite constructors are the first API; the suite-tree loader lands
   with TASK-212.

7. **Teal step files type-check in `check`.** `Environment.LanguageFor` plus
   `CheckFile` compile `.tl` steps against the generated stub, in-process with
   no server and no network, so the drift gate is hermetic. This is the
   strongest reason the feature belongs in the framework rather than in a
   downstream helper library.

8. **Failure and state semantics.** A Lua error becomes
   `t.Fatalf` with the line-numbered traceback (steps already run inside
   `t.Run`, and gobdd only recovers panics). Per-scenario state lives in a
   Lua state table cleared by a `WithBeforeScenario` hook, not in step
   closures. `print` is routed to a `t.Log` writer via `SetStdout` so script
   output shows in `go test` output. Each suite gets one fresh
   `hexlua.New()` closed in `t.Cleanup`, mirroring `NewRuntimeExecutor`.

9. **Feature/step validation is pre-flight.** Because step existence is no
   longer compile-checked, every feature step text is matched against the
   registered expressions before `Run()`, and unknown steps are reported
   together. gobdd already panics (`index out of range` in `getOutlineStep`)
   when an outline row references an undefined step, aborting the test
   binary; dynamic registration makes that failure mode much more likely.

10. **App-side Lua bindings are for arrangement, not assertion.** The
    component under test needs no Lua API for HTTP assertions — the harness
    does. Where a scenario needs to arrange state, hex already ships `db`,
    `cache` and `disk` bindings, so a step can seed through a real binding
    and assert over HTTP in the same scenario. This is also the nearest thing
    to a solution for the seeding gap that blocks `e2e/flows/` in
    `decision-25`.

11. **Page objects and reusable actions are plain Lua modules/tables.**
    A page module returns a table/factory over the portable page API exposed by
    `hex/webtest/lua`; methods are ordinary Lua functions (`Widgets:create(...)`),
    can compose shared `features/actions/*.lua` modules, and can expose custom
    assertions/actions returning page selections for chaining. There is no
    class/registry architecture: pages are user test code loaded from the
    embedded suite FS, not framework Go→Lua descriptors. Only the framework
    `webtest` Lua module is descriptor-backed and stub/drift-checked. Common
    actions work over HTTP and browser drivers; browser-only methods
    (`wait_for`, JS interactions, dialogs/screenshots) are capability-gated.

**Rejected alternatives:**

- **One generic `func(...any)` shim.** Structurally impossible: gobdd's
  arity check and `paramType` both reject it.
- **Codegen: Lua steps rendered into Go step files.** Turns a runtime
  dispatch problem into a build step and a generated-artefact drift gate, for
  no gain over arity dispatch.
- **A Gherkin parser and runner written in Lua.** Discards gobdd, its
  outlines, tags, data tables and `hex/bdd`'s FS handling.
- **Replacing Go step definitions.** Lua steps should not become the only
  way in; typed Go steps remain the precise, refactorable option.

## Open items

- **Relationship to hurl e2e (`decision-25`).** Still an owner call on whether
  both land and which one owns the "acceptance testing" story in docs.
- **Browser driver.** Resolved by accepted `decision-16` (2026-12-17):
  chromedp-first driver-agnostic `webtest/browser` interface; TASK-97 builds the
  first adapter, TASK-214 exposes it to Lua page objects.
- **Discovery vs explicitness.** Explicit suite construction first; the
  test-owned `fs.FS` suite-tree loader is TASK-212. The one-time Go harness
  (`//go:embed features` in `_test.go`, or `os.DirFS` for a root `features/`)
  can be scaffolded later; adding new scenarios must not require Go edits.
- **Asset ownership.** Acceptance features/steps/pages/actions are test assets,
  not runtime app assets: default `tests/acceptance/features` embedded only in
  `_test.go`; no production-binary embedding and no required `testdata/` path.
- **`bdd.NewSuiteFS` path flattening.** Resolved by TASK-93 (direct fs.FS
  features source preserving nested paths).
- **Scope of the v1 vocabulary.** The 18 HTTP steps plus page-object action /
  assertion vocabulary are in scope; `hex/webtest/lua` + Lua page objects land
  in TASK-212/213, browser capabilities in TASK-214.
- **hex does not dogfood gobdd.** ADR-0015 is explicit that hex's own tests
  stay standard `go test`; this feature's tests are Go tests of the glue, so
  the meta-note survives unchanged.
- **Docs.** Reference/guide examples and cross-links land in TASK-215.

## Taskout

Milestone `m-18` (Acceptance testing stack):

- `TASK-93` — direct fs.FS feature source in hex/bdd.
- `TASK-96` — HTTP webtest acceptance tier + portable page/driver seam.
- `TASK-97` — chromedp-first browser driver behind `webtest/browser`.
- `TASK-212` — `hex/bdd/lua` step authoring + embedded suite/page/action loader.
- `TASK-213` — `hex/webtest/lua` tier-agnostic Lua page objects + HTTP bindings.
- `TASK-214` — `webtest/browser/lua` browser capabilities for Lua page objects.
- `TASK-215` — docs, guide, and verified example for Lua acceptance testing.
- `TASK-216` — global `Given`/`When`/`Then`/`Step` step DSL and ambient Teal declarations (follow-up to TASK-212).

## Consequences

With this decision accepted:

- Acceptance tests become authorable without Go, while Go steps keep their
  type safety — the two coexist in one suite.
- The step vocabulary becomes a public, descriptor-backed, stub-described Lua
  surface, paying ADR-0026's costs (catalogue entry, generated stub, drift
  gate) but getting documentation and Teal type-checking for free.
- `decision-16`'s tier interface gains a concrete consumer: the same
  `.feature` files can target HTTP now and a driven browser later without
  rewriting scenarios.
- Two authoring languages (Gherkin + Lua/Teal) stack on top of three test
  tiers; vocabulary discipline in CONTEXT.md and the reference pages becomes
  load-bearing, not cosmetic.
- Slower failure discovery for step typos (runtime rather than compile time)
  is traded for a pre-flight validator and one more thing to keep honest.
