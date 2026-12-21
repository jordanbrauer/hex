---
id: doc-15
title: Error model and boundary handling
type: specification
created_date: '2026-12-17T20:32:00Z'
---
# Error model and boundary handling

**Status:** implemented (ADR-0036; TASK-218–223, milestone m-19 complete). `hex/errors`, `errors/lua`, `web` error boundary ship. This document is the historical design record.

**Date:** 2026-12-17

**Related:** [ADR-0036](../../../../docs/adr/0036-error-model-and-boundary-handling.md),
[doc-12](../architecture-coupling-and-capability/doc-12%20-%20Architecture-coupling-checks-and-capability-inventory.md),
[doc-14](../repl-and-tui/doc-14%20-%20REPL-and-TUI-architecture.md),
[doc-13](../model-and-operation-architecture/doc-13%20-%20Model-and-operation-architecture.md),
decision-6 (trusted Lua), decision-16 (browser driver), decision-20 (actors,
proposed), decision-24 (authorization core — superseded by decision-30/ADR-0037).

---

## 1. Thesis

Errors are **synchronous control flow** and must carry structured meaning, not
prose. Hex defines one canonical error vocabulary in `hex/errors`:

- application/domain code returns ordinary Go errors or predefined error values;
- error definitions are static values with a stable code, a small kind
  taxonomy, an optional message template, and optional metadata;
- callers attach structured attributes and wrap causes;
- transport/boundary adapters render that canonical error for HTTP, Lua, MCP,
  CLI, REPL, BDD, logs, and telemetry;
- `err.Error()` is a human rendering, never a machine-readable source.

Events, queues, and actors are separate concerns. Events/notifications are not
error delivery; queues are reliable background work; actors are a future
consumer of the serializable error envelope, not the owner of error semantics.

## 2. Canonical Go error surface

### 2.1 Definitions and sentinels

The simple path is one line:

```go
var (
    ErrOutOfStock = errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}")
    ErrInvalidQty = errors.Invalid("widget.invalid_quantity", "quantity must be at least 1")
)
```

- `errors.Conflict`, `Invalid`, `Unauthorized`, `Forbidden`, `NotFound`,
  `RateLimited`, `Timeout`, `Unavailable`, and `Internal` are kind helpers. They
  return immutable `*errors.Error` values implementing Go's `error` interface.
- `ErrOutOfStock` is a real Go error sentinel: it can be returned directly,
  wrapped with `fmt.Errorf("%w", ErrOutOfStock)`, compared with
  `errors.Is(err, ErrOutOfStock)` (code/definition equality), and matched via
  `errors.As`/`Unwrap` on the cause chain.
- `.With(...)` and `.Wrap(cause)` return a new instance; the sentinel is never
  mutated and is safe to reuse concurrently.
- Plain `fmt.Errorf`/stdlib errors remain valid; boundaries normalize an
  unclassified error to `kind=internal`, `code=internal`.

### 2.2 Structured instances

```go
if available < qty {
    return ErrOutOfStock.
        With("sku", id, "requested", qty, "available", available).
        Wrap(cause)
}
```

`With` accepts `slog`-style key/value pairs whose values are typed Go values
(string, int, bool, duration, JSON-safe values, etc.). Attributes are stored as
structured metadata, not formatted into the message. Message templates use
optional `{name}` placeholders. Static messages without placeholders work with
no attributes.

An error instance carries:

- **Code** — stable machine identifier, namespaced when app-defined
  (`widget.out_of_stock`); code is the default i18n lookup key.
- **Kind** — bounded taxonomy used for default mapping and policy:
  `invalid_argument`/`validation`, `unauthorized`, `forbidden`, `not_found`,
  `conflict`, `rate_limited`, `timeout`, `unavailable`, `internal` (exact names
  finalized during implementation).
- **Message** — static string or template with named attributes; rendered by
  `Error()` for Go ergonomics and by adapters using a translator when present.
- **Attrs** — typed structured metadata attached with `With`.
- **Fields** — structured validation issues (`FieldError`: field/path/code/
  message); shared by model actions and ordinary validation.
- **Details** — explicitly public, safe extension data.
- **Cause** — local Go error chain; never serialized or shown to clients.
- **Retryable** — hint used by queues/clients/metrics; default derived from
  kind when not set.
- **Visibility** — public vs internal-only message/detail; internal errors
  expose a generic public message while full information stays in logs/reports.

No attribute schema is required. A definition may optionally carry `Retryable`,
`MessageKey`, `Doc`, or advanced metadata; schemas/catalogs are opt-in.

### 2.3 Advanced definitions

Only when needed:

```go
var ErrOutOfStock = errors.Conflict("widget.out_of_stock", "insufficient stock").
    Retryable(false).
    MessageKey("errors.out_of_stock").
    Doc("Raised when reservation exceeds available inventory")
```

An optional `errors.Catalog` may aggregate framework and app definitions for
docs, REPL introspection, or per-operation OpenAPI error listings. There is no
required global mutable error registry.

### 2.4 Custom typed errors and validation

App types may embed `*errors.Error`, wrap a defined error with
`errors.Wrap`, or implement a small `Coded`/`Fielded` interface so
`errors.CodeOf`/`errors.FieldsOf` recognize them without string parsing.
Validation helpers attach canonical field errors; model validation produces the
same field shape. Ordinary Go errors remain first-class causes.

## 3. Serialization and envelope

A wire-safe **ErrorEnvelope** carries only the stable, serializable subset:

```text
code, kind, message (rendered), fields, public attrs/details, retryable
```

It never carries Go cause chains, stacks, internal-only attrs, headers, or
secrets. Local `*errors.Error` retains the cause for `errors.Is/As`; adapters
project to the envelope. The envelope is the contract for HTTP problem+json,
MCP tool errors, Lua error tables, future actors/remote calls, and structured
logs/telemetry helpers.

## 4. Kind and transport mapping

Kinds provide sensible defaults without domain code importing transports:

- HTTP status/title defaults map from kind (`invalid` → 400,
  `unauthorized` → 401, `forbidden` → 403, `not_found` → 404, `conflict` → 409,
  validation fields → 422, `rate_limited` → 429, `timeout` → 504,
  `unavailable` → 503, default → 500).
- App-specific codes can map custom status/title in provider/app composition
  (for example `webprovider.WithErrorMapping(...)`); mapping is not global and
  not part of domain packages.
- CLI keeps bubbling errors; later rendering can derive message/hint/exit
  category from kind/code.
- MCP/Lua/REPL/BDD need no HTTP status; they use code/kind/message/fields/attrs.
- `errors.HTTPStatus` may remain as compatibility sugar, but core error
  semantics are independent of `net/http`.

## 5. Lua error model

### 5.1 Lua API surface

The framework provides a descriptor-backed `require("errors")` module (static
module descriptor, generated `errors/lua/errors.d.tl` via `hex gen lua`/`just
lua`, framework catalogue entry, LuaDoc, Teal type-checking, drift gate). Its
functions mirror Go kind helpers in snake_case:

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

Lua error values are tables with code, kind, rendered message, fields, attrs,
retryable/visibility metadata, and a metatable providing:
`__tostring` (rendered message), `:with(attrs)` (immutable copy), `:wrap(cause)`,
and module helpers `errors.is(err, definition_or_code)` and `errors.raise(err)`.
Kinds mirror Go (`errors.invalid`, `errors.unauthorized`, `errors.forbidden`,
`errors.not_found`, `errors.conflict`, `errors.rate_limited`, `errors.timeout`,
`errors.unavailable`, `errors.internal`, `errors.new(code, message, opts?)`).

The static `errors` module descriptor describes generic records and functions
only. App-specific error codes/definitions are runtime values constructed by
`errors.conflict(...)` etc.; they are not generated as one function per code.
Model/action Lua modules remain programmatically built descriptors from the
model catalog (doc-13); the `errors` module is a fixed descriptor.

### 5.2 Go ↔ Lua conversion and ABI

- `(value, err)` convention stays. Go module handlers returning a canonical
  `*errors.Error` convert it into the structured Lua error table; all other
  module functions continue to return `(value, nil)` on success.
- Lua module/callback returns `nil, errTable` convert back to a canonical Go
  error (`code/kind/message/fields/attrs/retryable/visibility`, wrapped cause
  when a Go cause exists). A bare Lua `error("msg")` or runtime error becomes a
  canonical internal/script error with traceback retained locally.
- `error(errTable)` propagates the structured value through protected calls;
  Go boundaries extract the table instead of stringifying it.
- Making `err` a table instead of a plain string is a deliberate pre-1.0 ABI
  change: `err ~= nil` and `tostring(err)` keep working; code using string
  functions must use `err.message`/`tostring(err)`. Compatibility migration
  and docs/tests are part of implementation.
- `errors/lua` is a hand-written descriptor package (fixed API) registered in
  `gen/framework/catalog.go`; `just lua` generates/commits `errors.d.tl` and
  `just lua-check` plus `hex(3)` manpage checks keep it in sync.

## 6. Boundaries and panic safety

### 6.1 Error vs panic policy

- Domain code returns errors; it does not recover panics to hide bugs.
- Recover only at process/transport boundaries: HTTP requests, MCP calls, Lua
  protected calls/stored callbacks, BDD steps, queue/cron/job handlers, event
  subscribers, and top-level CLI/runner boundaries.
- A recovered panic becomes a canonical `internal` error with a generic public
  message; stack/full details are logged/reported locally, never serialized to
  clients.
- `recover` cannot catch infinite loops, OOM, fatal runtime errors, or
  unsynchronized shared-state corruption. Those require execution budgets,
  serialization/owner loops, or process isolation; Lua is trusted per
  decision-6, and a future sandbox is a separate decision.

### 6.2 Lua runtime boundaries

- **Compile/parse/typecheck** (`Compile`, `LoadString`, `CheckString`):
  return Go error before execution; no Lua state mutation.
- **Top-level script execution** (`Environment.Exec`/`SafeExec`): protected
  `PCall` turns Lua errors/runtime failures into Go errors; the current
  `Exec` outer recover that re-panics on an escaped panic is not an acceptable
  application boundary — it must return a canonical internal error with stack
  attached for reporting (or callers must use a safe boundary everywhere).
- **Module callbacks** (`lua.Module.bind`): handlers return `(value, error)`;
  errors become structured `(nil, errTable)` (through the Lua error module),
  never panic. Protected VM calls catch callback/VM panics; outer boundary
  handles any escaped panic.
- **Stored Lua callbacks** (`repl/lua.Scope.call`, `bdd/lua` steps, `site/lua`
  hooks, `view/lua` bridges/scripts): each uses a protected call
  (`PCall`/`CallByParam(Protect:true)`) plus a last-resort recover and maps
  errors to a canonical error + surface outcome (BDD test failure, REPL
  transcript/error report, HTTP error response, CLI error).
- **Serialization:** `LState` is not goroutine-safe. Access is serialized/owned
  per environment (REPL `invokeMu`, fresh env per BDD suite, synchronous
  view/site execution). Async event/actor handlers must not call Lua directly
  without an owner loop/serialized executor. Event bus async dispatch and
  actor mailboxes do not become Lua concurrency primitives implicitly.

### 6.3 HTTP boundary

- `hex/web` installs one default hex error handler/recovery boundary:
  returned errors and recovered panics become RFC 9457 `application/problem+json`
  with `type`, `title`, status, safe `detail`, `instance`, `code`, `kind`,
  `fields`, and public attrs/extensions; no cause/stack/internal metadata.
- `model/http` reuses that shared writer/handler instead of owning a separate
  problem format; raw Echo controllers get the same behavior.
- App providers may configure custom code→status/title mapping and a custom
  renderer or reporter; `site/provider` keeps its HTML 500 renderer while
  delegating normalization/reporting to the shared path.
- Echo's stock recovery is replaced or wrapped so recovered panics and returned
  errors follow the same problem+json + reporting path; `RequestID`/trace
  correlation is attached to the error report.

### 6.4 Other surfaces

- **MCP:** tool errors return structured error content with the envelope
  (`code/kind/message/fields/attrs`), not raw Go error strings.
- **BDD:** Lua/Go step errors fail the test with scenario/step context,
  rendered message, and traceback; structured metadata remains available in
  diagnostics.
- **REPL:** transcript shows compact code/kind/message/fields/attrs; full
  traceback/cause goes to logs. Hooks/commands surface canonical errors without
  crashing Bubble Tea.
- **CLI:** continuing to bubble errors to Cobra is acceptable for now; later
  rendering uses the same envelope/kind for exit code/hint.
- **Model actions:** dispatcher preserves canonical errors, adding
  model/action context; projections (HTTP/Lua/MCP/CLI) project the same
  envelope; a cross-projection conformance suite verifies validation, not-found,
  conflict, readonly/transient/relations, hook/transaction, and policy-denial
  behavior.

## 7. Reporting, logs, telemetry, and events

- One boundary reporter per request/operation: log + telemetry error record +
  optional audit event, once; adapters render rather than independently log.
- Stable log/telemetry fields: `error.code`, `error.kind`, `error.retryable`,
  rendered `error.message`, structured fields/attrs (public/safe namespaced
  keys). Keep cause/stack in local/debug fields, never in public payloads.
- Traces record bounded error code/kind/operation/model/action attributes;
  metrics use bounded labels only (`code`, `kind`, `operation`, `model`,
  `action`) — never user IDs/SKUs/high-cardinality attrs.
- Optional localized rendering uses `hex/i18n` at a boundary/renderer; logs and
  telemetry use stable codes/keys and generally stay unlocalized.
- Failure events (`operation.failed`, `security.denied`, actor lifecycle
  failures) are structured notifications, not error delivery. Events remain
  best-effort; durable/reliable background work uses `queue`/jobs.
- Event bus hardening and actor integration are separate workstreams (decision-
  20 proposed). The canonical `ErrorEnvelope` and boundary reporter are designed
  to be consumed by them later; they are not blockers for this design.

## 8. Non-goals

- No event-bus redesign, actor runtime, authz implementation, CLI error
  rendering overhaul, or full OpenAPI per-error catalog in this slice.
- No mandatory global error registry, schema/AttrSpec DSL, exception hierarchy,
  or typed error codegen per app error.
- No stack/cause/public internal details in transport payloads.
- No untrusted-Lua sandboxing; trusted-Lua policy from decision-6 stays intact.
- No string parsing of error text anywhere in framework logic.

## 9. Taskout (milestone `m-19`)

1. **TASK-218 — canonical error contract** — `hex/errors` kind helpers,
   immutable definitions/sentinels, attrs/fields/templates, visibility/retryable,
   envelope/serialization, custom `Coded`/`Fielded` interfaces, helpers/tests.
2. **TASK-219 — Lua safety boundaries** — `lua.Environment` safe
   execution/recovery and canonical Lua↔Go conversion seam; safe boundary
   helper; `bdd/lua`, `repl/lua`, `view/lua`, `site/lua` last-resort recover and
   mappings; traceback/report split and serialization rules.
   **TASK-220 — structured Lua errors module** — `hex/errors/lua` descriptor +
   generated `errors.d.tl`, error tables/records, Go↔Lua conversion, catalogue/
   LuaDoc/drift checks.
3. **TASK-221 — HTTP boundary** — shared `web` error middleware/handler + panic
   recovery + provider mapping/reporter hooks; refactor `model/http` and
   `site/provider` to reuse normalization/rendering; RFC 9457 tests.
4. **TASK-222 — other projections** — MCP structured tool errors; REPL/BDD
   canonical display/logging; model action cross-projection conformance tests;
   CLI remains bubbling.
5. **TASK-223 — observability/docs** — log/telemetry error helpers/attributes,
   correlation, bounded metric conventions, reporter tests; docs/reference for
   app-defined errors, custom mapping, Lua error API, panic/Lua-limit policy.

## 10. Open details for implementation

- Exact final kind names, code namespace convention, and default
  retryable/status tables.
- `With` API ergonomics (key/value varargs vs typed attr helpers) and
  `Coded`/`Fielded` interface names.
- Public `Details` vs `Attrs` safety/redaction rules and JSON value constraints.
- Lua table method/stub details (`:with`, `:wrap`, `errors.is/raise`) and
  compatibility migration for existing string-error checks.
- HTTP mapping configuration API shape and reporter interface ownership.
- Event/actor envelope integration timing (separate from this design).
