---
id: decision-1
title: 'Telemetry log bridge: implement slog-to-OTel bridge or formally defer'
date: '2026-12-04T21:05:00Z'
status: accepted
---
## Context

ADR-0014 shipped `hex/telemetry` with configured tracer + meter + propagation
behind a single `Shutdown`, but explicitly deferred the logger bridge: the
original plan (doc-1, Phase 17) promised "a logger bridge from hex/log so
spans carry log correlation" and v1 did not deliver it. This is an open
consequence of a locked ADR — it needs either implementation or a superseding
ADR recording the deferral.

Linked work: TASK-8.

## Decision

**Implemented the correlation-only bridge** — option 1, scoped to trace
correlation rather than OTel log emission.

`hex/telemetry` gains a slog handler wrapper that reads the record's
context and appends `trace_id` / `span_id` (and `trace_sampled`) from the
active span; `hex/log.Init` gains an opt-in `WithTraceCorrelation()`
option that installs it around the charmbracelet handler. No OTel logs SDK
dependency: the beta Go logs signal is deliberately not adopted.

Rejected: option 2 (formal defer) — the original Phase 17 promise is
cheap to keep, and collector-side correlation requires every consumer to
hand-wire the same attributes. Option 3 (full `otelslog` bridge) — the
logs SDK remains beta; revisit when it is stable, tracked as a note on
TASK-8 rather than a blocker.

ADR-0024 supersedes ADR-0014's deferred-logger clause. The `hex/ai` ADR
(TASK-82) takes 0025.

## Consequences

- TASK-8 is now implementable: handler wrapper + `WithTraceCorrelation()`
  + tests asserting IDs on records inside and outside spans, and absence
  gracefully when no span exists.
- `hex/log` keeps charmbracelet/log as the only handler backend; the
  wrapper composes with `WithAttrs`/`WithGroup`.
- Revisit trigger: OTel Go logs SDK reaches stable — then consider emitting
  real log records instead of attributes (new decision, not silent scope
  creep).
- ADR-0014 gets a short "see ADR-0024" supersession pointer.
## Consequences

Until decided, TASK-8 is blocked. (Superseded premise: doc-1 no longer
claims a log bridge — it records the ADR-0014 deferral — so the only open
question is implement vs formally defer.)
