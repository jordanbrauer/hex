---
id: TASK-220
title: 'errors/lua: structured Lua errors module and generated Teal stub'
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-17T20:33:00Z'
labels:
  - errors
  - lua
  - feature
milestone: m-19
dependencies:
  - TASK-218
  - TASK-219
ordinal: 220000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Implement the descriptor-backed require("errors") Lua module from ADR-0036/doc-15: static hand-written hex/errors/lua descriptor with snake_case kind helpers (invalid, unauthorized, forbidden, not_found, conflict, rate_limited, timeout, unavailable, internal, new), records for error/field_error/options, immutable error table methods with/wrap, errors.is(err, definition_or_code), errors.raise(err), and __tostring rendering. Convert canonical Go errors to structured Lua tables and Lua error tables back to canonical Go errors at module/boundary seams while preserving (value, err) tuple semantics (pre-1.0 string->table ABI change documented); raw Lua errors map to canonical internal/script errors with traceback locally. Add generated errors.d.tl via gen/framework/catalog.go + just lua, LuaDoc/docs, catalogue/manpage checks, Teal typing/drift tests, and runtime tests. App error definitions are runtime values via errors.conflict(...), not generated functions per code; static errors module descriptor vs dynamic model/action descriptors stays distinct.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex/errors/lua provides descriptor-backed require("errors") with kind helpers/options/records, immutable structured error tables (code/kind/message/attrs/fields/retryable/visibility), metatable __tostring, :with/:wrap, errors.is, and errors.raise; generated errors.d.tl/LuaDoc/catalogue/manpage and drift checks pass.
- [ ] #2 Go module errors convert to structured Lua error tables preserving code/kind/message/fields/attrs; Lua error tables convert back to canonical Go errors; (value, err) semantics remain, raw error("msg")/runtime errors map canonically with local traceback, and existing non-nil/tostring checks work.
- [ ] #3 Lua definitions/templates/attrs render statically and via boundaries without hiding structure in strings; app-specific codes are runtime values (no per-error codegen) and static errors descriptor usage is documented alongside dynamic model/action descriptors.
- [ ] #4 Black-box tests/fixtures cover Go->Lua and Lua->Go conversion, all kind helpers, attrs/fields, templates, immutability, errors.is/raise, raw errors, Teal typing/type errors, stub drift, BDD/REPL integration basics, and architecture boundaries; migration notes documented.
- [ ] #5 No new dependencies; gofmt/vet/build/race/arch/lint/lua-check/man-check/docs-site checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add errors/lua descriptor/records/functions and runtime error table conversion with metatable methods. 2. Wire Lua/Go conversion into module bindings and safe boundary seam; document ABI migration. 3. Generate errors.d.tl, catalogue/manpage/LuaDoc; add tests/drift/Typing checks and docs. 4. Run gates, review, commit.
<!-- SECTION:PLAN:END -->
