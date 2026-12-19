---
title: Logging
summary: "The slog-first hex/log surface: Init and levels, structured attributes, log.* config, Fatal semantics, and opt-in trace correlation."
aliases: [log, logger, structured logging, log levels, trace correlation, hex/log, error reporting]
tags: [reference, logging]
verified_until: 2027-06-08
infobox:
  package: "`hex/log`"
  config: "`log.level`, `log.caller`, `log.timestamp`"
  related: "[[App]], [[Environments]], [[Lua bindings]]"
---

# Logging

`hex/log` is a small, slog-first logging surface. Its package-level helpers
delegate to `log/slog`'s default logger, and `hex/log.Init` installs a
[charmbracelet/log](https://github.com/charmbracelet/log) handler as that
default. You get structured key/value records and slog's standard handler
contract, with hex's colour palette and a `Fatal` level that slog itself does
not have.

The package is deliberately thin: `Debug`, `Info`, `Warn`, `Error`, and `Fatal`
cover normal use; `Logger()`, `Handler()`, `With`, and `WithGroup` reach the
underlying slog types when you need per-request loggers or handler access.

## When to use it

- In `main`, call `log.Init(...)` once before booting the [[App]].
- In providers and application code, call `log.Info`, `log.Error`, and friends
  with structured attributes.
- In tests or the REPL, redirect output with `log.SetOutput` and adjust the
  level with `log.SetLevel`.

Do not build a second logging stack beside it. `hex/log` routes through
`slog.Default`, so a consumer that swaps the default handler keeps every hex
package that logs through `hex/log` and can redirect it without touching call
sites. (A package with its own logger, such as `tui/console`, is not covered by
that swap.)

## Init and defaults

```go
log.Init(
	log.WithLevel(log.InfoLevel),
	log.WithCaller(true),
	log.WithTimestamp(true),
)
```

`Init` is idempotent — the last call wins — and installs a fresh charm handler
through `slog.SetDefault`. Its built-in defaults are intentionally quiet:

| Option | Default |
|---|---|
| Level | `FatalLevel` (silent until the app opts in) |
| Caller annotation | off |
| Timestamps | off |
| hex colour palette | on |

The scaffolded app also registers `hex/log/provider`, which applies `log.*`
config at `Register` time. Its embedded defaults are `level = "info"`,
`caller = false`, `timestamp = true`, so a scaffolded app is not silent. The
provider's `DefaultLevel` is only used when that config key is unset or invalid;
it defaults to `InfoLevel`.

## Levels

| Constant | Numeric value | Notes |
|---|---|---|
| `DebugLevel` | `-4` | `slog.LevelDebug`. |
| `InfoLevel` | `0` | `slog.LevelInfo`. |
| `WarnLevel` | `4` | `slog.LevelWarn`. |
| `ErrorLevel` | `8` | `slog.LevelError`. |
| `FatalLevel` | `12` | hex extension matching charmbracelet/log. |

`Level` is an alias of `slog.Level`, so hex levels pass anywhere slog expects
one. `ParseLevel` accepts `debug`, `info`, `warn`, `error`, and `fatal`;
`SetLevel` and `GetLevel` update or read the installed handler.

`Fatal` is different from the other helpers. It routes through
charmbracelet/log's handler (slog has no fatal level), logs at `FatalLevel`, and
**terminates the process with status 1**. It takes no context, so it never
carries trace correlation. Use it only at the top of `main`; a fatal call skips
every deferred shutdown.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `Init` | `func Init(opts ...Option)` | Installs the global handler. Last call wins. |
| `WithLevel` | `func WithLevel(level Level) Option` | Minimum emitted level. |
| `WithCaller` | `func WithCaller(enabled bool) Option` | Adds `file:line`. |
| `WithTimestamp` | `func WithTimestamp(enabled bool) Option` | Adds the log timestamp. |
| `WithoutStyles` | `func WithoutStyles() Option` | Disables hex's colour palette. |
| `WithTraceCorrelation` | `func WithTraceCorrelation() Option` | Opt-in span annotation; see below. |
| `SetOutput` | `func SetOutput(w io.Writer)` | Redirects the charm handler globally. |
| `SetColorProfile` | `func SetColorProfile(profile termenv.Profile)` | Locks the ANSI profile. |
| `SetLevel`, `GetLevel` | `func SetLevel(Level)`, `func GetLevel() Level` | Runtime level control. |
| `SetCaller`, `SetTimestamp` | `func SetCaller(bool)`, `func SetTimestamp(bool)` | Runtime display toggles. |
| `ParseLevel` | `func ParseLevel(s string) (Level, error)` | String to level. |
| `Logger` | `func Logger() *slog.Logger` | `slog.Default()`. |
| `Handler` | `func Handler() slog.Handler` | The installed handler. |
| `With`, `WithGroup` | `func With(args ...any) *slog.Logger`, `func WithGroup(name string) *slog.Logger` | Scoped loggers. |
| `Debug`, `Info`, `Warn`, `Error` | `func(msg string, args ...any)` | Package-level slog helpers. |
| `Fatal` | `func(msg string, args ...any)` | Logs and exits; `main` only. |
| `NewErrorReport` | `func NewErrorReport(context.Context, error) ErrorReport` | Canonical boundary report with envelope, model/action, and context correlation. |
| `ReportError` | `func ReportError(context.Context, ErrorReport)` | Logs once and records bounded telemetry once. |
| `WithPrincipal`, `PrincipalFromContext` | context helpers | Attach/read local principal correlation metadata. |
| `ErrorReport`, `Correlation`, `Severity`, `ErrorReporter` | reporting types | Canonical aliases/types shared with `hex/telemetry`. |

Attribute helpers are re-exported from `log/slog` so callers do not need both
imports: `String`, `Int`, `Int64`, `Uint64`, `Float64`, `Bool`, `Any`, and
`Group`. `Attr` is an alias of `slog.Attr`.

## Example

```go
package main

import (
	"errors"

	"github.com/jordanbrauer/hex/log"
)

func main() {
	log.Init(log.WithLevel(log.InfoLevel))

	log.Info("server starting",
		log.String("addr", ":8080"),
		log.Int("workers", 4),
		log.Group("db", log.String("driver", "sqlite")),
	)

	logger := log.With(log.String("request_id", "req-42"))
	logger.Warn("slow query", log.Int("ms", 1200))

	if err := run(); err != nil {
		log.Error("run failed", log.String("error", err.Error()))
	}
}

func run() error {
	return errors.New("boom")
}
```

```text
INFO server starting addr=:8080 workers=4 db="[driver=sqlite]"
WARN slow query request_id=req-42 ms=1200
ERRO run failed error=boom
```

The text renderer abbreviates `ERROR` to `ERRO` and renders a group as a
bracketed string. A JSON or OTel handler sees the same records as nested
objects; the record shape is slog's, not hex's.

## Configuration

`hex/log/provider` reads three keys from the `log` namespace:

| Key | Type | Default | Effect |
|---|---|---|---|
| `log.level` | `debug`, `info`, `warn`, `error` | `info` | Calls `SetLevel`. CUE rejects an unknown value at config Load; a Store without the schema logs a warning and keeps the default. |
| `log.caller` | bool | `false` | Calls `SetCaller`. |
| `log.timestamp` | bool | `true` | Calls `SetTimestamp`. |

The defaults and CUE schema are embedded in `log/provider/config/log.toml` and
`log/provider/config/log.cue`. `log.caller` is only applied when the key is
present, and the same is true for `log.timestamp`; an absent key leaves the
value `Init` installed. The schema's level union is
`debug | info | warn | error`; `ParseLevel` also accepts `fatal`, but the config
schema does not.

## Trace correlation

Correlation is opt-in and annotation-only (ADR-0024,
`docs/adr/0024-telemetry-log-correlation-bridge.md`):

```go
log.Init(
	log.WithLevel(log.InfoLevel),
	log.WithTraceCorrelation(),
)

ctx, span := tracer.Start(context.Background(), "handle-request")
defer span.End()

log.Logger().InfoContext(ctx, "handled", log.String("route", "/users"))
```

When the context carries a valid span, the record gains `trace_id`, `span_id`,
and — when sampled — `trace_flags`. Inside a `WithGroup`, those attributes nest
in that group like any other attribute.

Two limits matter:

- Only **context-carrying** calls correlate. Use `Logger().InfoContext` or
  `Logger().LogAttrs`. The package helpers (`log.Info`, `log.Debug`, …) pass a
  background context and never gain trace attributes. `log.Fatal` takes no
  context at all.
- The attributes are ordinary record fields, not OTel `LogRecord`s. No OTel logs
  SDK is involved; a collector that parses `trace_id`/`span_id` can join the
  record to its trace.

Omitting `WithTraceCorrelation` leaves output byte-for-byte unchanged. A
consumer who swaps `slog.Default` for their own handler can wrap it with
`telemetry.LogHandler` directly.

## Reporting boundary errors

`log.ReportError(ctx, report)` is the canonical boundary error reporter. It
emits one structured `hex/log` record and records once through `hex/telemetry`
(`telemetry.RecordError`): bounded span attributes/event plus the bounded
`hex.errors` metric. `log.NewErrorReport(ctx, err)` builds the report from any
error and captures trace/span/principal correlation from `ctx`;
`log.WithPrincipal(ctx, id)` attaches a local principal for correlation; the
`hex/auth/http` and `hex/auth/basic` guards attach the authenticated Principal
ID automatically, and `log.PrincipalFromContext(ctx)` reads it back without
exposing it in public payloads.

Stable log fields are `error.code`, `error.kind`, `error.message`,
`error.retryable`, `error.operation`, `error.model`, `error.action`,
`error.recovered`, optional `error.fields`/`error.attrs`/`error.details`,
request/trace/principal correlation, and local-only `error.cause` and
`error.stack`. The `error.message` value is the wire-safe envelope message;
local causes and stacks never appear in public payloads, span attributes, or
metric labels.

`ErrorReport`, `Correlation`, and `Severity` are aliases for the
`hex/telemetry` report types, and `ErrorReporter` is
`func(context.Context, ErrorReport)`. Boundaries with an injectable hook
(`web`, `model/mcp`, `bdd/lua`) call the supplied reporter once instead of the
default. Custom reporters replace the default; call `log.ReportError` once to
keep canonical logging and telemetry. See [[Errors]], [[Telemetry]], and
[[Handle and report errors]] for the full attribute and boundary tables.

## Failure modes and threading

| Situation | Result |
|---|---|
| `Init` was never called | Package helpers use Go's standard `slog.Default` handler, not hex's charm handler. Handler-dependent calls (`Fatal`, `SetLevel`, `GetLevel`, `SetOutput`, and the other handler mutators) lazily install the charm handler first. |
| Level below the threshold | Record is dropped by the handler. |
| Invalid `log.level` in config | CUE rejects it at config Load; without the schema, the provider logs a warning and keeps its default level. |
| `Fatal` is called | Record is written and the process exits with status 1; deferred functions do not run. |
| `SetOutput` after a consumer replaced `slog.Default` | Has no effect on the replacement handler; redirect through that handler instead. |
| A package helper is called inside a span | No `trace_id`/`span_id`; use a context-carrying call. |

`slog` handlers are safe for concurrent use, so logging from many goroutines
does not need a lock. Call `Init` once, before the App boots; use `SetLevel` for
runtime changes instead of re-installing handlers while requests are in flight.
`hex/log` never owns the output file or stream — `SetOutput` only redirects the
handler, and closing the writer remains the caller's job.

The Lua `log` module (`hex/log/lua`) exposes `debug`, `info`, `warn`, and
`error` with an optional attributes table; see [[Lua bindings]] for the
`(value, err)` convention those functions follow.

## References

- GoDoc: [`hex/log`](https://pkg.go.dev/github.com/jordanbrauer/hex/log)
- ADR-0024 (`docs/adr/0024-telemetry-log-correlation-bridge.md`) — the
  correlation-only bridge, its opt-in option, and its limits.
- ADR-0014 (`docs/adr/0014-telemetry-wraps-otel.md`) — the telemetry wrapper
  whose deferred logger clause ADR-0024 supersedes.
- Tests: `log/log_test.go`, `log/error_test.go`, `telemetry/log_test.go`, `log/lua/lua_test.go`
- Guides: [[Install and scaffold your first project]] — where `log.Init` and the
  log provider are wired into a scaffolded app.
- [[Deploy, observe and secure a hex app]] — production log levels,
  trace-correlated records, and the request logger's uncorrelated access lines.
- Related: [[App]], [[Environments]], [[Lua bindings]], [[Errors]], [[Telemetry]], [[Handle and report errors]]
