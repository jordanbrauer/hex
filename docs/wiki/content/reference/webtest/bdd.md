---
title: Web acceptance steps
summary: "The Gherkin vocabulary hex/webtest/bdd registers over a webtest.Client: GET/DELETE, POST forms from data tables, POST/PUT/PATCH bodies from doc strings, response and DOM assertions, the client lifecycle, remaining gaps, and how to add custom steps."
aliases: [webtest/bdd, webtestbdd, gherkin steps, acceptance steps, browser steps, web bdd]
tags: [reference, testing]
verified_until: 2027-06-08
infobox:
  package: "`hex/webtest/bdd`"
  related: "[[Acceptance testing with Lua]], [[Web testing]], [[Browser testing]], [[Lua page objects]], [[BDD suites]], [[App in tests]]"
---

# Web acceptance steps

`hex/webtest/bdd` wires a [[Web testing|webtest.Client]] into a
[[BDD suites|hex/bdd suite]] as a fixed set of Gherkin steps. One call to
`Register` gives a `.feature` file a browser-test-shaped vocabulary — visit a
path, submit forms and request bodies, assert the status, assert text and
elements — without a browser dependency. The browser tier has its own
registration in `hex/webtest/bdd/browser`: it mirrors the portable phrases
over `browser.Driver` and adds capability-gated browser-only steps; see
[[Browser testing]].

The vocabulary is the client's assertion methods, not a new API: each step maps
to one `Client` or `Selection` call. The full surface is short enough to read
below, and knowing what is *not* registered matters as much as knowing what is.
This page documents the Go step registration; for Lua/Teal global steps, plain
Lua page objects and actions, and one feature tree running over HTTP or a
browser, see [[Acceptance testing with Lua]].

## When to use it

- The team writes acceptance tests as Gherkin and wants HTTP/DOM assertions
  without writing step definitions by hand.
- A feature file should read like a user story: visit, act, assert the page.

Do not use it when a plain Go test would say the same thing in fewer lines —
[[Web testing]] is the direct API, with no regexp layer. Do not use it for
JavaScript behaviour; use `hex/webtest/bdd/browser` ([[Browser testing]]) when
a scenario needs a real browser.

## Register

```go
func Register(suite bdd.StepRegistrar, factory func() *webtest.Client)
```

`Register` adds every step below to `suite` and returns. It does not run the
suite; add your own steps, then call `suite.Run()`. `suite` is any
`bdd.StepRegistrar` — both `*bdd.Suite` and `*bdd/lua.Suite` satisfy it, so the
same vocabulary works in Go and Lua step suites and Lua pre-flight validation
sees every registered expression.

The client lifecycle is the one detail to get right:

- `factory` is called lazily on the first step that needs a client.
- It is called **once per suite**, not once per scenario. The client — cookie
  jar, default headers, last response — is then shared by every scenario in
  that suite.
- To isolate features, give each feature its own suite and test; scenarios
  within one feature still share a client. Alternatively reset state on the app
  between scenarios. A new `Register` call on a new suite gets a new client.

Because the client is shared, a `Header` set in one scenario is still set in the
next, and the previous scenario's cookies are sent. State that should persist
across scenarios belongs on the app; state that must not persist does not
belong on the client.

The factory is not exposed to custom steps. When a custom step must share the
client that the built-in assertions read, build the client yourself and return
that same value from the factory:

```go
client := webtest.New(t, kernel)

webtestbdd.Register(suite, func() *webtest.Client { return client })
```

A custom step that closes over `client` then sets the response the built-in
steps assert on. The custom-step example below does exactly that.

## The step vocabulary

Requests:

| Step | Maps to |
|---|---|
| `When I visit "<path>"` | `Client.Get(path)` |
| `When I get "<path>"` | `Client.Get(path)` |
| `When I delete "<path>"` | `Client.Delete(path)` |
| `When I send header "<name>" = "<value>"` | `Client.Header(name, value)` |
| `When I post form to "<path>":` + data table | `Client.PostForm(path, form)`; each row is `| field | value |` |
| `When I post JSON to "<path>":` + doc string | `Client.Post(path, body, "application/json")` |
| `When I put JSON to "<path>":` + doc string | `Client.Put(path, body, "application/json")` |
| `When I patch JSON to "<path>":` + doc string | `Client.Patch(path, body, "application/json")` |
| `When I post text to "<path>":` + doc string | `Client.Post(path, body, "text/plain")` |
| `When I put text to "<path>":` + doc string | `Client.Put(path, body, "text/plain")` |
| `When I patch text to "<path>":` + doc string | `Client.Patch(path, body, "text/plain")` |
| `When I send a (POST\|PUT\|PATCH) to "<path>" with content type "<type>" and body:` + doc string | `Client.Post`/`Put`/`Patch(path, body, type)` |

The trailing colon in form/body step phrases is optional. Form steps require a
Gherkin data table; all body steps require a Gherkin doc string (`""" ... """`)
whose content becomes the request body unchanged. A data table row must have
exactly two cells (field name, value); a wrong-shaped row fails the step.

Response:

| Step | Maps to |
|---|---|
| `Then the response status should be <code>` | `Client.StatusIs(code)` |
| `Then I should see "<text>"` | `Client.See(text)` |
| `Then I should not see "<text>"` | Body does not contain the text |
| `Then the response header "<name>" should be "<value>"` | `Client.HeaderIs(name, value)` |
| `Then I should be redirected to "<path>"` | `Client.LocationIs(path)` — see the limitation below |

DOM:

| Step | Maps to |
|---|---|
| `Then "<selector>" should exist` | `Find(selector).Exists()` |
| `Then "<selector>" should not exist` | `Find(selector).DoesNotExist()` |
| `Then "<selector>" should have text "<text>"` | `Find(selector).HasText(text)` |
| `Then "<selector>" should have exact text "<text>"` | `Find(selector).HasExactText(text)` |
| `Then "<selector>" should have class "<class>"` | `Find(selector).HasClass(class)` |
| `Then "<selector>" should have attribute "<name>"` | `Find(selector).HasAttribute(name)` |
| `Then "<selector>" should have attribute "<name>" = "<value>"` | `Find(selector).HasAttributeValue(name, value)` |
| `Then there should be <n> elements matching "<selector>"` | `Find(selector).Count(n)`; the expression also accepts the singular `1 element`. |
| `Then there should be no elements matching "<selector>"` | `Find(selector).DoesNotExist()` |

Every expression is anchored (`^…$`), so the step text must match exactly —
including the quoting. Keywords (`Given`, `When`, `Then`, `And`, `But`) are not
part of the expression; the phrase after the keyword is.

## Request bodies and forms

A form step names its path and supplies key/value rows; the table is data, not
a header row:

```gherkin
Scenario: creates a note from a form
  When I post form to "/notes":
    | title | From Gherkin |
    | body  | Form body    |
  Then the response status should be 201
  And I should see "Saved From Gherkin"
```

JSON, text, and explicit content-type steps take a Gherkin doc string:

```gherkin
Scenario: sends request bodies
  When I post JSON to "/notes":
    """
    {"title":"JSON note"}
    """
  Then the response status should be 201

  When I put text to "/notes/1":
    """
    updated body
    """
  Then the response status should be 200

  When I send a PATCH to "/notes/1" with content type "application/merge-patch+json" and body:
    """
    {"title":"Patched"}
    """
  Then the response status should be 200
```

The JSON steps set `Content-Type: application/json`, text steps set
`text/plain`, and the `send a … with content type` step sends the quoted type
exactly (pass `""` to omit the header). The client records the last request,
status, and a bounded body dump on any assertion failure, the same diagnostics
[[Web testing]] describes.

## What is not registered

These are current gaps, not planned behaviour:

- **Redirects.** `I should be redirected to` is registered but cannot pass for a
  followed redirect: the client follows `3xx` responses, so the last response
  has no `Location` header. It reports `header Location = "", want "/target"`.
  Assert the destination page instead (see [[Web testing]], "Redirects").
- **Field-fill, submit, waiting, JavaScript.** This HTTP registration has no
  field-fill, form-submit, wait-for, screenshot, or browser step. Use page
  objects (`webtest.Page`) from Go, plain Lua page objects from
  [[Lua page objects|hex/webtest/lua]], write custom steps, or register
  `hex/webtest/bdd/browser` over a `browser.Driver` ([[Browser testing]]) for
  click/fill/wait/form-submit/JavaScript steps. htmx requests are testable here
  as plain requests with the `HX-Request` header, but the DOM swap is not.

## Custom steps

Add steps to the suite after `Register` and before `Run`. A step that takes a
Gherkin data table names `messages.DataTable`; gobdd appends the table after the
regexp groups when the step has one:

```go
// After Register, before Run. client is the one the factory returns.
suite.AddStep(`I seed notes:`, func(t bdd.StepTest, ctx bdd.Context, table messages.DataTable) {
	for _, row := range table.Rows {
		if len(row.Cells) != 2 {
			t.Fatalf("seed row %v: want 2 cells, got %d", row.Cells, len(row.Cells))
		}

		client.PostForm("/notes", url.Values{
			"title": {row.Cells[0].Value},
			"body":  {row.Cells[1].Value},
		})
	}
})
```

`messages` is `github.com/cucumber/messages/go/v28`. It is a direct dependency
of hex (through gobdd), but a consumer naming the type in its own test adds it
to its own `go.mod` (`go get github.com/cucumber/messages/go/v28`). gobdd hands
over the table rows verbatim: a first row like `| title | First note |` is data,
not a header.

The custom step uses the same `client` the factory returns, so the built-in
`Then the response status should be 201` reads the last response. A custom step
that creates its own client instead leaves the built-in assertions looking at
the previous response.

## Feature fixtures

Features are ordinary `.feature` files. The package's own fixtures live under
`webtest/bdd/testdata/features/` — embedded with `//go:embed` and handed to
`bdd.NewSuiteFS`, matching the repository fixture convention in [[BDD suites]].
A consumer acceptance suite does not need `testdata/`: the default layout is a
test-owned `tests/acceptance/features/` tree embedded only in `_test.go` (or a
top-level `features/` tree loaded with `os.DirFS`), as
[[Acceptance testing with Lua]] shows.

The package's fixtures are `homepage.feature` (one scenario against a demo
page, shown below), plus `forms.feature` (form data tables and request bodies)
and `routes.feature` (headers, response metadata, delete, and DOM steps):

```gherkin
Feature: homepage

  Scenario: welcomes the user
    When I visit "/"
    Then the response status should be 200
    And I should see "Welcome, Alice"
    And "h1" should have text "Welcome"
    And there should be 3 elements matching ".user-card"
    And ".user-card" should have class "active"
    And "button" should have attribute "data-testid" = "add-user"
    And ".missing" should not exist
```

## Example

The feature uses the built-in steps only. `features/dashboard.feature` (an
example feature; in a consumer suite keep it under
`tests/acceptance/features/`):

```gherkin
Feature: dashboard

  Scenario: shows the user list
    When I visit "/dashboard"
    Then the response status should be 200
    And I should see "Dashboard"
    And "h1" should have text "Dashboard"
    And there should be 3 elements matching ".user-card"
    And ".user-card" should have class "active"
    And "a[data-testid=add-user]" should have attribute "href" = "/users/new"
    And ".missing" should not exist

  Scenario: rejects bad credentials
    When I post form to "/login":
      | email    | ada@example.com |
      | password | wrong           |
    Then the response status should be 401
    And I should see "bad credentials"
```

`acceptance_test.go`, with the app's providers and a signed-in session seeded by
a before-scenario hook:

```go
package acceptance_test

import (
	"embed"
	"net/url"
	"testing"

	"github.com/jordanbrauer/hex/bdd"
	"github.com/jordanbrauer/hex/hextest"
	"github.com/jordanbrauer/hex/webtest"
	webtestbdd "github.com/jordanbrauer/hex/webtest/bdd"

	"example.com/yourapp/app"
)

//go:embed features/*.feature
var features embed.FS

func TestAcceptance(t *testing.T) {
	kernel := hextest.NewApp(t, app.Providers()...)

	// Build the client once and hand the same instance to Register: the
	// built-in assertion steps share one cookie jar and one last response.
	client := webtest.New(t, kernel)

	suite := bdd.NewSuiteFS(t, features, "features/*.feature",
		bdd.WithBeforeScenario(func(ctx bdd.Context) {
			client.PostForm("/login", url.Values{
				"email":    {"ada@example.com"},
				"password": {"hunter2"},
			})
		}),
	)

	webtestbdd.Register(suite, func() *webtest.Client { return client })

	suite.Run()
}
```

`app.Providers()` is the helper described in [[App in tests]]; the same wiring
works with any provider list that binds a `*web.Server` under `"http"`.

## Failure modes

| Situation | Result |
|---|---|
| A feature uses a step that is not registered | `t.Fatalf("cannot find step definition for step: …")`; later steps in the scenario do not run. |
| A DOM assertion fails | `webtest` reports through the client's own `testing.TB` — normally the outer test — so the outer test fails while the scenario and step subtests still print PASS. Read the failing line, not the subtest verdict. |
| An assertion step fails, including `I should not see` | `webtest` reports through the client's `testing.TB` with the last request, status, and a bounded body dump; the outer test fails while the step subtest can still print PASS. |
| A custom step builds a second client | The built-in assertion steps still read the factory client's last response, not the custom step's. Share one client. |
| A header or cookie leaks between scenarios | Expected: one client per suite. Split the suite or reset the app. |
| `I should be redirected to` | Cannot pass on a followed redirect; assert the destination page. |
| The app is not bootstrapped | `webtest.New` fails with `container: binding "http" not found`. |

## Threading and ownership

- One `Client` per suite. It is not goroutine-safe, and the suite runs its
  scenarios sequentially, so serial use is the contract.
- `Register` owns no resources beyond the suite's step definitions; the app and
  client are yours. Shut the app down where you booted it
  ([[App in tests|hextest.NewApp]] does that via `t.Cleanup`).
- The custom-step closure captures the client. Keep it in the test function, not
  in a package-level variable, so a second suite cannot share it by accident.

## References

- GoDoc: [`hex/webtest/bdd`](https://pkg.go.dev/github.com/jordanbrauer/hex/webtest/bdd),
  [`cucumber/messages`](https://pkg.go.dev/github.com/cucumber/messages/go/v28)
- Tests: `webtest/bdd/bdd_test.go`, fixtures in
  `webtest/bdd/testdata/features/`
- Related: [[Acceptance testing with Lua]], [[Web testing]],
  [[Browser testing]], [[BDD suites]], [[App in tests]], [[HTTP server]],
  [[Testing a hex app]]
