---
id: decision-32
title: Teal record types: derive from Go structs vs manual Module declaration
date: '2026-12-21T19:54:00Z'
status: proposed
---
## Context

TASK-115 decodes Lua tables into Go structs for typed table/struct args, but
the Teal side spells the record type manually in `Param.Type`, so the stub
and the Go struct can drift. TASK-121 is the design ticket deferred from
TASK-115/TASK-105.

## Decision

Pending. Choose derive-vs-manual for Teal record declarations:

- Option A — derive records from the Go struct types used by `Call.Decode`
  (explicit schema metadata or struct tags), removing manual drift at the
  cost of generator complexity and tag discipline.
- Option B — keep a manual record field on `Module`, with the drift risk
  documented and caught by review/docs.

## Consequences

- If Option A: `genlua` emits record declarations from struct metadata;
  follow-up implementation ticket split from TASK-121.
- If Option B: the manual record convention is documented in the bindings
  reference and generated stubs stay hand-declared records.
