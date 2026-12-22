---
title: Assets
summary: "Serving an application-built frontend from an asset.Source (a hex/disk disk or an fs.FS adapter): prefix normalisation, Vite manifest resolution, URLBase, immutable versus revalidating cache headers, and the asset() template helper."
aliases: [asset, hex/asset, static frontend, built assets, vite manifest, asset manifest, asset resolution, asset()]
tags: [reference, frontend]
verified_until: 2027-06-08
infobox:
  package: "`hex/asset`"
  used by: "`hex/site/provider`, app providers"
  related: "[[HTTP server]], [[Views]], [[Site hooks]]"
---

# Assets

`hex/asset` serves an application's built frontend files and resolves template
asset URLs. The application runs its own bundler — Vite, esbuild, anything that
emits files — and hands this package the output through an `asset.Source`: a
configured `hex/disk` disk in the common case, or an `fs.FS` wrapped with
`asset.FromFS` for embedded output and theme files. The package adds two things:

- an `http.Handler` that serves files under a URL prefix with a
  development-or-production cache policy;
- `Assets.URL`, which maps a logical asset name to the served URL, using Vite's
  standard `manifest.json` when the bundler emits one.

hex does not build, bundle, hash, or define a manifest format (decision-11;
ADR-0023, `docs/adr/0023-frontend-is-generator-scaffolding.md`). The source is
the app's choice: a local disk rooted at `dist/web` in development, a disk
configured through `hex/disk/provider`, or an `//go:embed all:dist` FS wrapped
with `FromFS` in a single-binary deploy. The framework never requires or assumes
embedding. App providers should resolve a configured disk from the container
rather than calling `os.DirFS`; `hex/disk/provider` owns disk configuration,
`hex/asset` owns serving and URL mapping.

The vocabulary is exact: an **Asset** is a built frontend file served from an
application-supplied source. Do not call it a static file or a resource — in
hex, `Static` names the embedded serving path in [[HTTP server|hex/web]] and an
asset is the frontend build output.

## When to use it

- The app's frontend build emits hashed filenames, and templates need to
  reference the current `app-4f2c1a.js` without hard-coding the hash.
- A production binary embeds `dist/` and serves it through `FromFS` with a
  year-long immutable cache, while development serves the same tree from a
  configured disk with revalidation.
- A site or theme project needs one handler for theme files plus built frontend
  output; the site assets loader builds a set over the project frontend and
  puts the theme's files underneath with `WithFallback`. The site's
  `asset_prefix` (default `/assets/`) feeds `Prefix`, and redirect validation
  reserves that same route tree.

Do not use it for assets that need an SPA fallback or range requests — use
`Server.Static` from [[HTTP server|hex/web]] for those. Do not use it as a build
tool: it never runs a bundler, never hashes a filename, and never writes a
manifest.

## The mental model

The source root is the bundler's output directory, and the URL prefix is where
the handler serves it:

```text
dist/                                  Source root
  manifest.json                        optional Vite manifest
  assets/app-4f2c1a.js                 hashed output
  assets/theme-09ab12.css
  favicon.ico                          unhashed passthrough

served at /assets/…                    prefix (default "/assets/")
```

`URL` is a pure string mapping: `URLBase + Prefix + path`, where `URLBase` is
empty by default and never inferred from the disk.

```text
URL("src/app.js")     → manifest["src/app.js"].file → "/assets/assets/app-4f2c1a.js"
URL("favicon.ico")    → no manifest entry           → "/assets/favicon.ico"
URL("/src/app.js")    → leading slash trimmed first → same as above

URLBase "https://cdn.example.com"
URL("src/app.js")                                 → "https://cdn.example.com/assets/assets/app-4f2c1a.js"
```

The manifest is read once in `New`, and only Vite's `file` field is used. The
`css`, `assets`, and `imports` arrays are ignored, so a JS entry's imported CSS
is not resolved automatically — reference those files by their own keys or emit
stable output paths for them.

Without `ManifestPath`, `URL` is a prefixer: names pass through unchanged under
the prefix. That is the esbuild/plain-output case.

## Options

| `Options` field | Default | Meaning |
|---|---|---|
| `Source` | required | The built-output read source, supplied by the application: a `hex/disk` disk or `FromFS(fsys)`. |
| `Prefix` | `"/assets/"` | URL prefix the handler serves under. Leading and trailing slashes are added when missing. |
| `URLBase` | `""` | Prepended to `Prefix` by `URL`, e.g. an explicit `https://cdn.example.com`. Trailing slashes are trimmed. Empty keeps URLs root-relative. |
| `Immutable` | `false` | `true` sets `Cache-Control: public, max-age=31536000, immutable`; `false` sets `no-cache`. |
| `ManifestPath` | `""` | Manifest inside the source (Vite: `manifest.json` or `.vite/manifest.json`). Empty disables manifest resolution. |

`Immutable` describes the filenames, not the environment: enable it only when
every served file is content-hashed. An unhashed `app.css` behind a year-long
immutable cache stays stale until the URL changes.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `Source` | `type Source interface` | The narrow read surface: `Get`, `Reader`, `Size`, `LastModified`. Satisfied by `disk.Disk` and `FromFS`. |
| `FromFS` | `func FromFS(fsys fs.FS) Source` | Adapts an embedded, theme, or union-of-filesystems `fs.FS` to a `Source`; a nil FS yields a nil `Source`. |
| `New` | `func New(opts Options) (*Assets, error)` | Validates `Source`, normalises the prefix, loads and parses the manifest when configured. |
| `NormalizePrefix` | `func NormalizePrefix(prefix string) string` | Canonicalises a prefix: empty becomes `DefaultPrefix`, a leading slash is added when missing, and a trailing slash is ensured. |
| `URL` | `func (a *Assets) URL(name string) string` | Resolves a template asset reference to a served URL. |
| `Prefix` | `func (a *Assets) Prefix() string` | The normalised prefix, with leading and trailing slashes. |
| `WithFallback` | `func (a *Assets) WithFallback(fallback Source) *Assets` | Returns a copy that serves this set first and `fallback` for names it lacks, keeping the prefix, URL base, cache mode, and manifest. A nil fallback returns the receiver. |
| `Handler` | `func (a *Assets) Handler() http.Handler` | Serves files under the prefix. |
| `ResolvePrefix` | `func ResolvePrefix(set *Assets, explicit string) string` | The effective prefix: the set's own prefix, else the explicit prefix, else `DefaultPrefix`. |
| `URLFunc` | `func URLFunc(set *Assets, explicit string) func(string) string` | The template `asset` resolver for a resolved set and prefix; falls back to a plain prefixer when no set exists. |
| `DefaultPrefix` | `const DefaultPrefix = "/assets/"` | The prefix used when `Options.Prefix` is empty. |
| `Assets` | `type Assets struct` | The set: source, prefix, URL base, cache mode, manifest map. |

`Assets` has no exported fields. It is constructed once and read-only
afterwards, so `URL` and `Handler` are safe to call concurrently. `WithFallback`
is the one way to layer sets: it returns a copy whose source tries the receiver
first and the fallback second, leaving both the receiver and the configuration
(prefix, `URLBase`, cache mode, manifest) intact. A layer owns every name it
has, so the earlier set always wins a same-named file. The cache mode is
inherited, so do not put an unhashed fallback (a theme's plain `chroma.css`)
under an `Immutable` production set.

`LastModified` is part of the `Source` contract so every source exposes
consistent metadata; the current handler does not emit `Last-Modified` or
conditional responses.

## Serving behaviour

The handler expects the request path to start with the prefix, strips it, and
serves the remainder:

| Request | Result |
|---|---|
| `GET /assets/assets/app-4f2c1a.js` | 200, file bytes, `Content-Type: text/javascript; charset=utf-8`, cache header from `Immutable`. |
| `HEAD` on the same path | 200 with headers and an empty body. |
| `GET /assets/missing.js` | 404. |
| `GET /assets/../secret` | Cleaned to a path inside the source root; it cannot escape. A root-level `secret` file would be served. |
| Path that resolves to a directory | 404; `Source.Size` must reject directories, which keeps the directory response from becoming a 200 with a copy error. |
| Any method other than `HEAD` | Served like `GET`; there is no method filter beyond the body skip. |

Content types are mapped explicitly for `.js`, `.mjs`, `.css`, `.svg`, `.woff2`,
`.json`, and `.webmanifest` (`application/manifest+json`); anything else falls
back to the platform MIME table, and an unknown extension is left for Go's
content sniffing.

The handler is deliberately simple: it writes the file with `io.Copy`, so it
does **not** implement `Range`, `If-Modified-Since`, or `ETag`. If a frontend
asset needs byte ranges (a video, a large download), serve it through
`web.Server.Static` or a dedicated handler instead.

Unlike `web.Static`, there is no SPA fallback: an unknown asset path is always a
404. SPA routing belongs to the app's own routes or to `web.Static` with
`SPAFallback`.

## Wiring it up

Mount the handler on the Echo instance and use `URL` as a template func. In a
hex app the providers do both: `hex/web/provider` mounts the set under
`Prefix()` and binds it as `"assets"`, and `hex/view/provider` injects the
standard `asset` func from that binding. The snippet below is the primitive
wiring those providers use; you need it only when building a server by hand.

An app provider resolves the configured disk from the container
(`container.Make[disk.Disk](app, "disk.web")`) and passes it as `Options.Source`.
Point a disk at `dist/web` in the disk config instead of calling `os.DirFS` in
app code; use `asset.FromFS` only for embedded output or a union-of-filesystems theme tree.
Set `URLBase` only when URLs must point at a CDN or object-storage host.

```go
package wiring

import (
	"html/template"
	"io/fs"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/asset"
	"github.com/jordanbrauer/hex/view"
	"github.com/jordanbrauer/hex/web"
)

// mount serves the built frontend under /assets/ and exposes asset() to
// templates. src is a configured disk.Disk or asset.FromFS(...).
func mount(src asset.Source, views fs.FS) error {
	assets, err := asset.New(asset.Options{Source: src, Immutable: true})
	if err != nil {
		return err
	}

	engine, err := view.New(views, view.WithFuncs(template.FuncMap{
		"asset": assets.URL,
	}))
	if err != nil {
		return err
	}

	srv := web.New(web.Options{})
	srv.Echo().Renderer = engine
	srv.Echo().GET(assets.Prefix()+"*", echo.WrapHandler(assets.Handler()))
	srv.Echo().HEAD(assets.Prefix()+"*", echo.WrapHandler(assets.Handler()))

	return nil
}
```

A template then writes `<script src="{{ asset "src/app.js" }}"></script>`, and the
resolved value changes with the bundler's hash.

Documentation sites use the same wiring through the unified docs profile:
`sitecfg.ResolveProfile` resolves the built frontend and layers the theme's
assets underneath with `WithFallback` (through `ResolveAssets`), and
`asset.ResolvePrefix`/`asset.URLFunc` turn that set and the configured prefix
into the URL function fed to the site's view bundle. The site provider mounts
the handler under `Prefix()+"*"` (or the profile snapshot's prefix on reload),
while static export writes the same files under the configured prefix.
`site/render` has no hard-coded `/assets/` fallback: the resolved set's prefix
wins over an explicit prefix, which wins over `asset.DefaultPrefix`. A theme
then references its own files and the built frontend through one resolution
path, and a project build overrides a same-named theme file in both the live
site and the static export. See [[Site rendering and themes]] for the theme
contract and [[Site hooks]] for the build-side hook registry.

## The frontend boundary

Four concerns have adjacent jobs; keep them apart:

| Concern | Owner |
|---|---|
| Bundling, hashing, writing `dist/`, emitting the manifest | The application's toolchain, generated as scaffolding by the hex CLI. |
| Serving that output, resolving names to URLs, and the `"assets"` binding | `hex/asset` (mechanism) and `hex/web/provider` (mount and binding). |
| Injecting `asset()` into templates | `hex/view/provider`, from the `"assets"` binding; `hex/view` itself stays storage-agnostic. |
| Serving an embedded FS with a cache string and optional SPA fallback | `web.Server.Static` for hand-authored public files and SPA entry points. |
| Documentation site build, theme contract, search index | `hex/site` (see [[Site engine]], [[Site rendering and themes]]). |

`hex/asset` is deliberately the middle row only. If you find yourself wanting a
hex-specific manifest format or a hashing step inside the framework, that is the
boundary ADR-0023 draws — the work belongs in the app's build.

## Example

This program uses an in-memory Vite-style output tree (trimmed to the manifest
fields this package reads), resolves two entries, serves one, and shows the
passthrough and dev-cache cases:

```go
package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing/fstest"

	"github.com/jordanbrauer/hex/asset"
)

func main() {
	dist := fstest.MapFS{
		"manifest.json": {Data: []byte(`{
			"src/app.js":    {"file": "assets/app-4f2c1a.js"},
			"src/theme.css": {"file": "assets/theme-09ab12.css"}
		}`)},
		"assets/app-4f2c1a.js":    {Data: []byte(`console.log("app")`)},
		"assets/theme-09ab12.css": {Data: []byte("body{}\n")},
	}

	a, err := asset.New(asset.Options{
		Source:       asset.FromFS(dist),
		ManifestPath: "manifest.json",
		Immutable:    true, // production: hashed filenames
	})
	if err != nil {
		panic(err)
	}

	fmt.Println("prefix:", a.Prefix())
	fmt.Println("app.js ->", a.URL("src/app.js"))
	fmt.Println("unknown ->", a.URL("logo.svg"))

	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, a.URL("src/app.js"), nil))

	fmt.Printf("GET -> %d %q cache=%q type=%q\n",
		rec.Code, rec.Body.String(), rec.Header().Get("Cache-Control"), rec.Header().Get("Content-Type"))

	rec = httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/missing.js", nil))
	fmt.Println("missing ->", rec.Code)

	// Without a manifest, names pass through under the prefix.
	dev, err := asset.New(asset.Options{Source: asset.FromFS(dist)})
	if err != nil {
		panic(err)
	}

	fmt.Println("no manifest:", dev.URL("assets/app-4f2c1a.js"))
}
```

```text
prefix: /assets/
app.js -> /assets/assets/app-4f2c1a.js
unknown -> /assets/logo.svg
GET -> 200 "console.log(\"app\")" cache="public, max-age=31536000, immutable" type="text/javascript; charset=utf-8"
missing -> 404
no manifest: /assets/assets/app-4f2c1a.js
```

## Failure modes

| Situation | Result |
|---|---|
| `New` without `Source` | `asset: Options.Source is required`. |
| `ManifestPath` set but missing | `asset: read manifest <path>: …`. |
| Manifest is malformed JSON | `asset: parse manifest <path>: …`. |
| Manifest entry has an empty `file` | The entry is dropped; `URL` falls back to the passthrough form. |
| `URL` name has no manifest entry | Passthrough under the prefix — a typo becomes a 404 at request time, not a startup error. |
| `URL` resolves to a file the source does not contain | 404 when served. |
| `Immutable: true` with unhashed filenames | Clients cache the old file for a year; the URL must change when the content does. |
| Request outside the prefix | The handler strips nothing and looks up the cleaned path; usually 404. |
| Traversal attempt | Cleaned against a rooted path; it cannot escape the source root, so it can only resolve inside it. |
| Range or conditional request | Ignored; the whole file is returned with 200. |

## Threading and ownership

- `Assets` is immutable after `New`: the source reference, prefix, URL base,
  cache flag, and manifest map are set once. `URL` and `Handler` are safe for
  concurrent use. `WithFallback` copies the set rather than mutating it, so a
  layered set is equally safe once returned.
- The handler streams the file into the response; it owns the opened reader and
  closes it per request (deferred), including the `HEAD` path. It calls
  `Source.Size` first so a directory is a 404, not a 200 with a copy error.
- The source is the application's. Reloading it on change is the app's job (a
  dev server typically rebuilds and restarts); there is no watcher here. A
  disk-backed source reads through `hex/disk`'s path rules and not-found
  sentinel; an `fs.FS` source keeps `fs.FS` path rules.
- The manifest map is not refreshed. A rebuild that changes hashes while the
  process is running keeps serving the old URLs until restart.
- `URLBase` is static configuration. `hex/asset` never calls `disk.URL` or any
  other disk method to guess a public base — a CDN host is an explicit choice.

## References

- GoDoc: [`hex/asset`](https://pkg.go.dev/github.com/jordanbrauer/hex/asset)
- Upstream: [Vite manifest format](https://vite.dev/guide/backend-integration.html)
- ADR-0023 (`docs/adr/0023-frontend-is-generator-scaffolding.md`) — the
  framework/consumer boundary for frontend builds, and why `hex/asset` is a thin
  serving layer.
- decision-11 — the accepted position that hex embeds no built frontend assets;
  the same boundary ADR-0023 records.
- Tests: `asset/asset_test.go` (fixtures in `asset/testdata/dist`)
- Related: [[HTTP server]], [[Views]], [[Site hooks]],
  [[Install and scaffold your first project]]
