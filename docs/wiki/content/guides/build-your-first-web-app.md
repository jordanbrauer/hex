---
title: Build your first web app
summary: "Go from an empty directory to a running, tested web app: scaffold with HTTP and SQLite, add a controller and routes, render views, serve static assets, and drive it all from a webtest."
aliases: [first web app, web app tutorial, hello world, controllers and routes, views and static assets]
tags: [guides, web, http]
owner: "@jordanbrauer"
verified_until: 2027-06-08
---

# Build your first web app

This guide continues from [[Install and scaffold your first project]]. It
scaffolds a web application with SQLite, a server-rendered view layer, and a
frontend directory, then adds a controller, a route, a view assertion, and an
HTTP test. Every command below ran against the current scaffolder and runtime.

The result is a running app you can open in a browser and a test that drives the
same routes without opening one. The mental model behind the files is in
[[What hex is]]; the exact command surface is in [[hex init]] and
[[hex make]].

## Before you start

- The `hex` CLI from [[Install and scaffold your first project]], on your
  `PATH`.
- Go 1.26 or newer, if you run or test the project.
- An empty parent directory to scaffold into. The generator creates the project
  directory itself.
- A Node.js toolchain if you want the compiled CSS; the Go app renders without
  it.

This guide scaffolds the JavaScript frontend flavour. It is the smallest
scaffold that already has views and a `public/` directory, so there is no
invented build step: the files below are the ones `hex init` writes.

## Scaffold the app

Run the generator from the empty parent directory. The flags answer every
prompt; `--yes` makes that explicit:

```bash
hex init webapp --module example.com/webapp --db sqlite --web --frontend js --yes
```

- `--module example.com/webapp` sets the Go module path and every generated
  import. Omit it to get `github.com/<your-user>/webapp`.
- `--db sqlite` adds the SQLite database provider, `config/database.toml`, and
  an initial migration pair.
- `--web` adds the Echo HTTP server provider, the routes provider, and the
  `app/controller/` package.
- `--frontend js` adds the view engine, a starter layout and page, the
  `public/` directory, and the frontend tooling. It requires `--web`.
- `--yes` takes the flag values instead of prompting. Drop it to answer the
  module path, binary name, database, and component questions yourself; the
  flags pre-select the answers.

The generator prints one line per filesystem action, then the next steps:

```text
→ /path/to/webapp/
→ /path/to/webapp/main.go
→ /path/to/webapp/app/boot.go
...
→ /path/to/webapp/web/views/pages/home.gotmpl
...
→ /path/to/webapp/lib/.gitkeep

hex project created at webapp

Next steps:
  cd webapp
  go mod tidy
  go run .
```

Paths are absolute. A `→` line is a create, overwrite, wire, or mkdir; the
`hex init` reference covers the full set and the prompts in [[hex init]].

## What the generator wrote

The tree is a complete app. This is a trimmed view of it; [[hex init]] lists
every generated path:

```text
webapp/
├── main.go
├── app/
│   ├── boot.go
│   ├── build/
│   ├── command/root.go
│   ├── controller/
│   │   ├── controller.go
│   │   └── home.go
│   └── provider/
│       ├── config.go
│       ├── database.go
│       ├── log.go
│       ├── lua.go
│       ├── repl_bindings.go
│       ├── routes.go
│       ├── view.go
│       └── web.go
├── config/
│   ├── app.toml
│   ├── database.toml
│   ├── log.toml
│   ├── repl.toml
│   ├── schema.cue
│   └── server.toml
├── database/
│   ├── migrations.go
│   └── migrations/
│       ├── 00000000000000_init.up.sql
│       └── 00000000000000_init.down.sql
├── web/views/
│   ├── layouts/main.gotmpl
│   ├── pages/home.gotmpl
│   └── views.go
├── public/
│   ├── .gitkeep
│   └── js/app.js
├── resources/css/app.css
├── package.json
├── go.mod
└── justfile
```

The files that matter for this guide:

- `main.go` boots the App, runs the command tree, and exits with its status.
- `app/boot.go` is the provider registry. Its list order is the boot order, and
  `// hex:providers` marks where new providers are inserted.
- `app/provider/web.go` constructs the HTTP server and serves `public/` at the
  site root through `PublicDir`.
- `app/provider/routes.go` owns route registration above `// hex:routes`.
- `app/provider/view.go` installs the view engine into the server.
- `web/views/` holds the embedded templates; `web/views/views.go` is the
  `//go:embed` that puts them in the binary.
- `config/` holds per-namespace TOML, and `config/schema.cue` is where your own
  constraints go. See [[Configuration]].

The `// hex:providers` and `// hex:routes` comments are not decoration. Each
generator finds its marker as the first non-whitespace token on its own line and
inserts above it; a marker inside a doc comment is just prose. Never delete one.
[[hex make]] documents the contract for every generator.

## Install dependencies and create the data directory

```bash
cd webapp
go mod tidy
mkdir -p data
```

`go mod tidy` resolves the module graph. `mkdir -p data` is not optional with
SQLite: the DSN is `./data/webapp.db`, `data/` is gitignored runtime state
rather than a scaffolded directory, and SQLite does not create it for you.
Booting without it fails:

```text
2026/12/08 11:19:21 FATA boot error="bootstrap: provider: boot *provider.Provider: db/provider: open: db: ping: unable to open database file (14)"
```

> [!NOTE]
> A CLI built from a checkout writes a Go pseudo-version that is not published
> to the module proxy. If `go mod tidy` cannot resolve it, add the
> `go mod edit -replace` from the troubleshooting section of
> [[Install and scaffold your first project]]. A released CLI writes its tag
> and needs no replace.

## Run the server

```bash
go run . serve
```

```text
2026/12/08 11:23:03 INFO db/provider: ready driver=sqlite
2026/12/08 11:23:03 INFO web: serving (press Ctrl+C to stop)
```

The web provider starts its listener during boot, and `serve` keeps the process
alive until `SIGINT` or `SIGTERM`. Leave it running and use a second terminal for
the requests below.

The health route is registered by `hex/web`, not by your routes provider:

```bash
curl -s -o /dev/null -w '%{http_code}\n' http://localhost:8080/healthz
```

```text
200
```

The root route comes from the starter frontend. The generated `Home` controller
renders the `pages/home` template, so `/` is an HTML page:

```bash
curl -s http://localhost:8080/ | grep -E '<title>|<h1'
```

```text
    <title>webapp</title>
    <h1 class="text-4xl font-bold tracking-tight">Welcome to webapp</h1>
```

Any path without a route is Echo's default 404, including `/notes` before the
next step:

```bash
curl -s -i http://localhost:8080/notes
```

```text
HTTP/1.1 404 Not Found
Content-Type: application/json
X-Request-Id: nNDwPZMxpxSBVUmqKTPwMCfWSaBoWeoU
...

{"message":"Not Found"}
```

That is the default route state, not an error in the app. A `--web`-only
scaffold has no application routes at all: `routes.go` contains only
`_ = e` and the `// hex:routes` marker, so `GET /` returns the same JSON 404.
`--frontend js` is what wires `GET /` and `GET /greet` in the generated routes
provider. The `/healthz` and `/readyz` routes come from the server either way.

> [!WARNING]
> The scaffolded `main` defers `kernel.Shutdown(ctx)` and then calls
> `os.Exit(...)`. `os.Exit` does not run deferred functions, so provider
> `Shutdown` hooks are skipped on every exit. If you own a pool, queue, or
> exporter, run the shutdown explicitly and exit afterwards:
>
> ```go
> code := command.Execute(kernel)
> if err := kernel.Shutdown(ctx); err != nil {
> 	log.Error("shutdown", "error", err)
> }
>
> os.Exit(code)
> ```
>
> [[hex init]] records the same trap.

## Add a controller and its routes

A controller is a struct whose methods satisfy `echo.HandlerFunc`. The
generator writes the file and registers its routes, so you do not edit a route
table by hand:

```bash
hex make controller notes --actions index,show
```

```text
→ /path/to/webapp/app/controller/notes.go
→ /path/to/webapp/app/provider/routes.go (added Notes)
```

The generated controller is deliberately plain:

```go
package controller

import "github.com/labstack/echo/v4"

// Notes handles HTTP requests for the Notes resource.
type Notes struct{}

// NewNotes constructs a Notes controller. Add dependencies
// (repositories, services, etc.) as fields on the struct and thread
// them in through this constructor's signature.
func NewNotes() *Notes {
	return &Notes{}
}

// Index handles GET requests.
func (c *Notes) Index(ctx echo.Context) error {
	return ctx.String(200, "Notes.Index")
}

// Show handles GET requests.
func (c *Notes) Show(ctx echo.Context) error {
	return ctx.String(200, "Notes.Show")
}
```

`--actions index,show` selects two of the five RESTful actions. The default is
`index` only, and `--all` scaffolds `index`, `show`, `store`, `update`, and
`destroy`. The actions are emitted in that canonical order whatever order you
list them in. [[hex make]] has the flag table and the other generators.

The routes provider gains a constructor call and one `Echo()` registration per
action, inserted above the marker:

```go
func (p *Routes) Register(app provider.Application) error {
	server, err := container.Make[*web.Server](app, "http")
	if err != nil {
		return err
	}

	e := server.Echo()
	_ = e // silences the unused warning until the first route is wired
	home := controller.NewHome()
	e.GET("/", home.Index)
	e.GET("/greet", home.Greet)

	notes := controller.NewNotes()
	e.GET("/notes", notes.Index)
	e.GET("/notes/:id", notes.Show)

	// hex:routes

	return nil
}
```

Two wiring details are worth knowing:

- **The import is promoted once.** A `--web`-only scaffold plants a blank
  `_ "example.com/webapp/app/controller"` import in `routes.go`. The first
  controller turns it into a real import; later controllers leave it alone.
- **Routes are registered in `Register`, not `Boot`.** Registering here binds
  every route before the web provider's `Boot` starts the listener. That is why
  the routes provider must appear after the web provider in `app/boot.go`.

Restart the server to pick up the new code, then request both routes:

```bash
curl -s http://localhost:8080/notes
echo
curl -s http://localhost:8080/notes/42
echo
```

```text
Notes.Index
Notes.Show
```

Each handler returns its own name until you replace the method body. The
`Notes.Show` route receives `:id` in `ctx.Param("id")` when you need it.

> [!NOTE]
> Generators write code but do not format it. Run `gofmt -s -w .` (or `just fmt`
> in the scaffolded project) before your first commit so the project's
> `fmt-check` recipe stays green.

## Render HTML with views

The frontend scaffold installs `hex/view` as the server's renderer. The layout
is an ordinary `html/template` file that calls a `content` block:

```gotmpl
{{ define "layouts/main" }}
<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>{{ .Title }}</title>
    <link rel="stylesheet" href="/css/app.css">
    <script src="/vendor/htmx.min.js" defer></script>
    <script src="/vendor/cdn.min.js" defer></script>
    <script src="/js/app.js" defer></script>
</head>
<body class="min-h-screen bg-slate-50 text-slate-900">
    {{ block "content" . }}{{ end }}
</body>
</html>
{{ end }}
```

The page defines `pages/home`, calls the layout, and fills `content` with its
own markup. It also defines an HTMX fragment the starter button fetches:

```gotmpl
{{ define "pages/home" }}
{{ template "layouts/main" . }}
{{ end }}

{{ define "content" }}
<main class="mx-auto max-w-3xl px-6 py-12" x-data="{ count: 0 }">
    <h1 class="text-4xl font-bold tracking-tight">{{ .Heading }}</h1>
    <p class="mt-4 text-lg text-slate-600">
        {{ .Message }}
    </p>

    <div class="mt-8 flex gap-3 items-center">
        <button
            @click="count++"
            class="rounded-lg bg-slate-900 px-4 py-2 text-white font-medium hover:bg-slate-800"
        >
            Clicked <span x-text="count"></span> times
        </button>

        <button
            hx-get="/greet"
            hx-target="#greeting"
            hx-swap="innerHTML"
            class="rounded-lg border border-slate-300 px-4 py-2 font-medium hover:bg-slate-100"
        >
            Fetch a greeting
        </button>
    </div>

    <div id="greeting" class="mt-6 text-slate-700"></div>
</main>
{{ end }}

{{ define "partials/greeting" }}
<p class="rounded-md bg-emerald-50 p-4 text-emerald-900">
    Hello, {{ .Name }} — server said hi at {{ .Time }}.
</p>
{{ end }}
```

A file's template name is its path under `web/views/` with the extension
removed: `layouts/main` and `pages/home`. `partials/greeting` is a
`{{ define }}` block inside `pages/home.gotmpl`, not a separate file. `hex/view`
parses every file once at boot, so the controller looks a page up by that name:

```go
// Index renders the full page.
func (c *Home) Index(ctx echo.Context) error {
	return ctx.Render(http.StatusOK, "pages/home", map[string]any{
		"Title":   "webapp",
		"Heading": "Welcome to webapp",
		"Message": "Edit web/views/pages/home.gotmpl and refresh — no rebuild needed.",
	})
}

// Greet returns an HTMX fragment. The template is a {{ define "partials/greeting" }}
// block in home.gotmpl; the browser swaps it into #greeting.
func (c *Home) Greet(ctx echo.Context) error {
	return ctx.Render(http.StatusOK, "partials/greeting", map[string]any{
		"Name": "friend",
		"Time": time.Now().Format(time.Kitchen),
	})
}
```

`web/views/views.go` embeds `layouts` and `pages` into the binary, and
`app/provider/view.go` hands that filesystem to the provider:

```go
//go:embed layouts pages
var Files embed.FS
```

```go
// View wires the hex/view Engine into the *web.Server registered by
// the web provider.
func View() *viewprovider.Provider {
	return &viewprovider.Provider{
		FS: views.Files,
	}
}
```

The view provider resolves the server from the container, so it must appear
after the web provider in `app/boot.go`. Changing a template requires a restart
because the engine is parsed once at construction; changing the handler's data
does not. [[Views]] covers the engine API, Markdown and Jade preprocessors, and
the `Partial` path for fragments.

> [!WARNING]
> The starter layout calls a single `content` block, and all templates are
> parsed into one set. A second page file that also defines `content` replaces
> the first one — the file parsed last wins. Give each page its own block and
> layout before adding a second page, or render fragments with `Partial`.

## Serve static assets

The scaffold serves `public/` directly. `app/provider/web.go` passes the
directory to the web provider, which mounts it with Echo's static middleware:

```go
func Web() *provider.Provider {
	return &provider.Provider{
		Namespace: "server",
		PublicDir: "public",
	}
}
```

`public/js/app.js` is served as-is, which is why the starter page can load it
without a build:

```bash
curl -s -o /dev/null -w '%{http_code} %{content_type}\n' http://localhost:8080/js/app.js
```

```text
200 text/javascript; charset=utf-8
```

The stylesheet is compiled from `resources/css/app.css` into
`public/css/app.css`. Install the frontend dependencies and build it with the
scaffolded `justfile`:

```bash
just install-fe
```

```text
pnpm install
...
pnpm exec cpy 'node_modules/htmx.org/dist/htmx.min.js' 'node_modules/alpinejs/dist/cdn.min.js' public/vendor/ --flat
```

```bash
just build-fe
```

```text
just sync-fe
pnpm exec cpy 'node_modules/htmx.org/dist/htmx.min.js' 'node_modules/alpinejs/dist/cdn.min.js' public/vendor/ --flat
pnpm exec tailwindcss -i ./resources/css/app.css -o ./public/css/app.css --minify
≈ tailwindcss v4.3.5

Done in 37ms
```

After the build, the stylesheet and the vendored htmx script are real files:

```bash
curl -s -o /dev/null -w '%{http_code} %{content_type}\n' http://localhost:8080/css/app.css
curl -s -o /dev/null -w '%{http_code}\n' http://localhost:8080/vendor/htmx.min.js
```

```text
200 text/css; charset=utf-8
200
```

The scaffold's `public/` path is the app-owned static directory. `hex/asset` is
the separate package for a bundler that emits a Vite manifest with hashed
filenames; this scaffold does not use it. [[Assets]] covers the manifest and
cache-header options, and [[HTTP server]] covers `Static` and SPA fallbacks.

If you scaffolded with `--web` only, `hex make frontend --force` adds the view
templates, the `public/` files, and the frontend tooling files, and registers
the view provider above `// hex:providers`. Pass `--force` up front: the
existing `.gitignore` is one of the files it writes, and a run that stops there
leaves the earlier files behind. It does not add the starter home routes or the
scaffold's `install-fe` and `build-fe` justfile recipes; register the routes
yourself, or start from the `--frontend` scaffold as this guide does.
[[hex make]] has the full list of files and flags.

## Add an HTTP test

`hex/webtest` wraps the app's Echo handler in an `httptest.Server` and sends real
requests through the middleware stack. Boot the app the same way `main` does,
then drive it:

```go
package main

import (
	"context"
	"net/http"
	"testing"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/env"
	"github.com/jordanbrauer/hex/webtest"

	"example.com/webapp/app"
)

// TestRoutes drives the booted app over HTTP, the way a browser would,
// and asserts the pages and status codes the app promises.
func TestRoutes(t *testing.T) {
	ctx := context.Background()
	kernel := hex.New(hex.WithEnvironment(env.Test))

	if err := app.Boot(kernel); err != nil {
		t.Fatalf("boot: %v", err)
	}

	if err := kernel.Bootstrap(ctx); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(ctx) })

	client := webtest.New(t, kernel)

	t.Run("home renders the layout", func(t *testing.T) {
		client.Get("/").
			StatusIs(http.StatusOK).
			See("Welcome to webapp").
			Find("h1").HasText("Welcome to webapp")
	})

	t.Run("notes index responds", func(t *testing.T) {
		client.Get("/notes").StatusIs(http.StatusOK).See("Notes.Index")
	})

	t.Run("unknown route is a 404", func(t *testing.T) {
		client.Get("/missing").StatusIs(http.StatusNotFound)
	})
}
```

The test lives in `main_test.go` at the project root. `package main` is the one
case where a test cannot import the package under test, so it stays in the main
package. The app's providers resolve paths relative to the working directory,
which is the project root for this test.

The test imports `hex/webtest`, which pulls in its HTML parser, so tidy the
module graph once more and run the suite:

```bash
go mod tidy
go test ./...
```

```text
ok  	example.com/webapp	0.285s
```

The remaining packages report `[no test files]`. Stop the `go run . serve`
process before running the test if you want a clean log: the app's own web
provider still boots a listener on `:8080`, while `webtest.New` serves the same
handler on a random port.

[[Web testing]] covers assertions, selections, cookies, redirects, and the
JavaScript boundary; [[App in tests]] covers `hextest.NewApp` and the
`app.Providers()` helper that removes the manual boot from this test. The
scaffold does not generate that helper, which is why the test above assembles
the app by hand.

## Where to go next

- [[Configuration]] — the `config/*.toml` tree, CUE constraints, and layering.
- [[Database]] — queries, pooling, and the migration pair the generator
  wrote.
- [[Web testing]], [[App in tests]], and [[Web acceptance steps]] — the
  acceptance tiers above `webtest`.
- [[HTTP server]], [[Views]], and [[Assets]] — the exact APIs behind this app.
- [[Telemetry]], [[Logging]], and [[Build metadata]] — what a deployed version
  of this app needs next.
- [[hex make]] and [[hex init]] — every generator and scaffold flag.
- [Guides](/guides/) — the rest of the task-oriented walkthroughs, starting with
  [[Install and scaffold your first project]].
