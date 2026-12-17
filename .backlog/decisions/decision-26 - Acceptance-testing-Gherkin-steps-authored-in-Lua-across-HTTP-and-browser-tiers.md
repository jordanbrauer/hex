---
id: decision-26
title: >-
  Acceptance testing: Gherkin steps authored in Lua, across HTTP and browser
  tiers
date: '2026-12-08T16:20:00Z'
status: proposed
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
plus a recompile, and the browser tier is now settled by accepted decision-16 (chromedp-first driver-agnostic `webtest/browser` interface).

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

**Pending — needs the owner.** The recommendation under review: step
definitions may be written in Lua (and Teal) instead of Go, against a
tier-agnostic vocabulary, so the same Gherkin features can run over the
in-process HTTP client today and a driven browser later. Nothing is built
until this is ratified; the points below are the proposal.

This is **not** positioned as a replacement for the hurl black-box suite in
`decision-25`. The two answer different questions — hurl runs declarative
entries against a deployed service it does not control; this runs Gherkin
in-process (and, if `decision-16` lands a driver, against a real browser).
Whether they overlap enough for one to win is explicitly left open.

1. **Lua steps are an option, not a replacement.** `AddStep` with a Go
   function stays the primary, fully-typed path. Lua steps exist so
   acceptance tests can be written, read and extended without a Go
   recompile — for QA, frontend and design contributors, not as a
   migration target.

2. **Steps register through descriptor-backed modules.** `hex/bdd/lua`
   provides the authoring surface (`given`, `when`, `then`, step loading);
   the tier vocabulary stays with its package (`hex/webtest/lua` for HTTP,
   a browser module if and when `decision-16` picks a driver). Both are
   ordinary `lua.Module` descriptors subject to ADR-0026: `Params`/`Returns`
   metadata, a `gen/framework` catalogue entry, a generated `.d.tl` stub,
   and the `just lua-check` drift gate. The step API is a documented public
   surface, not a test-only backdoor.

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

6. **Directory convention: `features/` is the whole suite tree.**
   `features/steps/*.lua` loads into every suite; `features/<suite>/` is one
   suite (its own steps plus its own `.feature` files), discovered by a
   `bdd.RunDir`-style helper and run as a subtest. Per-suite registration
   means identical expressions in two suites cannot collide — isolation the
   current single-suite API does not provide.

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

**Rejected in the recommendation:**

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

- **Relationship to hurl e2e (`decision-25`).** Complementary in principle
  (deployed vs in-process/browser), overlapping in practice if both ship.
  Needs the owner's call on whether both land, and which one owns the
  "acceptance testing" story in the docs.
- **Browser driver.** `decision-16` is still open (chromedp / playwright-go /
  rod / HTTP-only). This record assumes only that the step vocabulary sits
  behind an interface; the driver decision can land first, after, or not at
  all.
- **Discovery vs explicitness.** `RunDir` auto-discovery is convenient but
  magic; explicit per-suite calls in Go are predictable but reintroduce Go
  for every new suite. Lean: ship explicit first, discovery once the
  directory convention has proven stable.
- **`bdd.NewSuiteFS` flattens paths.** `materialiseFeatures` writes
  `filepath.Base(name)` into one temp dir, so `features/*/*.feature` would
  collide two suites' same-named files. Directory-as-suite needs preserved
  subpaths or the fs-backed source from TASK-93.
- **Scope of the v1 vocabulary.** The 18 definitions in `hex/webtest/bdd` are
  the obvious Lua mirror; whether page objects (`find(sel).has_text(…)`
  chains) arrive in v1 or later is unsettled.
- **hex does not dogfood gobdd.** ADR-0015 is explicit that hex's own tests
  stay standard `go test`; this feature's tests are Go tests of the glue, so
  the meta-note survives unchanged.
- **Docs.** `reference/bdd.md` and `reference/webtest.md` gain the Lua
  authoring path; CONTEXT.md gains step/authoring terms; the eventual guide
  is TASK-150 ("testing a hex app").

## Consequences

If the recommendation is accepted:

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
