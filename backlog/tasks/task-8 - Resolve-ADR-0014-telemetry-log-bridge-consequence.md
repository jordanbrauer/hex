---
id: TASK-8
title: Resolve ADR-0014 telemetry-log bridge consequence
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-06T20:36:00Z'
labels:
  - docs
milestone: m-0
dependencies: []
references:
  - docs/adr/
ordinal: 8000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
ADR-0014 shipped hex/telemetry with no logger bridge in v1 — an open consequence. Decided (decision-1, option A): implement a correlation-only slog bridge — append trace_id/span_id from the record context in `hex/telemetry` and expose `log.WithTraceCorrelation()`; no OTel logs SDK. ADR-0024 supersedes ADR-0014's logger clause.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex/telemetry exposes an slog.Handler wrapper that appends trace_id, span_id (and trace_flags when sampled) from the record context; no OTel logs SDK dependency.
- [ ] #2 hex/log.Init gains an opt-in WithTraceCorrelation() option that installs the wrapper around the charmbracelet handler; omitting it preserves current output exactly.
- [ ] #3 Black-box tests: a record logged inside a span carries IDs matching the span context; a record outside any span gains no trace attributes; WithAttrs/WithGroup compose without panic.
- [ ] #4 docs/adr/0024-*.md records the decision (Decision/Context/Consequences, past tense) superseding ADR-0014 logger clause; ADR-0014 carries a pointer to it.
- [ ] #5 gofmt clean, go vet, go test -race ./... green; no new dependency in go.mod.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Constraints for TASK-8 (orchestrator): telemetry core must not import hex/log (log -> telemetry direction only); no new dependency (OTel trace + slog already present); default logging behaviour unchanged when the option is off.
<!-- SECTION:NOTES:END -->
