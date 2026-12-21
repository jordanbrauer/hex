# ADR 0006 — hex/web is medium-scope: server + standard middleware (Echo v5)

- **Status:** Accepted (updated for Echo v5 in TASK-98)
- **Package:** `github.com/jordanbrauer/hex/web`

## Decision

`hex/web` wraps `labstack/echo/v5` and ships:

- an `*echo.Echo` service exposed via a provider,
- hex-standard middleware (request ID, structured logging, panic recovery, CORS),
- health/readiness endpoints,
- graceful shutdown wired to `app.Shutdown` via the `Shutdowner` interface.

Consumers register their own routes, handlers, and additional middleware. hex does not scaffold a controller/router directory convention (that stays app-specific — the bot's `web/controller/<name>/get.go` layout is one valid convention, not the only one).

**Amendment (2026-12-21):** `hex make controller` now scaffolds `app/controller/<pkg>.go` and wires the `// hex:routes` marker, so the app-level controller convention does exist as generator scaffolding; hex/web itself still prescribes nothing.

We rejected the "thin" alternative because every hex service needs the same middleware stack; making it opt-in guarantees drift. We rejected "thick" because the moment hex prescribes routing conventions, we lock in one app's shape and make hex less attractive to future consumers with different HTTP shapes.

### Echo v5

TASK-98 upgraded the wrapper from Echo v4 to Echo v5. Huma and the original
`hex/api` Huma-wrapper plan (decision-17) were later superseded by the
model-first HTTP/OpenAPI adapter in ADR-0029 and ADR-0030; Echo v5 remains the
HTTP server baseline, and Huma is not a framework dependency. Echo v5 changes `Context` from an interface
to a concrete struct and reshapes several middleware and response contracts, so
this is a breaking change for hex consumers and scaffolded apps. There is no
alias or compatibility layer: `Server.Echo()` returns the v5 `*echo.Echo`, and
the scaffolded templates and examples emit v5 handlers.

### Consumer migration note (Echo v4 → v5)

- **Import path.** Replace `github.com/labstack/echo/v4` with
  `github.com/labstack/echo/v5` (and `/middleware` with `/v5/middleware`).
- **Handlers and middleware.** `echo.Context` is a struct, so signatures take
  `*echo.Context`: `func(c *echo.Context) error`. Update every controller,
  route, and middleware closure.
- **Response access.** `c.Response()` returns `http.ResponseWriter`. Use
  `echo.UnwrapResponse(c.Response())` for `*echo.Response` fields (`Status`,
  `Size`, `Committed`), or `c.SetResponse` to wrap the writer.
- **Error handling.** `HTTPErrorHandler` is now
  `func(c *echo.Context, err error)`. `echo.NewHTTPError` takes a string
  message. Predefined errors (`echo.ErrNotFound`, …) are `HTTPStatusCoder`
  sentinels rather than `*echo.HTTPError`; use `echo.StatusCode(err)` instead of
  a type assertion.
- **Renderers.** `echo.Renderer` is now
  `Render(c *echo.Context, w io.Writer, templateName string, data any) error`
  (context first). `view.Engine.Render` implements the v5 form.
- **Form helpers.** `c.FormParams()` is now `c.FormValues()`; the generic
  `FormParam*` helpers were renamed to `FormValue*`.
- **CORS config.** Echo v5 requires `AllowOrigins` (or
  `UnsafeAllowOriginFunc`). `web.Options` defaults an empty `AllowOrigins` to
  `["*"]`; the stock `CORS: true` path uses `CORS("*")`.
- **Start/Shutdown.** Echo v5 removed `Echo.Shutdown` and moved server
  configuration/graceful shutdown to `StartConfig` (leaving `Echo.Start` as a
  minimal demo helper). `web.Server` keeps `Start()`/`Shutdown(ctx)` over its
  own `*http.Server`, so app and provider lifecycle code is unchanged.

## Context

The framework needs one place that owns the HTTP server, the shared middleware
stack, health probes, and the graceful drain, without dictating app layout.
The Echo v5 upgrade keeps that scope unchanged; Huma was originally expected to
use the v5 adapter but was later dropped from the model HTTP/OpenAPI direction
(ADR-0029) and removed from the model HTTP adapter contract (ADR-0030). Echo v5's simplified server lifecycle moved startup configuration
out of the `Echo` struct into `StartConfig`; `hex/web` retains its own
`Start`/`Shutdown` surface by owning the `*http.Server`, preserving the
provider lifecycle contract.

## Consequences

- Every HTTP handler and middleware in hex and its consumers uses
  `*echo.Context` and the `echo/v5` import path.
- `web.Server.Echo()` exposes the v5 server; `view.Engine.Render` satisfies the
  v5 `echo.Renderer` interface.
- Existing v4 handlers, custom error handlers, renderers, and form-helper calls
  do not compile unchanged — migrate using the checklist above.
- The wrapper stays thin: `Echo()` remains the escape hatch, `Options` owns the
  hex-standard middleware order, and `hex/web/provider` still wires startup and
  shutdown through the `Shutdowner` lifecycle.
- The model HTTP/OpenAPI adapter (`hex/model/http`, ADR-0030) targets Echo v5
  directly through `Server.Echo()` and has no Huma dependency or docs route.
