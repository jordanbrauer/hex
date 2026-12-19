---
title: Errors
summary: "The canonical hex error contract: immutable kind-helper sentinels, typed attributes and templates, structured fields, safe details, visibility and retryability, custom Coded/Fielded errors, and the wire-safe ErrorEnvelope."
aliases: [errors, hex/errors, error model, error handling, error kinds, error envelope, ErrorEnvelope, FieldError, error catalog, app errors, error reporting, error observability]
tags: [reference, errors]
verified_until: 2027-06-17
infobox:
  package: "`hex/errors`"
  subpackages: "`hex/errors/lua`"
  related: "[[Validation]], [[Model]], [[Model HTTP and OpenAPI]], [[Logging]], [[Telemetry]], [[HTTP server]], [[Lua runtime]], [[Lua bindings]], [[Handle and report errors]]"
---

# Errors

`hex/errors` is hex's canonical error vocabulary. It adds a stable,
machine-readable `Code`, a bounded `Kind`, named-attribute message templates,
typed `slog`-style attributes, shared structured `FieldError`s, explicitly
public `Details`, visibility and retryability metadata, and a local Go `Cause`
chain on top of the standard library's `errors` package.

The design is recorded in ADR-0036 (`docs/adr/0036-error-model-and-boundary-handling.md`)
and the error-model design doc (`.backlog/docs/designs/error-model/doc-15 - Error-model-and-boundary-handling.md`).
The contract is deliberately small: no mandatory registry, no schema DSL, no
exception hierarchy, and no generated function per application error code.
Plain `fmt.Errorf` and standard-library errors remain valid and normalize to
`code=internal`, `kind=internal` at boundaries. For the task-oriented path from
domain sentinel to boundary payload, see [[Handle and report errors]].

## When to use it

- Define an application or domain error once as an immutable sentinel and return
  it from actions, services, and repository ports.
- Attach request-specific structured context without formatting it into prose.
- Raise validation failures with the same `FieldError` shape that
  [[Model]] actions and [[Validation]] produce.
- Project any error to a wire-safe `ErrorEnvelope` for transport adapters,
  logs, telemetry, or future remote/actor calls.

Do not use it to parse error strings for control flow; framework code reads
metadata. Do not use it as an HTTP or Lua adapter: transport mapping and panic
recovery belong to boundary providers, which consume this contract.

## The simple path

Define a sentinel in one line with a kind helper:

```go
package widget

import "github.com/jordanbrauer/hex/errors"

var (
	ErrOutOfStock = errors.Conflict(
		"widget.out_of_stock",
		"insufficient stock for {sku}",
	)
	ErrInvalidQty = errors.Invalid(
		"widget.invalid_quantity",
		"quantity must be at least 1",
	)
)
```

Kind helpers return immutable `*errors.Error` values that implement Go's
`error` interface:

| Helper | `Kind` | Default retryable | Default HTTP hint |
|---|---|---|---|
| `Invalid(code, message)` | `invalid_argument` | false | 400 |
| `Unauthorized(code, message)` | `unauthorized` | false | 401 |
| `Forbidden(code, message)` | `forbidden` | false | 403 |
| `NotFound(code, message)` | `not_found` | false | 404 |
| `Conflict(code, message)` | `conflict` | false | 409 |
| `RateLimited(code, message)` | `rate_limited` | true | 429 |
| `Timeout(code, message)` | `timeout` | true | 504 |
| `Unavailable(code, message)` | `unavailable` | true | 503 |
| `Internal(code, message)` | `internal` | false | 500 |

`Internal` defaults to internal visibility. `errors.HTTPStatus(err)` remains a
compatibility helper for the default status hints above; it is not the owner of
transport mapping.

## Instances, attributes, and wraps

`With` accepts `slog`-style alternating key/value pairs. `Wrap(cause)` attaches
the local Go cause. Both return a **new** instance; the sentinel is never
mutated and is safe to reuse concurrently.

```go
if available < qty {
	return ErrOutOfStock.
		With("sku", id, "requested", qty, "available", available).
		Wrap(cause)
}
```

- Attributes keep their typed Go values (`string`, `int`, `bool`,
  `time.Duration`, maps, slices, and so on). They are metadata, not formatted
  into the message.
- Message templates support `{name}` placeholders. A missing attribute or a
  malformed brace is preserved literally (`insufficient stock for {sku}`), so
  missing context is deterministic and visible.
- `Error()` renders the template plus cause for local Go ergonomics. It is
  never parsed by framework logic.
- `errors.Is(err, ErrOutOfStock)` compares by code/definition equality, so a
  reconstructed error with the same code matches the sentinel. `errors.Is`,
  `errors.As`, and `errors.Unwrap` also walk the local cause chain.
- `WithInternal` attaches attributes for local rendering/logs only; they are
  never projected into a public envelope. `WithDetails`/`WithDetail` attach
  explicitly public extension data.

An `Error` instance carries:

| Field | Accessor | Notes |
|---|---|---|
| code | `Code()` | Stable identifier, for example `widget.out_of_stock`. |
| kind | `Kind()` | Bounded taxonomy table above. |
| template | `Template()` | Static message or `{name}` template. |
| message | `Message()`, `PublicMessage()` | Rendered locally; `PublicMessage` is wire-safe. |
| attrs | `Attrs()`, `InternalAttrs()` | Defensively copied typed maps. |
| fields | `Fields()` | Structured validation `FieldError` values. |
| details | `Details()` | Safe public extension data. |
| cause | `Unwrap()` | Local Go error chain; never serialized. |
| visibility | `Visibility()` | `public` or `internal`; internal renders the generic public message. |
| retryable | `IsRetryable()` | Explicit hint or kind default. |

## Validation fields and result semantics

`FieldError` is shared by `hex/errors`, `hex/validate`, and `hex/model`;
`model.FieldError` is a type alias for `errors.FieldError`.

| `FieldError` field | Meaning |
|---|---|
| `Field` | Canonical model or input field name. |
| `Path` | Full validation path with the leaf field last. |
| `Code` | Validation rule or issue code, for example `required` or `min`. |
| `Message` | Human-readable, safe-to-expose validation message. |

`validate.ToError(issues)` returns an `Invalid` error with
`CodeInvalidArgument`, `KindInvalidArgument`, and one `FieldError` per issue,
while its message still joins issues with `"; "` for logs. `model.Error`
wraps a canonical error with model/action context and exposes the same field
shape through `Fields()`. `errors.FieldsOf(err)` extracts fields from either
one, including custom errors implementing `Fielded`.

## Visibility, details, and retryability

- `VisibilityPublic` (the default for non-internal kinds) allows the rendered
  message, public attributes, public details, and fields into an
  `ErrorEnvelope`.
- `VisibilityInternal` (the default for `Internal` and plain normalized
  errors) projects only the generic `errors.DefaultInternalMessage`, with no
  attributes, details, or fields. The full rendering stays local for logs.
- `Public()` / `Internal()` / `WithVisibility(...)` override visibility.
- `Retryable(bool)` sets an explicit hint; otherwise it derives from kind
  (`rate_limited`, `timeout`, and `unavailable` are retryable by default).

## Advanced metadata and catalog

Only use these when needed; none are required to define or return an error:

```go
var ErrOutOfStock = errors.Conflict("widget.out_of_stock", "insufficient stock").
	Retryable(false).
	MessageKey("errors.out_of_stock").
	Doc("Raised when a reservation exceeds available inventory")
```

`Retryable`, `MessageKey`, and `Doc` return new instances and never mutate the
base definition. `MessageKeyOf` and `DocOf` read them.

`errors.NewCatalog(definitions...)` returns an optional immutable `Catalog`
for docs, REPL introspection, or API listings. It has `Lookup(code)`,
`Definitions()`, and `Len()`. Hex creates no global catalog and requires no
registration.

## Custom typed errors

Application types do not need to embed `*errors.Error` to participate:

```go
type stockError struct {
	code   errors.Code
	fields []errors.FieldError
	cause  error
}

func (e *stockError) Error() string             { return "insufficient stock" }
func (e *stockError) Code() errors.Code         { return e.code }
func (e *stockError) Fields() []errors.FieldError { return e.fields }
func (e *stockError) Unwrap() error             { return e.cause }
```

- Implement `Coded` (`Code() Code`) and `Fielded` (`Fields() []FieldError`), plus
  `Kinded` (`Kind() Kind`) when the kind is not derivable from a common code.
- `CodeOf`, `KindOf`, `FieldsOf`, and `EnvelopeOf` recognize these through
  `errors.As`, so wrapping the custom type in `fmt.Errorf("%w", ...)` still
  works.
- A custom type may also expose canonical projection methods (`Attrs`,
  `Details`, `PublicMessage`, `Visibility`, `IsRetryable`) or delegate to a
  named `*errors.Error` field. `Normalize` and model-action contextualization
  preserve those curated projection methods, fields, attributes, visibility,
  and explicit retryability while keeping the full `Error()` text local.

## ErrorEnvelope: the wire contract

`EnvelopeOf(err)` (or `err.Envelope()`) returns the only subset transport
adapters should serialize:

```json
{
  "code": "widget.out_of_stock",
  "kind": "conflict",
  "message": "insufficient stock for A-1",
  "fields": [
    { "field": "sku", "path": ["items", "sku"], "code": "min", "message": "must order at least one" }
  ],
  "attrs": { "sku": "A-1", "requested": 3 },
  "details": { "hint": "retry later" },
  "retryable": false
}
```

The envelope never carries Go cause chains, stacks, headers, secrets, internal
attributes, `MessageKey`, or `Doc`. Public attribute/detail values are
sanitized to JSON-friendly values (durations render as strings, times as RFC
3339, maps/slices recursively). `ErrorEnvelope.Map()` returns the equivalent
plain map; `json.Marshal` works on both forms.

Plain Go errors normalize to an internal envelope:

```go
env := errors.EnvelopeOf(fmt.Errorf("database password is hunter2"))
// code=internal, kind=internal, message="internal error", retryable=false
```

## Lua: `require("errors")`

`hex/errors/lua` is a static, hand-written descriptor-backed Lua module
installed by `hex/lua/provider` alongside the other foundational modules
(`config`, `env`, `events`, `log`) and by `hex/bdd/lua` into every suite
environment. `hex(3)` and the generated `errors/lua/errors.d.tl` Teal stub
derive from the same descriptor; the module is fixed API, not one generated
function per application error code.

```lua
local errors = require("errors")

local ErrOutOfStock = errors.conflict(
  "widget.out_of_stock",
  "insufficient stock for {sku}"
)

local ok, err = widgets.reserve("A-1", 3)
if not ok then
  return nil, ErrOutOfStock:with{
    sku = "A-1",
    requested = 3,
    available = 1,
  }
end
```

Kind helpers mirror Go in `snake_case`: `errors.invalid`,
`errors.unauthorized`, `errors.forbidden`, `errors.not_found`,
`errors.conflict`, `errors.rate_limited`, `errors.timeout`,
`errors.unavailable`, `errors.internal`, plus `errors.new(code, message, opts?)`
for inferred or explicitly selected kinds. Every constructor takes
`(code, message, options?)`; the optional `options` record accepts `kind`,
`fields` (array of `field_error`), `attrs` (template values and public
attributes), `details` (explicitly public extension data), `retryable`, and
`visibility` (`"public"` or `"internal"`). Unknown keys and wrong value types
fail through the `(value, err)` tuple.

Lua error values are immutable structured tables:

| Field | Meaning |
|---|---|
| `code` | Stable application code, e.g. `widget.out_of_stock`. |
| `kind` | Canonical kind: `invalid_argument`, `unauthorized`, `forbidden`, `not_found`, `conflict`, `rate_limited`, `timeout`, `unavailable`, `internal`. |
| `message` | Rendered template message; `tostring(err)` returns the same text. |
| `attrs` | Public typed attributes / template values (absent when empty). |
| `fields` | Array of `field_error` records (`field`, `path`, `code`, `message`). |
| `details` | Public extension details (absent when empty). |
| `retryable` | Explicit hint or kind default (`rate_limited`, `timeout`, `unavailable` are retryable). |
| `visibility` | `public` or `internal`; internal errors project the generic `internal error` message and suppress attrs, fields, and details in the table. |

The metatable provides `__tostring` (renders `message`), `:with(attrs)` and
`:wrap(cause)`, both returning **new** error tables without mutating the
receiver. `:with` merges attrs and re-renders `{name}` template placeholders;
`:wrap` attaches a local Lua cause (never a public table field) that converts
back to a Go cause. `errors.is(err, definition_or_code)` matches by code, and
`errors.raise(err)` raises the error table itself so protected-call boundaries
extract its metadata instead of stringifying it. A nil error never matches
`errors.is`; malformed `errors.is` arguments return a structured internal error
tuple, while `errors.raise` on a non-error value raises a structured
`invalid_argument` error table.

### Go ↔ Lua conversion and the pre-1.0 ABI change

`hex/lua` owns the conversion seam (`ErrorInfoOf`, `ErrorToLua`,
`ErrorInfoToLua`, `ErrorFromLua`) that both the `errors` module and module
bindings use:

- Go module handlers returning `*errors.Error` or custom `Coded` / `Kinded` /
  `Fielded` errors produce `(nil, errTable)` with code, kind, message, fields,
  public attrs, details, retryability, and visibility preserved. Public
  model/action errors also carry `model` and `action` in `attrs` (and in the
  rendered message), matching the model/action context projected by HTTP, MCP,
  and CLI without changing the fixed error-table shape. Plain Go errors
  normalize to internal errors while keeping their local message for the
  trusted Lua caller; their public `ErrorEnvelope` stays generic.
- Lua error tables crossing back to Go (returned from a callback/module or
  raised through a protected call) become canonical `*errors.Error` values with
  the same metadata and a wrapped local cause when `:wrap` was used.
- Raw Lua `error("msg")` and runtime failures map to canonical internal
  `lua.raw` / `lua.runtime` errors with the Lua traceback retained locally
  (`lua.TracebackOf` / `lua.Report`), never encoded in a table or envelope.
  No Go cause chains, stacks, or internal-only attributes are serialized.

Moving the second `(value, err)` tuple value from a plain string to a structured
error table is a deliberate **pre-1.0 ABI change** (ADR-0036/doc-15). `err ~= nil`
checks and `tostring(err)` rendering keep working; code that treated `err` as a
string must use `err.message` or `tostring(err)` (for example
`string.find(tostring(err), "…")` instead of `string.find(err, "…")`). Module
Teal stubs type the error slot as `any` because Teal records are file-local;
the `require("errors")` stub declares the full `error`, `field_error`, and
`options` records for detailed typing.

Static descriptors versus dynamic model/action modules: `hex/errors/lua` is a
fixed hand-written descriptor. Model Lua projections (`hex/model/lua`) remain
programmatically built descriptors from the model catalog; both use the same
conversion seam and Teal stub catalogue.

### Panic boundaries, trusted Lua, and serialization limits

- Domain code returns errors; it does not recover panics to hide bugs. Recover
  happens only at process/transport boundaries: HTTP requests, MCP tool calls,
  Lua protected calls and stored callbacks, BDD steps, and top-level CLI/runner
  edges (ADR-0036/doc-15). HTTP, MCP, Lua, BDD, and REPL have canonical panic
  boundaries today; queue/cron/job handlers currently recover into plain errors
  or log lines, `hex/events` does not recover subscriber panics, and CLI bubbles
  errors. Broader event-bus hardening and canonical queue/cron/event reporting
  remain separate follow-up workstreams.
- A recovered panic becomes a canonical `internal` error with the generic public
  message `internal error`. Panic text and stack stay in local logs/reports,
  never in a public envelope, Lua error table, or metric label.
- Lua is trusted per decision-6; it is not an untrusted sandbox. Protected
  calls plus a last-resort recover catch Lua errors, Go callback panics, and
  escaped panics, but cannot catch infinite loops, OOM, fatal runtime errors, or
  unsynchronized shared-state corruption. Bound those with execution budgets,
  process isolation, or owner-loop design.
- An `*lua.LState` is not goroutine-safe. Access is serialized or owned per
  environment: REPL uses `invokeMu`, each BDD suite owns a fresh environment,
  and `view/lua` pools a state per concurrent render. Asynchronous event or
  actor handlers must not call Lua directly without an owner loop or
  serialized executor.
- Raw Lua `error("msg")` and runtime failures have no structured table to
  preserve: they become canonical internal `lua.raw` / `lua.runtime` errors with
  the public envelope generic and the Lua traceback retained locally through
  `lua.TracebackOf` / `lua.Report`. A structured table raised with
  `errors.raise(err)` keeps its code/kind/message/fields/attrs/details,
  retryability, and visibility through the Go conversion seam.

## Reporting: logs and telemetry

A boundary reports each error **once** through the canonical reporter. The
`hex/log` surface is `log.ReportError(ctx, report)` with `log.ErrorReport`
(aliased from `telemetry.ErrorReport`), `log.NewErrorReport(ctx, err)`,
`log.Correlation`, `log.Severity` (`SeverityError` default, `SeverityWarn`),
`log.WithPrincipal`, and `log.PrincipalFromContext`. `log.ReportError` emits one
structured `hex/log` record and records once through `hex/telemetry`. Auth
guards (`hex/auth/http`, `hex/auth/basic`) attach the authenticated Principal
ID through `log.WithPrincipal`, so HTTP error reports carry principal
correlation while public problem bodies never do.

```go
ctx := log.WithPrincipal(context.Background(), "user-42")

report := log.NewErrorReport(ctx, err)
report.LogMessage = "widget lookup failed"
report.Operation = "service.widget.get"
report.Correlation.RequestID = "req-123"

log.ReportError(ctx, report)
```

`telemetry.RecordError(ctx, report)` is the lower-level telemetry-only helper;
`telemetry.NewErrorReport(ctx, err)` builds the transport-neutral record and
captures trace/span/principal correlation from the context. `ErrorReport`
carries `LogMessage`, `Error`, `Envelope`, `Operation`, `Model`, `Action`,
`Correlation`, `Severity`, `Recovered`, `Cause`, `Stack`, and `LocalAttrs`
(boundary-specific log attributes such as status, method, path, source, hook,
or step).

### Stable structured attributes

| Attribute | Signals | Meaning |
|---|---|---|
| `error.code` | log, span, event, metric (`code`) | Stable machine-readable code. |
| `error.kind` | log, span, event, metric (`kind`) | Bounded kind. |
| `error.message` | log only | Wire-safe rendered envelope message (generic `internal error` for internal/plain errors). |
| `error.retryable` | log, span, event | Effective retryability hint. |
| `error.fields` | log only | Structured validation `FieldError` list. |
| `error.attrs` | log only | Public structured attributes. |
| `error.details` | log only | Explicitly public extension details. |
| `error.operation` | log, span, event, metric (`operation`) | Bounded boundary operation, for example `http.request` or `mcp.tool`. |
| `error.model`, `error.action` | log, span, event, metric (`model`/`action`) | Model/action context when model-scoped. |
| `error.recovered` | log, span, event | `true` for a recovered panic. |
| `error.cause` | log only | Local cause text; never public, span, or metric metadata. |
| `error.stack` | log only | Local Go stack or Lua traceback; never public, span, or metric metadata. |
| `request_id`, `trace_id` | log; HTTP `problem+json` correlation | Request/trace correlation; never metric labels or span attributes. |
| `span_id`, `principal` | log only | Local correlation; never public payloads, metric labels, or span attributes. |

Trace recording is bounded: the active span receives only `error.code`,
`error.kind`, `error.retryable`, `error.operation`, `error.model`,
`error.action`, and `error.recovered`, plus a span event named `error` with the
same bounded attributes. Error severity (`SeverityError`, the default) sets span
status to error; `SeverityWarn` leaves the span status unset. Messages, fields,
attributes, details, causes, stacks, and correlation identifiers are never span
attributes.

Metrics use one counter, `hex.errors`, with bounded labels `code`, `kind`,
`operation`, `model`, and `action`. High-cardinality values — messages, fields,
public attrs/details, request IDs, trace/span IDs, principals, causes, stacks,
or free-form error text — never become metric labels. Libraries and
applications adding their own error metrics should follow the same rule.

### Public payloads versus local diagnostics

- Wire payloads — HTTP `problem+json` (plus `request_id`/`trace_id`
  correlation), MCP structured content, and Lua error tables — serialize only
  the wire-safe `ErrorEnvelope` plus model/action context where the surface has
  a slot. They never carry `error.cause`, `error.stack`, internal attributes,
  secrets, or raw Go error strings.
- Local diagnostic surfaces keep operator detail without widening wire
  payloads: logs carry `error.message` (the safe envelope message) plus
  `error.cause`/`error.stack`; BDD failure text intentionally includes its local
  traceback; the REPL transcript renders the compact `ErrorView` (internal/plain
  errors keep their locally rendered message text) and omits tracebacks. None
  copy internal-only attributes into a wire envelope.
- Traces and metrics stay bounded and redacted: no messages, causes, stacks,
  attrs/details, or correlation identifiers.

### Boundary wiring and injection

| Boundary | Operation | Reporter hook |
|---|---|---|
| HTTP (`hex/web`) | `http.request` | `Options.ErrorReporter`; nil uses `web.DefaultErrorReporter`. |
| Model MCP projection (`hex/model/mcp`) | `mcp.tool` | `modelmcp.Options.ErrorReporter`; nil uses `log.ReportError`. |
| REPL (`hex/repl/lua`, `hex/lua/repl`) | `repl.evaluate`, `repl.callback` | default `log.ReportError`. |
| BDD (`hex/bdd/lua`) | `bdd.step`, `bdd.validate` | `bddlua.WithErrorReporter`; nil uses `log.ReportError`. |
| Site hook actions (`hex/site/hooks`) | `site.hook` | default `log.ReportError`. |
| Site preview reload (`hex/site/preview`) | `site.reload` | default `log.ReportError`. |

Setting a custom reporter replaces the default; it is called once per error.
To keep the default behavior, call `log.ReportError` once from the custom
reporter (or `web.DefaultErrorReporter(report)` in the HTTP hook) instead of
adding a second independent logger or telemetry record. Adapters such as
`hex/model/http`, `hex/site/render`, `hex/view/lua`, and `hex/site/lua`
normalize, render, or return errors; they do not report independently, so the
owning boundary reports once.

## Events, queues, and actors

Errors are synchronous control flow and are never delivered through
`hex/events`. The event bus is a best-effort notification mechanism: `Emit`
returns the first subscriber error, and `EmitAsync` logs subscriber failures
without returning them. Durable background work belongs to `hex/queue` and
`hex/queue/jobs` with retries, backoff, and dead letters. Structured failure
notifications (`operation.failed`, security/audit/actor lifecycle events) are
optional observability signals, not error delivery. Event-bus hardening and the
proposed actor runtime (decision-20) are separate workstreams; a future actor or
remote surface reuses the serializable `ErrorEnvelope` and boundary reporter
rather than coupling error semantics to the bus.

## API summary

| Symbol | Signature | Notes |
|---|---|---|
| `Error` | `type Error struct` | Immutable canonical error; builders return copies. |
| Kind helpers | `Invalid`, `Unauthorized`, `Forbidden`, `NotFound`, `Conflict`, `RateLimited`, `Timeout`, `Unavailable`, `Internal` | `func(Code, string) *Error`. |
| `New`, `Newf`, `Wrap` | compatibility constructors | Preserve earlier `hex/errors` usage; kind is derived from common codes. |
| `With`, `WithInternal` | `func (e *Error) With(args ...any) *Error` | `slog`-style key/value pairs; internal attrs local-only. |
| `Wrap` | `func (e *Error) Wrap(cause error) *Error` | Local cause chain; sentinel unchanged. |
| `WithFields`, `WithDetail(s)` | field/detail builders | Defensively copied; public details only. |
| `Public`, `Internal`, `WithVisibility` | visibility builders | Override kind default visibility. |
| `Retryable`, `MessageKey`, `Doc` | metadata builders | Return new instances. |
| `Coded`, `Fielded`, `Kinded` | interfaces | Custom typed error participation. |
| `CodeOf`, `KindOf`, `FieldsOf`, `AttrsOf`, `DetailsOf` | extraction helpers | Walk wrapped chains. |
| `VisibilityOf`, `RetryableOf`, `MessageKeyOf`, `DocOf` | metadata helpers | Defaults applied. |
| `Normalize` | `func Normalize(error) *Error` | Plain errors become internal with cause preserved. |
| `EnvelopeOf`, `Envelope`, `ErrorEnvelope`, `ErrorEnvelope.Map` | wire projection | Only safe fields; no cause/stack/internal data. |
| `NewCatalog`, `Catalog` | optional definition collection | Immutable; no global registry. |
| `HTTPStatus`, `Is`, `As`, `Unwrap`, `Join` | compatibility helpers | `HTTPStatus` maps kind defaults; `Is`/`As`/`Unwrap`/`Join` passthrough to stdlib. |
| `hex/errors/lua` | `require("errors")` | Static Lua module: kind helpers, error tables with `:with`/`:wrap`/`__tostring`, `errors.is`, `errors.raise`; generated `errors.d.tl`. |
| `log.ErrorReport`, `log.Correlation`, `log.Severity` | aliases | Canonical boundary report types from `hex/telemetry`. |
| `log.NewErrorReport` | `func(context.Context, error) ErrorReport` | Builds a canonical report with envelope, model/action, and context correlation. |
| `log.ReportError` | `func(context.Context, ErrorReport)` | Logs once through `hex/log` and records once through `hex/telemetry`. |
| `log.WithPrincipal`, `log.PrincipalFromContext` | context helpers | Attach/read local principal correlation metadata. |
| `telemetry.NewErrorReport`, `telemetry.RecordError` | report builders/recorders | Transport-neutral report plus bounded span event/attributes and `hex.errors` metric. |

## Failure modes

| Situation | Result |
|---|---|
| Sentinel used directly without `With` | Template placeholders with no matching attr stay literal. |
| `With` receives odd args or a non-string key | A `!BADKEY` attribute is recorded, following `slog` conventions. |
| Internal error projected to an envelope | Message is `internal error`; attrs, details, and fields are omitted. |
| Plain error reaches a boundary | Normalizes to `code=internal`, `kind=internal`; public envelope is generic. |
| Public template references an internal-only attr | Local `Error()` renders it; envelope renders with public attrs only, preserving the placeholder. |
| Duplicate code registered in a `Catalog` | First definition wins; registration still immutable. |
| `EnvelopeOf(nil)` | Zero `ErrorEnvelope{}`. |
| Custom error embeds/wraps canonical error | It may need to satisfy `Code`/`Fields` or delegate through a named `*errors.Error` field; `errors.As` recognizes interfaces on wrapped chains. |
| Reporter called for an internal or plain error | Logs `error.message=internal error`, keeps local cause/stack in `error.cause`/`error.stack`, and records only `internal` code/kind plus bounded context on spans/metrics. |
| Error carries public attrs, fields, details, request ID, trace ID, or principal | Public attrs/fields/details appear in logs and, where the surface supports them, wire envelopes; `request_id`/`trace_id` also appear in HTTP problem correlation; `principal` and `span_id` stay in local logs only. Metrics get only `code`/`kind`/`operation`/`model`/`action`, and spans get only bounded error attributes. |
| Boundary reports an error twice | Custom reporters replace the default; call `log.ReportError` or `web.DefaultErrorReporter` once, and let adapters render rather than log. |
| Lua error table raised through a protected call | Preserves code/kind/message/fields/public attrs/details/retryability/visibility; local traceback stays in logs, not in the table or envelope. |

## Threading and ownership

- Sentinels and all `Error` instances are immutable after construction. Share
  them across goroutines freely; every builder returns a fresh copy with
  defensively copied maps, slices, and field paths.
- Attach request-specific values with `With` on a fresh copy per call; do not
  mutate maps passed into `With`/`WithDetails` and expect the error to change
  (the error kept its own copy).
- `Catalog` is immutable after construction; `Definitions()` returns a copy of
  the definition slice.

## HTTP boundary and projections

The shared `hex/web` HTTP boundary normalizes returned errors and recovered
panics through this contract and renders RFC 9457 `application/problem+json`
with kind/custom status and title mapping, safe rendered detail, `instance`,
`code`, `kind`, `fields`, public attrs/details, retryability, and
request/trace correlation. `hex/model/http` returns typed errors and shares the
same `Problem` shape instead of owning a separate format, and
`hex/site/provider` overrides only 5xx HTML rendering while delegating
normalization and reporting to the boundary. The default HTTP reporter is
`web.DefaultErrorReporter`, which reports once through `log.ReportError`; see
[[HTTP server]] and [[Model HTTP and OpenAPI]] for the configured
mapping/reporter/renderer hooks.

The other projections consume the same canonical metadata:

- **MCP (`hex/model/mcp`)** returns `IsError: true` tool results whose
  `structuredContent` and equivalent JSON text fallback carry the wire-safe
  `ErrorEnvelope` (`code`, `kind`, `message`, `fields`, public `attrs`/`details`,
  `retryable`) plus `model`/`action`. Bind failures normalize to
  `invalid_argument`, plain errors and recovered panics to generic internal;
  raw Go error strings and causes are never the primary contract. Each failed
  tool call is reported once (`mcp.tool`, `mcp.tool` log attribute) through
  `modelmcp.Options.ErrorReporter` or the default `log.ReportError`.
- **REPL (`hex/repl`, `hex/repl/lua`, `hex/lua/repl`)** renders a compact
  `ErrorView` with code/kind/message/fields/attrs (plain string/Go errors keep
  their legacy text-only transcript). `Result.Error`, `CommandResult.Error`,
  `HookEvent.Error`, and `Model.LastError` expose the structured metadata.
  Evaluation/callback failures are reported once with operation `repl.evaluate`
  or `repl.callback`: canonical fields, cause, and local traceback reach logs
  and telemetry; tracebacks never enter the transcript. Panicking Go
  commands/keymaps/hooks/evaluators and protected Lua callbacks never crash the
  Bubble Tea loop.
- **BDD (`hex/bdd/lua`)** step failures include canonical code/kind/message,
  structured fields, public attrs/details, step-expression context,
  scenario context from gobdd, and the local traceback; structured Lua error
  tables from `require("errors")` or module `(nil, errTable)` tuples flow
  through unchanged. Failures report once through the canonical reporter
  (`bdd.step` / `bdd.validate`), injectable with
  `bddlua.WithErrorReporter`.
- **Model actions** contextualize errors as `*model.Error`; the
  cross-projection conformance suite (`model/conformance_test.go`) verifies
  validation, not-found, conflict, readonly/transient/relations,
  hook/transaction failures, and policy-denial shapes across HTTP, Lua, MCP,
  and CLI. CLI continues to bubble `*model.Error` to Cobra with metadata
  intact.

## References

- GoDoc: [`hex/errors`](https://pkg.go.dev/github.com/jordanbrauer/hex/errors)
- ADR-0036: `docs/adr/0036-error-model-and-boundary-handling.md`
- Design: `.backlog/docs/designs/error-model/doc-15 - Error-model-and-boundary-handling.md`
- GoDoc: [`hex/errors/lua`](https://pkg.go.dev/github.com/jordanbrauer/hex/errors/lua)
- Tests: `errors/errors_test.go`, `errors/canonical_test.go`,
  `errors/envelope_test.go`, `errors/architecture_test.go`,
  `errors/lua/lua_test.go`, `errors/lua/stub_test.go`,
  `errors/lua/integration_test.go`, `validate/validate_test.go`,
  `log/error_test.go`, `telemetry/error_test.go`,
  `model/field_error_compat_test.go`, `model/conformance_test.go`,
  `model/mcp/errors_test.go`, `model/mcp/reporting_test.go`,
  `web/error_report_test.go`, `repl/errors_test.go`,
  `repl/lua/reporting_test.go`, `bdd/lua/safety_test.go`,
  `bdd/lua/reporting_test.go`, `site/lua/reporting_test.go`
- Guide: [[Handle and report errors]]
- Related: [[Validation]], [[Model]], [[Model HTTP and OpenAPI]],
  [[Logging]], [[Telemetry]], [[HTTP server]], [[Lua runtime]], [[Lua bindings]],
  [[Events]], [[Queue]]
