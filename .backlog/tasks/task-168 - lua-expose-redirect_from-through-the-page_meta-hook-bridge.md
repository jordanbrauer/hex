---
id: TASK-168
title: 'lua: expose redirect_from through the page_meta hook bridge'
status: Done
assignee: []
created_date: '2026-12-12T00:05:00Z'
updated_date: '2026-12-15T02:58:00Z'
labels:
  - lua
  - site
  - feature
milestone: m-8
dependencies:
  - TASK-154
type: feature
ordinal: 168000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
TASK-154 added redirect_from to frontmatter and site entries, but the Lua page_meta bridge cannot read or set it. Extend the hook metadata record/merge so Lua hooks can inspect and derive redirects while preserving authored redirect semantics.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The Lua page_meta bridge exposes redirect_from as a string list and accepts a replacement list from filters.
- [x] #2 Authored redirect_from survives hooks that do not touch it; hook-set redirects are validated like frontmatter redirects.
- [x] #3 Generated Lua/Teal stubs and LuaDoc include the field without hand-maintained stubs.
- [x] #4 Tests cover read, set, clear, merge semantics and validation failures; docs updated.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add redirect_from to the Lua page_meta/frontmatter bridge conversion (metaToLua/metaFromLua) with merge semantics (absent key preserves authored list, present table replaces/clears).
2. Declare redirect_from on the site module frontmatter and page_meta records in site/lua/lua.go and update LuaDoc source markdown (site/lua/docs/page_meta.md, frontmatter.md) plus site hooks/engine reference docs.
3. Regenerate site/lua/site.d.tl via `just lua` and docs/man via `go run ./cmd/hex gen man`; update Teal record fixtures for redirect_from type-checking.
4. Add black-box Lua hook tests + testdata fixtures for read, set, clear, merge/preserve, hook validation failures and wrong-type errors.
5. Verify gofmt, go build, go vet, go test -race ./..., just lua-check, just lua, just lint (noting golangci-lint availability), just docs-site, just example-site; then fresh reviewer and commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented redirect_from on the Lua page_meta/frontmatter hook bridge (metaToLua/metaFromLua): exposed as a string list, absent key preserves authored redirects, returned list replaces them, and {} clears them. Declared redirect_from on both frontmatter and page_meta records in site/lua/lua.go, updated LuaDoc markdown plus site hooks/engine reference docs, regenerated site/lua/site.d.tl and docs/man/hex.3.md, and added Teal fixture/stub guards. Added black-box Lua hook tests and testdata fixtures covering read, preserve/merge, replacement/normalization, clear, reserved/extension/collision validation failures, and list type errors. Evidence: gofmt clean, go build, go vet, go test -race ./..., golangci-lint 0 issues, gen lua/gen man idempotent, just docs-site, just example-site.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed the Lua site hook bridge to read and accept redirect_from on page meta/frontmatter records, preserved authored redirects when hooks omit the field, routed hook-set lists through the existing frontmatter redirect validation, regenerated Teal/LuaDoc/manpage artifacts, and updated reference docs. Verification: gofmt clean; go build; go vet; go test -race ./...; golangci-lint run ./... 0 issues; docs-site and example-site builds pass. Risks: none beyond hook-set redirects now reaching the existing validation path, which is covered by tests.
<!-- SECTION:FINAL_SUMMARY:END -->
