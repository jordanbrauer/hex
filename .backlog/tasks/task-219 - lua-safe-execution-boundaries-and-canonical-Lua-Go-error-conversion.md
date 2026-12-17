---
id: TASK-219
title: 'lua: safe execution boundaries and canonical Lua/Go error conversion'
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-17T20:33:00Z'
labels:
  - lua
  - repl
  - bdd
  - site
  - view
  - feature
milestone: m-19
dependencies:
  - TASK-218
ordinal: 219000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Harden every Lua entry/exit boundary for ADR-0036: compile/load errors return Go errors; Environment.Exec/ExecString/ExecFile must not re-panic at application boundaries (protected calls + last-resort recover -> canonical internal error with local stack metadata); module callbacks return canonical structured errors rather than panicking; stored Lua callbacks in bdd/lua, repl/lua, view/lua, and site/lua use protected calls + last-resort recover and map failures consistently (BDD test failure, REPL transcript/log, HTTP error, CLI error). Preserve LState serialization/owner rules and trusted-Lua decision-6 limits. Include safe boundary helpers and docs/tests for Lua runtime errors, Go callback panics, raw error("msg") vs structured errors, tracebacks, and serialization. Coordinate with errors/lua conversion seam without implementing the errors module itself (TASK-220).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 lua.Environment compile/load/exec safe boundaries return Go errors (including canonical internal conversion for escaped panics/stacks locally) rather than re-panicking; normal Lua errors retain tracebacks; error mapping distinguishes compile/Lua runtime/Go callback panic/raw error.
- [ ] #2 lua.Module callback boundaries preserve canonical Go errors for structured Lua conversion and never let callback/VM panics escape a protected boundary; raw functions documented as owning their stack behavior.
- [ ] #3 bdd/lua, repl/lua, view/lua, and site/lua stored callback boundaries all use protected calls plus last-resort recover and surface canonical failures to their surfaces; BDD tracebacks/test failures, REPL transcript/log behavior, and HTTP/view/site propagation remain correct.
- [ ] #4 LState access remains serialized/owned (REPL invoke locking, fresh BDD suite env, synchronous view/site); docs state recover limits (infinite loops/OOM/fatal runtime/concurrency need budgets/isolation/owner loops) and trusted-Lua policy.
- [ ] #5 Black-box tests cover Lua error/panic sources, Go binding panic, raw vs structured propagation seam, callback recover, traceback/report split, concurrency/race, and architecture boundaries; no new dependencies; gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Audit every Lua entry/callback boundary and define safe call/recover helper + canonical error mapping. 2. Harden Environment load/exec, module bindings, and stored callback adapters (bdd/repl/view/site) while preserving tracebacks/serialization. 3. Add black-box safety/conversion tests and docs limits/trusted-Lua policy. 4. Run gates, review, commit.
<!-- SECTION:PLAN:END -->
