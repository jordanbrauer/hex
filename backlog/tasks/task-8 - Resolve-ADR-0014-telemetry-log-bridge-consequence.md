---
id: TASK-8
title: Resolve ADR-0014 telemetry-log bridge consequence
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-04T21:06:00Z'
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

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Decision-1 resolved 2026-12-06 (option A). Scope: ~60-line handler wrapper in telemetry, opt-in option in hex/log, tests for inside/outside-span records, ADR-0024, supersession pointer in ADR-0014. Revisit only if the OTel logs SDK leaves beta.
<!-- SECTION:NOTES:END -->
