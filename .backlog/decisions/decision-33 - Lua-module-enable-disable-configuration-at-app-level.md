---
id: decision-33
title: Lua module enable/disable configuration at app level
date: '2026-12-21T19:54:00Z'
status: proposed
---
## Context

Apps install the Lua modules their providers contribute (decision-18), but
there is no application-level way to turn modules off — useful for hardening
production scripts (e.g. db/disk) without removing the provider. TASK-122
holds the open design questions (config shape, default-on vs default-off,
error on disabled module access).

## Decision

Pending. Settle:

1. Config shape — a `lua.modules.enabled` allow-list vs `lua.modules.disabled`
   deny-list in app TOML + env override.
2. Default posture — all installed modules on (opt-out) vs explicit allow-list.
3. Access behaviour — `require("db")` on a disabled module returns a canonical
   not-found/disabled error naming the module.

## Consequences

- Implementation ticket split from TASK-122 once the three points are settled:
  provider respects the config, `require` behaviour tested, docs reference updated.
- Default must not silently drop modules existing apps rely on.
