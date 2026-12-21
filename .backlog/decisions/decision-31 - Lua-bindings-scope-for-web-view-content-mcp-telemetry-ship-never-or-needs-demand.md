---
id: decision-31
title: >-
  Lua bindings scope for web, view, content, mcp, telemetry: ship, never, or
  needs-demand
date: '2026-12-21T19:54:00Z'
status: proposed
---
## Context

Milestone m-8 ("Lua API parity") left five packages without a Lua surface:
web, view, content, mcp, telemetry. Each has Go providers but the binding
value is unclear: web (server lifecycle vs script control), view (template
rendering from Lua?), content (loader vs site engine already exposes pages),
mcp (server/tool registration; TASK-101 model-action MCP adapter shapes the
story), telemetry (tracing/metrics from scripts?). TASK-110 is the
assessment ticket; no bindings are built under this decision or the task.

## Decision

Pending. Assessment outcome: for each of the five packages, record one of
`ship` (with a split implementation ticket), `never` (with the reason), or
`needs-demand` (with the trigger that would reopen it).

## Consequences

- The `ship` / `never` / `needs-demand` table is appended here once TASK-110
  completes; concrete bindings only for `ship` packages, each under its own
  ticket in the decision-18 descriptor shape with generated Teal stubs.
- No Lua surface for a `never` package; no code changes in this decision.
