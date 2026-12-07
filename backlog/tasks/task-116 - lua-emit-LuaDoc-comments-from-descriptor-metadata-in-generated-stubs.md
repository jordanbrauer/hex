---
id: TASK-116
title: 'lua: emit LuaDoc comments from descriptor metadata in generated stubs'
status: Done
assignee: []
created_date: '2026-12-07T18:32:00Z'
updated_date: '2026-12-07T18:36:00Z'
labels:
  - lua
  - tooling
  - docs
milestone: m-8
dependencies:
  - TASK-103
ordinal: 116000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Owner request (2026-12-07): generated .d.tl stubs should expose the scripting API as LuaDoc so users and LLMs can see module/function docs, types and params without reading Go. Minimal version first.

Do: genlua.Render emits, inside each generated stub record, the function markdown from Function.Doc as `---` comment lines plus LuaDoc tags generated from descriptor metadata: `---@param <name> <type>` for every Param and `---@return <type>` for every Returns entry. Keep the module header short (StubDoc), as today. No per-param/per-return prose yet - that is a follow-up task once the structure lands. Optional params still get their name/type tag (Teal has no optional function-type syntax).

LuaDoc tags are documentation-only: the Teal compiler ignores comments and editor support varies; do not claim IDE/LLM support beyond the file content. Comments inside a record are ignored by genman, so hex(3) stays signatures-only. Everything remains generated from metadata: no hand-written comments, no drift; `just lua-check` and teal.Check stay green.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 genlua.Render emits the function Doc as `---` prose plus `---@param name type` / `---@return type` tags from Params/Returns; output is deterministic and the module header stays StubDoc-short.
- [x] #2 All descriptor-backed stubs (cache, disk, future modules) regenerate with the comments; `just lua-check` is clean and no hand edits are needed.
- [x] #3 Teal type-check tests still pass; genman output is unchanged (comments ignored), and hex(3) has no unintended drift.
- [x] #4 Render tests cover prose formatting, tags for params/returns/optional params, empty and multiline docs, and byte-stable idempotency.
- [x] #5 No new module dependencies; gofmt/vet/race, just examples and the pinned lint are green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Render function Doc as `---` prose and Params/Returns as `---@param`/`---@return` tags in genlua.Render; document the tags are documentation-only.
2. Extend genlua render tests: prose formatting (multiline/blank), param/return/optional tags, empty Doc, byte-stable render, reference cache/disk stubs.
3. Skip `--`/`---` comment lines inside records in genman parseTealStub; add a genman test with a colon-bearing comment fixture under testdata/.
4. Regenerate cache/disk stubs (just lua), verify lua-check and hex(3) gen-man diff are clean.
5. Run gofmt, build, vet, race tests, just examples, pinned lint; independent review; one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented in cmd/hex/app/command/genlua/render.go: renderField emits Function.Doc as `---` prose (blank markdown line -> bare `---`, trailing whitespace trimmed), then `---@param <name> <type>` per Param (optional params included, same name/type) and `---@return <type>` per Returns entry, then the record field. Header stays GeneratedHeader + StubDoc. Tags are documented as documentation-only in Render, the genlua package comment, and docs/wiki/content/lua-bindings.md; no per-param/return prose (Param.Doc deliberately unused, noted in renderField).

Regenerated cache/lua/cache.d.tl and disk/lua/disk.d.tl with `just lua`; no hand edits. genman parseTealStub now skips `--`/`---` comment lines while building a record, so prose colons are not parsed as fields; new genman_test (testdata/probe.d.tl fixture) proves hex.3 renders signatures only. Verified the test fails when the parser case is reverted (bogus `probe.--- Returns `(value` field and 2 probe fields).

Evidence: just lua-check clean; go run ./cmd/hex gen-man produced no docs/man diff (hex.3 unchanged); Teal Check tests green; gofmt -l . empty; go build ./...; go vet ./...; go test -race ./... (92 ok, 0 fail); just examples; GOTOOLCHAIN=go1.26.11 just lint (golangci-lint v2.15.0, 0 issues).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: genlua.Render/renderField emits markdown Doc + LuaDoc param/return tags as comments in generated records; cache/disk stubs regenerated; genman skips comment lines inside records so hex(3) stays byte-identical; render and genman tests added; generator docs and the Lua-bindings wiki page note the tags are documentation-only.

Why: the descriptor stays the single source of truth, and scripts/readers see function docs and types without reading Go, without affecting Teal checking or hex(3).

Verification: just lua-check, gen-man no-diff, gofmt, build, vet, go test -race (92 packages), just examples, pinned just lint (0 issues).

Risks: none identified; tags are comments only. Deferred as scoped: per-param/per-return prose and any IDE-specific tag spelling.
<!-- SECTION:FINAL_SUMMARY:END -->
