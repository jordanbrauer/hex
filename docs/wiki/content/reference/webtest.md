---
title: Web testing
summary: "Drive a booted hex app over real HTTP: the Client, request helpers, cookies and headers, status/body/DOM assertions, failure output, and the JavaScript boundary."
aliases: [webtest, hex/webtest, http testing, dom assertions, acceptance tests, end-to-end tests, e2e, test client, response assertions]
tags: [reference, testing]
verified_until: 2027-06-08
infobox:
  package: "`hex/webtest`"
  related: "[[Web acceptance steps]], [[App in tests]], [[BDD suites]], [[HTTP server]]"
---

# Web testing

`hex/webtest` is a supertest-flavoured HTTP client with a
react-testing-library-flavoured DOM assertion surface. `New` wraps the app's
`*web.Server` `Echo()` handler in an `httptest.Server`, so every request travels
the real middleware stack — routing, request IDs, logging, and recover, plus
CORS or compression when the server is configured for them — and the response
body is parsed with
[goquery](https://github.com/PuerkitoBio/goquery) so a DOM assertion needs no
second round trip.

It is fast enough for a tight feedback loop and realistic enough that cookies,
redirects, and error handling behave as they do in production. What it does not
do is execute JavaScript: see the JavaScript boundary section below before
writing a test that depends on Alpine or htmx running in a browser.

The vocabulary: a **Client** is one stateful HTTP client bound to one app; a
**request** is one verb plus path; a **response** is the last result the client
holds; a **Selection** is a set of elements matched from that response's HTML.

## When to use it

- An acceptance test drives a route end to end: status, headers, cookies,
  redirect effects, and the rendered HTML.
- A template or view change needs an assertion on the markup a handler emits.
- A smoke test should hit every route of a booted app in-process.

Do not use it for a handler's internal branches — `httptest.NewRecorder` around
`Echo().ServeHTTP` is lighter and needs no app. Do not use it to test
client-side JavaScript; no browser driver ships with hex. Do not use it as a
load generator; it is one request at a time.

## The mental model

```text
hex.App (bootstrapped, binds *web.Server under "http")
  └── webtest.New(t, app)
       ├── httptest.NewServer(srv.Echo())    real listener, real middleware
       ├── http.Client + cookie jar           cookies persist between requests
       └── state                              last response, body, goquery doc
```

Every request replaces the client's last response and resets the parsed
document. Assertions read that state, so `Get` … `StatusIs` … `Find` is one
sequence against one response. The next request makes every `Selection` taken
from the previous one stale.

## Getting a client

`webtest.New(t testing.TB, app *hex.App) *Client` resolves `*web.Server` from
the app's Container under the binding name `"http"`, starts an `httptest.Server`
around `Echo()`, creates a cookie jar, and registers `t.Cleanup(ts.Close)`.

The app must be bootstrapped before `New`: `hex.App.Register` only queues
providers, and the `"http"` binding is created when `Bootstrap` runs each
provider's `Register`. Boot with [[App in tests|hextest.NewApp]] or by hand, as
shown in the example below. A register-only app fails with
`webtest: resolve *web.Server: container: binding "http" not found`.

The provider that owns the routes is part of the app, not the client. A test
client sees exactly the routes the app registered.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `New` | `func New(t testing.TB, app *hex.App) *Client` | Boots an `httptest.Server` around the app's Echo instance. |
| `Client.URL` | `func (c *Client) URL() string` | Base URL of the test server, for building absolute URLs. |
| `Client.Header` | `func (c *Client) Header(name, value string) *Client` | Adds a default header to every later request. |
| `Client.Get` | `func (c *Client) Get(path string) *Client` | `GET path`. |
| `Client.Post` | `func (c *Client) Post(path string, body io.Reader, contentType string) *Client` | Raw body; `""` omits `Content-Type`. |
| `Client.PostForm` | `func (c *Client) PostForm(path string, form url.Values) *Client` | `application/x-www-form-urlencoded`. |
| `Client.PostJSON` | `func (c *Client) PostJSON(path string, body any) *Client` | JSON-encodes `body`; `application/json`. |
| `Client.Put` | `func (c *Client) Put(path string, body io.Reader, contentType string) *Client` | Raw body; `""` omits `Content-Type`. |
| `Client.Delete` | `func (c *Client) Delete(path string) *Client` | `DELETE path`. |
| `Client.Status` | `func (c *Client) Status() int` | Last status code; fails the test if no request was sent. |
| `Client.StatusIs` | `func (c *Client) StatusIs(code int) *Client` | Asserts the last status. |
| `Client.Body` | `func (c *Client) Body() string` | Last response body as a string. |
| `Client.BodyContains` | `func (c *Client) BodyContains(sub string) *Client` | Asserts a raw substring. |
| `Client.See` | `func (c *Client) See(text string) *Client` | Alias of `BodyContains`. |
| `Client.HeaderIs` | `func (c *Client) HeaderIs(name, value string) *Client` | Asserts a response header. |
| `Client.LocationIs` | `func (c *Client) LocationIs(path string) *Client` | Asserts `Location`; see the redirects section below. |
| `Client.Doc` | `func (c *Client) Doc() *goquery.Document` | Parsed HTML; escape hatch to the goquery API. |
| `Client.Find` | `func (c *Client) Find(selector string) *Selection` | Starts a CSS-selector assertion chain. |

Every request method returns the client, so requests and assertions chain:
`client.Get("/").StatusIs(200).See("Hello")`.

## Requests

Bodies are `io.Reader` values — `strings.NewReader`, `bytes.NewReader`, or a
file. `PostForm` sorts and encodes `url.Values`; `PostJSON` marshals with
`encoding/json` and fails the test if the value cannot be marshalled.

`Post` and `Put` send no `Content-Type` header when `contentType` is empty. The
`Put` docstring says an empty value is sent as `text/plain`, but the
implementation omits the header — pass `"text/plain"` explicitly when the
handler reads it.

There is no `Patch` helper, and the method-name plumbing is unexported, so a
`PATCH` handler cannot be driven by this client. Test it with
`httptest.NewRecorder` or a plain `http.Client` instead.

Paths are relative to the test server root; `URL()` returns that root when a test
needs an absolute URL. Query strings belong in the path: `/search?q=hex`.

## Headers and cookies

`Header(name, value)` stores a default header applied to every later request.
It uses `http.Header.Add`, so calling it twice with the same name sends both
values, and a handler's `Header.Get` returns the first one. A header cannot be
replaced or removed once set — create a new `Client` when a test needs a
different value.

The cookie jar follows `Set-Cookie` automatically and scopes with the public
suffix list, so a session established by one request is sent by the next. There
is no accessor for the jar. To seed a cookie, send the header yourself —
`client.Header("Cookie", "session=abc")` — and the jar's cookies are added
alongside it. To inspect a response cookie, assert the `Set-Cookie` header with
`HeaderIs`, which compares the first such header exactly; there is no other
response-cookie API.

> [!NOTE]
> `Header` persists for the rest of the client's life. Under
> [[Web acceptance steps]] that means a header set in one scenario is still set
> in the next.

## Assertions

These assertions all report through the `testing.TB` passed to `New`:

| Call | Passes when |
|---|---|
| `StatusIs(code)` | The last response has that status. |
| `BodyContains(sub)` / `See(text)` | The raw body contains the substring. |
| `HeaderIs(name, value)` | The response header equals the value exactly. |
| `LocationIs(path)` | The `Location` header equals the path — only observable when the client did not follow the redirect (see the redirects section below). |

`Status`, `Body`, and `Doc` fail the test with
`webtest: no request has been sent yet` when called before the first request.

Assertions use `t.Errorf`, not `t.Fatalf`, so a chain keeps going: one response
can report several failures, and every assertion runs before the test ends.

## Selections

`Find` parses the last body as HTML lazily and returns a `Selection`, a thin
chainable wrapper over `*goquery.Selection`:

| Method | Passes when |
|---|---|
| `Exists()` | At least one element matched. |
| `DoesNotExist()` | No element matched. |
| `Count(n)` | Exactly `n` elements matched. |
| `HasText(sub)` | The matched elements' combined text contains `sub`. |
| `HasExactText(want)` | The trimmed combined text equals `want`. |
| `HasClass(name)` | The selection has the class. |
| `HasAttribute(name)` | The attribute exists, any value. |
| `HasAttributeValue(name, want)` | The attribute equals `want`. |
| `Attr(name) string` | Reads an attribute; no assertion. |
| `Text() string` | Reads combined text; no assertion. |
| `First() *Selection` | Narrows to the first match. |
| `Nth(n) *Selection` | Narrows to the 0-indexed match. |
| `Find(sel) *Selection` | Scopes a descendant selection. |
| `Underlying() *goquery.Selection` | Escape hatch to the full goquery API. |

Text matching is deliberately literal: `HasText` does not normalise whitespace
and `HasExactText` trims only the ends of the combined text. When several
elements match, both read the concatenation of all their text — call `First()` or
`Nth(i)` first when the assertion is about one element.

CSS selectors are cascadia's: `h1`, `.user-card`, `#main`, `[data-testid="x"]`,
`ul > li`, `a[href^="/"]`. A selector that matches nothing is not an error;
`Exists` and `Count` are the assertions that decide.

## Redirects

The underlying `http.Client` follows redirects — Go's default, up to ten — and
`hex/webtest` exposes no switch to stop it. The client's last response is
therefore the response after the redirect chain, and its `Location` header is
usually empty. Verified against a `302` handler: `Status()` is the target's
`200`, and `LocationIs("/target")` reports `header Location = ""`.

Test a redirect by its effect — the final page's status, body, and URL — or test
the handler with `httptest.NewRecorder` and assert `Location` on the recorder
directly. The [[Web acceptance steps]] step `I should be redirected to` has the
same limitation.

## Failure diagnostics

A failed assertion names the last request, the expectation, and what was
observed:

```text
GET /dashboard: "h1" text missing "Welcome"
actual text:
Dashboard
```

`BodyContains` prints the whole body (`GET /dashboard: body missing "nope"`,
then the body). `HasExactText` prints both values, and `Count` reports the
selector and the count it found (`".user-card" count = 3, want 2`). There is no
`Dump()` helper and no truncation: a failure on a large page prints the large
page. Keep assertions specific so the output stays readable.

The client records the last request as `METHOD /path` — the path you passed, not
the redirected URL — which is what the messages prefix.

## Example

A complete, runnable test file. The provider is the app's web provider in
miniature — it binds a `*web.Server` under `"http"` — and `hextest.NewApp`
boots it with the environment pinned to Test:

```go
package web_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/hextest"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/web"
	"github.com/jordanbrauer/hex/webtest"
)

// dashboardProvider is the app's web provider in miniature: bind a
// *web.Server under "http" with the routes the test drives.
type dashboardProvider struct{ provider.Base }

func (p *dashboardProvider) Register(app provider.Application) error {
	srv := web.New(web.Options{Address: ":0"})

	srv.Echo().GET("/dashboard", func(c *echo.Context) error {
		return c.HTML(http.StatusOK, `<h1>Dashboard</h1>
<ul>
  <li class="user-card active">Alice</li>
  <li class="user-card">Bob</li>
  <li class="user-card">Carol</li>
</ul>`)
	})

	srv.Echo().POST("/login", func(c *echo.Context) error {
		form, err := c.FormValues()
		if err != nil {
			return err
		}

		if form.Get("password") != "hunter2" {
			return c.HTML(http.StatusUnauthorized, `<p>bad credentials</p>`)
		}

		return c.HTML(http.StatusOK, `<p>signed in</p>`)
	})

	app.Singleton("http", func(*container.Container) (any, error) {
		return srv, nil
	})

	return nil
}

func TestDashboard(t *testing.T) {
	client := webtest.New(t, hextest.NewApp(t, &dashboardProvider{}))

	client.Get("/dashboard").
		StatusIs(http.StatusOK).
		See("Dashboard").
		Find("h1").HasText("Dashboard")

	client.Find(".user-card").Count(3)
	client.Find(".user-card").First().HasClass("active")
	client.Find(`[data-testid="add-user"]`).DoesNotExist()

	client.PostForm("/login", url.Values{
		"email":    {"ada@example.com"},
		"password": {"hunter2"},
	}).StatusIs(http.StatusOK).See("signed in")
}
```

In a real app the provider list comes from the app package, so the middle of the
test becomes one line:

```go
client := webtest.New(t, hextest.NewApp(t, app.Providers()...))
```

`examples/swapi/main_test.go` is the in-repo version of that shape: it boots the
full app, then drives every route through one client.

## The JavaScript boundary

The client asserts on HTML as delivered by the server. It does not run
JavaScript, so behaviour that only exists in a browser is out of reach: Alpine
state, htmx DOM swaps, a search palette, client-side routing. No browser driver
ships with hex.

htmx requests are ordinary HTTP requests with a header, so the server half is
testable:

```go
client.Header("HX-Request", "true").Get("/partial").StatusIs(http.StatusOK)
```

That covers the fragment route, not the DOM swap the browser would perform.
Keep the JavaScript's own tests in the frontend toolchain (Vitest is the
scaffolder's default) and use this client for the server contract.

## Current limits

These are the gaps a test writer hits today; none is a promise about future
work:

- No `Patch` request helper, and no way to send an arbitrary method.
- No way to stop following redirects (see the redirects section above).
- No accessor for the request/response cookie jar; seed with a header instead.
- No external base URL constructor; `New` always wraps an app in-process.
- No page-object helper — selectors are repeated across tests by hand.
- No bounded body dump: a body assertion failure prints the entire body.
- No waiting or retry helpers; a handler that needs async settling must be
  polled by the test.

## Failure modes

| Situation | Result |
|---|---|
| `New` on an app whose `"http"` binding is missing | `t.Fatalf("webtest: resolve *web.Server: …")`. Bootstrap the app first. |
| `Status`, `Body`, or `Doc` before any request | `t.Fatal("webtest: no request has been sent yet")`. |
| The server cannot be reached | `t.Fatalf` on the request, naming the method and path. |
| The body is not HTML | `Doc` parses it leniently; `Find` matches nothing. Use `BodyContains`/`See` for JSON. |
| A redirect handler | Followed; the last response is the target's, so `StatusIs(302)` and `LocationIs` fail. |
| A header set twice | Both values are sent; `Header.Get` sees the first. |
| A selector matches nothing | No error; `Exists`/`Count` fail, `HasText` fails on empty text. |
| `PostJSON` value cannot be marshalled | `t.Fatalf("webtest: PostJSON: encode body: …")`. |

## Threading and ownership

- A `Client` is not goroutine-safe. One client per test (or per scenario), never
  shared between parallel subtests.
- `New` owns the `httptest.Server` and closes it via `t.Cleanup`; it does not
  own the app. Whoever booted the app shuts it down — `hextest.NewApp` does.
- A `Selection` wraps the parsed document of the last response. The next request
  replaces the document, so a stored `Selection` is stale afterwards.
- The goquery `*goquery.Document` returned by `Doc()` is the same live value;
  treat it as read-only and do not hold it across requests.
- Requests are synchronous; a test that needs concurrency must use several
  clients and synchronisation of its own.

## References

- GoDoc: [`hex/webtest`](https://pkg.go.dev/github.com/jordanbrauer/hex/webtest),
  [`PuerkitoBio/goquery`](https://pkg.go.dev/github.com/PuerkitoBio/goquery)
- Tests: `webtest/webtest_test.go`, `examples/swapi/main_test.go`
- Related: [[Web acceptance steps]], [[App in tests]], [[BDD suites]],
  [[HTTP server]], [[Views]], [[Testing a hex app]]
