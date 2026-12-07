---
id: TASK-115
title: 'lua: decode Lua tables into Go structs (typed table/struct args)'
status: To Do
assignee: []
created_date: '2026-12-07T17:21:00Z'
updated_date: '2026-12-07T17:25:00Z'
labels:
  - lua
  - feature
milestone: m-8
dependencies:
  - TASK-102
ordinal: 115000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Owner request (2026-12-07): Lua bindings must be able to accept table arguments as typed Go structs, not just raw *lua.LTable/map[string]any. Today lua.Call exposes Table/OptTable returning *lua.LTable, and lua/conv.ToGo decodes tables to map[string]any or []any only - no struct binding. This shows up wherever an options/argument table is natural (db exec/query options, ai call options, queue publish options).

Add a dependency-free reflection decoder (do not adopt yuin/gluamapper: it is one-way table->Go only, last released 2015, and its coercion rules differ from lua/conv):
- conv.Decode(lv lua.LValue, out any) error populating structs, maps, slices/arrays, nested structs, pointers (nil = absent), with integral checks for integer fields and clear path-aware errors (e.g. "options.timeout_ms: want integer, got string").
- Call.Decode(n int, out any) error and an optional-argument sibling; handlers stay in the (value, err) convention.
- Struct field naming: a lua:"name" tag with case-insensitive field-name fallback and "-" to skip; decide unknown-field policy (recommended: strict by default with an IgnoreUnknown option, because silent typos in Lua is the failure mode we are trying to remove).
- No auto-generated Teal record types yet: descriptor Param.Type stays an explicit Teal type string; deriving stub records from Go structs is a follow-up decision for gen-lua/TASK-105.

Keep it black-box tested and dependency-free; this decoder should be what TASK-104 uses when migrating db/ai option tables.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 conv.Decode (and Call.Decode/OptDecode) bind a Lua table into structs/maps/slices, including nested structs, pointers and numeric coercion with integral checks; errors carry the field path.
- [ ] #2 Tag/naming rules are implemented and documented (lua tag, case-insensitive fallback, skip, unknown-field policy with an option).
- [ ] #3 Black-box tests cover nested values, slices, pointers/absent fields, unknown fields under both policies, wrong types and numeric edge cases.
- [ ] #4 No new module dependencies; the decoder is exported API with full docstrings and does not change existing Handlers.
- [ ] #5 gofmt clean, go vet, go test -race ./..., just examples, GOTOOLCHAIN=go1.26.11 just lint green; docs mention the struct-argument pattern.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Defaults chosen at pickup (2026-12-07): tag `lua`, case-insensitive field-name fallback, `-` skips, unknown fields are an error by default with an explicit IgnoreUnknown option; pointer fields mean "absent"; integer fields accept Lua numbers only when integral and in range (no implicit string->number coercion); errors carry the field path. API suggestion: conv.Decode(lv, out) strict plus conv.DecodeWith(lv, out, conv.IgnoreUnknown()) (or equivalent), and Call.Decode/OptDecode wrappers. Struct-decoding does not generate Teal records; Param.Type stays explicit.
<!-- SECTION:NOTES:END -->
