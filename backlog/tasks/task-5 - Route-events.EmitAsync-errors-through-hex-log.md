---
id: TASK-5
title: Route events.EmitAsync errors through hex/log
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-05T21:57:00Z'
labels:
  - bug
milestone: m-0
dependencies: []
references:
  - events/events.go
ordinal: 5000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
events.EmitAsync logs handler errors via stdlib log/slog directly, bypassing the framework logger (hex/log wraps charmbracelet/log) — inconsistent with the rest of the framework.

CORRECTION (2026-12-05): there is NO import cycle. hex/log imports no hex packages and hex/events imports only log/slog, so `events -> log` is acyclic; the trivial fix (import hex/log, drop the slog call) compiles today.

The real call is layering/testability: should a low-level primitive depend on the global mutable hex/log logger, or should EmitAsync take an injectable error handler/logger (test-friendly, keeps events dependency-free)? Pick one before implementing. Either way, black-box tests must prove the async error path does not panic and is observable (handler invoked or logged).
<!-- SECTION:DESCRIPTION:END -->
