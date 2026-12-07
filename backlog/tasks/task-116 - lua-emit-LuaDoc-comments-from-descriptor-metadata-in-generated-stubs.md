---
id: TASK-116
title: 'lua: emit LuaDoc comments from descriptor metadata in generated stubs'
status: To Do
assignee: []
created_date: '2026-12-07T18:32:00Z'
updated_date: '2026-12-07T18:32:00Z'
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
- [ ] #1 genlua.Render emits the function Doc as `---` prose plus `---@param name type` / `---@return type` tags from Params/Returns; output is deterministic and the module header stays StubDoc-short.
- [ ] #2 All descriptor-backed stubs (cache, disk, future modules) regenerate with the comments; `just lua-check` is clean and no hand edits are needed.
- [ ] #3 Teal type-check tests still pass; genman output is unchanged (comments ignored), and hex(3) has no unintended drift.
- [ ] #4 Render tests cover prose formatting, tags for params/returns/optional params, empty and multiline docs, and byte-stable idempotency.
- [ ] #5 No new module dependencies; gofmt/vet/race, just examples and the pinned lint are green.
<!-- AC:END -->
