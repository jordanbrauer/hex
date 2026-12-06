# ADR 0024 — hex/log correlates records with the active telemetry span

- **Status:** Accepted
- **Packages:** `hex/telemetry` (new `LogHandler`), `hex/log` (new `WithTraceCorrelation` option)
- **Supersedes:** ADR-0014's deferred-logger clause (the "No logger bridge in v1" section only; the rest of ADR-0014 stands)
- **Tracker:** milestone m-0, backlog decision-1, TASK-8

## Decision

We implemented a correlation-only logging bridge between `hex/log` and
`hex/telemetry`:

- `telemetry.LogHandler(next slog.Handler) slog.Handler` returns a handler
  that reads `trace.SpanContextFromContext(ctx)` in `Handle` and appends
  `trace_id` and `span_id` (hex strings) to the record when the span
  context is valid, plus `trace_flags` (the W3C flags byte, e.g. `"01"`
  when sampled) when the span is sampled. `WithAttrs` and `WithGroup`
  re-wrap the decorated handler so the wrapper composes with either.
- `log.WithTraceCorrelation()` is an opt-in `log.Init` option that
  installs the wrapper around the charmbracelet handler. Omitting it
  leaves `log.Init` output byte-for-byte unchanged.
- No OTel logs SDK dependency was added. The OTel Go logs signal stayed
  beta, so the bridge annotates ordinary log records rather than emitting
  `LogRecord`s through an OTel exporter: `log/slog` and
  `go.opentelemetry.io/otel/trace` were already direct dependencies, and
  `go.mod` did not change.
- The dependency direction is one-way: `hex/log` imports `hex/telemetry`,
  never the reverse. `hex/telemetry`'s core continues to import only OTel
  and the standard library.

We rejected the two alternatives from decision-1: formally deferring the
bridge again (the original Phase 17 promise was cheap to keep, and
collector-side correlation would require every consumer to hand-wire the
same attributes), and adopting `go.opentelemetry.io/contrib/bridges/otelslog`
with the logs SDK (beta; see the revisit trigger below).

## Context

ADR-0014 shipped `hex/telemetry` with a tracer provider, meter provider,
propagation, and a single `Shutdown`, but deliberately deferred the logger
bridge: `hex/log` wraps charmbracelet/log, which does not speak OTel logs,
and both obvious bridges — rewriting `hex/log` onto `log/slog` + `otelslog`
or writing a custom writer that emits `LogRecord`s — were larger than one
phase. That left an open consequence: the plan's Phase 17 promise of spans
carrying log correlation was undelivered, so a record logged inside a span
carried no trace identifiers unless the consumer extracted them by hand.

decision-1 settled the follow-up in favour of implementing the promise at
the cheapest useful scope. Correlation is what makes logs and traces
navigable in a backend; emitting real OTel log records is a separate
signal with its own exporter configuration, and the Go logs SDK was still
beta at decision time. Annotating the record's attributes gives every
collector that already parses `trace_id`/`span_id` the join keys it needs
without a new dependency or exporter.

## Consequences

- Consumers opt in with one option — `log.Init(log.WithTraceCorrelation())`
  — and every record logged through `slog` with a span-bearing context
  carries `trace_id`/`span_id`, so log lines join their trace without
  per-call-site plumbing. The zero-option default is unchanged, so no
  existing output or test shifts.
- The correlation attributes are ordinary record attributes, not native
  OTel log fields. On a handler with an open group they nest inside that
  group like any other attribute; consumers that need them top-level use
  `WithAttrs` or no group.
- Correlation rides on the record's context, so it applies to
  context-carrying calls (`Logger().InfoContext`, `LogAttrs`). The
  package-level helpers (`log.Info`, `log.Debug`, …) pass a background
  context and therefore never carry trace attributes, and a propagated
  remote span context correlates the same as a local span.
- `log.Fatal` still routes straight through charmbracelet's `Fatal`, which
  takes no context, so fatal records carry no correlation attributes.
  Records logged without a span context are untouched.
- charmbracelet/log remains the only handler backend. The wrapper is a
  `slog.Handler` decorator, so a consumer that swaps `slog.Default` for
  their own handler can apply `telemetry.LogHandler` directly.
- Revisit trigger: if the OTel Go logs SDK reaches stable, emitting real
  log records instead of attributes becomes worth a new decision. That is
  not a silent scope extension of this ADR.
- ADR-0014 keeps its tracing/metrics decision and now carries a pointer to
  this record for the logger clause it deferred.
