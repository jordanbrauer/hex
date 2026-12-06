---
id: decision-1
title: 'Telemetry log bridge: implement slog-to-OTel bridge or formally defer'
date: '2026-12-04T21:05:00Z'
status: proposed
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

Pending. Options:

1. **Implement the bridge.** Add a slog `Handler` (or `hex/log` hook) that
   attaches trace/span IDs to log records and/or emits log records as OTel
   log events. Pros: delivers the original Phase 17 promise; log↔trace
   correlation is the main operational payoff of OTel. Cons: OTel's Go logs
   signal was long unstable; adds surface area to both `hex/log` and
   `hex/telemetry`.
2. **Formally defer via superseding ADR.** Write a future ADR (the next free number, currently 0024 — ADR-0018 is now web static assets/compression) closing the
   consequence: logs stay in charmbracelet/log, correlation happens at the
   collector via resource attributes. Pros: honest docs, zero code. Cons:
   consumers wire correlation themselves.

## Consequences

Until decided, TASK-8 is blocked. (Superseded premise: doc-1 no longer
claims a log bridge — it records the ADR-0014 deferral — so the only open
question is implement vs formally defer.)
