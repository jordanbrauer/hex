---
id: TASK-128
title: 'lua: variadic function support in module descriptors and generated stubs'
status: Done
assignee: []
created_date: '2026-12-07T20:15:00Z'
updated_date: '2026-12-07T20:26:00Z'
labels:
  - lua
  - core
milestone: m-8
dependencies:
  - TASK-102
ordinal: 128000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Owner decision (2026-12-07) on the db design: variadic arguments are a general descriptor feature, not a db-only workaround. Add variadic metadata to lua.Function (e.g. a Variadic(type) option, default type any) so a function can declare trailing varargs; genlua renders them as `...: <type>` in the Teal signature and LuaDoc, Module.Validate keeps rejecting non-snake visible names, and Install is unchanged (handlers read extra arguments via Call). Add a small Call helper for the variadic tail (e.g. Args(from int) []lua.LValue or Rest) to avoid hand-rolled loops. Tests: signature rendering, determinism, Teal check, runtime tail access, generated stub/hex.3, no new deps.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 lua.Function/lua.Module expose variadic metadata; genlua renders `...: <type>` (default any) plus a LuaDoc tag.
- [x] #2 Call offers a documented helper for arguments after a fixed index; handlers can consume them without hand-rolled stack loops.
- [x] #3 Generated stub + Teal type-check tests (positive/negative) and hex.3 updated; just lua-check clean.
- [x] #4 No new dependencies; gofmt/vet/race/examples/lint green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add lua.Variadic FuncOption + Function.VariadicType (default any) and Validate the type is non-blank Teal type, not a snake_case name.
2. Render the variadic tail in genlua: `...: <type>` in the signature and `---@vararg <type>` LuaDoc tag; pin bytes + determinism in genlua tests, plus Teal accept/reject type checks against the rendered stub.
3. Add Call.Args(from) and Call.ArgValues(from) for the variadic tail; test runtime access through an installed module in lua/call_test.go.
4. Add genman fixture/test coverage for a variadic signature in hex.3; regenerate stubs + manpages (`go run ./cmd/hex gen-man`).
5. Docs: variadic section in docs/wiki/content/lua-bindings.md and a sentence in ADR-0026.
6. Verify: gofmt, build, vet, test -race, just examples, just lua-check, gen-man, lint.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented general variadic descriptor support (not db-specific):
- lua.Function.VariadicType (empty = not variadic) plus the lua.Variadic(types ...string) FuncOption. The option defaults to "any", reads at most one type, and a blank option value falls back to "any".
- genlua renders the tail last in the Teal signature (`...: <type>`) and tags it with LuaDoc `---@vararg <type>`; the `---@param ... <type>` form is documented as the unused equivalent. Fields, records and all other output are unchanged; bytes are deterministic.
- Call.Args(from) returns the raw tail LValues (index below 1 clamps to 1, no tail yields an empty slice, caller-passed nils are preserved). Call.ArgValues(from) converts the tail with lua/conv and names the failing position. The existing accessors are untouched.
- Module.Validate still applies snake_case to every Lua-visible name; VariadicType is a Teal type string, exempt from the naming rule, but a declared-blank type is rejected. Install is unchanged.

Docs: new "Variadic arguments" section in docs/wiki/content/lua-bindings.md, `---@vararg` added to the stub-tags section, a paragraph in ADR-0026, and a CONTEXT.md glossary entry.

Evidence:
- genlua: byte-exact stub plus same-descriptor determinism (TestRender_emitsDeterministicVariadicSignatures); Teal accepts and rejects calls against the rendered stub (TestRender_variadicStubTypechecksCallers + testdata/variadic_accept.tl, testdata/variadic_reject.tl, the negative asserting "expected integer"); blank-type rejection (TestRender_rejectsBlankVariadicType).
- lua: metadata defaults/exposure (TestModule_exposesVariadicMetadata), runtime tail access through an installed module (TestCall_argsReadsTheVariadicTail, TestCall_argValuesConvertsTheVariadicTail), Validate (TestModule_validateRejectsBlankVariadicType).
- genman: testdata/probe.d.tl now carries `query: function(sql: string, ...: any): ({{string:any}}, string)`; TestGenMan_skipsCommentLinesInsideRecords asserts hex.3 renders that signature verbatim and that the LuaDoc prose/tags stay comments.
- `go run ./cmd/hex gen-lua` and `go run ./cmd/hex gen-man` leave the tree clean: no cataloged module declares varargs yet, and hex.3 already renders db's `...: any` from its hand-written stub. TASK-124 (db migration) is the first consumer of Variadic.
- Gates: gofmt clean, go build ./..., go vet ./..., go test -race ./..., just examples, just lua-check, GOTOOLCHAIN=go1.26.11 just lint (golangci-lint: 0 issues).

Review: two independent subagent review rounds; 4/4 ACs PASS, 0 blocking findings. Round-1 non-blocking items were fixed (empty-tail consistency, self-contained Args example, blank/multi-type tests, stale Validate wording, genlua package doc, stronger negative-teal assertion, explicit-nil ArgValues, "spread" vocabulary); Raw+Variadic and padded-type trimming were deliberately deferred (renderer is handler-agnostic; Param.Type is equally untrimmed).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added variadic metadata to the Lua module descriptor (`lua.Variadic` / `Function.VariadicType`, default Teal type `any`), rendered it as `...: <type>` plus a `---@vararg <type>` tag in generated Teal stubs, added `Call.Args`/`Call.ArgValues` for consuming the trailing arguments, and documented the feature in the wiki, ADR-0026 and CONTEXT. Validate keeps the snake_case rule for names and rejects a declared-blank variadic type; Install is unchanged.

Why: TASK-124 needs db functions like `query(sql, ...)` to describe their tail through the descriptor instead of a hand-written stub. Making variadic a general descriptor feature keeps the runtime module and the generated stub/stub doc in agreement.

Verification: gofmt clean; go build ./...; go vet ./...; go test -race ./...; just examples; just lua-check; GOTOOLCHAIN=go1.26.11 just lint (0 issues). Byte-exact stub + determinism, Teal accept/reject against the rendered stub, runtime tail access, metadata defaults and Validate are all covered by tests; gen-man leaves docs/man unchanged (no cataloged module declares varargs yet; db's hand-written stub already renders `...: any`).

Risks: `Variadic` reads only the first type and treats a blank option value as `any` (documented); padded type strings are rendered verbatim like `Param.Type`; the first real user of the feature is TASK-124.
<!-- SECTION:FINAL_SUMMARY:END -->
