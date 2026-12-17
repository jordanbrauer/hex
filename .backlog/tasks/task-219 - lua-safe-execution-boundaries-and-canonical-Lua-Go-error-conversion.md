---
id: TASK-219
title: 'lua: safe execution boundaries and canonical Lua/Go error conversion'
status: Done
assignee: []
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-17T21:16:00Z'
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
- [x] #1 lua.Environment compile/load/exec safe boundaries return Go errors (including canonical internal conversion for escaped panics/stacks locally) rather than re-panicking; normal Lua errors retain tracebacks; error mapping distinguishes compile/Lua runtime/Go callback panic/raw error.
- [x] #2 lua.Module callback boundaries preserve canonical Go errors for structured Lua conversion and never let callback/VM panics escape a protected boundary; raw functions documented as owning their stack behavior.
- [x] #3 bdd/lua, repl/lua, view/lua, and site/lua stored callback boundaries all use protected calls plus last-resort recover and surface canonical failures to their surfaces; BDD tracebacks/test failures, REPL transcript/log behavior, and HTTP/view/site propagation remain correct.
- [x] #4 LState access remains serialized/owned (REPL invoke locking, fresh BDD suite env, synchronous view/site); docs state recover limits (infinite loops/OOM/fatal runtime/concurrency need budgets/isolation/owner loops) and trusted-Lua policy.
- [x] #5 Black-box tests cover Lua error/panic sources, Go binding panic, raw vs structured propagation seam, callback recover, traceback/report split, concurrency/race, and architecture boundaries; no new dependencies; gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Audit Lua entry/callback boundaries and add canonical error seam + safe protected/recover helpers in hex/lua.
2. Harden Environment compile/load/check/exec, Module.bind callbacks, and stored callback adapters in bdd/lua, repl/lua, view/lua, site/lua.
3. Add black-box tests/fixtures for canonical mapping, conversion seam, callback recovery, traceback/report separation, concurrency, and architecture boundaries.
4. Update package docs and docs/wiki references/guides for error boundaries, traceback split, trusted-Lua limits, and recover limitations.
5. Run gofmt/build/vet/race/architecture/lint/lua-check/man-check/docs-site gates, independent review, finalize ACs and commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented Lua boundary safety and canonical error conversion seam in hex/lua: compile/load/check return canonical lua.compile errors preserving cause chains; Environment.Exec uses protected PCall plus last-resort recover returning canonical lua.runtime/lua.raw/lua.callback_panic/lua.recovered_panic errors with local tracebacks (TracebackOf/Report/LocalMessage/SummaryError); Module.bind recovers handler/value-conversion panics and routes errors through ErrorInfoOf while keeping the pre-1.0 string tuple with deterministic canonical metadata suffix and no stack leak; ErrorInfo/ErrorToLua/ErrorInfoToLua/ErrorFromLua provide the structured Go/Lua conversion seam for TASK-220. Hardened bdd/lua, repl/lua, view/lua, and site/lua callbacks with protected calls plus last-resort recover, canonical failure surfaces, REPL traceback-to-log/compact-UI split, BDD traceback+code/kind failures, structured returned error tables, and serialized LState ownership. Updated package docs and docs/wiki references/guides for boundary codes, traceback/report split, trusted decision-6 Lua, recover limits, and owner-loop rules. Added black-box tests/fixtures for all error classes, seam round-trips, panic recovery, traceback split, concurrency, and architecture boundaries.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: canonical Lua execution/error boundaries and Go↔Lua conversion seam in lua/errors.go, lua/lua.go, lua/module.go, lua/repl; safe callback boundaries in bdd/lua, repl/lua, view/lua, site/lua; focused wiki/package docs; black-box safety tests/fixtures. Why: ADR-0036/doc-15 require boundary-owned panic safety, canonical error classification, local traceback reporting, and a structured Lua conversion seam without breaking the pre-1.0 (value, err) string ABI yet. Verification: gofmt clean; go build ./...; go vet ./...; go test -race -count=1 ./... (all packages pass); go test -run '^TestArchitecture_' ./...; golangci-lint run ./... (0 issues); just lua-check; just man-check; just docs-site. Risks: legacy module tuple remains a string with metadata suffix until TASK-220 switches module bindings to structured tables; classifyRawFailure uses a documented gopher-lua stack-frame heuristic to distinguish raw error/assert from VM runtime errors; recover cannot cover infinite loops/OOM/fatal runtime/concurrency (documented limits and owner-loop rules).
<!-- SECTION:FINAL_SUMMARY:END -->
