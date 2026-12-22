---
title: HTTP server
summary: "The Echo v5 wrapper: options and defaults, middleware order, security headers, explicit-origin CORS validation, server lifecycle, embedded static serving, streaming-safe compression, health routes, and the shared RFC 9457 error/recovery boundary."
aliases: [web, hex/web, http server, echo, echo server, middleware, static assets, static files, spa fallback, compression, gzip, health check, readiness, graceful shutdown, problem+json, error boundary, panic recovery, security headers, hsts, csp, cors]
tags: [reference, http]
verified_until: 2027-06-08
infobox:
  package: "`hex/web`"
  provider: "`hex/web/provider`"
  config: "`server.*` ([[Configuration]])"
  related: "[[Providers]], [[Logging]], [[Views]], [[Assets]], [[Model HTTP and OpenAPI]], [[CSRF]], [[Session]], [[Rate-limit middleware]]"
---

# HTTP server

`hex/web` wraps [labstack/echo](https://echo.labstack.com/) v5. A `Server` owns
one `*echo.Echo` pre-wired with hex's middleware stack, health and readiness
routes, optional embedded static serving and compression, and graceful
shutdown. You register your own routes on the underlying Echo instance.

The scope is deliberately medium (ADR-0006,
`docs/adr/0006-web-scope-medium.md`): hex owns the server, the shared middleware
stack, the health endpoints, and the shutdown path. It does **not** prescribe a
controller, router, or directory convention — those stay application decisions.
Every hex app that serves HTTP uses this package; the [[Providers]] lifecycle
decides when it starts and stops.

hex wraps Echo v5. Handlers receive a concrete `*echo.Context` (v5 changed
`Context` from an interface to a struct), and `Echo()` returns the v5
`*echo.Echo`. The upgrade from v4 is a breaking change with no compatibility
layer; see [Migrating from Echo v4](#migrating-from-echo-v4).

## When to use it

- The app's web provider constructs a `Server`, binds it under `"http"`, and
  starts it during Boot.
- A routes provider resolves `*web.Server` from the [[Container]] and registers
  handlers on `Echo()`.
- The app has a built frontend (Vite, esbuild, …): the web provider mounts the
  configured `*asset.Assets` under its prefix and binds it as `"assets"`; see
  [[Assets]].
- A self-contained binary ships hand-authored public files and an SPA fallback
  with `Server.Static` instead of reading a `public/` directory from disk.
- A test drives a real handler chain with `srv.Echo().ServeHTTP(rec, req)`
  without opening a port.

Do not build a second server per app. One `Server` owns one Echo instance, one
middleware stack, and one listener; a second one duplicates the health routes
and the logging contract.

## The mental model

A `Server` is an `*echo.Echo` plus the `Options` it was built from:

```text
web.New(Options)
  ├── echo.New()
  ├── middleware, outermost first:
  │     panic recovery → RequestID → request logger → security headers
  │       → [CORS] → [compression]
  ├── shared HTTPErrorHandler: normalize → report once → render problem+json
  ├── GET /healthz, GET /readyz (unless disabled or renamed)
  └── timeouts copied onto the http.Server

Start()  → blocks in the accept loop
Shutdown(ctx) → drains in-flight requests until ctx's deadline
```

Requests travel through the middleware chain in registration order, then reach
the route. `Echo()` is the escape hatch for everything the wrapper does not
model: routes, groups, `Renderer`, `HTTPErrorHandler`, additional middleware,
Echo's own static middleware.

There is one rule that governs response middleware (ADR-0018 §2,
`docs/adr/0018-hex-web-static-and-compression.md`): **set status and headers
before the response commits** — on the first body write, an explicit `Flush`,
or the return of a headers-only handler. Writes after the commit are dropped.
Compression obeys the same rule from the other direction: it decides
`Content-Encoding` at commit time and never pre-sets it, so an error response
produced after the handler unwinds is plain identity rather than a plaintext
body advertising `gzip`.

## Options

`web.New` applies defaults to the zero value. Every field is optional.

| Field | Type | Default | Meaning |
|---|---|---|---|
| `Address` | `string` | `":8080"` | Listen address, e.g. `":8080"` or `"127.0.0.1:3000"`. |
| `ReadTimeout` | `time.Duration` | `net/http` default (none) | Copied to `http.Server.ReadTimeout`. |
| `WriteTimeout` | `time.Duration` | `net/http` default (none) | Copied to `http.Server.WriteTimeout`. |
| `IdleTimeout` | `time.Duration` | `net/http` default (none) | Copied to `http.Server.IdleTimeout`. |
| `HealthPath` | `string` | `"/healthz"` | Liveness route. `""` means default; `"-"` disables the route. |
| `ReadyPath` | `string` | `"/readyz"` | Readiness route. Same conventions as `HealthPath`. |
| `ReadyFn` | `func(context.Context) error` | `nil` | Runs on every readiness request. `nil` error is 200; an error is 503 with the error text as the body. |
| `CORS` | `bool` | `false` | Enables Echo's default CORS middleware: `*` origins, methods `GET, HEAD, PUT, PATCH, POST, DELETE`. |
| `CORSConfig` | `*echomw.CORSConfig` | `nil` | Custom CORS configuration; setting it enables CORS even when `CORS` is false. An empty `AllowOrigins` with no `UnsafeAllowOriginFunc` defaults to `["*"]`. |
| `DisableRequestID` | `bool` | `false` | Skips the `RequestID` middleware. |
| `DisableRecover` | `bool` | `false` | Skips panic recovery. Do not set this in production. |
| `Compression` | `bool` | `false` | Enables hex's streaming-safe gzip middleware. |
| `DisableLogger` | `bool` | `false` | Skips the `hex/log` request logger. |
| `SecurityHeaders` | `*SecurityHeaders` | `nil` (default baseline) | Configures the baseline security headers middleware. `nil` uses `DefaultSecurityHeaders()`: `X-Content-Type-Options: nosniff`, `Referrer-Policy: strict-origin-when-cross-origin`, `X-Frame-Options: DENY`, HSTS for HTTPS/trusted-proxy HTTPS (one-year max age), and no CSP. Empty string fields use defaults; `"-"` omits a header. |
| `DisableSecurityHeaders` | `bool` | `false` | Skips the baseline security headers middleware entirely. |
| `ErrorMapping` | `map[errors.Code]ErrorMapping` | `nil` | Per-code HTTP status/title overrides applied before rendering. |
| `ErrorReporter` | `ErrorReporter` | `nil` (default `web.DefaultErrorReporter`) | Called once per handled error with canonical error/envelope, rendered problem, and request/trace/principal correlation. The default logs through `hex/log` and records bounded spans/metrics through `hex/telemetry`; a custom reporter replaces it, so delegate to `web.DefaultErrorReporter` or `log.ReportError` once to keep default reporting. |
| `ErrorRenderer` | `ErrorRenderer` | `nil` (`problem+json`) | Overrides how an error response is written (for example a themed HTML 500 page); returning false falls back to `problem+json`. |

CORS is opt-in: the zero value sends no CORS headers, because many hex services
are internal-only. Set `CORS: true` or provide a `CORSConfig`.

The `HealthPath`/`ReadyPath` conventional values deserve attention: an empty
string selects the default route, and the sentinel `"-"` disables it. Setting a
custom path replaces the default; it does not mount both.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `New` | `func New(opts Options) *Server` | Applies defaults, middleware, health routes, and timeouts. Does not listen. |
| `Echo` | `func (s *Server) Echo() *echo.Echo` | The escape hatch: routes, groups, `Renderer`, `HTTPErrorHandler`, extra middleware. |
| `Address` | `func (s *Server) Address() string` | The configured listen address. |
| `Start` | `func (s *Server) Start() error` | Blocks in the accept loop. Returns `http.ErrServerClosed` after a normal `Shutdown`. |
| `Shutdown` | `func (s *Server) Shutdown(ctx context.Context) error` | Graceful drain bounded by `ctx`. |
| `Static` | `func (s *Server) Static(o StaticOptions) error` | Mounts an `fs.FS` under a prefix. See below. |
| `Options` | `type Options struct` | The table above. |
| `StaticOptions` | `type StaticOptions struct` | See [Static serving](#static-serving). |
| `SetErrorMapping` | `func (s *Server) SetErrorMapping(map[errors.Code]ErrorMapping)` | Replaces code-to-status/title overrides; `nil` clears them. |
| `SetErrorReporter` | `func (s *Server) SetErrorReporter(ErrorReporter)` | Replaces the reporter; `nil` restores the default. |
| `SetErrorRenderer` | `func (s *Server) SetErrorRenderer(ErrorRenderer)` | Replaces the renderer; `nil` restores default problem+json. |
| `DefaultErrorReporter` | `func DefaultErrorReporter(report ErrorReport)` | Canonical HTTP reporter: one structured `hex/log` record plus bounded `hex/telemetry` span/metric recording for the handled error. Call once from a custom `ErrorReporter` to add work without double reporting. |
| `WriteError` | `func WriteError(c *echo.Context, err error) error` | Fallback shared boundary for projections mounted on a bare `*echo.Echo`: normalize, report once, write problem+json. |
| `WriteProblem` | `func WriteProblem(c *echo.Context, problem Problem) error` | Shared RFC 9457 writer used by the boundary and HTTP projections. |
| `SecurityHeaders` | `type SecurityHeaders struct` | Configures HSTS/proxy trust, `X-Content-Type-Options`, `Referrer-Policy`, `X-Frame-Options`, and CSP. |
| `DefaultSecurityHeaders` | `func DefaultSecurityHeaders() SecurityHeaders` | Secure baseline used when `Options.SecurityHeaders` is nil. |
| `ValidateCORSConfig` | `func ValidateCORSConfig(cfg middleware.CORSConfig) error` | Rejects wildcard origins with credentials, wildcard mixed with explicit origins, or malformed origins using canonical `web.invalid_cors`. |

`hex/web/provider` implements `provider.Shutdowner`, which is how its graceful
drain is wired into [[App|hex.App]] shutdown. See [[Providers]] for the
interface.

## Middleware order

`web.New` registers middleware with `Echo().Use`, so the first one registered is
the outermost. With everything enabled the built-in order is:

```text
panic recovery → RequestID → request logger (hex/log) → security headers
    → [CORS] → [compression] → route
```

Applications append security middleware after the built-ins in this order:

```text
panic recovery → request ID/logger → security headers → CORS/preflight
    → session load → auth guard → CSRF → authz guards → handler
```

Consequences worth knowing:

- **Panic recovery is outermost.** A panic becomes a canonical internal error
  with a local stack and flows through the shared error handler, reporter, and
  renderer. The logger still records status 500 for panics because it logs from
  a deferred block, and compression restores the response writer and releases
  its pool entry before re-panicking.
- **Request ID next.** The logger reads `X-Request-ID` from the response and
  emits it as `request_id`, so the ID exists before the log line is written.
- **Security headers sit before CORS.** CORS preflight short-circuits return
  `204` immediately, before session, auth, and CSRF middleware run, and still
  carry the baseline security headers.
- **CORS and compression are opt-in.** CORS explicit origins with credentials
  are safe; wildcard origins with credentials are rejected by
  `ValidateCORSConfig` (and `hex/web/provider` fails Register instead of letting
  `web.New` panic). Compression sits inside CORS so CORS headers are set before
  compression commits the response.

Middleware you add with `Echo().Use` runs after the built-in stack, in the order
you register it. Middleware that augments a response must respect the
header-commit rule above. Install session middleware before CSRF and auth;
see [[CSRF]] and [[Session]] for their adapter contracts. Route rate limiting
lives in the standalone [[Rate-limit middleware|hex/web/ratelimit]] adapter.

The request logger writes one structured line per request through
[[Logging|hex/log]]: `method`, `path`, `status`, `latency`, `remote_ip`, plus
`request_id` when present. Successful requests log at Info, 4xx at Warn, and 5xx
at Error. Error details are reported once by the error boundary reporter, not
duplicated in the access log.

## Lifecycle

`New` → `Start` → `Shutdown` (an excerpt from `main`; `home` is your handler and
the imports are `context`, `errors`, `net/http`, `time`, and `hex/log`):

```go
srv := web.New(web.Options{Address: ":8080"})

srv.Echo().GET("/", home)

go func() {
	if err := srv.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("http", "error", err)
	}
}()

// ... later, on SIGINT/SIGTERM
ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()

_ = srv.Shutdown(ctx)
```

`Start` blocks until the listener stops, so a real app runs it in a goroutine.
Treat `http.ErrServerClosed` as success: it is what the accept loop returns after
`Shutdown`. `Shutdown` closes the listener and waits for in-flight requests,
bounded by the context — give it a deadline in seconds, not a zero timeout.

`hex/web/provider` wraps this pattern: `Register` builds the server and binds it
(no I/O), `Boot` starts it in a goroutine, and `Shutdown` drains it and returns
any listener error that `Start` reported earlier. `provider.ServeCommand()` adds
a `serve` command that blocks on `SIGINT`/`SIGTERM`; it does not shut anything
down itself — draining is `hex.App.Shutdown`'s job. Keep `os.Exit` out of the
function that holds the deferred `Shutdown`: it skips deferred calls.

Register routes before the accept loop starts. Echo's router is a dynamic trie,
but mutating it while requests are being dispatched is not race-free. A routes
provider whose Boot runs after the web provider registers routes while the
listener is already accepting; that works in practice — Echo's mux accepts new
routes at runtime — but it is not a synchronization guarantee. When the route
set is fixed at startup, register it in the web provider's `Configure` hook,
which runs before `Boot` starts the listener.

## Model HTTP/OpenAPI adapter

Model actions project onto the same Echo server through the package-only
`hex/model/http` adapter, with programmatic OpenAPI 3.1 generated by
`hex/model/openapi` (ADR-0030). There is no Huma dependency, no Huma docs UI or
docs route, and no generated DTO/Go codegen component; the model core stays
transport-free. The full adapter contract — options, route table, binding rules,
RFC 9457 problem responses, OpenAPI component schemas, and failure modes — is
in [[Model HTTP and OpenAPI]].

`modelhttp.New` takes the app's `*model.Catalog` (and optionally a shared
`*model.Dispatcher`) plus `Options` for route `Prefix`, `SpecPath` (default
`/openapi.json`, `-` disables), OpenAPI `Title`, `Version`, `Description`,
`Servers`, and optional per-surface model/action selection. `Mount` registers
model routes and the spec on the server's `*echo.Echo`; middleware passed to
`Mount` wraps those routes (auth, request context), while raw Echo routes and
middleware coexist unchanged.

```go
catalog, err := container.Make[*model.Catalog](app, "models")
if err != nil {
	return err
}

adapter, err := modelhttp.New(catalog, modelhttp.Options{
	Prefix:   "/api",
	SpecPath: "/api/openapi.json",
	Title:    "My API",
	Version:  "1.0.0",
})
if err != nil {
	return err
}

if err := adapter.Mount(server); err != nil {
	return err
}
```

Default routes are `GET /<collection>` (index), `GET /<collection>/:<primary>`
(show), `POST /<collection>` (store, `201`), `PATCH /<collection>/:<primary>`
(update), `DELETE /<collection>/:<primary>` (destroy, `204`), and
`POST /<collection>/<action>` for custom actions; disabled/selected actions
follow the model schema and adapter options. Request binding is schema-driven
from model metadata and `httpx` tags (path primary, index `limit`/`offset`,
allowlisted `filter.<field>`, `sort`, and `include` query parameters, JSON body
fields; custom inputs use `httpx:"query:<name>"`, `httpx:"header:<name>"`,
`httpx:"path:<name>"`, or plain body names). Index responses use the `Page`
envelope (`items`/`total`/`limit`/`offset`), and all responses use `httpx`
names/visibility, not generic `json` tags. Validation
failures return `422 application/problem+json`; typed model errors map to
RFC 9457 problem responses. Every adapter route dispatches through the shared
model dispatcher, so validation, policy, hooks, and transactions stay in model
core. The served spec feeds the [[Site engine|site]]'s optional API docs tab
when a docs tree declares `[api] spec`.

`hex make controller` raw Echo handlers remain the escape hatch for low-level
or custom endpoints and can live beside the adapter on the same server. See
[[hex make]] for controller guidance and ADR-0030 for the full contract.

## Configuration

The web provider reads the `server` namespace, using `ExtraOptions` to fill gaps
and to OR the boolean flags. The embedded defaults are:

```toml
# server.toml contributed by hex/web/provider
address = ":8080"
read_timeout = "10s"
write_timeout = "10s"
idle_timeout = "60s"
health_path = "/healthz"
ready_path = "/readyz"
cors = false
disable_request_id = false
disable_recover = false
disable_logger = false
disable_security_headers = false

[security_headers]
hsts = true
hsts_max_age = "8760h"
hsts_include_subdomains = false
hsts_preload = false
trust_proxy = false
content_type_options = "nosniff"
referrer_policy = "strict-origin-when-cross-origin"
frame_options = "DENY"
content_security_policy = ""
```

| Config key | Option it feeds |
|---|---|
| `server.address` | `Options.Address` |
| `server.read_timeout` | `Options.ReadTimeout` |
| `server.write_timeout` | `Options.WriteTimeout` |
| `server.idle_timeout` | `Options.IdleTimeout` |
| `server.health_path` | `Options.HealthPath` |
| `server.ready_path` | `Options.ReadyPath` |
| `server.cors` | `Options.CORS` |
| `server.disable_request_id` | `Options.DisableRequestID` |
| `server.disable_recover` | `Options.DisableRecover` |
| `server.disable_logger` | `Options.DisableLogger` |
| `server.disable_security_headers` | `Options.DisableSecurityHeaders` |
| `server.security_headers.hsts` | Enables HSTS for HTTPS/trusted-proxy HTTPS (`false` sets `DisableHSTS`). |
| `server.security_headers.hsts_max_age` | `Options.SecurityHeaders.HSTSMaxAge` (duration; default `8760h`). |
| `server.security_headers.hsts_include_subdomains` | `HSTSIncludeSubDomains`. |
| `server.security_headers.hsts_preload` | `HSTSPreload`. |
| `server.security_headers.trust_proxy` | `TrustProxy` (trust `X-Forwarded-Proto: https`). |
| `server.security_headers.content_type_options` | `ContentTypeOptions` (default `nosniff`; `"-"` omits). |
| `server.security_headers.referrer_policy` | `ReferrerPolicy` (default `strict-origin-when-cross-origin`; `"-"` omits). |
| `server.security_headers.frame_options` | `FrameOptions` (default `DENY`; `"-"` omits). |
| `server.security_headers.content_security_policy` | `ContentSecurityPolicy` (empty omits). |

Precedence depends on the value's type:

- **Strings and durations** take the config value when non-empty (a zero
  duration counts as absent); `ExtraOptions` is the fallback. Because the
  embedded defaults set all of them, change `server.address` in your own
  `config/server.toml` rather than setting `ExtraOptions.Address`.
- **Boolean flags** (`cors`, `disable_request_id`, `disable_recover`,
  `disable_logger`) are OR-ed: `ExtraOptions` can turn one on, but cannot turn
  off a config value that is already `true`.

`ExtraOptions` is also the place for values config cannot express: `ReadyFn` and
`CORSConfig`. An explicit `ExtraOptions.SecurityHeaders` replaces the config-derived
security header values; `DisableSecurityHeaders` is OR-ed with config.

Compression is not part of that mapping. `ExtraOptions.Compression` is not
copied onto the built `Options`, and no `server.*` key turns it on, so a
provider-registered server runs without hex's compression middleware. Enable it
by constructing `web.New(web.Options{Compression: true})` yourself, or add
another compression middleware through `Configure`:

```go
func compressThroughProvider() *webprovider.Provider {
	return &webprovider.Provider{
		Configure: func(srv *web.Server) error {
			srv.Echo().Use(echomw.Gzip())

			return nil
		},
	}
}
```

The snippet needs `echomw "github.com/labstack/echo/v5/middleware"` and
`webprovider "github.com/jordanbrauer/hex/web/provider"`.

The two are not equivalent. hex's middleware skips event streams, small declared
bodies, and incompressible media types, and honours a handler-chosen encoding;
Echo's `Gzip` buffers writes up to `MinLength` and does not special-case
`text/event-stream`. Pick one deliberately rather than layering both.

The provider also exposes:

| Field | Default | Meaning |
|---|---|---|
| `Binding` | `"http"` | Container name for the `*web.Server`. |
| `Namespace` | `"server"` | Config namespace to read. |
| `ExtraOptions` | zero | Values layered under config, as described above. |
| `Assets` | `nil` | The built frontend asset set. When set, its handler is mounted under `Assets.Prefix()` and the set is bound as `"assets"`. |
| `AssetsFrom` | `nil` | Builds the asset set during `Register` when `Assets` is nil — the seam for a source resolved out of the container. Returning `(nil, nil)` means no built frontend. |
| `Configure` | `nil` | Runs after the server is built and before it is bound; receives the `*web.Server`. |
| `ErrorMapping` | `nil` | Per-code HTTP status/title overrides; layered over `ExtraOptions.ErrorMapping`. |
| `ErrorReporter` | `nil` | Error reporter hook; nil uses the canonical `hex/log` + `hex/telemetry` reporter, and the provider field wins over `ExtraOptions.ErrorReporter`. Delegate once to `web.DefaultErrorReporter` from a custom hook to avoid double reporting. |
| `ErrorRenderer` | `nil` | Error renderer hook; nil uses problem+json, the provider field wins over `ExtraOptions.ErrorRenderer`, and `hex/site/provider` uses this seam for themed 5xx HTML pages. |

`Assets` is how built frontend output reaches the server. The provider owns the
mount and the `"assets"` binding; `hex/asset` owns serving and URL resolution.
`AssetsFrom` exists so a generated app can pull a configured `hex/disk` disk out
of the container and build the set during `Register`, instead of hard-coding an
OS path. An explicit `Assets` wins over `AssetsFrom`.

With neither field set, the provider binds no `"assets"` and mounts nothing.
That is a valid configuration, not an error: hand-authored files keep going
through `Server.Static`.

Provider order matters. Register `hex/web/provider` before any provider that
resolves `"http"` or `"assets"` during its own `Register`.
`hex/view/provider` resolves `"http"` to install the renderer and, when
`"assets"` is bound, injects the `asset` template func from the same set.

There is no `PublicDir`. A public directory is an `fs.FS` mounted with
`Server.Static`, which also carries the SPA fallback.

The provider also exports `Configs()`, the embedded `server.toml` and
`server.cue` pair. Add it to `config.Provider.Sources` before your own config
directory when you want the defaults and schema layered (see
[[Configuration]]).

## Static serving

`Server.Static` mounts an application-supplied `fs.FS` under a URL prefix
(ADR-0018). Hand-authored files ship inside the binary when the app embeds them;
nothing is read from the working directory unless the app passes `os.DirFS`.

| `StaticOptions` field | Default | Meaning |
|---|---|---|
| `FS` | required | Filesystem to serve. Typically an `embed.FS`. |
| `Prefix` | `"/static/"` | URL prefix. Missing leading or trailing slashes are added. |
| `Cache` | `"no-cache"` | `Cache-Control` applied to served files. |
| `SPAFallback` | `""` | File served with `no-cache` for unmatched paths under the prefix. Empty means unmatched paths 404. |

Behaviour:

- Requests are path-cleaned against a rooted path, so `..` segments collapse and
  cannot escape the FS root.
- Files are served with `http.ServeContent`, so `Range` and
  `If-Modified-Since` work, `Content-Type` comes from the extension, and
  `HEAD` is registered alongside `GET`.
- A directory is treated as a miss, so it falls through to the SPA fallback.
- Real files always win over the fallback. The fallback itself always
  revalidates, because it references content-hashed assets that change beneath
  it.
- With no fallback, an unmatched path under the prefix is a 404.

Give hashed filenames `Cache: "public, max-age=31536000, immutable"` and
unhashed ones the default `no-cache`. The prefix itself does not redirect: a
request to `/static` with the default prefix is a 404, not a 301.

## Built assets

The provider mounts a configured asset set rather than owning a public
directory:

```go
func Web() *webprovider.Provider {
	return &webprovider.Provider{
		Namespace: "server",
		Assets:    assets, // asset.New over a configured disk or asset.FromFS
	}
}
```

The snippet needs `webprovider "github.com/jordanbrauer/hex/web/provider"`; see
[[Assets]] for constructing the set. Prefer `AssetsFrom` when the source is a
container binding — a configured disk rooted at `dist/web`, for example — so no
filesystem path is hard-coded in app code.

`AssetsFrom` runs during `Register`, after the config provider but in the same
phase as every other provider's `Register`. A binding it resolves (a
`hex/disk` disk, for example) must therefore be registered by an earlier
provider. Construction may read the bundler manifest through the source, so a
missing or malformed manifest fails startup rather than the first request.

| Binding | Type | Owner |
|---|---|---|
| `"http"` | `*web.Server` | `hex/web/provider` |
| `"assets"` | `*asset.Assets` | `hex/web/provider`, only when a set is configured |

The set is mounted under `Assets.Prefix()` (default `/assets/`) for `GET` and
`HEAD`, with the cache policy and manifest resolution from [[Assets]]. When
`hex/view/provider` registers after the web provider, templates get the
corresponding `asset` func (see [[Views]]). `hex/site/provider` also reads the
binding — during Boot, when its own `Assets` field is nil — and serves the set
with the theme's assets as a fallback layer (see [[Site engine]]). Without a
configured set none of this appears: `Server.Static` keeps the hand-authored
public files and the SPA fallback.

## Security headers

`web.New` installs a baseline security headers middleware by default
(`DisableSecurityHeaders: true` skips it). The baseline sets
`X-Content-Type-Options: nosniff`, `Referrer-Policy:
strict-origin-when-cross-origin`, and `X-Frame-Options: DENY`, and emits
`Strict-Transport-Security: max-age=31536000` only on HTTPS requests (TLS on the
request, or `X-Forwarded-Proto: https` when `SecurityHeaders.TrustProxy` is
enabled). Headers are set before CORS and before the handler, so preflight and
error responses carry them too. CSP is configurable and omitted by default so
applications opt into their own policy.

```go
srv := web.New(web.Options{
	SecurityHeaders: &web.SecurityHeaders{
		HSTSMaxAge:             12 * time.Hour,
		HSTSIncludeSubDomains:  true,
		TrustProxy:             true, // only behind a trusted TLS-terminating proxy
		ContentSecurityPolicy:  "default-src 'self'",
		ReferrerPolicy:         "no-referrer",
		FrameOptions:           "SAMEORIGIN",
	},
})
```

Set a string field to `"-"` to omit that header, `DisableHSTS` or a negative
`HSTSMaxAge` to disable HSTS, and `DisableSecurityHeaders: true` to skip the
middleware entirely. Never enable `TrustProxy` unless a trusted proxy overwrites
`X-Forwarded-Proto`; otherwise clients can spoof the header.

CORS explicit origins with credentials stay safe: `ValidateCORSConfig` rejects
`*` with `AllowCredentials`, `*` mixed with explicit origins, and malformed
origins with `web.invalid_cors`. `web.New` panics on an invalid config (as Echo's
CORS middleware does); `hex/web/provider` validates during Register and returns
the canonical error instead. CORS preflight requests are handled by the CORS
middleware before session/auth/CSRF middleware and return `204`.
`Options.CORS: true` uses wildcard origins without credentials, and a custom
`UnsafeAllowOriginFunc` bypasses origin-list validation; never reflect `*` with
credentials. CSP is omitted by default so each app sets its own policy.

## Compression

`Options.Compression` installs hex's gzip middleware. It is opt-in and enabled
only through `web.New`, as described under [Configuration](#configuration).

It never pre-sets `Content-Encoding`; the decision happens when the response
commits, from the status and headers the handler has set. That is what makes an
error response safe: a handler that returns an error without writing a body
leaves the response uncommitted, Echo's error handler writes the 500 after the
chain unwinds, and the body is plain identity — never a plaintext 500 that
claims to be gzip.

Skips and side effects:

| Situation | Result |
|---|---|
| Client does not send `Accept-Encoding: gzip` | Identity body; `Vary: Accept-Encoding` is still set. |
| Status below 200, `204`, or `304` | No encoding, and no compression `Vary`. |
| Handler already set `Content-Encoding` | The handler's choice is preserved. |
| `Content-Type: text/event-stream` | Never compressed, so SSE flushes incrementally. |
| `HEAD` request | Never compressed. |
| Declared `Content-Length` below 1024 bytes | Not compressed; the length stays valid. |
| No declared `Content-Length` (chunked/streaming) | Compressed; buffering to decide would break streaming. |
| Compressible media type | `text/*`, JSON, JavaScript, XML and the common `+xml` types, `application/wasm`, `image/svg+xml`. |
| No `Content-Type` set yet | Compressed; the handler may not have sniffed. |
| Other media types (`application/pdf`, images) | Not compressed. |
| Body gzipped | `Content-Length` is dropped (it no longer describes the body). |

`Flush` and `Hijack` pass through to the underlying `http.ResponseWriter`, and
`Unwrap` lets `http.ResponseController` reach it, so streaming endpoints and
websocket upgrades keep working. Gzip writers are pooled; a response that was
committed is finished exactly once.

## Health and readiness

`web.New` mounts two `GET` routes:

| Route | Body | Status |
|---|---|---|
| `/healthz` | `ok` | Always 200 while the process is serving. |
| `/readyz` | `ready` | 200 when `ReadyFn` is nil or returns nil. |

When `ReadyFn` returns an error, `/readyz` responds 503 with the error text as
the body. Liveness answers "is the process up"; readiness answers "should the
load balancer send traffic yet" — a database ping, a cache warm-up, a
migrations-complete flag. Keep `ReadyFn` cheap and non-blocking where possible;
it runs on every probe.

Disable either route with `"-"`, or rename it. The provider maps
`server.health_path` and `server.ready_path` onto the same conventions.

## Error handling

`web.New` installs one shared HTTP error boundary for every route (ADR-0036,
`docs/adr/0036-error-model-and-boundary-handling.md`). Returned errors and
recovered panics follow the same path:

1. **Normalize** through `hex/errors`: canonical `*errors.Error` values keep
   their code/kind/fields/attrs/details; custom `Coded`/`Kind`/`Fielded` errors
   are recognized; plain Go errors become canonical `internal` errors;
   `*echo.HTTPError`, Echo sentinels, and other `HTTPStatusCoder` values keep
   their HTTP status as a transport fallback.
2. **Report once** through the configured `ErrorReporter` (nil uses
   `DefaultErrorReporter`) with canonical error/envelope, rendered problem,
   request metadata (`method`, `path`, `request_id`), trace correlation
   (`trace_id`, `span_id`), optional principal correlation
   (`log.WithPrincipal`), model/action, and for panics the local stack. The
   default reporter emits one structured `hex/log` record with stable
   `error.code`/`error.kind`/`error.message`/`error.retryable`/
   `error.fields`/`error.attrs`/`error.details` fields and records bounded span
   attributes/event plus a `hex.errors` metric through `hex/telemetry` (labels
   `code`/`kind`/`operation`/`model`/`action` only). Cause and stack stay in the
   local log, never the HTTP body, span attributes, or metric labels. Adapters
   and middleware do not log the error separately.
3. **Render** RFC 9457 `application/problem+json` (or the configured
   `ErrorRenderer`).

The shared response shape is:

```json
{
  "type": "about:blank",
  "title": "Validation Failed",
  "status": 422,
  "detail": "model Widget action store: validation failed: name: name is required",
  "instance": "/widgets",
  "code": "invalid_argument",
  "kind": "invalid_argument",
  "retryable": false,
  "fields": [
    { "field": "name", "path": ["name"], "code": "required", "message": "name is required" }
  ],
  "attrs": { "sku": "A-1" },
  "details": { "hint": "retry later" },
  "model": "Widget",
  "action": "store",
  "request_id": "req-123",
  "trace_id": "0102030405060708090a0b0c0d0e0f10"
}
```

Only the wire-safe `hex/errors.ErrorEnvelope` fields are projected: no Go
cause chains, stacks, internal-only attributes, or `Internal` messages. An
`errors.Internal` or plain Go error always renders the generic `internal error`
detail.

Default status/title mapping:

| Kind | Status | Title |
|---|---|---|
| `invalid_argument` (no fields) | 400 | `Bad Request` |
| `invalid_argument` with fields | 422 | `Validation Failed` |
| `unauthorized` | 401 | `Unauthorized` |
| `forbidden` | 403 | `Forbidden` |
| `not_found` | 404 | `Not Found` |
| `conflict` | 409 | `Conflict` |
| `rate_limited` | 429 | `Too Many Requests` |
| `timeout` | 504 | `Gateway Timeout` |
| `unavailable` | 503 | `Service Unavailable` |
| `internal` / unknown | 500 | `Internal Server Error` |

Application-specific codes map explicitly through `Options.ErrorMapping` (or
`web/provider.Provider.ErrorMapping` / `Server.SetErrorMapping`):

```go
srv := web.New(web.Options{
	ErrorMapping: map[errors.Code]web.ErrorMapping{
		"widget.out_of_stock": {Status: http.StatusGone, Title: "Out of Stock"},
	},
	ErrorReporter: func(report web.ErrorReport) {
		// report.Error, report.Envelope, report.Problem, report.Context
		// Custom audit work runs once here, then delegate to the default
		// hex/log + hex/telemetry reporter without reporting twice.
		web.DefaultErrorReporter(report)
	},
})
```

`ErrorReport.Context` also carries `Principal` from `log.WithPrincipal` on the
request context; `RequestContext` is the request context used for
trace-correlated logging and span recording. A custom reporter replaces the
default, so calling `web.DefaultErrorReporter` (or `log.ReportError`) once is
the way to augment rather than duplicate reporting. The task-oriented walkthrough
is in [[Handle and report errors]].

Transport fallbacks from Echo (`echo.ErrNotFound`, `NewHTTPError`, custom
`HTTPStatusCoder`) keep their status and expose only their explicit message or
the status text, never a wrapped cause. A custom mapping wins over both kind
defaults and transport status; a status-only mapping derives its title from the
new status, and a title-only mapping keeps the kind-derived status.

**Panics.** Unless `DisableRecover` is true, hex replaces Echo's stock `Recover`
middleware. A recovered panic becomes a canonical `internal` error with a
generic public response and the panic text/stack retained only in the local
report. `DisableRecover` skips recovery (the panic reaches `net/http`), while
the normal error handler still renders returned errors as problem+json.

**HEAD and no-content.** HEAD error responses carry the status and
`Content-Type: application/problem+json` with no body; a mapped 204/304 error
status writes no body too. A handler that already committed a response keeps
its committed status/body (the commit rule); the error is still reported.

**Renderer override.** `ErrorRenderer` runs after normalization/reporting and
before the default writer. Returning true means the renderer wrote the response;
returning false falls back to problem+json. `hex/site/provider` uses this seam
to render its theme's `500` page for 5xx responses while delegating
normalization and reporting to this boundary. The default error boundary reports
errors, so a raw Echo controller returning an error gets the same problem+json
behavior as a model route.

Error responses from a handler that already started writing cannot change the
status or add headers — the commit rule again. Validate, authorize, and resolve
dependencies before the first write.

## Example

This program starts a server on a free port, calls the health route and a
parameterised route, then shuts it down. It is a real listener, not a recorder:

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/web"
)

// freePort asks the kernel for an unused port, then releases it. A real
// service uses a fixed address; examples need a port that is free in CI.
func freePort() string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}

	addr := l.Addr().String()
	_ = l.Close()

	return addr
}

func main() {
	srv := web.New(web.Options{
		Address:       freePort(),
		DisableLogger: true, // keep this example's output deterministic
	})

	srv.Echo().GET("/hello/:name", func(c *echo.Context) error {
		return c.String(http.StatusOK, "hi "+c.Param("name"))
	})

	go func() {
		if err := srv.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			panic(err)
		}
	}()

	base := "http://" + srv.Address()

	// Wait for the accept loop. A real service waits on /readyz instead.
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if resp, err := http.Get(base + "/healthz"); err == nil {
			_ = resp.Body.Close()

			break
		}
	}

	for _, path := range []string{"/healthz", "/hello/hex"} {
		resp, err := http.Get(base + path)
		if err != nil {
			panic(err)
		}

		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()

		fmt.Printf("GET %s -> %d %q\n", path, resp.StatusCode, body)
	}

	// The example's client holds a keep-alive connection; close it so the
	// graceful drain can finish immediately.
	http.DefaultClient.CloseIdleConnections()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		panic(err)
	}

	fmt.Println("shutdown complete")
}
```

```text
GET /healthz -> 200 "ok"
GET /hello/hex -> 200 "hi hex"
shutdown complete
```

Static serving and compression work the same way without a listener — drive the
Echo instance directly:

```go
package main

import (
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing/fstest"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/web"
)

func serve(srv *web.Server, path string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	rec := httptest.NewRecorder()
	srv.Echo().ServeHTTP(rec, req)

	return rec
}

func main() {
	dist := fstest.MapFS{
		"css/app.css": {Data: []byte("body { color: rebeccapurple; }\n")},
		"index.html":  {Data: []byte("<div id=app></div>\n")},
	}

	srv := web.New(web.Options{DisableLogger: true})
	if err := srv.Static(web.StaticOptions{
		FS:          dist,
		Cache:       "public, max-age=31536000, immutable",
		SPAFallback: "index.html",
	}); err != nil {
		panic(err)
	}

	rec := serve(srv, "/static/css/app.css", nil)
	fmt.Printf("asset %d %q cache=%q\n", rec.Code, rec.Body.String(), rec.Header().Get("Cache-Control"))

	rec = serve(srv, "/static/settings/profile", nil)
	fmt.Printf("fallback %d %q cache=%q\n", rec.Code, rec.Body.String(), rec.Header().Get("Cache-Control"))

	zipped := web.New(web.Options{
		Compression:      true,
		DisableLogger:    true,
		DisableRequestID: true, // keep this example's output deterministic
	})
	zipped.Echo().GET("/json", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"data": strings.Repeat("hex-", 400)})
	})
	zipped.Echo().GET("/boom", func(c *echo.Context) error {
		return fmt.Errorf("kaboom")
	})

	rec = serve(zipped, "/json", map[string]string{"Accept-Encoding": "gzip"})
	gz, _ := gzip.NewReader(rec.Body)
	body, _ := io.ReadAll(gz)
	fmt.Printf("compressed %d encoding=%q vary=%q body=%.12q...\n", rec.Code, rec.Header().Get("Content-Encoding"), rec.Header().Get("Vary"), body)

	rec = serve(zipped, "/boom", map[string]string{"Accept-Encoding": "gzip"})
	fmt.Printf("error %d encoding=%q body=%q\n", rec.Code, rec.Header().Get("Content-Encoding"), strings.TrimSpace(rec.Body.String()))
}
```

```text
asset 200 "body { color: rebeccapurple; }\n" cache="public, max-age=31536000, immutable"
fallback 200 "<div id=app></div>\n" cache="no-cache"
compressed 200 encoding="gzip" vary="Accept-Encoding" body="{\"data\":\"hex"...
error 500 encoding="" body="{\"type\":\"about:blank\",\"title\":\"Internal Server Error\",\"status\":500,\"detail\":\"internal error\",\"instance\":\"/boom\",\"code\":\"internal\",\"kind\":\"internal\",\"retryable\":false}"
```

## Failure modes

| Situation | Result |
|---|---|
| `Start` cannot bind the address | Returns the listener error (`net.OpError`, usually `EADDRINUSE`). The provider logs it and reports it from `Shutdown`. |
| `Start` returns after a normal `Shutdown` | `http.ErrServerClosed`; treat it as success. |
| `Shutdown` context expires | Returns the context error. The listener is already closed; connections still draining are not forcibly closed. |
| `Static` without `StaticOptions.FS` | `web: StaticOptions.FS is required`. |
| `Static` request for a missing file, no fallback | 404. |
| `Static` traversal attempt (`..`, encoded `..%2f`) | Collapses to a path inside the FS root; it cannot escape it. The collapsed name may still match a root-level file. |
| `Static` request for a directory | Treated as a miss; falls through to the SPA fallback or 404. |
| Handler panics, `DisableRecover` false | 500 `application/problem+json` (`internal`, generic detail), reported once with local stack; server keeps serving. |
| Handler panics, `DisableRecover` true | The panic reaches `net/http`, which closes the connection and logs to stderr. Returned errors still render problem+json. |
| Handler returns an error | Normalized to problem+json with kind/custom status and title; reported once. |
| Handler maps a code with `ErrorMapping` | Mapping status/title wins over kind defaults and Echo transport status. |
| HEAD request or mapped 204/304 error | Status and headers, no body. |
| Handler errors under compression | Plaintext problem+json body with no `Content-Encoding`. |
| CORS not enabled | No `Access-Control-*` headers on any response. |
| `ReadyFn` returns an error | 503 with the error text as the body. |
| Route registered after `Start` while serving | Usually routed, but the registration races Echo's trie; register routes before the listener starts. |

## Threading and ownership

- The `Server` is safe to use concurrently once it is serving. `Echo()` is a
  plain accessor for the underlying instance.
- Echo's router is not safe to mutate concurrently with dispatch. Do all route
  and middleware registration before `Start`.
- The gzip writer pool is guarded by `sync.Pool`; per-request state lives on the
  request's writer, so requests do not share encoding state.
- The `Server` creates the listener and owns it. `Shutdown` (or the provider's
  `Shutdown`) is the only correct way to stop it; abandoning `Start`'s goroutine
  leaks the listener.
- `Server` does not own the handler graph. Anything a handler allocates — a
  database handle, a client — is owned by the provider that built it.
- The request logger writes through the process-wide `hex/log` logger; see
  [[Logging]] for the level and output contract.

## Migrating from Echo v4

Echo v5 is a breaking release; hex exposes it without a compatibility layer.
The changes consumers feel most often:

- **Import path.** Replace `github.com/labstack/echo/v4` with
  `github.com/labstack/echo/v5` (and the matching `/middleware` package).
- **Handler signatures.** `echo.Context` is now a concrete struct, so every
  handler and middleware takes `*echo.Context`:
  `func(c *echo.Context) error` instead of `func(c echo.Context) error`.
- **Response access.** `c.Response()` returns `http.ResponseWriter`. Use
  `echo.UnwrapResponse(c.Response())` when you need the `*echo.Response` fields
  (`Status`, `Size`, `Committed`), or call `c.SetResponse(writer)` to wrap it.
- **Error handling.** `HTTPErrorHandler` now has the signature
  `func(c *echo.Context, err error)`. `echo.NewHTTPError` takes a string
  message. Predefined errors like `echo.ErrNotFound` are sentinels that
  implement `HTTPStatusCoder` rather than `*echo.HTTPError`; get a status with
  `echo.StatusCode(err)` instead of a `*echo.HTTPError` type assertion.
- **Renderers.** `echo.Renderer` is now
  `Render(c *echo.Context, w io.Writer, templateName string, data any) error`
  (context first). `view.Engine.Render` implements the v5 signature.
- **Form helpers.** `c.FormParams()` is now `c.FormValues()`; the generic
  `FormParam*` helpers were renamed to `FormValue*`.
- **CORS config.** Echo v5 requires `AllowOrigins` (or
  `UnsafeAllowOriginFunc`) on `CORSConfig`. `web.Options` fills an empty
  `AllowOrigins` with `["*"]` and uses `CORS("*")` for the stock config.
- **Start/Shutdown.** Echo v5 removed `Echo.Shutdown` and moved server
  configuration/graceful shutdown to `StartConfig` (leaving `Echo.Start` as a
  minimal demo helper); `web.Server` keeps its `Start()`/`Shutdown(ctx)` methods
  over its own `*http.Server`, so app and provider lifecycle code is unchanged.

Scaffolded controllers and templates emit `*echo.Context` handlers on the v5
import. Regenerate or edit existing controllers accordingly.

## References

- GoDoc: [`hex/web`](https://pkg.go.dev/github.com/jordanbrauer/hex/web),
  [`hex/web/provider`](https://pkg.go.dev/github.com/jordanbrauer/hex/web/provider)
- Upstream: [Echo documentation](https://echo.labstack.com/docs)
- ADR-0006 (`docs/adr/0006-web-scope-medium.md`) — why the scope is a server plus
  the standard middleware, not a routing convention.
- ADR-0018 (`docs/adr/0018-hex-web-static-and-compression.md`) — embedded static
  serving, the header-commit rule, and the streaming-safe compression contract.
- ADR-0036 (`docs/adr/0036-error-model-and-boundary-handling.md`) — canonical
  error model and shared HTTP error/recovery boundary.
- Tests: `web/web_test.go`, `web/error_test.go`, `web/error_report_test.go`, `web/static_test.go`,
  `web/compress_test.go`
- Guide: [[Install and scaffold your first project]] — `hex init --web`
  scaffolds the server, the routes provider, and `config/server.toml`.
- Example: `examples/swapi/app/provider/routes.go` registers routes on a
  provider-built server; `examples/swapi/app/controller/controllers.go` renders
  through [[Views]].
- Related: [[Providers]], [[Container]], [[Configuration]], [[Logging]],
  [[Views]], [[Assets]], [[Model HTTP and OpenAPI]],
  [[Threat model and security checklist]]
