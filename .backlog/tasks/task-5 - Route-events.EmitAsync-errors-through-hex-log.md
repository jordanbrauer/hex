---
id: TASK-5
title: Route events.EmitAsync errors through hex/log
status: Done
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-06T20:36:00Z'
labels:
  - bug
milestone: m-0
dependencies: []
references:
  - events/bus.go
ordinal: 5000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
events.EmitAsync logs handler errors via stdlib log/slog directly, bypassing the framework logger (hex/log wraps charmbracelet/log) — inconsistent with the rest of the framework.

CORRECTION (2026-12-05): there is NO import cycle. hex/log imports no hex packages and hex/events imports only log/slog, so `events -> log` is acyclic; the trivial fix (import hex/log, drop the slog call) compiles today.

The real call is layering/testability: should a low-level primitive depend on the global mutable hex/log logger, or should EmitAsync take an injectable error handler/logger (test-friendly, keeps events dependency-free)? Pick one before implementing. Either way, black-box tests must prove the async error path does not panic and is observable (handler invoked or logged).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 events/bus.go reports async subscriber errors through hex/log (hexlog.Error with event + error attrs); the direct log/slog import and call are gone.
- [x] #2 Package doc and EmitAsync docstring say errors are reported through the framework logger, not stdlib slog.
- [x] #3 Black-box test proves the async error path logs and does not panic: install a capturing slog handler as default, emit an async event whose subscriber errors, assert one record with event name and error, and that the background goroutine terminates.
- [x] #4 gofmt clean, go vet, go test -race ./... green; no new public API.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Replace log/slog in events/bus.go with hex/log Error (event + error attrs); update package doc and EmitAsync docstring.
2. Add black-box test in events/bus_test.go installing a capturing slog handler as default; assert one Error record with event name + error and that dispatch finishes.
3. Verify: gofmt -l ., go build ./..., go vet ./..., go test -race ./... .
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented option A: events imports github.com/jordanbrauer/hex/log unaliased (no collision in package events, so no alias per AGENTS.md) and calls log.Error with event + error attrs; the log/slog import and call are gone. Package doc and EmitAsync docstring now name the framework logger. Black-box test TestEmitAsync_logsSubscriberError (package events_test) installs a recording slog.Handler via slog.SetDefault with t.Cleanup restore, emits an async event with a failing subscriber followed by a trailing subscriber that closes a channel, and asserts: exactly one Error record, event attr == order.paid, error attr contains boom, and dispatch finishes within 1s (goroutine terminates). Mutation-checked: deleting the log call makes the test fail with 'EmitAsync did not log the subscriber error within 1s'. Evidence: gofmt -l . clean, go build ./... ok, go vet ./... ok, go test -race ./... green (120 packages), go test -race -count=5 -run TestEmitAsync ./events/ green and race-free. golangci-lint is not installed locally, so just lint/just check deferred to CI. Review: fresh subagent 4/4 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: events/bus.go now reports EmitAsync subscriber errors through hex/log instead of stdlib log/slog; package doc and EmitAsync docstring updated. Added black-box test events/bus_test.go that captures slog records and proves the async error path logs one Error with event + error attrs and does not leak its goroutine.

Why: the framework logger (charmbracelet/log via hex/log) was bypassed, so async event errors escaped the app log configuration. Owner settled the layering call on 2026-12-06 as option A (direct hex/log, no injectable hook) because hex/log imports no hex packages (acyclic) and queue/jobs already does the same.

Verification: gofmt -l . clean; go build ./...; go vet ./...; go test -race ./... green across 120 packages; go test -race -count=5 -run TestEmitAsync ./events/ green; mutation check confirms the new test fails when the log call is removed. Lint (golangci-lint) deferred to CI — not installed locally.

Risks: none material; events now depends on hex/log, which is acyclic and already the pattern used by queue/jobs, web, cli, and mcp.
<!-- SECTION:FINAL_SUMMARY:END -->
