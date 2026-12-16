---
id: TASK-107
title: 'search: Lua bindings'
status: Done
assignee: []
created_date: '2026-12-07T01:14:00Z'
updated_date: '2026-12-07T18:59:00Z'
labels:
  - lua
  - feature
milestone: m-8
dependencies:
  - TASK-103
ordinal: 107000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Milestone "Lua API parity": add Lua bindings for hex/search in the decision-18 module-descriptor shape (Full-text search (memory/sqlite) — index/query/delete, hit tables.). Follow the (value, err) tuple convention and ship a generated Teal stub; register from the package's provider in Register (soft no-op when no shared lua env). Do not add a new binding implementation style — extend the descriptor/builder if something is missing.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex/search/lua exposes New(bindings) *lua.Module with documented functions and a generated stub.
- [x] #2 Provider installs the module in Register and no-ops cleanly without a shared lua environment.
- [x] #3 Black-box Lua tests cover each function and the error path; Teal type-check test passes.
- [x] #4 wrapped-libraries/AGENTS/docs updated only if the surface changes them.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Extend lua.Module with auxiliary Teal record metadata (Record/RecordField + Records accessor) and render it from genlua ahead of/after the module record.
2. Add search/lua: New(bindings) *lua.Module with add/update/delete/search, Call.Decode into TASK-115 structs, explicit "all"|"any"|"phrase" mode mapping, Luau-style {total,hits} results, module.md + docs/*.md, generated search.d.tl.
3. Add search/lua/provider: installs the module in Register against a consumer-supplied search.Index; silent no-op without a shared lua env.
4. Register search in the genlua catalog; add black-box Lua tests (memory driver, all functions, modes, errors, empty results), Teal type-check tests against the generated stub, and provider install/no-op tests.
5. Update CONTEXT.md Module glossary + genlua catalog comment; regenerate hex.3.
6. Verify: gofmt, go build, go vet, go test -race, just examples, just lua-check, gen-man, lint.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented: search/lua exposes New(bindings) *lua.Module with add/update/delete/search; documents and queries decode via Call.Decode into TASK-115 structs; mode is the explicit string all|any|phrase (default all), and raw overrides text+mode so it is not validated; results are {total, hits={{id,score,snippet}}} and the module never closes the caller-owned index. search/lua/provider installs the module in Register against a consumer-supplied search.Index and silently no-ops when no lua env is bound (search/provider stays opener-only). Added a small additive lua.Module extension (Record/RecordField/Records) rendered by genlua after the module record, so the generated search.d.tl declares document/query/hit/results; search joined the genlua catalog and hex.3 gained a search module section plus the four types. Tests: black-box Lua suite on the memory driver with a fixed schema (all functions, modes, paging/fields, empty results, argument/decode/index errors, duplicate add, unknown/double delete, close-spy, context-spy, nil-results guard), Teal positive + two negative type-checks, provider install/no-op/phase tests. Docs: CONTEXT.md, AGENTS.md, docs/wiki/content/lua-bindings.md (Auxiliary records), justfile comment; wrapped-libraries unchanged (no new dependency, go.mod untouched).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: new search/lua (descriptor, module.md, docs/*.md, generated search.d.tl) and search/lua/provider; additive aux-record support in lua.Module + genlua; search cataloged; hex.3 regenerated; docs updated. Why: Lua API parity for hex/search in the decision-18 descriptor shape. Verification: gofmt clean, go build, go vet, go test -race ./... (all packages), just examples, just lua-check, golangci-lint v2.15.0 0 issues, gen-man idempotent; man-check's pre-commit diff is the expected uncommitted hex.3 change. Risks: aux records are hand-declared Teal metadata (TASK-121 still owns deriving them from Go structs); provider swallows any container.Make error for the lua binding, matching cache/disk/db precedent.
<!-- SECTION:FINAL_SUMMARY:END -->
