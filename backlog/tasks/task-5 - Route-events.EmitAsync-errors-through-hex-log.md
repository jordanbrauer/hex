---
id: TASK-5
title: Route events.EmitAsync errors through hex/log
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-06T20:33:00Z'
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
- [ ] #1 events/bus.go reports async subscriber errors through hex/log (hexlog.Error with event + error attrs); the direct log/slog import and call are gone.
- [ ] #2 Package doc and EmitAsync docstring say errors are reported through the framework logger, not stdlib slog.
- [ ] #3 Black-box test proves the async error path logs and does not panic: install a capturing slog handler as default, emit an async event whose subscriber errors, assert one record with event name and error, and that the background goroutine terminates.
- [ ] #4 gofmt clean, go vet, go test -race ./... green; no new public API.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Resolved 2026-12-06 during m-0 run: use hex/log directly (option A). Rationale: hex/log imports no hex packages (acyclic), queue/jobs already reports through hexlog, and an injectable hook would be the only one of its kind in the framework. No WithErrorHandler API.
<!-- SECTION:NOTES:END -->
