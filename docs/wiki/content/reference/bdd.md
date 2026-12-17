---
title: BDD suites
summary: "Gherkin feature files in a hex app: NewSuite and NewSuiteFS, step expressions, Context, tags, hooks, parallel behaviour, and testdata conventions."
aliases: [bdd, hex/bdd, gherkin, feature file, feature files, gobdd, bdd testing, behavior-driven testing, suite, step definition]
tags: [reference, testing]
verified_until: 2027-06-08
infobox:
  package: "`hex/bdd`"
  related: "[[Acceptance testing with Lua]], [[Lua acceptance steps]], [[Web acceptance steps]], [[Web testing]], [[App in tests]]"
---

# BDD suites

`hex/bdd` runs Gherkin `.feature` files through
[gobdd](https://github.com/go-bdd/gobdd), so a hex app can express acceptance
tests as Given/When/Then prose. The wrapper is deliberately thin: type aliases,
option re-exports, and two constructors — `NewSuite` for fixtures on disk and
`NewSuiteFS` for features compiled into the test binary with `//go:embed`.
ADR-0015 (`docs/adr/0015-bdd-wraps-gobdd.md`) records the decision.

The wrapper adds no assertions and no runner of its own. A step is a Go function
that receives gobdd's `Context`; what it does with it — drive a
`webtest.Client`, call a domain service, read a database — is the app's choice.
[[Web acceptance steps]] is the ready-made vocabulary for HTTP tests.

hex's own test suite is plain `go test`; ADR-0015 makes that explicit. `hex/bdd`
is a library hex applications may use, not the framework's internal test style.

The vocabulary is `CONTEXT.md`'s: a **Feature** is a `.feature` file, a
**Scenario** is one example inside it, and a **Step** is one Given/When/Then
line bound to a Go function. Do not call a step a handler.

## When to use it

- The behaviour has a name a product person recognises — "a signed-in user sees
  their dashboard" — and the test reads better as prose than as a Go table.
- Several collaborators agree on the happy path and its alternatives, and want
  one file per feature to hang the conversation on.
- You want the feature files shipped inside the test binary as embedded
  fixtures rather than read from the working directory.

Do not use it as a unit-test replacement. The nesting cost (suite → feature →
scenario → step) only pays off for behaviour that spans a request or a use case.
When there is no prose to gain, a table-driven `go test` is cheaper to read and
debug.

## The mental model

```text
TestXxx
└── Suite                 NewSuite (on disk) / NewSuiteFS (embed.FS)
     ├── Feature           one .feature file
     │    └── Scenario     one given/when/then example
     │         ├── before-scenario hooks
     │         ├── Background steps
     │         ├── step     before-step → step func → after-step
     │         ├── step
     │         └── after-scenario hooks
     └── Feature
```

gobdd mirrors that tree into `testing` subtests: the suite calls
`t.Run("Feature …")`, then `t.Run("Scenario …")`, then one subtest per step. A
failing step reports under its own step name, and `go test -run` filters work at
every level.

State travels in a `Context`, a small key/value bag carried from step to step
within one scenario. Every scenario starts from its own copy, so `ctx.Set` in
one scenario cannot leak into another. `Context` is not goroutine-safe.

## API

| Symbol | Kind | Notes |
|---|---|---|
| `Suite` | alias | `= gobdd.Suite` — the runner. |
| `StepRegistrar` | interface | The `AddStep(expr string, step any)` surface shared by `*bdd.Suite` and `*bdd/lua.Suite`; helpers such as `webtest/bdd.Register` accept it. |
| `SuiteOptions` | alias | `= gobdd.SuiteOptions` — the option bag. |
| `Context` | alias | `= gobdd.Context` — per-scenario state. |
| `StepTest` | alias | `= gobdd.StepTest`, a `testing.TB`. First parameter of every step function. |
| `TestingT` | alias | `= gobdd.TestingT` — the `*testing.T` subset gobdd needs. |
| `Option` | alias | `= func(*gobdd.SuiteOptions)`. |
| `NewSuite` | constructor | `func NewSuite(t TestingT, opts ...Option) *Suite` — features from disk. |
| `NewSuiteFS` | constructor | `func NewSuiteFS(t TestingT, f fs.FS, glob string, opts ...Option) *Suite` — features read directly from an `fs.FS`. |
| `TestingTB` | alias | `= gobdd.TestingT`, kept for callers that still name it; same as `TestingT`. |

The options re-export gobdd's:

| Option | Effect |
|---|---|
| `RunInParallel()` | Marks the suite's test as parallel (`t.Parallel()`). |
| `WithFeaturesPath(path)` | Replaces the default `features/*.feature` glob (on disk). |
| `WithFeaturesFS(f, patterns...)` | Reads features from an `fs.FS` using the given glob patterns; also what `NewSuiteFS` uses. |
| `WithTags(tags ...string)` | Runs only scenarios carrying one of the tags. |
| `WithIgnoredTags(tags ...string)` | Skips scenarios carrying one of the tags. |
| `WithBeforeScenario(fn func(Context))` | Runs before each scenario, before its Background steps. |
| `WithAfterScenario(fn func(Context))` | Runs after each scenario, even when a step failed. |
| `WithBeforeStep(fn func(Context))` | Runs before every step. |
| `WithAfterStep(fn func(Context))` | Runs after every step. |

`Suite` keeps gobdd's methods:

| Method | Notes |
|---|---|
| `AddStep(expr string, fn any)` | Binds a regular expression to a step function. |
| `AddRegexStep(expr *regexp.Regexp, fn any)` | The same, with a pre-compiled expression. |
| `AddParameterTypes(from string, to []string)` | Adds a Cucumber-expression parameter type. |
| `Run()` | Loads features, runs every scenario, fails the test on errors. |

A step function takes `bdd.StepTest` and `bdd.Context` first, then the capture
groups:

```go
func add(t bdd.StepTest, ctx bdd.Context, n int) {
	got, err := ctx.GetInt("counter", 0)
	if err != nil {
		t.Fatalf("counter: %v", err)
	}

	ctx.Set("counter", got+n)
}
```

## Step expressions

gobdd compiles each expression with `regexp.Compile` and tests it against the
step text, so an unanchored expression matches anywhere in the line. Capture
groups are extracted in order. Anchor with `^…$` when the phrase must match
exactly — every step in [[Web acceptance steps]] is anchored.

Capture groups map to parameters in order. A parameter may be a `string`, an
`int`, a `float32` or `float64`, a `[]byte`, or a `messages.DataTable`; gobdd
rejects any other type when the step runs. A step with a doc string appends one
`string` after the groups, and a step with a data table appends the
`messages.DataTable`.

gobdd pre-registers four Cucumber-expression parameter types, so a definition
can use `{int}` instead of `(\d+)`:

| Placeholder | Matches |
|---|---|
| `{int}` | `(-?\d+)` |
| `{float}` | `([-+]?\d*\.?\d+)` |
| `{word}` | one run of non-space characters |
| `{text}` | a `"…"` or `'…'` quoted string |

Add your own with `AddParameterTypes` before the steps that use it. The
expression is rewritten to the replacement regexps, so keep the alternatives
mutually exclusive.

## Lua, Teal, and Fennel steps

Step definitions can also be written in Lua, Teal, or Fennel instead of Go,
through
`hex/bdd/lua`. Its `Suite` embeds `bdd.Suite` so Go `AddStep` definitions keep
working, while the global `Given`/`When`/`Then`/`Step` DSL registers steps from
a test-owned `features/` tree loaded directly from an `fs.FS` (an advanced
`require("bdd")` module remains available). Each suite gets a fresh Lua
environment, `state` clears per scenario, Lua errors carry line-numbered
tracebacks, Teal steps type-check against the ambient global declarations, and
unknown steps are reported together before `Run`. See [[Lua acceptance steps]]
for the layout (`tests/acceptance/features` embedded in `_test.go` by default,
or a top-level `features/` via `os.DirFS`), the authoring API, and the loader
options, and [[Acceptance testing with Lua]] for the complete worked example
with page objects and the browser tier.

## Features on disk and embedded

`NewSuite` uses gobdd's default `features/*.feature` glob, resolved against the
test's working directory — the package directory under `go test`:

```go
suite := bdd.NewSuite(t, bdd.WithFeaturesPath("testdata/acceptance/*.feature"))
```

`NewSuiteFS` takes any `fs.FS` and a glob relative to its root; an empty glob
means `features/*.feature`. Feature files are read directly from the
filesystem through gobdd's `WithFeaturesFS` source — nothing is copied to a
`t.TempDir()`, and the constructor needs only gobdd's `TestingT`:

```go
//go:embed testdata/features/*.feature
var features embed.FS

suite := bdd.NewSuiteFS(t, features, "testdata/features/*.feature")
```

`NewSuite` can use the same source via `bdd.WithFeaturesFS(f, patterns...)`.

Two behaviours matter:

- `NewSuiteFS` fails the test when the glob matches nothing; `NewSuite` does
  not. gobdd's fs source yields zero features and `Run` succeeds silently, so a
  suite that seems to run nothing usually has a bad path.
- Each match keeps its full path, so nested globs such as
  `features/*/*.feature` run every file even when two directories hold the same
  leaf file name.

Repository convention for framework fixtures is a real file under `testdata/`,
embedded with `//go:embed` — never a Gherkin string literal in Go. Consumer
acceptance suites keep their test-owned `.feature`, step, page, and action tree
under `tests/acceptance/features` (or a top-level `features/` tree loaded via
`os.DirFS`) rather than `testdata/`; see [[Acceptance testing with Lua]].

## Tags

Tags are `@name` annotations on a Feature, Rule, or Scenario:

```gherkin
Feature: dashboard

  @smoke
  Scenario: shows the user list
    Then the dashboard lists every user
```

`WithTags("@smoke")` runs only scenarios that carry the tag (a tag on the
Feature applies to its scenarios); `WithIgnoredTags("@slow")` skips them. The
`@` is part of the name — `WithTags("smoke")` matches nothing. Ignored features
and scenarios are skipped with a log line, not a failure.

## Hooks

Hooks run in this order:

```text
before-scenario
  (Background steps)
  before-step → step → after-step      once per step
after-scenario
```

A hook receives the scenario's `Context`, so a `WithBeforeScenario` that seeds
state is visible to every step in that scenario. `WithAfterScenario` is deferred
and runs even when a step failed. Hooks get no `*testing.T` parameter; assert
inside a step, where `StepTest` is available.

## Parallelism

`RunInParallel()` calls `t.Parallel()` on the test that owns the suite, so the
suite runs alongside other top-level tests. Scenarios inside one suite still run
sequentially — gobdd does not parallelise a suite's subtests. Step functions are
closures shared by every scenario in the suite, so mutable Go state captured by
a closure is suite-scoped even though `Context` is scenario-scoped. Give each
parallel suite its own app and its own client.

## Example

`testdata/features/counter.feature` (an example fixture):

```gherkin
Feature: counter

  @math
  Scenario: adding
    When I add 5
    And I add 3
    Then the counter is 8
```

`counter_test.go`:

```go
package counter_test

import (
	"embed"
	"testing"

	"github.com/jordanbrauer/hex/bdd"
)

//go:embed testdata/features/*.feature
var features embed.FS

func TestCounter(t *testing.T) {
	suite := bdd.NewSuiteFS(t, features, "testdata/features/*.feature",
		bdd.WithTags("@math"),
		bdd.WithBeforeScenario(func(ctx bdd.Context) {
			ctx.Set("counter", 0)
		}),
	)

	suite.AddStep(`I add (\d+)`, add)
	suite.AddStep(`the counter is (\d+)`, checkCounter)

	suite.Run()
}

func add(t bdd.StepTest, ctx bdd.Context, n int) {
	got, err := ctx.GetInt("counter")
	if err != nil {
		t.Fatalf("counter: %v", err)
	}

	ctx.Set("counter", got+n)
}

func checkCounter(t bdd.StepTest, ctx bdd.Context, want int) {
	got, err := ctx.GetInt("counter")
	if err != nil {
		t.Fatalf("counter: %v", err)
	}

	if got != want {
		t.Fatalf("counter = %d, want %d", got, want)
	}
}
```

`go test ./...` produces one subtest per feature, scenario, and step. The
`@math` filter selects the scenario, and the hook seeds the key the steps read;
remove the hook and the first step fails with `the key counter does not exist`.

## Failure modes

| Situation | Result |
|---|---|
| A step text matches no definition | `t.Fatalf("cannot find step definition for step: …")` on the scenario; later steps do not run. |
| `AddStep` gets a function without `StepTest` and `Context` first | `t.Errorf` naming the expression, then `Run` fails with "the test contains invalid step definitions". |
| A step function panics | Recovered and reported as an error on that step. |
| An expression does not compile | `t.Errorf` at `AddStep`; `Run` fails. |
| `NewSuiteFS` glob matches nothing | `t.Fatalf("bdd: no feature files matched glob …")`. |
| `NewSuite` glob matches nothing | The suite passes with zero features. |
| A tag filter matches no scenario | The suite passes with zero scenarios. |
| `ctx.GetInt` on a missing key, no default | Returns `the key … does not exist`. Pass a default or seed it in a hook. |
| A step needs a data table | Declare a `messages.DataTable` parameter last, after the groups. |
| A scenario outline row references an undefined step | gobdd panics with `index out of range` inside `getOutlineStep`, aborting the test binary. Define a step for every placeholder shape the examples produce. |

## Threading and ownership

- A `Suite` is single-goroutine: build the definitions, then call `Run` once.
  `AddStep` is not safe to call while the suite runs.
- `Context` belongs to one scenario and is not goroutine-safe. Do not hand it to
  a goroutine, and do not use it to share values between scenarios.
- A step's closure is suite-scoped, not scenario-scoped. Put per-scenario state
  in `Context`; put per-suite state (the app, a client) in the closure
  deliberately.
- Embedded features cost nothing at runtime; `NewSuiteFS` reads them in place
  from the `fs.FS` without copying to disk.

## References

- GoDoc: [`hex/bdd`](https://pkg.go.dev/github.com/jordanbrauer/hex/bdd),
  [`go-bdd/gobdd`](https://pkg.go.dev/github.com/go-bdd/gobdd)
- ADR: `docs/adr/0015-bdd-wraps-gobdd.md`
- Tests: `bdd/bdd_test.go`, fixtures in `bdd/testdata/features/`
- Related: [[Acceptance testing with Lua]], [[Lua acceptance steps]],
  [[Web acceptance steps]], [[Web testing]], [[App in tests]], [[Container]],
  [[Providers]], [[Testing a hex app]]
