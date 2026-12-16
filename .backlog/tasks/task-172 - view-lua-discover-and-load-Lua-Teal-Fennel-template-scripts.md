---
id: TASK-172
title: 'view/lua: discover and load Lua/Teal/Fennel template scripts'
status: Done
assignee: []
created_date: '2026-12-15T17:15:00Z'
updated_date: '2026-12-15T19:25:00Z'
labels:
  - lua
  - view
  - feature
milestone: m-12
dependencies:
  - TASK-171
type: feature
ordinal: 172000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add the optional hex/view/lua loader for arbitrary .lua, .tl and .fnl files under the view/theme FS. Scripts in one directory share an environment, execute once at engine build/reload before template parsing, and expose top-level globals: functions to FuncMap and values to map data; local stays private. No special data filename and no export table.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Any .lua, .tl or .fnl under the template root is discovered; no special filename or return export table is required.
- [x] #2 Same-directory scripts share a scope environment and can call each other; parent scopes are inherited; local definitions stay private; stdlib/internal globals are excluded.
- [x] #3 Top-level global functions become template funcs and non-function globals become root map data defaults; same-scope duplicate globals are load errors.
- [x] #4 Teal/Fennel scripts compile through hex/lua before execution; scripts load once before templates parse; errors identify the script path.
- [x] #5 Tests cover .lua/.tl/.fnl discovery, shared env, inheritance, shadowing, duplicate errors, local privacy and gotmpl rendering; no component registry is introduced.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add view/lua package with Loader/Load discovery of .lua/.tl/.fnl under an fs.FS, compiling through hex/lua Teal/Fennel support.
2. Build per-directory shared Lua environments with inherited parent scopes, child shadowing, sibling isolation, safe stdlib sanitization, and per-script global snapshots excluding stdlib/internal globals and private locals.
3. Convert top-level global functions to template funcs (minimal conv bridge seam for TASK-173) and non-function globals to data defaults; report same-scope duplicates naming both script paths and load errors naming the script path.
4. Add embedded testdata fixtures and black-box tests for .lua/.tl/.fnl discovery, shared env, inheritance/shadowing/isolation, duplicate errors, local privacy, stdlib/internal exclusion, load-once, error paths, gotmpl rendering, and Pug.
5. Update README package matrix if needed, then verify gofmt, go build, go vet, go test -race, just lua-check and review.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented hex/view/lua Loader: walks any fs.FS for arbitrary .lua/.tl/.fnl files, compiles all scripts through hex/lua LanguageFor/LoadString (Teal/Fennel supported) before execution, and loads each script once before template parsing. Each directory gets one shared safe-stdlib Lua environment; parent scopes are inherited (including functions callable from child scripts with lexical parent resolution), child scopes shadow, siblings stay isolated, local definitions stay private, and stdlib/compiler/internal globals are excluded by before/after snapshots plus proxy write tracking. Top-level globals become view.ScopeTree funcs (minimal conv bridge seam marked for TASK-173) or map-root data defaults via Bundle.Scopes; same-scope duplicates name both script paths, and load/compile/runtime errors name the script path. Added black-box view/lua tests and embedded testdata fixtures for discovery of all three languages, shared env, inheritance/shadowing, sibling isolation, duplicate function/data errors, local privacy, stdlib/internal exclusion, load-once, error paths, gotmpl rendering and basic Pug rendering. Updated README package matrix and doc-1 package row. Evidence: gofmt -l . empty; go build ./...; go vet ./...; go test -race ./... (all packages incl view/lua); just lua-check clean; golangci-lint unavailable locally (CI). Independent subagent review: 5/5 ACs PASS, 0 blocking findings (non-blocking notes left: deterministic duplicate key iteration and optional extra edge fixtures).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added optional hex/view/lua package (Loader.Load/Scopes/Close), per-directory Lua/Teal/Fennel scope loading into view.ScopeTree, minimal Go template function bridge seam for TASK-173, black-box tests with testdata fixtures, and README/doc-1 registration.
Why: TASK-172 delivers m-12 script discovery/loading and scope environment semantics without pulling TASK-173 bridge/concurrency/SafeHTML/caching work into scope or introducing a component registry.
Verification: gofmt -l . (empty), go build ./..., go vet ./..., go test -race ./... all pass; just lua-check clean; no Teal stubs affected. Independent reviewer verdict 5/5 ACs pass, 0 blocking findings; golangci-lint deferred to CI.
Risks: minimal bridge returns multiple Lua results as []any and does not yet implement TASK-173 (value, err), SafeHTML, caching or per-scope state pooling; duplicate error key choice over maps is nondeterministic when one script collides on multiple names (non-blocking).
<!-- SECTION:FINAL_SUMMARY:END -->
