---
title: Handle and report errors
summary: "Define canonical Go and Lua errors once, map them at each boundary, report each failure once to logs and telemetry with stable attributes, and keep causes, stacks, and internal details out of public payloads."
aliases: [error handling guide, errors guide, report errors, observability errors, error reporting]
tags: [guides, errors, observability]
owner: "@jordanbrauer"
verified_until: 2027-06-17
---

# Handle and report errors

Hex gives every layer one error vocabulary: an app defines an error once, the
boundary that owns the failure normalizes and reports it once, and every
transport projects the same wire-safe envelope. The exact contract lives in
[[Errors]]; this guide is the task path from a domain sentinel to HTTP, Lua,
MCP, REPL, BDD, logs, traces, and metrics.

The rule of thumb is:

```text
domain code returns a canonical error   (no transport imports)
  -> boundary normalizes + maps/reports/renders once
    -> projections serialize only code/kind/message/fields/public attrs/details/retryable
```

Cause chains, stacks, and internal-only attributes stay local. Wire payloads
(HTTP `problem+json`, MCP structured content, Lua error tables) never carry
them; local diagnostic surfaces such as logs and BDD failure text retain the
detail operators need.

## Before you start

- Go 1.26 or newer and this repository on disk.
- A scratch module that imports the checkout, because its pseudo-version is not
  on the module proxy:

```bash
mkdir errdemo && cd errdemo
go mod init example.com/errdemo
go mod edit -require=github.com/jordanbrauer/hex@v0.0.0
go mod edit -replace github.com/jordanbrauer/hex=/path/to/hex
```

Use an absolute path if the checkout is not a sibling directory. The examples
below ran against this tree; paste each program into its own subdirectory under
the module and run `go mod tidy` once.

## Define a domain error once

Use a kind helper for the simple path. It returns an immutable `*errors.Error`
value that implements Go's `error`, so you return it like any other error:

```go
var ErrOutOfStock = errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}")
```

The kind helper already supplies the bounded `Kind`, a default retryability
hint, and a default HTTP mapping. `Invalid`, `Unauthorized`, `Forbidden`,
`NotFound`, `Conflict`, `RateLimited`, `Timeout`, `Unavailable`, and `Internal`
cover the taxonomy; the full table is on [[Errors]]. You do not need a global
registry, a schema, or one generated function per code.

## Attach context without formatting the message

`With` takes `slog`-style key/value pairs, `WithFields` attaches structured
validation errors, `WithDetail` attaches explicitly public extension data, and
`Wrap` attaches a local cause. Every builder returns a new copy; the sentinel is
safe to reuse concurrently.

This complete program builds one failure with public and local metadata and
prints its wire-safe envelope:

```go
package main

import (
	"fmt"

	"github.com/jordanbrauer/hex/errors"
)

var ErrOutOfStock = errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}")

func main() {
	err := ErrOutOfStock.
		With("sku", "A-1", "requested", 3, "available", 1).
		WithFields(errors.FieldError{Field: "sku", Code: "min", Message: "must order at least one"}).
		WithDetail("hint", "reduce quantity").
		WithInternal("warehouse_secret", "hunter2").
		Wrap(fmt.Errorf("reservation failed"))

	env := errors.EnvelopeOf(err)
	fmt.Println("code:", env.Code)
	fmt.Println("kind:", env.Kind)
	fmt.Println("message:", env.Message)
	fmt.Println("retryable:", env.Retryable)
	fmt.Println("sku:", env.Attrs["sku"], "hint:", env.Details["hint"])
	fmt.Println("is sentinel:", errors.Is(err, ErrOutOfStock))
}
```

Run it:

```bash
go run ./envelope
```

```text
code: widget.out_of_stock
kind: conflict
message: insufficient stock for A-1
retryable: false
sku: A-1 hint: reduce quantity
is sentinel: true
```

What this demonstrates:

- `{sku}` in the template is filled from the typed attributes, while the
  attributes stay structured metadata (`env.Attrs`, `env.Details`).
- `WithInternal` participates in local rendering and logs, but never appears in
  an `ErrorEnvelope`.
- `errors.Is(err, ErrOutOfStock)` compares by code/definition equality, so
  sentinel checks survive wrapping and reconstruction.
- `errors.EnvelopeOf(err)` drops the cause and internal attribute; the public
  envelope only has `code`, `kind`, `message`, `fields`, public `attrs`/`details`,
  and `retryable`.

### Visibility, details, and retryability

- Non-internal kinds default to public visibility: the rendered message,
  public attributes, public details, and fields reach the envelope.
- `errors.Internal` (and plain `fmt.Errorf` errors after normalization) default
  to internal visibility: the public message becomes the generic
  `internal error`, and attributes, details, and fields are suppressed. The
  full local rendering remains available to logs and tests.
- `Public()`, `Internal()`, or `WithVisibility(...)` override visibility.
- `Retryable(true|false)` overrides the kind default. `rate_limited`, `timeout`,
  and `unavailable` are retryable by default.
- Put secrets in `WithInternal` (or leave them in the local Go cause), never in
  `With` or `WithDetail`.

## Map errors at the HTTP boundary

`hex/web` installs one shared error boundary for every route. Returned errors
and recovered panics normalize through `hex/errors`, report once, and render RFC
9457 `application/problem+json`; see [[HTTP server]]. Kinds supply default
statuses and titles, and an app maps its own codes explicitly through
`ErrorMapping`:

```go
srv := web.New(web.Options{
	DisableLogger:    true,
	DisableRequestID: true,
	ErrorMapping: map[errors.Code]web.ErrorMapping{
		"widget.out_of_stock": {Status: http.StatusGone, Title: "Out of Stock"},
	},
	ErrorReporter: func(report web.ErrorReport) {
		// Custom audit work runs once here; delegate to the canonical
		// hex/log + hex/telemetry reporter without reporting twice.
		web.DefaultErrorReporter(report)
	},
})

srv.Echo().GET("/reserve", func(*echo.Context) error {
	return ErrOutOfStock.With("sku", "A-1", "requested", 3, "available", 1)
})
```

Serving `GET /reserve` through the handler (the example uses
`httptest.NewRecorder`) produces:

```text
status: 410
content-type: application/problem+json
body: {"type":"about:blank","title":"Out of Stock","status":410,"detail":"insufficient stock for A-1","instance":"/reserve","code":"widget.out_of_stock","kind":"conflict","retryable":false,"attrs":{"available":1,"requested":3,"sku":"A-1"}}
```

`Options.ErrorReporter` is the injection seam. Leaving it `nil` uses
`web.DefaultErrorReporter`; setting a custom reporter **replaces** it, so call
`web.DefaultErrorReporter(report)` once if you want to keep the default logging
and telemetry alongside your own work. The request logger writes only the
access line and does not repeat error details.

To render an HTML error page instead of problem+json, set an `ErrorRenderer`.
Returning `false` falls back to the shared problem writer; returning `true`
means you wrote the response:

```go
srv.SetErrorRenderer(func(c *echo.Context, problem web.Problem, report web.ErrorReport) bool {
	if problem.Status < http.StatusInternalServerError {
		return false
	}

	c.Response().Header().Set(echo.HeaderContentType, echo.MIMETextHTMLCharsetUTF8)
	_ = c.String(problem.Status, "<h1>"+problem.Title+"</h1>")

	return true
})
```

Providers compose the same hooks instead of calling `web.New` directly:

```go
webprovider.Provider{
	ErrorMapping: map[errors.Code]web.ErrorMapping{
		"widget.out_of_stock": {Status: http.StatusGone, Title: "Out of Stock"},
	},
	ErrorReporter: func(report web.ErrorReport) {
		web.DefaultErrorReporter(report)
	},
	ErrorRenderer: func(c *echo.Context, problem web.Problem, report web.ErrorReport) bool {
		return false // keep the shared problem+json writer
	},
}
```

`hex/site/provider` uses the renderer seam: a theme's `500` template renders 5xx
responses as HTML while normalization, `web.DefaultErrorReporter` reporting, and
every non-5xx response stay on the shared problem+json boundary. `hex/web/provider`
and `hex/web.Options` both expose `ErrorMapping`, `ErrorReporter`, and
`ErrorRenderer`; provider fields layer over `ExtraOptions`.

## Speak errors from Lua

`require("errors")` mirrors the Go kind helpers in `snake_case` and installs
through `hex/lua/provider` (and into every `hex/bdd/lua` suite environment).
Lua error values are immutable structured tables with `code`, `kind`,
`message`, `attrs`, `fields`, `details`, `retryable`, and `visibility`, plus
metatable methods. This program runs the full path — construct, `:with`,
`errors.is`, `:wrap`, and `errors.raise`:

```go
package main

import (
	errorslua "github.com/jordanbrauer/hex/errors/lua"
	hexlua "github.com/jordanbrauer/hex/lua"
)

func main() {
	env := hexlua.New()
	defer func() { _ = env.Close() }()

	if err := errorslua.New(errorslua.Bindings{}).Install(env); err != nil {
		panic(err)
	}

	script := `
local errors = require("errors")

local ErrOutOfStock = errors.conflict(
  "widget.out_of_stock",
  "insufficient stock for {sku}"
)

local err = ErrOutOfStock:with{
  sku = "A-1",
  requested = 3,
  available = 1,
}

print(tostring(err))
print(err.code, err.kind, err.retryable)
print(errors.is(err, ErrOutOfStock), errors.is(err, "widget.out_of_stock"))
print(err.attrs.sku)

local wrapped = err:wrap(errors.invalid("widget.bad_sku", "bad sku {sku}"):with{ sku = "A-1" })
local ok, raised = pcall(function()
  errors.raise(wrapped)
end)
print(ok, raised.code, raised.kind, tostring(raised))
`

	if err := env.ExecString(script, "errors_demo.lua"); err != nil {
		panic(err)
	}
}
```

```text
insufficient stock for A-1
widget.out_of_stock	conflict	false
true	true	nil
A-1
false	widget.out_of_stock	conflict	insufficient stock for A-1
```

The `errors` module is fixed descriptor API; app-specific codes are runtime
values (`errors.conflict(code, message, options?)`), not generated functions.
`options` accepts `kind`, `fields`, `attrs`, `details`, `retryable`, and
`visibility`. `:with(attrs)` and `:wrap(cause)` return new tables and never
mutate the original.

### The string-to-table ABI change and raw errors

Module functions keep the `(value, err)` tuple, but `err` is now a structured
error table (or `nil`), not a string. This is a deliberate pre-1.0 ABI change:

```lua
-- Works before and after:
if err ~= nil then
  print(tostring(err))
end

-- Old string code must migrate to a field or rendering:
-- string.find(err, "stock")       -- no longer valid
string.find(tostring(err), "stock") -- valid
local code = err.code               -- valid
```

Conversion goes both ways through `hex/lua`'s `ErrorInfoOf`, `ErrorToLua`,
`ErrorInfoToLua`, and `ErrorFromLua`; a Go handler returning a canonical error
becomes `(nil, errTable)`, and a returned or raised structured table becomes a
canonical Go error with its metadata intact (including a wrapped `:wrap` cause).
Plain Lua `error("msg")`, runtime failures, and Go callback panics cannot carry
structure: they become canonical internal errors (`lua.raw`, `lua.runtime`,
`lua.callback_panic`, `lua.recovered_panic`) with a generic public message and a
local Lua traceback or Go stack.

### Trusted Lua, panic limits, and ownership

- Lua is trusted server-side code (decision-6); it is not an untrusted sandbox.
- Protected calls plus a last-resort recover catch Lua errors and Go callback
  panics at hex Lua boundaries, but **cannot** catch infinite loops, OOM, fatal
  runtime errors, or unsynchronized shared-state corruption. Bound work with
  execution budgets or process isolation.
- An `*lua.LState` is not goroutine-safe. Access is serialized or owned per
  environment: REPL uses its invoke lock, each BDD suite owns a fresh
  environment, and `view/lua` pools one state per concurrent render. Async event
  or actor handlers must not call Lua directly without an owner loop or
  serialized executor.
- `errors.raise` raises the error table itself so protected-call boundaries
  extract metadata instead of stringifying it. A malformed argument returns a
  structured `invalid_argument`/`internal` error tuple or raised table; it does
  not panic.

## Report once to logs and telemetry

Every boundary reports one error once through the canonical reporter. The
default in `hex/log` is `log.ReportError(ctx, report)`, which logs one structured
record and records one bounded span update/event and one `hex.errors` metric
through `hex/telemetry`. `log.NewErrorReport(ctx, err)` builds the
transport-neutral record; set `Operation`, `LogMessage`, correlation, and local
diagnostics before reporting.

```go
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/log"
)

func main() {
	log.Init(log.WithLevel(log.InfoLevel), log.WithoutStyles())
	log.SetOutput(os.Stdout)

	ctx := log.WithPrincipal(context.Background(), "user-42")

	err := errors.NotFound("widget.not_found", "widget {id} is missing").
		With("id", "w-9").
		WithDetail("hint", "check the id").
		WithInternal("sql", "SELECT * FROM widgets").
		Wrap(fmt.Errorf("query failed"))

	report := log.NewErrorReport(ctx, err)
	report.LogMessage = "widget lookup failed"
	report.Operation = "service.widget.get"
	report.Correlation.RequestID = "req-123"

	log.ReportError(ctx, report)
}
```

```text
ERRO widget lookup failed error.code=widget.not_found error.kind=not_found error.message="widget w-9 is missing" error.retryable=false error.operation=service.widget.get error.attrs=map[id:w-9] error.details="map[hint:check the id]" request_id=req-123 principal=user-42 error.cause="widget w-9 is missing: query failed"
```

The stable fields are:

| Field | Where | Notes |
|---|---|---|
| `error.code`, `error.kind` | log, span attributes/event, metric labels (`code`/`kind`) | Stable canonical metadata. |
| `error.message` | log only | Wire-safe rendered envelope message. |
| `error.retryable` | log, span attributes/event | Effective retryability hint. |
| `error.fields`, `error.attrs`, `error.details` | log only | Safe structured metadata. Never metric labels or span attributes. |
| `error.operation`, `error.model`, `error.action` | log, span attributes/event, metric labels | Bounded context: boundary operation plus model/action when model-scoped. |
| `error.recovered` | log, span attributes/event | `true` for recovered panics. |
| `request_id`, `trace_id`, `span_id`, `principal` | log; `request_id`/`trace_id` also in HTTP problem correlation; `span_id`/`principal` log only | Local correlation. `log.WithPrincipal` attaches a principal (the auth guards set it automatically for authenticated requests); HTTP request ID and trace context are captured by the boundary. None are metric labels or span attributes. |
| `error.cause` | log only | Local cause text, never public, span, or metric metadata. |
| `error.stack` | log only | Local Go stack or Lua traceback, never public, span, or metric metadata. |

Traces receive only bounded attributes (`error.code`, `error.kind`,
`error.retryable`, `error.operation`, `error.model`, `error.action`,
`error.recovered`) plus an `error` span event; error severity also sets span
status to error, while warn severity (HTTP 4xx) leaves it unset. Metrics use one
counter `hex.errors` with bounded labels `code`, `kind`, `operation`, `model`,
and `action`. Messages, fields, public attributes/details, causes, stacks,
request IDs, trace IDs, and principals are never metric labels, so cardinality
and secret leakage stay bounded.

`telemetry.RecordError(ctx, report)` is the lower-level telemetry-only helper;
`log.ReportError` calls it after writing the log record. Boundaries with an
injectable reporter are:

| Boundary | Operation | Hook |
|---|---|---|
| HTTP (`hex/web`) | `http.request` | `web.Options.ErrorReporter` / `web.DefaultErrorReporter` |
| Model MCP projection (`hex/model/mcp`) | `mcp.tool` | `modelmcp.Options.ErrorReporter` |
| REPL evaluation/callback (`hex/repl/lua`, `hex/lua/repl`) | `repl.evaluate`, `repl.callback` | default canonical reporter |
| Lua BDD steps/validation (`hex/bdd/lua`) | `bdd.step`, `bdd.validate` | `bddlua.WithErrorReporter` |
| Site hook actions (`hex/site/hooks`) | `site.hook` | default canonical reporter |
| Site preview reload (`hex/site/preview`) | `site.reload` | default canonical reporter |

Injection replaces the default: a custom `ErrorReporter` is called once
instead of `log.ReportError`. To keep the default behavior, call
`log.ReportError` (or `web.DefaultErrorReporter` inside the HTTP hook) once from
your reporter rather than adding a second logger. Adapters render and return
errors instead of logging independently, so HTTP, MCP, REPL, BDD, and view/site
Lua boundaries each produce one report.

## Project the same error on every surface

The same canonical metadata drives every surface:

| Surface | Projection |
|---|---|
| HTTP (`hex/web`, `hex/model/http`) | RFC 9457 `application/problem+json` with `code`, `kind`, `detail`, `fields`, public `attrs`/`details`, `retryable`, model/action, request ID, trace ID; optional `ErrorRenderer` for HTML. |
| MCP (`hex/model/mcp`) | `IsError: true` tool result whose `structuredContent` and JSON text fallback carry the wire-safe `ErrorEnvelope` plus `model`/`action`. |
| REPL (`hex/repl`, `hex/repl/lua`, `hex/lua/repl`) | Compact `ErrorView` (code/kind/message/fields/attrs/details/model/action) in the transcript; internal/plain errors keep their locally rendered message text, but cause chains and tracebacks go to logs/telemetry and never the transcript. |
| BDD (`hex/bdd/lua`) | Local test-failure text with code/kind/message, fields, public attrs/details, step expression, scenario context, and the local traceback; also reported once through the canonical reporter. |
| CLI (`hex/model/cli`) | Errors bubble to Cobra with canonical metadata intact; exit-code/hint rendering is intentionally not owned by the error model yet. |
| Lua (`hex/lua`) | Structured error tables with code/kind/message/fields/attrs/details/retryable/visibility; raw Lua errors and Go panics become generic internal errors with local traceback. |

### Panic and recover boundaries

Return errors from domain code; do not recover panics to hide bugs. Recover
only at process or transport boundaries: HTTP requests, MCP tool calls, Lua
protected calls and stored callbacks, BDD steps, and top-level CLI/runner
edges (ADR-0036/doc-15). A recovered panic becomes a canonical `internal` error
with the generic public message `internal error`, while the panic text and
stack stay in local logs/reports.

Implemented today: HTTP owns one shared recovery middleware — a panic becomes
an internal error with a local stack, flows through the same reporter, and
renders `problem+json` (or the configured renderer), while `DisableRecover`
opts out of recovery and returned errors still use the error boundary.
`hex/model/mcp` recovers a panicking action into a generic internal tool result
and reports it once with local stack. Lua protected calls, REPL command/keymap/
hook/evaluator panics, and BDD Lua step panics become canonical internal errors
rather than crashing the UI or test process. `recover` cannot catch infinite
loops, OOM, fatal runtime errors, or unsynchronized shared-state corruption.

Queue/cron/job handlers recover panics into plain errors or log lines today,
`hex/events` does not recover subscriber panics, and CLI continues to bubble
errors to Cobra. Broader event-bus hardening, canonical queue/cron/event error
reporting, and the proposed actor runtime remain separate follow-up workstreams.

## Keep errors separate from events and queues

Errors are synchronous control flow. They are never delivered through
`hex/events`:

- **Errors** are returned and handled by the caller (or normalized at a
  boundary).
- **Events** (`hex/events`) are best-effort notifications. `Emit` runs
  subscribers synchronously and returns the first subscriber error; `EmitAsync`
  is fire-and-forget and logs failures. They are not an error transport.
- **Queues and jobs** (`hex/queue`, `hex/queue/jobs`) are durable,
  at-least-once background work with retries, backoff, and dead letters.

Structured failure notifications (`operation.failed`, `security.denied`, actor
lifecycle events) are optional observability events, not the way an error is
returned. Event-bus hardening and the proposed actor runtime (decision-20) are
separate workstreams; a future actor/remote surface can consume the same
serializable `ErrorEnvelope` and boundary reporter without redefining error
types or coupling error delivery to the bus. See [[Events]], [[Queue]], and
[[Queue jobs]].

## Testing checklist

- Assert `errors.CodeOf`, `errors.KindOf`, `errors.Is`, and `errors.EnvelopeOf`
  in domain tests; golden-check the envelope shape where a transport contract
  matters.
- Assert wire payloads (HTTP body, MCP content, Lua error tables) contain only
  safe metadata and never a cause, stack, internal attribute, or secret. For
  local diagnostic surfaces, assert the REPL transcript omits tracebacks and
  BDD failure text carries its intended local traceback without leaking
  internal-only attributes.
- Capture `slog.Default` and OTel spans/metrics in boundary tests to prove one
  report per failure, stable field names, correlation, and bounded metric
  labels.
- Exercise panic recovery at each boundary, not in domain code.

## Where to go next

- [[Errors]] — the complete contract, APIs, Lua module, and observability
  reference.
- [[HTTP server]] — middleware order, problem+json, mapping/reporter/renderer
  hooks, and recovery.
- [[Model MCP projection]], [[REPL]], and [[Lua acceptance steps]] — surface
  projections and their failure modes.
- [[Lua runtime]] and [[Lua bindings]] — the conversion seam, panic limits, and
  module descriptors.
- [[Logging]] and [[Telemetry]] — structured logs, trace correlation, exporters,
  and the error-report helpers.
- [[Deploy, observe and secure a hex app]] — turning these signals on in a real
  deployment.
