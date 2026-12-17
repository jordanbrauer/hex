---
title: Telemetry
summary: "One-call OpenTelemetry setup: tracer and meter providers, stdout and OTLP exporters, propagation, service resources, shutdown, provider config, and trace-correlated logs."
aliases: [telemetry, hex/telemetry, opentelemetry, otel, tracing, metrics, tracer, meter, span, exporter, otlp, log correlation, trace id, hex/telemetry/provider, error reporting]
tags: [reference, observability]
verified_until: 2027-06-08
infobox:
  package: "`hex/telemetry`"
  provider: "`hex/telemetry/provider`"
  config: "`telemetry.*` ([[Configuration]])"
  related: "[[Logging]], [[Build metadata]], [[Environments]], [[Providers]], [[Install and scaffold your first project]]"
---

# Telemetry

`hex/telemetry` is the framework's OpenTelemetry setup. One `Setup` call builds
a tracer provider, a meter provider, a service resource, and W3C propagation,
then installs them as the OTel globals so every library that calls
`otel.Tracer` or `otel.Meter` sees the same pipeline. A single `Shutdown`
flushes and closes both providers.

The wrapper covers the two signals hex apps need today — traces and metrics —
with two exporters: stdout for development and OTLP over gRPC for production.
Anything else is one import away: the `Options` escape hatches accept any OTel
SDK exporter. See ADR-0014
(`docs/adr/0014-telemetry-wraps-otel.md`) for the wrapper decision, and
ADR-0024 (`docs/adr/0024-telemetry-log-correlation-bridge.md`) for the log
correlation bridge described below.

## When to use it

- In `main` (or `hex/telemetry/provider` in a hex app) once, before serving
  traffic.
- To emit spans around a unit of work: an HTTP request, a queue job, a cron run,
  an outbound call.
- To emit counters, histograms, and gauges through an OTel meter.
- To give application logs `trace_id`/`span_id` fields so a backend can join
  them to the span that produced them.

Do not create a second telemetry stack beside it. `Setup` owns the OTel globals;
a second `Setup` replaces them, and the first `Provider` still owns the providers
it created. Call it once per process.

## The mental model

```text
telemetry.Setup(ctx, Options)
  ├── resource: service.name, service.version, deployment.environment, extras
  ├── tracer provider → batch span processor → exporter (stdout | OTLP | custom)
  ├── meter provider  → periodic reader      → exporter (stdout | OTLP | custom)
  ├── text map propagator: tracecontext + baggage
  └── otel.SetTracerProvider / SetMeterProvider / SetTextMapPropagator

Provider.Shutdown(ctx)
  └── flush + close tracer provider, then meter provider (idempotent)

telemetry.Tracer(name) / telemetry.Meter(name)  → the installed globals
telemetry.LogHandler(next)                       → slog decorator for correlation
```

Two consequences follow from "installs the globals". First, package code should
ask for a `Tracer` or `Meter` by instrumentation name at use time, not cache one
before `Setup`; a tracer obtained from OTel's default no-op provider before setup
records nothing. Second, `Setup` is a startup operation: do not swap providers
while requests are in flight.

## Options

| Field | Type | Default | Meaning |
|---|---|---|---|
| `ServiceName` | `string` | required | `service.name` on every span and metric. `Setup` returns an error when empty. |
| `ServiceVersion` | `string` | empty | `service.version`. Feed `build.Version()` here; the provider does that automatically when config leaves it unset. |
| `Environment` | `string` | empty | `deployment.environment` (`dev`, `staging`, `production`, …). |
| `Exporter` | `Exporter` | zero value (`ExporterNone`) | Selects the exporter for both signals. Pass it explicitly. |
| `ResourceAttributes` | `map[string]string` | nil | Extra resource attributes attached to every span and metric. |
| `TraceExporter` | `sdktrace.SpanExporter` | nil | Overrides the trace exporter for one signal. Wins over `Exporter`. |
| `MetricExporter` | `sdkmetric.Exporter` | nil | Overrides the metric exporter for one signal. Wins over `Exporter`. |

> [!WARNING]
> `ExporterNone` is the zero value of `Exporter`, so `Options{ServiceName: …}`
> with no `Exporter` discards spans and metrics. Pass `ExporterStdout` or
> `ExporterOTLP` when calling `Setup` directly. The provider avoids the trap by
> resolving its config to `stdout` before it calls `Setup`.

## Exporters

| Value | Traces | Metrics | Use |
|---|---|---|---|
| `ExporterNone` (`0`) | No exporter; spans are created but discarded | No exporter; instruments record into the SDK but nothing is exported | Tests and local runs that should stay silent |
| `ExporterStdout` | Pretty-printed JSON objects to stdout | JSON to stdout | Development, debugging, a quick look at one span |
| `ExporterOTLP` | OTLP over gRPC | OTLP over gRPC | Production collectors (Grafana Alloy, OTel Collector, Datadog Agent, Honeycomb, …) |

The OTLP exporter reads its endpoint and headers from the standard environment
variables — `OTEL_EXPORTER_OTLP_ENDPOINT`,
`OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`, `OTEL_EXPORTER_OTLP_METRICS_ENDPOINT`, and
their headers/timeout companions. `hex/telemetry` does not add a second config
surface for them. An unrecognised `Exporter` value falls back to stdout.

`TraceExporter` and `MetricExporter` are the escape hatch for anything the two
built-ins do not cover: pass a Jaeger, Prometheus, Zipkin, or in-memory
exporter. The signal-specific field wins over `Exporter`.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `Setup` | `func Setup(ctx context.Context, opts Options) (*Provider, error)` | Builds and installs the globals. Requires `ServiceName`. |
| `Provider.Shutdown` | `func (p *Provider) Shutdown(ctx context.Context) error` | Flushes and closes both providers. Idempotent; errors are joined. |
| `Provider.TracerProvider` | `func (p *Provider) TracerProvider() *sdktrace.TracerProvider` | Escape hatch for samplers and span processors. |
| `Provider.MeterProvider` | `func (p *Provider) MeterProvider() *sdkmetric.MeterProvider` | Escape hatch for readers and views. |
| `Provider.Resource` | `func (p *Provider) Resource() *resource.Resource` | The configured resource; useful in tests. |
| `Tracer` | `func Tracer(name string, opts ...trace.TracerOption) trace.Tracer` | `otel.Tracer` against the installed global. |
| `Meter` | `func Meter(name string, opts ...metric.MeterOption) metric.Meter` | `otel.Meter` against the installed global. |
| `LogHandler` | `func LogHandler(next slog.Handler) slog.Handler` | Decorates a slog handler with trace correlation; see below. Existing `trace_id`/`span_id` attributes are not duplicated. |
| `ErrorReport`, `Correlation`, `Severity` | report types | Transport-neutral boundary error record shared with `hex/log`. |
| `NewErrorReport`, `RecordError` | report helpers | Build a report/context-correlation record and record bounded span attributes/event plus the `hex.errors` metric. |
| `WithPrincipal`, `PrincipalFromContext` | context helpers | Attach/read principal correlation metadata for logs and reports. |

`Provider` also exposes the underlying SDK providers so a consumer can add a
span processor, change the sampler, or attach a view. Those changes apply to the
provider `Setup` installed, not to a copy.

## Service resource

Every span and metric carries a resource built from `Options`:

```text
service.name            <- ServiceName (required)
service.version         <- ServiceVersion (optional)
deployment.environment  <- Environment (optional)
<key>=<value>           <- ResourceAttributes (optional)
```

The provider fills `service.version` from `hex/build.Version()` when
`telemetry.service_version` is empty, so emitted telemetry identifies the build
that produced it without extra wiring. See [[Build metadata]].

## The service provider

`hex/telemetry/provider` reads `telemetry.*` config, calls `Setup` during
`Boot`, binds the returned `*telemetry.Provider` into the [[Container]] under
`"telemetry"`, and calls `Shutdown` during app shutdown. It requires the
`*config.Store` binding under `"config"`, so register `hex/config/provider`
first (the scaffold does).

| Config key | Type | Default | Effect |
|---|---|---|---|
| `telemetry.service_name` | `string` | `""` | Becomes `Options.ServiceName`. An empty value makes `Setup` fail, so set it. |
| `telemetry.service_version` | `string` | `""` | `Options.ServiceVersion`; empty means `build.Version()`. |
| `telemetry.environment` | `string` | `""` | `Options.Environment` / `deployment.environment`. |
| `telemetry.exporter` | `"stdout"`, `"otlp"`, `"grpc"`, `"otlp-grpc"`, `"none"`, `"off"`, `"disabled"`, `""` | `"stdout"` | Selects both exporters. `otlp`/`grpc`/`otlp-grpc` are aliases; `none`/`off`/`disabled` disable export. An unknown value falls back to stdout, and an empty string (or an unset key) maps to stdout. |

The defaults and CUE schema live in `telemetry/provider/config/telemetry.toml`
and `telemetry/provider/config/telemetry.cue`; `telemetry/provider.Configs()`
returns them for `hex/config.Provider.Sources`.

| Provider field | Meaning |
|---|---|
| `Binding` | Container name for the `*telemetry.Provider`. Defaults to `"telemetry"`. |
| `Namespace` | Config namespace. Defaults to `"telemetry"`. |
| `ServiceName` | Overrides `telemetry.service_name` when non-empty. |
| `ExporterOverride` | Replaces the config-selected exporter when non-zero. |
| `AdditionalAttrs` | Merged into `Options.ResourceAttributes`. |

The CUE schema rejects an unknown `telemetry.exporter` value at config load;
the fallback to stdout only applies to values that bypass the schema, such as a
direct Go `Options` value or a Store without the schema.

## Error reporting

`telemetry.RecordError(ctx, report)` records one boundary failure without
emitting a log record; `hex/log.ReportError` writes the structured log record
and calls it. If `ctx` carries a recording span, the span receives only bounded
attributes (`error.code`, `error.kind`, `error.retryable`,
`error.operation`, `error.model`, `error.action`, `error.recovered`), an
event named `error` with the same bounded attributes, and an error status for
`SeverityError` (the default; `SeverityWarn` leaves the status unset). The
`hex.errors` counter receives only bounded labels: `code`, `kind`,
`operation`, `model`, and `action`.

Messages, structured fields/attributes/details, causes, stacks, request IDs,
trace/span IDs, principals, and free-form error text are never written to span
attributes or metric labels. `telemetry.NewErrorReport(ctx, err)` captures
trace/span/principal correlation for the log side; see [[Errors]] and
[[Logging]] for the canonical attribute table and [[Handle and report errors]]
for the boundary walkthrough.

## Trace-correlated logs

Correlation is opt-in and annotation-only (ADR-0024). Wrap the handler the app
already uses:

```go
log.Init(
	log.WithLevel(log.InfoLevel),
	log.WithTraceCorrelation(),
)
```

Then log with a context that carries a span:

```go
ctx, span := telemetry.Tracer("checkout/handler").Start(ctx, "POST /checkout")
defer span.End()

log.Logger().InfoContext(ctx, "order accepted", log.String("order_id", "ord-1"))
log.Info("outside a span", log.String("order_id", "ord-2"))
```

The record gains `trace_id`, `span_id`, and — when the span is sampled —
`trace_flags`, named after OpenTelemetry's log data model. With `log.Init`'s
text handler the output looks like this (IDs vary per run):

```text
INFO order accepted order_id=ord-1 trace_id=f302ac42456d021133f5d542d91580ed span_id=4aef534c698dfbe1 trace_flags=01
INFO outside a span order_id=ord-2
```

A JSON handler wrapped with `telemetry.LogHandler` receives the same keys as
JSON fields; the wrapper only adds attributes and leaves the handler's format
alone. If the record already carries `trace_id`, `span_id`, or `trace_flags`
(for example from `log.ReportError`), the wrapper keeps the existing value
instead of adding a duplicate.

The limits are part of the design:

- **No OTel logs SDK.** The bridge adds attributes to ordinary slog records; it
  does not emit OTel `LogRecord`s and needs no logs exporter. A collector that
  already parses `trace_id`/`span_id` can join the record to its trace.
- **Context-carrying calls only.** `Logger().InfoContext` and `Logger().LogAttrs`
  correlate; package helpers such as `log.Info` pass a background context and do
  not. `log.Fatal` takes no context at all.
- **Groups nest the attributes.** On a handler with an open group, `trace_id`
  and `span_id` appear inside that group like any other record attribute. Use
  `WithAttrs` or no group when the backend expects them at the top level.
- **Remote spans correlate too.** A propagated `SpanContext` carries the same
  IDs even when no local span exists.
- **Zero-option output is unchanged.** Omitting `WithTraceCorrelation` leaves
  `log.Init` byte-for-byte as before. A consumer that installs its own
  `slog.Default` handler can wrap it with `telemetry.LogHandler` directly.

See [[Logging]] for the rest of the logging surface.

## Shutdown and threading

Call `Shutdown` once, deferred in the function that owns the kernel (the
scaffold's `run()`, which `main` wraps in `os.Exit`):

```go
tp, err := telemetry.Setup(ctx, telemetry.Options{ /* … */ })
if err != nil {
	return err
}

defer func() {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	_ = tp.Shutdown(shutdownCtx)
}()
```

Traces are batched and metrics are exported by a periodic reader (60 seconds by
default), so a process that exits without `Shutdown` can lose the last batch.
`Shutdown` flushes both, closes both, and is idempotent; a second call is a
no-op. It joins the tracer and meter errors with `errors.Join`, so one failing
signal does not hide the other. The context bounds the flush — give it enough
time for the exporter to drain.

| Situation | Result |
|---|---|
| `ServiceName` empty | `Setup` returns `telemetry: ServiceName is required`. |
| `Exporter` left at its zero value | `ExporterNone`: no exporter is installed, so spans and metrics are discarded silently. |
| Exporter construction fails | `Setup` returns `telemetry: trace exporter: …` or `telemetry: metric exporter: …`. |
| OTLP collector unreachable | Export fails asynchronously through OTel's exporter; `Setup` itself does not require a reachable collector. |
| `Shutdown` context expires | Flush is interrupted; some telemetry can be lost. The providers are still marked shut down. |
| `Tracer`/`Meter` called before `Setup` | OTel's default no-op provider is returned; spans are non-recording and invalid. |
| `Setup` called twice | The globals point at the second pipeline; the first `Provider` still owns its exporters and should be shut down. |
| Log record outside a span | No correlation attributes; the record is otherwise unchanged. |

The tracer and meter providers are safe for concurrent use, and `LogHandler`
adds per-record attributes without shared mutable state; the wrapped handler's
own concurrency contract still applies. `Setup` and `Shutdown` are lifecycle
calls — run them from one goroutine at startup and shutdown, not from request
handlers.

## Example

`ExporterNone` keeps the output deterministic while still exercising the real
tracer, meter, and shutdown path:

```go
package main

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex/telemetry"
)

func main() {
	ctx := context.Background()

	tp, err := telemetry.Setup(ctx, telemetry.Options{
		ServiceName:    "checkout",
		ServiceVersion: "1.4.0",
		Environment:    "dev",
		Exporter:       telemetry.ExporterNone,
	})
	if err != nil {
		panic(err)
	}
	defer func() { _ = tp.Shutdown(ctx) }()

	tracer := telemetry.Tracer("checkout/handler")
	ctx, span := tracer.Start(ctx, "POST /checkout")
	defer span.End()

	meter := telemetry.Meter("checkout/handler")
	orders, err := meter.Int64Counter("checkout.orders")
	if err != nil {
		panic(err)
	}
	orders.Add(ctx, 1)

	fmt.Println("span valid:", span.SpanContext().IsValid())
	fmt.Println("trace id:", span.SpanContext().TraceID())
	fmt.Println("sampled:", span.SpanContext().IsSampled())
}
```

```text
span valid: true
trace id: 8c0947c8bbdec7fc091aee617100f095
sampled: true
```

Swap `ExporterNone` for `ExporterStdout` to see one pretty-printed JSON object
per span at shutdown, including the `service.name`, `service.version`, and
`deployment.environment` resource attributes from `Options`. The trace ID is
random on every run.

## References

- GoDoc: [`hex/telemetry`](https://pkg.go.dev/github.com/jordanbrauer/hex/telemetry)
- ADR-0014 (`docs/adr/0014-telemetry-wraps-otel.md`) — the OTel wrapper,
  exporter defaults, and the deferred logger clause.
- ADR-0024 (`docs/adr/0024-telemetry-log-correlation-bridge.md`) — the
  correlation-only logging bridge and its limits.
- Tests: `telemetry/telemetry_test.go`, `telemetry/log_test.go`, `telemetry/error_test.go`
- Guide: [[Deploy, observe and secure a hex app]] — exporter choice, OTLP
  environment variables, shutdown/flush, and trace-correlated logs in a running
  service.
- Related: [[Logging]], [[Build metadata]], [[Environments]], [[Configuration]],
  [[Providers]], [[Lua bindings]], [[Errors]], [[Handle and report errors]]
