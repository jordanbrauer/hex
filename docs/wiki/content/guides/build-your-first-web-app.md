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
scaffold that already has views and a collocated `web/` source tree, so there is
no invented build step: the files below are the ones `hex init` writes.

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
- `--frontend js` adds the view engine, a starter layout and page, the `web/`
  source tree (`views/`, `resources/`, `public/`, `package.json`, build
  config), and the `dist/web` disk the web provider mounts. It requires
  `--web`.
- Add `--templating jade` to scaffold Pug/Jade starter views instead of the
  default Go `html/template` `.gotmpl` files; the generated view provider wires
  the FS-aware Pug/Jade compiler over `web/views`.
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
│       ├── repl.go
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
├── web/
│   ├── views/
│   │   ├── layouts/main.gotmpl
│   │   ├── pages/home.gotmpl
│   │   └── views.go
│   ├── resources/
│   │   ├── css/app.css
│   │   └── js/app.js
│   ├── public/
│   │   └── .gitkeep
│   ├── package.json
│   ├── biome.json
│   └── vitest.config.js
├── dist/web/                   # frontend build output (gitignored)
├── go.mod
└── justfile
```

The files that matter for this guide:

- `main.go` boots the App, runs the command tree, shuts providers down, and
  exits with the command's status.
- `app/boot.go` is the provider registry. Its list order is the boot order, and
  `// hex:providers` marks where new providers are inserted.
- `app/provider/web.go` constructs the HTTP server; `app/provider/frontend.go`
  mounts the built frontend from the configured disk and serves `web/public/`
  at the site root through `web.Static`.
- `app/provider/routes.go` owns route registration above `// hex:routes`.
- `app/provider/view.go` installs the view engine into the server.
- `app/provider/disk.go` binds `config/disk.toml`, the local disk rooted at
  `dist/web`. It must register before `app/provider/web.go`, which resolves it.
- `web/views/` holds the embedded templates and any optional server-side
  `.lua`/`.tl`/`.fnl` template scripts; `web/views/views.go` is the
  `//go:embed all:*` that puts the whole tree in the binary. `web/resources/`
  is CSS/JS source and `web/public/` is hand-authored static files.
- `config/` holds per-namespace TOML, and `config/schema.cue` is where your own
  constraints go. See [[Configuration]].

The `// hex:providers` and `// hex:routes` comments are not decoration. Each
generator finds its marker as the first non-whitespace token on its own line and
inserts above it; a marker inside a doc comment is just prose. Never delete one.
[[hex make]] documents the contract for every generator.

## Install dependencies

```bash
cd webapp
go mod tidy
```

`go mod tidy` resolves the module graph. The SQLite scaffold leaves
`database.dsn` empty; boot resolves it through `sqlite.DefaultPath("webapp")`
to the OS per-user state directory (Linux `$XDG_STATE_HOME/webapp/webapp.db`
or `~/.local/state/webapp/webapp.db`, macOS
`~/Library/Application Support/webapp/webapp.db`, Windows
`%LOCALAPPDATA%\webapp\webapp.db`) and creates the directory. There is no
repo-local `data/` directory. Override the location with `database.dsn` in
`config/database.toml`; an explicit path's parent directory must already exist.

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
Content-Type: application/problem+json
X-Request-Id: nNDwPZMxpxSBVUmqKTPwMCfWSaBoWeoU
...

{"type":"about:blank","title":"Not Found","status":404,"detail":"Not Found","instance":"/notes","code":"not_found","kind":"not_found","retryable":false,"request_id":"nNDwPZMxpxSBVUmqKTPwMCfWSaBoWeoU"}
```

That is the default route state, not an error in the app. A `--web`-only
scaffold has no application routes at all: `routes.go` contains only
`_ = e` and the `// hex:routes` marker, so `GET /` returns the same JSON 404.
`--frontend js` is what wires `GET /` and `GET /greet` in the generated routes
provider. The `/healthz` and `/readyz` routes come from the server either way.

> [!NOTE]
> The scaffolded `main` hands the command's exit code to `os.Exit` from
> `main`, while the deferred `kernel.Shutdown(ctx)` lives in `run()`, so
> provider `Shutdown` hooks — the database pool, the HTTP server, telemetry —
> run on every exit path. Keep that shape when you customise `main`: calling
> `os.Exit` in the same function as the deferred shutdown skips it.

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

import "github.com/labstack/echo/v5"

// Notes handles HTTP requests for the Notes routes.
type Notes struct{}

// NewNotes constructs a Notes controller. Add dependencies
// (repositories, services, etc.) as fields on the struct and thread
// them in through this constructor's signature.
func NewNotes() *Notes {
	return &Notes{}
}

// Index handles GET requests.
func (c *Notes) Index(ctx *echo.Context) error {
	return ctx.String(200, "Notes.Index")
}

// Show handles GET requests.
func (c *Notes) Show(ctx *echo.Context) error {
	return ctx.String(200, "Notes.Show")
}
```

`--actions index,show` selects two of the five RESTful actions. The default is
`index` only, and `--all` scaffolds `index`, `show`, `store`, `update`, and
`destroy`. The actions are emitted in that canonical order whatever order you
list them in. [[hex make]] has the flag table and the other generators.

> Raw Echo controllers are the escape hatch for endpoints outside the model
> action projection. Model CRUD and custom actions can be projected onto the
> same server by `hex/model/http` with programmatic OpenAPI 3.1 (no Huma, no
> DTO codegen); see [[Model HTTP and OpenAPI]], [[HTTP server]], and ADR-0030.
> Raw routes and model routes coexist on the same Echo instance.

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
    <link rel="stylesheet" href="{{ asset "css/app.css" }}">
    <script src="{{ asset "vendor/htmx.min.js" }}" defer></script>
    <script src="{{ asset "vendor/cdn.min.js" }}" defer></script>
    <script src="{{ asset "js/app.js" }}" defer></script>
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
func (c *Home) Index(ctx *echo.Context) error {
	return ctx.Render(http.StatusOK, "pages/home", map[string]any{
		"Title":   "webapp",
		"Heading": "Welcome to webapp",
		"Message": "Edit web/views/pages/home.gotmpl and refresh — no rebuild needed.",
	})
}

// Greet returns an HTMX fragment. The template is a {{ define "partials/greeting" }}
// block in home.gotmpl; the browser swaps it into #greeting.
func (c *Home) Greet(ctx *echo.Context) error {
	return ctx.Render(http.StatusOK, "partials/greeting", map[string]any{
		"Name": "friend",
		"Time": time.Now().Format(time.Kitchen),
	})
}
```

`web/views/views.go` embeds the whole views tree into the binary with
`//go:embed all:*`, so templates, Markdown pages, and any `.lua`/`.tl`/`.fnl`
template scripts at any depth load, and `app/provider/view.go` hands that
filesystem to the provider:

```go
//go:embed all:*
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
the `Partial` path for fragments. To add server-side helpers or data defaults
beside the templates, drop a `.lua`, `.tl`, or `.fnl` file under `web/views/`;
[[Template scripts]] walks through a helper and component directory, and
[[Lua template scripts]] is the reference.

> [!WARNING]
> The starter layout calls a single `content` block, and all templates are
> parsed into one set. A second page file that also defines `content` replaces
> the first one — the file parsed last wins. Give each page its own block and
> layout before adding a second page, or render fragments with `Partial`.

## Serve static assets

The scaffold splits static files by ownership. Built frontend output goes to
`dist/web` and is served under `/assets`; hand-authored files live in
`web/public` and are served at `/`. Templates never hard-code either path: the
view provider injects an `asset` function that resolves names through
`hex/asset`.

`config/disk.toml` points a local disk at the build output:

```toml
default = "web"

[disks.web]
driver = "local"
root = "dist/web"
```

`app/provider/disk.go` binds it, and `app/provider/frontend.go` builds the asset
set from it:

```go
func assetsFromDisk(app provider.Application) (*asset.Assets, error) {
	built, err := container.Make[disk.Disk](app, "disk.web")
	if err != nil {
		return nil, err
	}

	return asset.New(asset.Options{Source: built})
}

func publicFiles(srv *web.Server) error {
	return srv.Static(web.StaticOptions{FS: os.DirFS("web/public"), Prefix: "/"})
}
```

`app/provider/web.go` attaches both hooks to the provider:

```go
func Web() *provider.Provider {
	return &provider.Provider{
		Namespace:  "server",
		AssetsFrom: assetsFromDisk,
		Configure:  publicFiles,
		// hex:web-provider
	}
}
```

`--frontend js` writes nothing to `dist/web` until you build it. Install the
frontend dependencies and run the scaffolded `justfile`:

```bash
just install-fe
```

```text
cd web && pnpm install
...
```

```bash
just build-fe
```

```text
rm -rf dist/web
just sync-fe
cd web && pnpm exec cpy 'node_modules/htmx.org/dist/htmx.min.js' 'node_modules/alpinejs/dist/cdn.min.js' ../dist/web/vendor/ --flat
cd web && pnpm exec cpy 'resources/js/*.js' ../dist/web/js/ --flat
cd web && pnpm exec tailwindcss -i ./resources/css/app.css -o ../dist/web/css/app.css --minify
≈ tailwindcss v4.3.5

Done in 37ms
```

After the build, the stylesheet, the app script, the CSRF helper, and the
vendored htmx script are real files under `/assets`:

```bash
curl -s -o /dev/null -w '%{http_code} %{content_type}\n' http://localhost:8080/assets/css/app.css
curl -s -o /dev/null -w '%{http_code} %{content_type}\n' http://localhost:8080/assets/js/app.js
curl -s -o /dev/null -w '%{http_code} %{content_type}\n' http://localhost:8080/assets/js/csrf.js
curl -s -o /dev/null -w '%{http_code}\n' http://localhost:8080/assets/vendor/htmx.min.js
```

```text
200 text/css; charset=utf-8
200 text/javascript; charset=utf-8
200 text/javascript; charset=utf-8
200
```

Everything under `dist/` is generated and gitignored: the app builds there, and
goreleaser writes its release tree there too. `web/public/` is the hand-authored
side — put a `favicon.ico`, `robots.txt`, uploads, or an SPA entry point there
and it is served at `/` without a build step. [[Assets]] covers the manifest and
cache-header options, and [[HTTP server]] covers `Static` and SPA fallbacks.

If you scaffolded with `--web` only, `hex make frontend` adds the `web/` source
tree, `config/disk.toml`, the `app/provider/{disk,frontend}.go` files, and the
wiring: `provider.Disk()` above `provider.Web()` in `app/boot.go`, `AssetsFrom`
and `Configure` above the `// hex:web-provider` marker, and `provider.View()`
above `// hex:providers`. It appends the frontend ignore rules to the existing
`.gitignore` without needing `--force`; pass `--force` only to overwrite
template files an earlier run already wrote. It does not add the starter home
routes or the scaffold's `install-fe` and `build-fe` justfile recipes; register
the routes yourself, or start from the `--frontend` scaffold as this guide does.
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
