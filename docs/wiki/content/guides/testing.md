---
title: Testing a hex app
summary: "Test a hex app at every level: black-box unit tests, a booted kernel with hextest, HTTP and DOM acceptance with webtest, Gherkin features with bdd, side-effect fixtures/assertions, plus the database suite and the gates CI runs."
aliases: [testing guide, test a hex app, how to test a hex app, bdd guide, test conventions]
tags: [guides, testing]
owner: "@jordanbrauer"
verified_until: 2027-06-08
---

# Testing a hex app

A hex app is testable at five levels, and the levels share one property: they
drive the app through its public surface instead of reaching inside it.

| Level | Tool | What it proves |
|---|---|---|
| Unit | `go test` | One function or type behaves as its contract says. |
| Kernel | [[App in tests]] | The real providers register, boot, and bind what the app needs. |
| HTTP/DOM | [[Web testing]] | A route renders the status, cookies, and markup a browser would see. |
| Feature | [[BDD suites]] + [[Web acceptance steps]] | A product-readable scenario still passes after a refactor. |
| Browser | [[Browser testing]] (`hex/webtest/browser/chromedp`) | JavaScript behaviour — theme toggles, palettes, htmx swaps — works in a real Chrome-family browser, with clean skips when none is installed. |

For the complete acceptance suite — a test-owned features tree, global Lua/Teal
Gherkin steps, plain Lua page objects and actions, and one feature tree running
over HTTP or a browser — see [[Acceptance testing with Lua]]. This guide's
feature and browser sections cover the Go-only paths.

This guide builds one small notes app in a scratch module, then tests it at all
five levels, runs a database suite, and finishes with the commands and fixture
rules CI enforces. Every command and output below ran against this checkout,
except the compose recipes that need a Docker runtime (noted in the Postgres
section); the example imports hex through a `replace` directive, so nothing
depends on a published release.

## Before you start

- Go 1.26.12 or newer. The toolchain is the only hard requirement; the scratch
  app has no CLI and no frontend build.
- A checkout of this repository. The example's `replace` points at it; change
  the path to yours.
- No database server for the example. The Postgres section uses the repository's
  own tagged suite, and the skip path is shown so a local run stays green.

Create the module, the packages, and the fixture directory the example needs:

```bash
mkdir -p notes/domain/note notes/app/provider notes/app/testdata/features
cd notes
go mod init example.com/notes
go mod edit -replace github.com/jordanbrauer/hex=/Users/jorb/Code/github.com/jordanbrauer/hex
```

`go mod init` writes a `go.mod`; the `replace` makes that module resolve to your
checkout. `go mod tidy` fills the `require` block after the source files exist,
so run it before the first test that imports hex. The scratch app is an app, not
a framework package: it uses the same imports a scaffolded project uses and none
of hex's internal test helpers.

```text
notes/
├── go.mod
├── domain/note/
│   ├── note.go
│   └── note_test.go
└── app/
    ├── app.go
    ├── app_test.go
    ├── acceptance_test.go
    ├── provider/web.go
    └── testdata/features/notes.feature
```

## Follow the black-box rule

The repository's test convention is a rule about reach, not about file
placement. A test lives beside the package it tests but declares a different
package: `note_test`, not `note`. It imports the package by its module path and
can therefore call only exported identifiers.

```go
package note_test

import (
	"testing"

	"example.com/notes/domain/note"
)
```

The suffix is what makes the test black-box. Because the test cannot see
unexported state, it exercises the same surface a consumer does. That has three
consequences worth keeping:

- **Refactors stay cheap.** Renaming an unexported helper or changing a struct's
  fields does not touch the test. If a change breaks the test, the behaviour
  changed, not the implementation detail.
- **The test cannot lie about reachability.** A behaviour that only works
  through an unexported path is not usable by an app, so a test that needs that
  path is pointing at an API gap.
- **Test-only seams never appear.** Do not add an exported method, an unexported
  hook, or a mutable global just to make a test possible. Add an option or a
  constructor instead. `hextest` is a real package that boots the real kernel,
  not a seam into it.

`package main` is the one exception: it cannot be imported, so an entrypoint's
test stays in `package main`. The `main_test.go` in
[[Build your first web app]] is that case.

Fixtures follow the same discipline. Gherkin features, test-only SQL, TOML, CUE,
and templates are real files under `testdata/`, embedded with `//go:embed`:

```go
//go:embed testdata/features/*.feature
var features embed.FS
```

Go's build ignores a directory named `testdata` when it matches packages, and an
`embed` declaration in a `_test.go` file contributes only to the test binary.
The fixture is still a plain file a person can open, diff, and syntax-highlight.
Never inline a feature file or a migration as a Go string literal, and never
write into `testdata/` at run time: use `t.TempDir()` for anything mutable.

Consumer acceptance assets are the one test-owned tree that does not need
`testdata/`: keep `.feature` files, steps, pages, and actions under
`tests/acceptance/features/` embedded only in `_test.go` (or a top-level
`features/` tree loaded with `os.DirFS`), with no production-binary embedding.
[[Acceptance testing with Lua]] shows that layout and harness.

Test names state the guarantee: `TestNew_trimsAndValidates`, not `TestNew`.
Subtests use sentence case: `t.Run("rejects an empty title", ...)`.

## Write a unit test first

The domain is a note with a validation rule and an in-memory store. Nothing here
needs the kernel, a server, or a database, so it is a plain unit test.

`domain/note/note.go`:

```go
// Package note is the notes domain model: one note, its validation, and the
// in-memory store the example app serves.
package note

import (
	"errors"
	"strings"
	"sync"
)

// ErrEmptyTitle is returned when a note has no title after trimming.
var ErrEmptyTitle = errors.New("note: title is required")

// Note is one saved note.
type Note struct {
	Title string
	Body  string
}

// New validates and normalises a note.
func New(title, body string) (Note, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return Note{}, ErrEmptyTitle
	}

	return Note{Title: title, Body: strings.TrimSpace(body)}, nil
}

// Store is an in-memory set of notes. It is safe for concurrent use.
type Store struct {
	mu    sync.Mutex
	notes []Note
}

// NewStore returns a store holding notes.
func NewStore(notes ...Note) *Store {
	return &Store{notes: append([]Note(nil), notes...)}
}

// Add appends a note.
func (s *Store) Add(n Note) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.notes = append(s.notes, n)
}

// List returns a copy of the stored notes.
func (s *Store) List() []Note {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]Note(nil), s.notes...)
}

// Reset empties the store.
func (s *Store) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.notes = nil
}
```

`domain/note/note_test.go` asserts the two behaviours a caller depends on:
surrounding space is trimmed, and a blank title is rejected with a sentinel
error.

```go
package note_test

import (
	"errors"
	"testing"

	"example.com/notes/domain/note"
)

func TestNew_trimsAndValidates(t *testing.T) {
	t.Run("trims surrounding space", func(t *testing.T) {
		got, err := note.New("  Ship the guide  ", " body ")
		if err != nil {
			t.Fatalf("New: %v", err)
		}

		if got.Title != "Ship the guide" {
			t.Errorf("Title = %q, want %q", got.Title, "Ship the guide")
		}

		if got.Body != "body" {
			t.Errorf("Body = %q, want %q", got.Body, "body")
		}
	})

	t.Run("rejects an empty title", func(t *testing.T) {
		_, err := note.New("   ", "body")
		if !errors.Is(err, note.ErrEmptyTitle) {
			t.Fatalf("New error = %v, want ErrEmptyTitle", err)
		}
	})
}
```

Run it with the package path; `-v` shows the subtests:

```bash
go test -v ./domain/note
```

```text
=== RUN   TestNew_trimsAndValidates
=== RUN   TestNew_trimsAndValidates/trims_surrounding_space
=== RUN   TestNew_trimsAndValidates/rejects_an_empty_title
--- PASS: TestNew_trimsAndValidates (0.00s)
    --- PASS: TestNew_trimsAndValidates/trims_surrounding_space (0.00s)
    --- PASS: TestNew_trimsAndValidates/rejects_an_empty_title (0.00s)
PASS
ok  	example.com/notes/domain/note	0.071s
```

Check the second subtest against `errors.Is`, not a string match: it proves the
exported sentinel is the error a caller can test, which is the contract.

## Boot the app kernel with hextest

An app's wiring is a behaviour too, and hand-assembling a kernel in every test
lets the test drift from `main`. `hextest.NewApp` performs the same four steps a
`main` does — environment pinned to Test, providers registered, `Bootstrap` run,
`Shutdown` scheduled in `t.Cleanup` — and fails the test at the step that broke.

The app package exposes its provider list:

```go
// Package app wires the notes service: the providers main boots are the same
// ones a test boots.
package app

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex"
	hexprovider "github.com/jordanbrauer/hex/provider"

	"example.com/notes/app/provider"
	"example.com/notes/domain/note"
)

// Providers returns the providers Boot registers, so main and tests share one
// list instead of drifting apart.
func Providers() []hexprovider.Service {
	store := note.NewStore(
		note.Note{Title: "Write the guide", Body: "Draft the testing walkthrough."},
		note.Note{Title: "Ship it", Body: "Cut the release."},
	)

	return []hexprovider.Service{provider.NewWeb(store)}
}

// Boot registers every provider on kernel.
func Boot(kernel *hex.App) error {
	return kernel.Register(Providers()...)
}

// Bootstrap registers providers, then runs the kernel lifecycle.
func Bootstrap(ctx context.Context, kernel *hex.App) error {
	if err := Boot(kernel); err != nil {
		return fmt.Errorf("register providers: %w", err)
	}

	if err := kernel.Bootstrap(ctx); err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}

	return nil
}
```

The import alias is forced: the app's own `app/provider` subpackage and
`hex/provider` are both named `provider`. Only the framework's `Service` type
needs the alias; the app's constructors keep the plain name.

A real scaffold lists more providers in `Boot`, but the shape is identical:
`Providers()` returns the same slice `Boot` registers, and the test passes that
slice to `hextest.NewApp`. `hex init` does not generate the helper; add it when
the first test needs it. The reference page [[App in tests]] covers the helper
and the lifecycle in full.

The app's provider binds the server and the store, and owns the routes the test
drives. It deliberately does not start a listener: `webtest` wraps the Echo
handler in an in-process `httptest.Server`.

`app/provider/web.go`:

```go
// Package provider holds the notes service providers.
package provider

import (
	"html"
	"net/http"
	"net/url"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/web"

	"example.com/notes/domain/note"
)

// Web binds a *web.Server under "http" and the note store under "notes".
// It does not start a listener: webtest wraps Echo() in an in-process
// httptest.Server, so a test needs no port.
type Web struct {
	provider.Base

	store *note.Store
}

// NewWeb returns a provider serving store.
func NewWeb(store *note.Store) *Web {
	return &Web{store: store}
}

// Register wires the routes and both container bindings.
func (p *Web) Register(app provider.Application) error {
	// The request logger is noise in test output, and its timings would
	// differ on every run. webtest reports the request it made on failure.
	srv := web.New(web.Options{Address: ":0", DisableLogger: true})

	e := srv.Echo()
	e.GET("/notes", p.list)
	e.POST("/notes", p.create)
	e.GET("/notes/fragment", p.fragment)
	e.GET("/old-notes", func(c *echo.Context) error {
		return c.Redirect(http.StatusFound, "/notes")
	})

	app.Singleton("http", func(*container.Container) (any, error) {
		return srv, nil
	})

	app.Singleton("notes", func(*container.Container) (any, error) {
		return p.store, nil
	})

	return nil
}

func (p *Web) list(c *echo.Context) error {
	page := "<h1>Notes</h1>" + lastNote(c) + "<ul>" + cards(p.store.List()) + "</ul>"

	return c.HTML(http.StatusOK, page)
}

func (p *Web) create(c *echo.Context) error {
	form, err := c.FormValues()
	if err != nil {
		return err
	}

	n, err := note.New(form.Get("title"), form.Get("body"))
	if err != nil {
		return c.HTML(http.StatusUnprocessableEntity,
			`<p class="error">`+html.EscapeString(err.Error())+`</p>`)
	}

	p.store.Add(n)

	c.SetCookie(&http.Cookie{
		Name:  "last_note",
		Value: url.QueryEscape(n.Title),
		Path:  "/",
	})

	return c.HTML(http.StatusCreated,
		`<p class="flash">Saved `+html.EscapeString(n.Title)+`</p>`)
}

func (p *Web) fragment(c *echo.Context) error {
	return c.HTML(http.StatusOK, cards(p.store.List()))
}

func cards(notes []note.Note) string {
	var list strings.Builder

	for _, n := range notes {
		list.WriteString(`<li class="note-card">` + html.EscapeString(n.Title) + `</li>`)
	}

	return list.String()
}

// lastNote renders the cookie the form handler set, when the request has one.
func lastNote(c *echo.Context) string {
	cookie, err := c.Cookie("last_note")
	if err != nil {
		return ""
	}

	title, err := url.QueryUnescape(cookie.Value)
	if err != nil {
		return ""
	}

	return `<p class="last">Last: ` + html.EscapeString(title) + `</p>`
}
```

The store is bound under `"notes"` as well as the server under `"http"` so a test
can arrange state without a second wiring path. A scaffold does the same through
its providers: the `"db"` binding, the `"http"` binding, and so on.

The kernel test is one boot and one client:

```go
client := webtest.New(t, hextest.NewApp(t, app.Providers()...))
```

The full `app/app_test.go` below wraps that in a helper so each subtest gets a
fresh app.

`NewApp` is a real lifecycle, not a mock: a provider whose `Register` or `Boot`
fails stops the test at that point, and a provider that needs cleanup gets its
`Shutdown` call. Keep booting tests serial. The config default is process-wide,
and `t.Parallel()` around two boots makes the last one win.

## Drive HTTP and DOM with webtest

`webtest.New` resolves `*web.Server` from the app's container under `"http"`,
starts an `httptest.Server` around `Echo()`, and gives the client a cookie jar.
Requests therefore travel the real middleware stack, and a response can be
asserted either as a raw body or as parsed HTML.

`app/app_test.go` drives the four routes. Each subtest boots a fresh app, so no
subtest inherits the previous one's store, cookies, or client:

```go
package app_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/jordanbrauer/hex/hextest"
	"github.com/jordanbrauer/hex/webtest"

	"example.com/notes/app"
)

func newClient(t *testing.T) *webtest.Client {
	t.Helper()

	return webtest.New(t, hextest.NewApp(t, app.Providers()...))
}

func TestApp_servesTheNotesPages(t *testing.T) {
	t.Run("lists every note", func(t *testing.T) {
		client := newClient(t)

		client.Get("/notes").
			StatusIs(http.StatusOK).
			See("Notes").
			Find("h1").HasText("Notes")

		client.Find(".note-card").Count(2)
	})

	t.Run("saves a form and keeps the cookie", func(t *testing.T) {
		client := newClient(t)

		client.PostForm("/notes", url.Values{
			"title": {"Test the app"},
			"body":  {"Follow the guide."},
		}).
			StatusIs(http.StatusCreated).
			Find(".flash").HasText("Saved Test the app")

		// The POST response is only the flash; fetch the list to see it.
		client.Get("/notes").Find(".note-card").Count(3)

		// The cookie jar carried last_note into this next request.
		client.Find(".last").HasText("Test the app")
	})

	t.Run("follows a redirect", func(t *testing.T) {
		client := newClient(t)

		// The handler answers 302; the client follows it to /notes.
		client.Get("/old-notes").StatusIs(http.StatusOK).See("Notes")
	})

	t.Run("serves an htmx fragment", func(t *testing.T) {
		client := newClient(t)

		client.Header("HX-Request", "true").
			Get("/notes/fragment").
			StatusIs(http.StatusOK).
			Find("li.note-card").Count(2)
	})
}
```

The request and assertion methods chain, but each request replaces the client's
last response and its parsed document. `Find` reads whichever response is
current, which is why the form test fetches `/notes` again before counting
cards.

What the subtests prove, one surface at a time:

- **Status, body, markup.** `StatusIs`, `See`, and `Find(...).HasText` cover the
  response contract. `Count`, `Exists`, `HasClass`, and `HasAttributeValue`
  cover the markup a browser acts on.
- **Forms.** `PostForm` sends `application/x-www-form-urlencoded`. `Post`,
  `PostJSON`, `Put`, `Patch`, `Delete`, and `Get` cover the other verbs.
- **Cookies.** The jar follows `Set-Cookie` automatically, so the second request
  in the form subtest sends `last_note` without the test doing anything. To seed
  a cookie, send the header yourself with
  `client.Header("Cookie", "session=abc")`.
- **Redirects.** Go's client follows up to ten redirects, and `webtest` exposes
  no switch to stop it. The last response is the destination's, so
  `LocationIs("/notes")` cannot pass on a followed redirect. Assert the
  destination page, or test the handler with `httptest.NewRecorder` when the
  `Location` header itself is the contract.
- **The JavaScript boundary.** The client asserts on the HTML the server sends;
  it does not run Alpine, htmx, or any browser code. An htmx request is still
  just an HTTP request with a header, which is what the fragment subtest drives.
  Keep the DOM swap and component state in the frontend's own tests (the
  scaffold's Vitest setup), not here.

Resolve the app's imports once, then run the package:

```bash
go mod tidy
go test -v -run TestApp ./app
```

```text
=== RUN   TestApp_servesTheNotesPages
=== RUN   TestApp_servesTheNotesPages/lists_every_note
=== RUN   TestApp_servesTheNotesPages/saves_a_form_and_keeps_the_cookie
=== RUN   TestApp_servesTheNotesPages/follows_a_redirect
=== RUN   TestApp_servesTheNotesPages/serves_an_htmx_fragment
--- PASS: TestApp_servesTheNotesPages (0.00s)
    --- PASS: TestApp_servesTheNotesPages/lists_every_note (0.00s)
    --- PASS: TestApp_servesTheNotesPages/saves_a_form_and_keeps_the_cookie (0.00s)
    --- PASS: TestApp_servesTheNotesPages/follows_a_redirect (0.00s)
    --- PASS: TestApp_servesTheNotesPages/serves_an_htmx_fragment (0.00s)
PASS
ok  	example.com/notes/app	0.222s
```

A failure names the request, the expectation, the response status, and a bound
truncated body dump. Break the count on purpose and the output starts:

```text
--- FAIL: TestApp_servesTheNotesPages (0.00s)
    --- FAIL: TestApp_servesTheNotesPages/lists_every_note (0.00s)
        app_test.go:29: GET /notes: ".note-card" count = 2, want 3
            last response: GET /notes -> 200
            body:
            <h1>Notes</h1>...
```

The dump keeps the first 2048 bytes and appends a truncation marker on larger
pages; request and response headers are never included, so auth headers and
cookies do not leak. Assertions report with `t.Errorf`, so a chain keeps going
and one response can show every mismatch. [[Web testing]] is the full API:
headers, selections, failure diagnostics, and the current limits.

### Point at an already-running server

`webtest.NewURL(t, baseURL)` keeps the same cookie jar, headers, request
helpers, assertions, and diagnostics while targeting a server the test did not
boot — an `httptest.Server`, a local process, or a staging instance. The caller
closes the server:

```go
server := httptest.NewServer(handler)
t.Cleanup(server.Close)

client := webtest.NewURL(t, server.URL)
client.Header("X-Token", "abc").
	Get("/notes").
	StatusIs(http.StatusOK).
	Find("h1").HasText("Notes")
```

`New(t, app)` stays the default for an app in the same test binary; `NewURL`
normalises a trailing slash and joins relative paths, `/` paths, queries, and
absolute URLs predictably.

### Compose page objects and reusable actions

`webtest.Page` is a small page-object helper over the transport-agnostic
`webtest.Driver` seam: path, optional root selector, `Visit`, scoped `Find`,
`Fill`/`Submit`/`SubmitForm`, and `See`/`NotSee`. `*webtest.Client` implements
`Driver`; page objects are ordinary Go structs or functions, and components are
pages with a narrower root. It overlays the same page state on the running app
in the guide's notes example:

```go
type NotesPage struct {
	*webtest.Page
}

func NewNotesPage(client *webtest.Client) *NotesPage {
	return &NotesPage{Page: webtest.NewPage(client, "/notes", "")}
}

func (p *NotesPage) CreateNote(title, body string) *NotesPage {
	p.Visit().Fill("title", title).Fill("body", body).Submit()

	return p
}

func (p *NotesPage) Cards() *webtest.Page {
	return p.Component(".note-card")
}

func TestNotesPage(t *testing.T) {
	client := webtest.New(t, hextest.NewApp(t, app.Providers()...))
	page := NewNotesPage(client)

	page.CreateNote("From a page object", "Reusable action").
		Find(".flash").HasText("Saved")

	page.Visit()
	page.Cards().Find("").First().HasText("Write the guide")
}
```

`Fill` keys values by each input's `name` attribute. `Submit()` posts the filled
values to the driver's last request path (the page path after `Visit()`);
`SubmitForm(selector)` resolves the form's `action` and `method`, collects its
default fields (hidden inputs, selected options, textareas, checked checkboxes),
and overlays the filled values. No goquery type crosses the `Driver`/`Element`
seam, so a browser driver satisfies the same page contract;
`Client.Find`, `Client.Doc`, and `Selection.Underlying()` remain the HTTP-only
goquery escape hatch. [[Web testing]] documents the full page and driver API.

### Drive page objects from Lua

Lua and Teal acceptance suites can reuse the same page vocabulary through
`hex/webtest/lua`. Bind the module to a `webtest.Client` and pass it to
`bdd/lua`'s `WithModules`; `features/pages/*.lua` and `features/actions/*.lua`
load from the same test-owned `fs.FS` as the features and steps:

```go
suites, err := bddlua.LoadFS(t, features,
	bddlua.WithModules(webtestlua.New(webtestlua.Bindings{Driver: client})),
)
```

A page module calls `webtest.page(path, root?)`, adds custom methods to the
plain table, and composes shared action modules; steps store the page in the
per-scenario `state` table. Browser-only actions are capability-gated and
return a clear error on HTTP. The same features, steps, pages, and actions run
over the browser tier by installing `hex/webtest/browser/lua` with a
`browser.Driver` instead of the HTTP module; [[Lua page objects]] documents
the driver selection, capability matrix, and cleanup, and
[[Acceptance testing with Lua]] has the full test-owned layout and one-time
harness.

## Write a Gherkin feature with bdd

A unit test names a function; a feature names a behaviour a product person
recognises. `hex/bdd` runs Gherkin files through gobdd, and `hex/webtest/bdd`
registers a browser-shaped vocabulary over a `webtest.Client`: visit a path,
assert the status, assert text and elements.

This Go-only example keeps the feature under `testdata/` and embeds it, which
is fine for a package fixture. The default consumer acceptance layout is a
test-owned `tests/acceptance/features/` tree with no `testdata/` requirement,
shown in [[Acceptance testing with Lua]].

`app/testdata/features/notes.feature`:

```gherkin
Feature: notes

  Scenario: lists every note
    When I visit "/notes"
    Then the response status should be 200
    And I should see "Notes"
    And there should be 2 elements matching ".note-card"

  Scenario: saves a note through the form
    When I post form to "/notes":
      | title | Test the app |
      | body  | From a feature file |
    Then the response status should be 201
    And I should see "Saved Test the app"
    When I visit "/notes"
    Then there should be 3 elements matching ".note-card"
    And ".last" should have text "Test the app"
```

The suite is an ordinary `go test`. It boots one app, builds one client, and
registers the built-in step vocabulary — including `When I post form to …:` with
a data table:

`app/acceptance_test.go`:

```go
package app_test

import (
	"embed"
	"testing"

	"github.com/jordanbrauer/hex/bdd"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/hextest"
	"github.com/jordanbrauer/hex/webtest"
	webtestbdd "github.com/jordanbrauer/hex/webtest/bdd"

	"example.com/notes/app"
	"example.com/notes/domain/note"
)

//go:embed testdata/features/*.feature
var features embed.FS

func TestAcceptance(t *testing.T) {
	kernel := hextest.NewApp(t, app.Providers()...)

	store, err := container.Make[*note.Store](kernel, "notes")
	if err != nil {
		t.Fatalf("resolve notes store: %v", err)
	}

	client := webtest.New(t, kernel)

	suite := bdd.NewSuiteFS(t, features, "testdata/features/*.feature",
		bdd.WithBeforeScenario(func(bdd.Context) {
			// A fresh baseline per scenario: the shared client and the
			// suite's store would otherwise carry state across examples.
			store.Reset()
			store.Add(note.Note{Title: "Write the guide"})
			store.Add(note.Note{Title: "Ship it"})
		}),
	)

	webtestbdd.Register(suite, func() *webtest.Client { return client })

	suite.Run()
}
```

Two lifecycle details are load-bearing:

- **One client per suite, not per scenario.** `Register` builds the client lazily
  on the first step and reuses it for every scenario in that suite, so cookies
  and default headers travel between examples. The `WithBeforeScenario` hook
  resets the store to a known baseline; a header or cookie that must not leak
  needs its own suite.
- **A custom step must use the same client.** The built-in assertion steps read
  the client the factory returns. A custom step closes over `client` too, so
  `Then the response status should be 201` sees its response. A custom step
  that builds a second client leaves the assertions looking at the previous
  response.

Run the suite; gobdd mirrors the feature tree into subtests, so `-v` shows one
line per feature, scenario, and step:

```bash
go mod tidy
go test -v -run TestAcceptance ./app
```

```text
=== RUN   TestAcceptance
=== RUN   TestAcceptance/Feature_notes
=== RUN   TestAcceptance/Feature_notes/Scenario_lists_every_note
=== RUN   TestAcceptance/Feature_notes/Scenario_lists_every_note/When_I_visit_"/notes"
=== RUN   TestAcceptance/Feature_notes/Scenario_lists_every_note/Then_the_response_status_should_be_200
=== RUN   TestAcceptance/Feature_notes/Scenario_lists_every_note/And_I_should_see_"Notes"
=== RUN   TestAcceptance/Feature_notes/Scenario_lists_every_note/And_there_should_be_2_elements_matching_".note-card"
=== RUN   TestAcceptance/Feature_notes/Scenario_saves_a_note_through_the_form
=== RUN   TestAcceptance/Feature_notes/Scenario_saves_a_note_through_the_form/When_I_post_form_to_"/notes":
=== RUN   TestAcceptance/Feature_notes/Scenario_saves_a_note_through_the_form/Then_the_response_status_should_be_201
=== RUN   TestAcceptance/Feature_notes/Scenario_saves_a_note_through_the_form/And_I_should_see_"Saved_Test_the_app"
=== RUN   TestAcceptance/Feature_notes/Scenario_saves_a_note_through_the_form/When_I_visit_"/notes"
=== RUN   TestAcceptance/Feature_notes/Scenario_saves_a_note_through_the_form/Then_there_should_be_3_elements_matching_".note-card"
=== RUN   TestAcceptance/Feature_notes/Scenario_saves_a_note_through_the_form/And_".last"_should_have_text_"Test_the_app"
--- PASS: TestAcceptance (0.00s)
    --- PASS: TestAcceptance/Feature_notes (0.00s)
        --- PASS: TestAcceptance/Feature_notes/Scenario_lists_every_note (0.00s)
            --- PASS: TestAcceptance/Feature_notes/Scenario_lists_every_note/When_I_visit_"/notes" (0.00s)
            --- PASS: TestAcceptance/Feature_notes/Scenario_lists_every_note/Then_the_response_status_should_be_200 (0.00s)
            --- PASS: TestAcceptance/Feature_notes/Scenario_lists_every_note/And_I_should_see_"Notes" (0.00s)
            --- PASS: TestAcceptance/Feature_notes/Scenario_lists_every_note/And_there_should_be_2_elements_matching_".note-card" (0.00s)
        --- PASS: TestAcceptance/Feature_notes/Scenario_saves_a_note_through_the_form (0.00s)
            --- PASS: TestAcceptance/Feature_notes/Scenario_saves_a_note_through_the_form/When_I_post_form_to_"/notes": (0.00s)
            --- PASS: TestAcceptance/Feature_notes/Scenario_saves_a_note_through_the_form/Then_the_response_status_should_be_201 (0.00s)
            --- PASS: TestAcceptance/Feature_notes/Scenario_saves_a_note_through_the_form/And_I_should_see_"Saved_Test_the_app" (0.00s)
            --- PASS: TestAcceptance/Feature_notes/Scenario_saves_a_note_through_the_form/When_I_visit_"/notes" (0.00s)
            --- PASS: TestAcceptance/Feature_notes/Scenario_saves_a_note_through_the_form/Then_there_should_be_3_elements_matching_".note-card" (0.00s)
            --- PASS: TestAcceptance/Feature_notes/Scenario_saves_a_note_through_the_form/And_".last"_should_have_text_"Test_the_app" (0.00s)
PASS
ok  	example.com/notes/app	0.181s
```

A step with no definition fails the scenario where it appears:

```text
gobdd.go:566: cannot find step definition for step: When I click "Save"
```

The built-in vocabulary covers `Get`/`Delete` requests, `When I post form to
"<path>":` with a data table, and `POST`/`PUT`/`PATCH` JSON, text, or explicit
content-type bodies from Gherkin doc strings (`When I post JSON to "<path>":`,
`When I put text to …`, `When I send a PATCH to "<path>" with content type
"…" and body:`). It has no field-fill or form-submit step, no wait, screenshot,
or browser step; those live in `hex/webtest/bdd/browser` over a
`browser.Driver` ([[Browser testing]]). `I should be redirected to` is
registered but cannot pass on a followed redirect, for the same reason
`LocationIs` cannot. Write the step the suite needs; [[Web acceptance steps]]
lists every registered phrase and the custom-step recipe in full.

## Test JavaScript in a browser

The HTTP and Gherkin tiers above do not execute JavaScript. When a scenario
needs Alpine state, a htmx DOM swap, a search palette, or client-side routing,
use the opt-in browser tier: `hex/webtest/browser` defines the portable
contract and `hex/webtest/browser/chromedp` drives an installed Chrome,
Chromium, Edge, or Brave over CDP (ADR-0035, decision-16). No browser is
bundled or downloaded.

The practical rules:

- **Reuse the page object.** `webtest.NewPage` takes `webtest.Driver`;
  `browser.Driver` embeds that seam, so the same page object runs over either
  tier. Browser-only operations (`WaitFor`, click/fill, `Evaluate`, dialogs,
  screenshots, HTML) are capability-gated and return an error wrapping
  `browser.ErrUnsupportedCapability` when a driver cannot do them.
- **Skip when no browser is installed.** `chromedp.New` returns an error
  wrapping `chromedp.ErrBrowserUnavailable`; skip on that sentinel rather than
  treating it as a test failure. CI's `browser` job sets
  `HEX_REQUIRE_BROWSER=1` so missing Chrome fails loudly there.
- **Use `WaitFor`, not sleeps.** Browser interactions are asynchronous; wait
  for a selector or condition instead of `time.Sleep`.

A minimal real-browser test against an app-style handler:

```go
package app_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jordanbrauer/hex/webtest/browser/chromedp"
)

func TestCounter_runsJavaScript(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, `<!DOCTYPE html><html><body>
<button id="add" onclick="document.getElementById('count').textContent = String(Number(document.getElementById('count').textContent) + 1)">Add</button>
<p id="count">0</p>
</body></html>`)
	})

	ts := httptest.NewServer(mux)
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

	driver.Visit("/")
	driver.Status() // 200
	driver.Query("#count").HasText("0")

	if err := driver.Click("#add"); err != nil {
		t.Fatalf("click: %v", err)
	}

	driver.Query("#count").HasExactText("1")
}
```

For Gherkin, `hex/webtest/bdd/browser` registers the same portable step phrases
over `browser.Driver` plus browser-only steps (`I click`, `I wait for`,
`I fill`, `I submit the form`, `I evaluate script:`, dialogs, screenshot,
element HTML). A browser-only step whose capability the driver does not
advertise skips with the capability name in the message. The docs/wiki smoke
scenario (`docs/wiki/smoke_test.go`) exercises the theme toggle, search
palette, and one htmx search swap against the real documentation site; it skips
locally until `just frontend` builds the frontend assets and a browser is
available.

Run the browser checks locally:

```bash
just frontend
go test -race -count=1 ./webtest/browser/... ./webtest/bdd/browser ./docs/wiki
HEX_BROWSER_HEADED=1 go test -v ./docs/wiki -run TestBrowserSmoke_docsWiki
```

CI has a dedicated `browser` job on `ubuntu-latest` (which ships Chrome). It
verifies the browser binary, builds the docs/wiki frontend, runs the browser
adapter/BDD tests and the docs/wiki smoke scenario with
`HEX_REQUIRE_BROWSER=1`, retries the command **once** on failure (never a
loop), and uploads failure artifacts: a screenshot and bounded HTML dump from
`HEX_BROWSER_ARTIFACTS` plus both run logs. Local runs never retry. See
[[Browser testing]] for every option (`WithHeadless`, `WithExecutablePath`,
`WithRemoteURL`, `WithTimeout`, `WithDebug`), the capability table, and the
full failure-mode list.

The canonical fixture app's `examples/parity/browser_test.go` shows the same
skip/require pattern around a booted app: it logs in against the real server and
asserts the rendered home page, skipping when no Chrome-family browser is
available unless `HEX_REQUIRE_BROWSER=1` is set.

## Test the database

Database tests split into a fast SQLite tier and a tagged Postgres tier. Both
use a real database; neither mocks `database/sql`.

**SQLite is the unit-test database.** An app database test opens a file in
`t.TempDir()`, applies the app's embedded migrations, seeds what it needs, and
lets cleanup delete the file. `hextest.NewSQLiteDB` packages that sequence: it
opens a fresh temp-dir SQLite file with `MaxOpenConns: 1`, applies the raw SQL
migrations from an `fs.FS`, runs an optional `Seed` callback, and closes and
removes the file via `t.Cleanup` with no App, config, or production global
touched.

The `Seed` option takes `func(ctx context.Context, conn *sql.DB) error` and runs
after migrations on the same connection, so it can construct the app's
repository over `conn` and call its seeder.

The test asserts through the repository's public methods, so a schema change is
caught by the real migration rather than by a hand-built fixture.
[[Database and migrations]] walks through the full repository test; the
conventions are:

- app migrations are real `.sql` files under `database/migrations/`, embedded
  once in production code (`database/migrations.go`) and applied by the test;
  test-only SQL (catalog queries, a deliberately broken migration, extra
  fixtures) lives under `testdata/` and is embedded in the `_test.go` file;
- the DSN points at `t.TempDir()`, so no two tests share a file and nothing
  mutable is committed;
- seeding through `Seed` invokes the same app-owned `database/seeders` and
  `database/factories` code the `seed` command runs — there is no test-only
  fixture copy (decision-36);
- `:memory:` is fine for a driver-level test that keeps to one connection, but a
  file in `t.TempDir()` behaves like the app and avoids SQLite's in-memory
  pooling surprises.

Run the framework's own SQLite suite for driver-level coverage, from your hex
checkout. It opens `:memory:` connections and exercises the migrator; the
repository test in [[Database and migrations]] is the `t.TempDir()` file pattern
described above, and `hextest` runs the harness's own migrate/seed/cleanup tests
against `t.TempDir()` files.

```bash
go test -race ./db/sqlite
```

```text
ok  	github.com/jordanbrauer/hex/db/sqlite	1.274s
```

**Postgres lives behind a build tag.** The suite in `db/postgres` is the
reference implementation for an app that needs a real server:

- the file is `db/postgres/migrate_integration_test.go`, declares
  `//go:build integration`, and uses `package postgres_test`;
- `HEX_TEST_POSTGRES_DSN` gates every test, and an unset variable produces a
  clean `t.Skip`, so `go test ./...` needs no server;
- the role in the DSN needs `CREATE DATABASE`: each test creates a uniquely
  named database through a maintenance connection and drops it in `t.Cleanup`,
  which keeps the suite `t.Parallel`-safe with no shared schema state;
- every fixture, including the catalog queries, is a real `.sql` file under
  `db/postgres/testdata/`, embedded with `//go:embed`; no SQL lives in a Go
  string.

Run the skip path locally:

```bash
HEX_TEST_POSTGRES_DSN= go test -tags=integration -v -run TestMigrate_appliesAllUp ./db/postgres
```

```text
=== RUN   TestMigrate_appliesAllUp
=== PAUSE TestMigrate_appliesAllUp
=== CONT  TestMigrate_appliesAllUp
    migrate_integration_test.go:53: HEX_TEST_POSTGRES_DSN is not set; run `just postgres-up` then `just test-integration`
--- SKIP: TestMigrate_appliesAllUp (0.00s)
PASS
ok  	github.com/jordanbrauer/hex/db/postgres	0.109s
```

`compose.yaml` pins the fixture (`postgres:17-alpine`, healthcheck, host port
5433, so it does not collide with a developer's server on 5432), and the
justfile drives it. These recipes need a Docker-compatible runtime; this guide
verified the skip path above, and CI runs the same recipe against the same
pinned image.

```bash
just postgres-up        # start the pinned service
just test-integration   # HEX_TEST_POSTGRES_DSN defaulted to the fixture
just postgres-down      # stop and delete the volume
```

`just test-integration` honours an already-exported `HEX_TEST_POSTGRES_DSN` and
otherwise points at the compose fixture; it runs `go test -race
-tags=integration ./...`. CI's `qa` job also runs `go vet -tags=integration
./...`, which keeps tagged code compiling even on a run with no server, and the
ubuntu integration job runs the same recipe against the same pinned image. Copy both commands into an app's gate
when it adopts the pattern; [[Database]] has the migration API, and
[[Database and migrations]] has the worked repository test.

## Assert side effects with hextest

Action and service tests can assert emitted events, queued jobs, cache state,
and disk effects through the documented `hextest` helpers instead of hand-rolled
spies:

```go
import (
	"testing"

	"github.com/jordanbrauer/hex/hextest"
)

func TestCheckoutNotifiesAndRecords(t *testing.T) {
	events := hextest.NewEventRecorder(t, app.Events(), "order.paid")
	queue := hextest.NewRecordingQueue(t)
	cache := hextest.NewRecordingCache(t, nil)
	disk := hextest.NewDisk(t)

	// call the action/service with queue, cache, disk

	events.AssertEmitted("order.paid")
	queue.AssertPublished("jobs")
	cache.AssertPresent("order:ord-1")
	disk.AssertContents("receipts/ord-1.txt", []byte("paid"))
}
```

Each helper is isolated per call and safe for concurrent use; cleanup it owns
runs via `t.Cleanup` (event unsubscribe, queue close, temp-disk removal).
`NewEventRecorder` captures only the named events on the real bus;
`NewRecordingQueue` records publishes and options without delivering (use
`hex/queue/memory` for consumption tests); `NewRecordingCache` delegates to a
real cache and records every operation while state assertions inspect it without
adding operations; `NewDisk` embeds a `hex/disk/local` disk rooted in
`t.TempDir()`. See [[App in tests]] for the full API and failure messages.

## Test a driver with its contract suite

Every framework driver seam ships a shared conformance suite as an ordinary
package of test helpers. External driver authors import the suite and call
`Run` from a black-box test; the contract package imports only the interface
parent and `testing`, never a concrete driver.

| Seam | Contract package | Factory |
|---|---|---|
| `hex/cache` | `hex/cache/cachetest` | `func(t *testing.T) cache.Cache` |
| `hex/disk` | `hex/disk/disktest` | `func(t *testing.T) disk.Disk` |
| `hex/queue` | `hex/queue/queuetest` | `func(t *testing.T, maxRetries int) queue.Queue` |
| `hex/session` | `hex/session/sessiontest` | `func(t *testing.T) session.Store` |
| `hex/policy` | `hex/policy/policytest` | `func(t *testing.T, rows [][]string) policy.Adapter` |

The factory must return a fresh, isolated driver per call and register any
cleanup on the provided `t` — a temporary directory, a closed database, a
closed queue. The suite does not reach into driver internals, so a driver
validates the same contract the framework expects:

```go
package mydrv_test

import (
	"testing"

	"github.com/jordanbrauer/hex/cache"
	"github.com/jordanbrauer/hex/cache/cachetest"
)

func TestMyCache_satisfiesSharedContract(t *testing.T) {
	cachetest.Run(t, func(t *testing.T) cache.Cache {
		c := mycache.New()

		t.Cleanup(c.Close)

		return c
	})
}
```

Run it like any other test: `go test ./path/to/mydriver`. Queue factories get
the requested `maxRetries` and should use short poll/retry delays so the retry
contract completes quickly. Policy factories seed the supplied rule rows and
pass `policytest.Options{ReadOnly: true}` for adapters that refuse writes.
Session factories return a `session.Store`; SQLite-backed drivers should open an
isolated temp database and clean it up via `t.Cleanup`. The framework's own
drivers run these suites — `hex/cache/memory`, `hex/disk/local`,
`hex/queue/memory`, `hex/queue/sqlite`, `hex/session/file`, `hex/session/sql`,
and the `hex/policy` memory, file, embedded read-only, and SQL adapters — so
contract coverage cannot silently drift. See each seam's reference page for the
semantics the suite asserts.

## Run the gates

Run the same commands locally and in CI. From the module root:

```bash
gofmt -l .              # must print nothing
go vet ./...
go test ./...
go test -race ./...
```

```text
ok  	example.com/notes/app	0.149s
?   	example.com/notes/app/provider	[no test files]
ok  	example.com/notes/domain/note	0.074s
```

`go test -race ./...` is the gate that matters for a provider that starts a
goroutine or a store that is shared by handlers. `-count=1` defeats the test
cache when a run looks suspiciously fast, and `-run` filters at every subtest
level:

```bash
go test -race -count=1 ./...
go test -count=20 -run 'TestNew' ./domain/note
```

`-count=20` is a cheap flake detector: a test that races or depends on ordering
usually fails within twenty repeats.

Coverage needs one caveat with black-box tests. `go test -cover ./...` reports
the package a test file sits beside, so `app_test.go` covers `app` but not
`app/provider`. Aggregate the whole program instead:

```bash
go test -coverpkg=./... ./...
```

For the HTML report the hex repository itself uses:

```bash
go test -race -coverprofile=coverage.out ./...
go tool cover -html=coverage.out -o coverage.html
```

An app scaffold also gets a `justfile` with `fmt-check`, `vet`, `race`, and
(when `--lint` is on) `lint`; `just check` is the full gate. In this repository
`just check` is `lint vet race examples`; `lint` runs `fmt-check`, `lua-check`,
`man-check`, and `golangci-lint`, with the linter installed at the pinned
version by `just lint-tool`. If the linter is unavailable, say so rather than
claiming the gate passed; run `gofmt`, `go vet`, and `go test -race` directly.

Fixture hygiene is part of the gate:

- `testdata/` is for read-only fixtures. Anything a test writes belongs in
  `t.TempDir()`, which `go test` removes.
- An `//go:embed` in a non-test file ships the fixture in the binary. Put the
  embed in the `_test.go` file unless production code genuinely needs the file.
- Keep fixtures small and deterministic. A 100 MB database file or a fixture
  that captures a timestamp makes the suite slow and flaky; a read-only fixture
  like `swapi`'s checked-in database is the exception, not the default.
- A test that needs an external service skips cleanly when the variable that
  names it is unset. Do not make the default `go test ./...` reach the network.

## Avoid the common traps

- **The config default is process-wide.** `hex/config` installs its store as the
  package-level default, and the last app to boot wins. Boot app tests serially,
  and avoid `t.Parallel()` around `hextest.NewApp`; if a test needs parallelism,
  give each test its own app and keep package-level `config.Get` calls out of
  them.
- **`t.Setenv` and parallel tests do not mix.** An environment override is
  process-wide, and Go rejects `t.Setenv` in a parallel test. Set the variable
  on the test that needs it and keep that test serial.
- **Cleanup is LIFO.** `hextest.NewApp` schedules `Shutdown`; a resource
  registered after it is torn down before the app, and one registered before it
  outlives the app. Boot a resource after `hextest.NewApp` when it depends on
  the app, and never hand the app to a goroutine that outlives the test.
- **Close what you open.** A manual `hex.New` + `Bootstrap` without a
  `t.Cleanup(Shutdown)` leaks listeners and goroutines into later tests.
  `hextest` exists to make that hard to forget.
- **The last response is not always the page you mean.** A POST returns the
  POST's body; a redirect returns the destination's. Fetch the page you want to
  assert, as the form test does, or you will count cards on a flash fragment and
  see zero.
- **Cookies and headers persist on a client.** A `Header` call applies to every
  later request, a header sent twice is sent twice, and the cookie jar keeps
  accepting `Set-Cookie`. Use one client per test, and split a feature into
  suites when scenarios must not share a session.
- **The redirect API is one-way.** The client follows redirects and cannot be
  told to stop. `LocationIs` and `I should be redirected to` are only useful
  with a handler tested through `httptest.NewRecorder`, not through `webtest`.
- **HTTP and Gherkin tiers do not run JavaScript.** Alpine state, an htmx DOM
  swap, and client-side routing never run there. Test the server half with
  `HX-Request`, test the JavaScript in the frontend toolchain (Vitest in the
  scaffold), or opt into the real-browser tier ([[Browser testing]]). Remember
  browser tests skip when no Chrome-family browser is installed unless CI sets
  `HEX_REQUIRE_BROWSER=1`.
- **Do not wait with `time.Sleep`.** `webtest` has no polling or retry helpers,
  and a sleep is a flake with a delay. Make the handler synchronous where you
  can; for asynchronous work, inject a [[Clock|clock]] or expose completion through a
  channel the test can wait on with a context deadline.
- **No test-only seams.** An exported method or mutable global added for a test
  is a permanent public API with no user. If the public surface cannot reach a
  behaviour, add an option or a constructor to the package; the test should use
  the same door a consumer does.
- **The scaffold's web provider starts a listener.** Booting the full provider
  list in a test opens `server.address` (`:8080` by default) even though
  `webtest` uses its own random port. Stop the dev server before the test, or
  point the test configuration at `:0`; do not assume two runs can share the
  port.
- **The environment is Test, not a test TOML file.** `hextest` pins
  `env.Test`, and config's per-environment overlay is `.env.test` when the app's
  config provider loads an env file. Per-namespace TOML is not
  environment-selected; use a separate `Sources` entry or a `UserDir` when a test
  needs a different config layer. See [[App in tests]] and [[Configuration]].

## Where to go next

- [[Acceptance testing with Lua]] — the complete test-owned Gherkin suite:
  global Lua/Teal/Fennel steps, page objects, reusable actions, and shared
  features across the HTTP and browser tiers.
- [[App in tests]] — `hextest.NewApp`, `hextest.NewSQLiteDB`, the event/queue/
  cache/disk recording helpers, the `Providers()` helper, isolation, and failure
  modes.
- [[Web testing]] — the full `webtest` client, selections, cookies, redirects,
  and diagnostics.
- [[Browser testing]] — the real-browser tier, chromedp options, capabilities,
  browser BDD steps, and CI flake/screenshot policy.
- [[BDD suites]] — gobdd's expressions, hooks, tags, outlines, and parallel
  behaviour.
- [[Web acceptance steps]] — every registered phrase, the missing ones, and the
  custom-step recipe.
- [[Database]] and [[Database and migrations]] — the migration API, the
  repository test, and the Postgres fixture line by line.
- [[Configuration]] and [[Environments]] — `.env.test`, layered config, and the
  process-wide default the traps section warns about.
- [[Build your first web app]] and [[Install and scaffold your first project]] —
  the scaffold this example mirrors, including its `main_test.go`.
- [[Deploy, observe and secure a hex app]] — production config and secrets,
  health and shutdown, telemetry, and security boundaries.
- `examples/parity/` — canonical typical-app fixture: `app_test.go`,
  `http_test.go`, `cli_test.go`, `lua_test.go`, `mcp_test.go`, and
  `browser_test.go` exercise every surface with `hextest`, `webtest`, and
  `chromedp`.
- [[Releasing hex]] — shipping the binary and its configuration today.
- [Guides](/guides/) — the rest of the task-oriented walkthroughs.
