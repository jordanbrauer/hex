---
id: TASK-8
title: Resolve ADR-0014 telemetry-log bridge consequence
status: Done
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-06T20:41:00Z'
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
- [x] #1 hex/telemetry exposes an slog.Handler wrapper that appends trace_id, span_id (and trace_flags when sampled) from the record context; no OTel logs SDK dependency.
- [x] #2 hex/log.Init gains an opt-in WithTraceCorrelation() option that installs the wrapper around the charmbracelet handler; omitting it preserves current output exactly.
- [x] #3 Black-box tests: a record logged inside a span carries IDs matching the span context; a record outside any span gains no trace attributes; WithAttrs/WithGroup compose without panic.
- [x] #4 docs/adr/0024-*.md records the decision (Decision/Context/Consequences, past tense) superseding ADR-0014 logger clause; ADR-0014 carries a pointer to it.
- [x] #5 gofmt clean, go vet, go test -race ./... green; no new dependency in go.mod.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add telemetry.LogHandler — an slog.Handler wrapper that appends trace_id/span_id (and trace_flags when sampled) from the record context, composing WithAttrs/WithGroup; tests in telemetry/log_test.go (inside span, outside span, unsampled, attrs/group).
2. Add log.WithTraceCorrelation() option; log.Init wraps the charmbracelet handler only when set; tests in log/log_test.go assert default output has no trace attrs and the option adds IDs from the record context.
3. Write docs/adr/0024-telemetry-log-correlation-bridge.md (Decision/Context/Consequences, past tense) superseding ADR-0014 logger clause; add pointer in 0014; cite ADR-0024 in telemetry package doc.
4. Verify: gofmt -l ., go build ./..., go vet ./..., go test -race ./...; confirm no go.mod/go.sum change. Independent reviewer subagent, then one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented per decision-1 option A. telemetry/log.go: LogHandler(next slog.Handler) decorates Handle by reading trace.SpanContextFromContext, appending trace_id/span_id (hex) when the span context is valid and trace_flags (TraceFlags().String(), e.g. "01") only when sampled; WithAttrs/WithGroup re-wrap the decorated handler. log.WithTraceCorrelation() sets a traceCorrelation flag in options; Init wraps the charmbracelet handler only when set, so the default path is unchanged (pinned byte-for-byte by tests). Dependency direction stays log -> telemetry; telemetry core imports only OTel + stdlib. No new module dependency (go.mod/go.sum unchanged). Documented limitations: correlation only applies to context-carrying calls (InfoContext/LogAttrs) since package-level helpers use a background context; log.Fatal bypasses the wrapper (charm's Fatal takes no context); attributes nest under an open slog group (inherent handler behaviour). Evidence: 11 ticket tests pass (go test ./log/ ./telemetry/ -v), gofmt -l . clean, go build ./..., go vet ./..., go test -race ./... => 83 packages ok, 0 FAIL. Lint deferred to CI (golangci-lint not installed locally).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: new telemetry.LogHandler slog.Handler wrapper (telemetry/log.go) appending trace_id/span_id/trace_flags from the record context; new opt-in log.WithTraceCorrelation() that logs.Init applies around the charmbracelet handler (log/log.go); black-box tests in telemetry/log_test.go and log/log_test.go (inside span, unsampled, remote span, outside span, WithAttrs/WithGroup composition, exact default output); ADR-0024 records the decision and supersedes ADR-0014's logger clause, with a pointer in 0014 and ADR citations in the telemetry package doc.
Why: closes ADR-0014's open consequence per decision-1 option A (correlation-only bridge, no OTel logs SDK).
Verification: gofmt -l . clean; go build ./...; go vet ./...; go test -race ./... green (83 packages); go.mod/go.sum unchanged; independent reviewer 5/5 ACs pass, 0 blocking findings. Lint deferred to CI (golangci-lint unavailable locally).
Risks: correlation attrs nest under an open slog group and are absent from log.Fatal and non-context log calls — all documented; revisit if the OTel Go logs SDK stabilises.
<!-- SECTION:FINAL_SUMMARY:END -->
