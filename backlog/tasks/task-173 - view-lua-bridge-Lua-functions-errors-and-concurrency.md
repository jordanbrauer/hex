---
id: TASK-173
title: 'view/lua: bridge Lua functions, errors and concurrency'
status: Done
assignee: []
created_date: '2026-12-15T17:15:00Z'
updated_date: '2026-12-15T19:36:00Z'
labels:
  - lua
  - view
  - feature
milestone: m-12
dependencies:
  - TASK-172
type: feature
ordinal: 173000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Complete the Lua template script runtime after discovery: wrap Lua function globals into Go template funcs with hex/lua/conv argument and return conversion, (value, err) handling, SafeHTML/template.HTML support, error propagation, compiled-script caching, and per-scope state pooling for concurrent renders.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Lua function globals are callable from templates with Go/Lua conversion through hex/lua/conv and documented (value, err) semantics.
- [x] #2 Errors identify the script and Lua function; values can return trusted HTML through SafeHTML without bypassing normal escaping.
- [x] #3 Scripts are cached after load; Lua states are pooled/made safe for concurrent renders; no per-render script execution.
- [x] #4 Tests cover arguments, table returns, errors, trusted HTML, concurrency/race and state reuse.
- [x] #5 gofmt, vet, build, race tests and lint pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Extend view/lua bridge with conv-based arguments/returns, documented (value, err) semantics, SafeHTML marker mapping to template.HTML, and script+function error identity.
2. Cache compiled scripts once per loader and add per-scope Lua state pools initialized from cached chunks, seeding the load state and wiring inherited funcs through owner-scope pools; make Close release all pooled states.
3. Add embedded testdata fixtures and black-box tests for arguments, table returns, (value, err) success/error, error identity, trusted HTML vs escaping, state reuse, sequential load-once and concurrent/race rendering.
4. Verify gofmt, build, vet, targeted uncached view/lua race tests, full race tests and just lua-check; run independent review, check ACs and commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented the view/lua template runtime bridge: exported Lua globals call from templates through hex/lua/conv in both directions; tables return as map[string]any/[]any; two results follow documented (value, err) semantics (Lua nil success, non-nil second result propagated as an error) while >2 results stay []any; errors carry source script path + Lua function name. SafeHTML registers an internal script global returning private Go userdata restored to template.HTML at the template/data boundary (including nested tables and inherited scopes), while ordinary strings/tables stay escaped; template data cannot forge the userdata marker. Compiled hexlua.Script chunks are cached per loader and per-scope state pools seed the load-time state, borrow per call, lazily initialize additional concurrent states from cached chunks, and close all states via Loader.Close; inherited funcs call owner-scope pools. Added black-box bridge fixtures/tests for arguments, table returns, (value, err) success/error identity, runtime error identity, SafeHTML vs escaping, marker forgery rejection, pooled state reuse, load-once, and concurrent/race renders. Evidence: gofmt -l . empty; go build ./...; go vet ./...; go test -race -count=1 ./view/lua ./view; go test -race ./...; just lua-check clean; golangci-lint run ./view/lua/ 0 issues (repo-wide run only reports 6 pre-existing findings in untouched site/view files). Independent review round 2: 5/5 ACs PASS, 0 blocking findings. Non-blocking follow-ups for TASK-175 docs: Teal scripts calling SafeHTML need a global type declaration, and mutable Lua state is per pooled state.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: completed view/lua runtime bridge (conv argument/return conversion, (value, err) convention, script+function error labels, SafeHTML userdata -> template.HTML with normal escaping preserved), added cached compiled chunks with per-scope concurrent Lua state pools and owner-scope inherited calls, and added embedded bridge fixtures plus black-box tests for arguments, table returns, errors, trusted HTML, forgery rejection, state reuse, concurrency/race.
Why: TASK-173 finishes the post-discovery runtime without changing TASK-172 discovery/scope semantics or view/bundle seams, and leaves provider/embed wiring and full docs to TASK-174/TASK-175.
Verification: gofmt clean, go build ./..., go vet ./..., go test -race -count=1 ./view/lua ./view, go test -race ./..., just lua-check; golangci-lint run ./view/lua/ 0 issues; full repo lint has only 6 pre-existing findings in untouched files.
Risks: pooled states give each state independent mutable Lua globals (documented state reuse test relies on this); Close assumes renders have completed; Teal SafeHTML global typing is a TASK-175 documentation concern.
<!-- SECTION:FINAL_SUMMARY:END -->
