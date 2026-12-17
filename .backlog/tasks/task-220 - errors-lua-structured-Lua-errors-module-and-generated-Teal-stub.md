---
id: TASK-220
title: 'errors/lua: structured Lua errors module and generated Teal stub'
status: Done
assignee: []
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-17T21:45:00Z'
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
- [x] #1 hex/errors/lua provides descriptor-backed require("errors") with kind helpers/options/records, immutable structured error tables (code/kind/message/attrs/fields/retryable/visibility), metatable __tostring, :with/:wrap, errors.is, and errors.raise; generated errors.d.tl/LuaDoc/catalogue/manpage and drift checks pass.
- [x] #2 Go module errors convert to structured Lua error tables preserving code/kind/message/fields/attrs; Lua error tables convert back to canonical Go errors; (value, err) semantics remain, raw error("msg")/runtime errors map canonically with local traceback, and existing non-nil/tostring checks work.
- [x] #3 Lua definitions/templates/attrs render statically and via boundaries without hiding structure in strings; app-specific codes are runtime values (no per-error codegen) and static errors descriptor usage is documented alongside dynamic model/action descriptors.
- [x] #4 Black-box tests/fixtures cover Go->Lua and Lua->Go conversion, all kind helpers, attrs/fields, templates, immutability, errors.is/raise, raw errors, Teal typing/type errors, stub drift, BDD/REPL integration basics, and architecture boundaries; migration notes documented.
- [x] #5 No new dependencies; gofmt/vet/build/race/arch/lint/lua-check/man-check/docs-site checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Implement hex/errors/lua descriptor (records, kind helpers, errors.new/is/raise, docs, module.md).
2. Extend hex/lua conversion seam for immutable Lua error tables (:with/:wrap, __tostring, template preservation, local plain-error messages) and switch Module.bind plus raw db/webtest tuple helpers to structured tables.
3. Install errors module alongside foundational modules (lua/provider, bdd/lua), catalogue in gen/framework, generate errors.d.tl/manpages, update framework tests and Teal stubs for table ABI.
4. Add black-box errors/lua tests/fixtures (runtime, conversion, immutability, Teal typing/type errors, stub drift, BDD/REPL integration, architecture) and update docs/migration notes.
5. Run gofmt/build/vet/race/arch/lint/lua-check/man-check/docs-site, independent review, finalize ACs and commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented hex/errors/lua static descriptor (error/field_error/options records, snake_case kind helpers, errors.new/is/raise, docs/module.md, generated errors.d.tl) and extended the hex/lua conversion seam with immutable error-table :with/:wrap/__tostring methods, template preservation, canonical Lua->Go conversion with local causes, and template-safe contextual wrapper handling. Switched lua.Module.bind and raw/custom tuple helpers (db.transaction, webtest pages, plugin runtime) from legacy string errors to structured tables; updated framework Teal stubs to type the error slot as any and documented the pre-1.0 string->table ABI migration across wiki/CONTEXT/man/README. Installed require("errors") in lua/provider, bdd/lua suites, and plugin runtime; catalogued errors/lua in gen/framework; regenerated errors.d.tl/hex.3.md. Added black-box runtime/stub/Teal/BDD/REPL/architecture tests and fixtures for all kind helpers, options/templates/fields/details/visibility/retryability, immutability, is/raise, Go<->Lua conversion, raw errors, traceback/cause locality, wrapped Go context and raised-table template re-emission, and stub drift.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added hex/errors/lua (static descriptor, docs, generated errors.d.tl, black-box tests/fixtures), extended lua/errors.go conversion seam with immutable error tables (:with/:wrap/__tostring, template-safe rendering, canonical cause conversion), migrated module tuple ABI to structured error tables across framework bindings/raw helpers/tests/stubs/docs/man, installed errors module in lua/provider+bdd/lua+plugin runtime, updated gen/framework catalogue and migration documentation. Why: ADR-0036/doc-15 require one structured error contract across Go and Lua with a deliberate pre-1.0 string->table ABI migration. Verification: gofmt clean; go build ./...; go vet ./...; go test -race -count=1 ./... (122 packages ok); go test -run '^TestArchitecture_' ./...; golangci-lint run ./... (0 issues); just examples; just docs-site; gen lua/gen man idempotent. Reviewer rounds: round 1 found webtest page/element Teal record error slots still string (fixed + regenerated); round 2 found wrapped-Go/raised-Lua template context loss on :with and strict errors.raise shape (fixed + regression tests). Risks: other module Teal stubs type the error slot as any because Teal auxiliary records are file-local; model/action dynamic descriptors kept distinct; no new dependencies.
<!-- SECTION:FINAL_SUMMARY:END -->
