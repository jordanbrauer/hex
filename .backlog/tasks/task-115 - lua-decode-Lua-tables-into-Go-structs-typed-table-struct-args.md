---
id: TASK-115
title: 'lua: decode Lua tables into Go structs (typed table/struct args)'
status: Done
assignee: []
created_date: '2026-12-07T17:21:00Z'
updated_date: '2026-12-07T17:49:00Z'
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
- [x] #1 conv.Decode (and Call.Decode/OptDecode) bind a Lua table into structs/maps/slices, including nested structs, pointers and numeric coercion with integral checks; errors carry the field path.
- [x] #2 Tag/naming rules are implemented and documented (lua tag, case-insensitive fallback, skip, unknown-field policy with an option).
- [x] #3 Black-box tests cover nested values, slices, pointers/absent fields, unknown fields under both policies, wrong types and numeric edge cases.
- [x] #4 No new module dependencies; the decoder is exported API with full docstrings and does not change existing Handlers.
- [x] #5 gofmt clean, go vet, go test -race ./..., just examples, GOTOOLCHAIN=go1.26.11 just lint green; docs mention the struct-argument pattern.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add lua/conv decode.go: Decode/DecodeWith with DecodeOption/IgnoreUnknown; reflection decoder for structs (lua tags, case-insensitive fallback, skip, embedded flattening, strict unknown + option), maps (string keys), slices/arrays (Lua 1..n array part), pointers-as-absent, scalars with integral/range checks and path-aware errors.
2. Add Call.Decode/DecodeWith/OptDecode/OptDecodeWith in lua/call.go with doc example; update conv + lua package docs and CONTEXT vocabulary.
3. Add black-box tests: lua/conv/decode_test.go (nested, pointers/absent, slices/maps, tags/fallback/skip, strict vs IgnoreUnknown, wrong types, integral/range edges, paths) and lua/call_test.go (required/optional, wrong type, option variants).
4. Verify: gofmt, build, vet, go test -race, just examples, just lua-check, gen-man drift, GOTOOLCHAIN=go1.26.11 just lint; then independent review + one commit.

5. Memory safety (resumed run): thread a visited-table set through conv.ToGo and conv.Decode (path-scoped, so shared subtrees still convert), reporting "conv: cyclic table" with the field path from Decode; mirror the guard in ToLua/reflectToLua for cyclic Go slices/maps; guard structFields against pointer-embedded recursive types; add black-box cycle tests at conv and Call level; measure go test ./lua/conv max RSS under GOMEMLIMIT=256MiB and characterise the array-length-driven allocation.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Memory-safety follow-up (2026-12-07): owner saw a pathological memory spike during the interrupted implementer run; current tree measures ~100 MB max RSS for TestDecode. Add the real protection: a visited-table set in conv.ToGo and conv.Decode so self-referential Lua tables return a "cyclic table" error instead of recursing to OOM, with tests for both entry points. Record `go test ./lua/conv` max RSS in the notes. No artificial length cap beyond the table already existing in memory.

Cycle guard done (2026-12-07, resumed run): conv.ToGo and conv.Decode carry a path-scoped visited set, so a self-referential Lua table (struct field, array element, map value, direct or indirect) returns "conv: cyclic table" instead of recursing; Decode prefixes the field path (e.g. "conv: decode: items[1].self: cyclic table") and a table merely shared by two keys still converts. ToLua/reflectToLua got the same guard for Go values ("conv: cyclic slice"/"conv: cyclic map"), and structFields now refuses to unroll pointer-embedded recursive types ("type T struct { *T }"), a second unbounded recursion on the same path. Tests: TestToGo_cyclicTableErrors, TestDecode_cyclicTablesError, TestDecode_cyclicCollectionsError, TestDecode_sharedTableDecodesTwice, TestDecode_recursiveEmbeddedTypesTerminate, TestToLua_cyclicValueErrors, TestCall_decodeReportsCyclicTable.

Memory measurements (macOS arm64, GOMEMLIMIT=256MiB): go test ./lua/conv -count=1 = max RSS 104,792,064 B (~100 MiB, includes the go tool + compile), real 0.25s; the standalone test binary built with go test -c = max RSS 12,238,848 B (~11.7 MiB), real 0.15s; a cyclic ToGo/Decode now returns after 0.4 MB of heap (previously unbounded recursion to OOM).

Allocation investigation (slices sized from Lua table lengths): ToGo sizes its []any from MaxN, but gopher-lua MaxN only counts the already-allocated array part and caps array indices at MaxArrayIndex (67,108,864), so a table cannot advertise a length it has not already paid for; hash-part integer keys (e.g. 1e18) do not inflate MaxN and such tables take the map branch. Probe with a one-element table at index 2,000,000: table alone 140.7 MB max RSS, table + ToGo output (2,000,000-element []any = 32 MB) + a failing slice Decode 209.7 MB, i.e. <=1x the table array plus GC headroom. Decode allocates nothing for a sparse array (arrayLen fails at the first hole: "want array, missing index 1") and only sizes the slice after proving keys 1..n exist. No artificial length cap added, per the owner note; the remaining cost is the linear copy every conversion pays.

Final measurement after the round-2 fixes (macOS arm64, GOMEMLIMIT=256MiB): go test ./lua/conv -count=1 = 106,905,600 B max RSS (~102 MiB, includes the go tool + compile), real 0.22s, test 0.095s; standalone test binary (go test -c) = 12,451,840 B (~11.9 MiB), real 0.15s.

Reviews: round 1 (fresh reviewer) — 5/5 ACs PASS, 0 blocking; round 2 (fresh reviewer, after fixes) — 5/5 ACs PASS, 0 blocking, VERDICT: SHIP. Round-2 fixes: interface-mediated cycles now share the decode path and report a single path-carrying message, plus tests for map merge, root-level map/slice destinations, nested IgnoreUnknown propagation and a table shared through two any fields; doc notes for partial population on error, unexported embedded pointers, NaN/Inf float fields and map-merge semantics.

History: most of the implementation landed in the interrupted mixed WIP commit 982d01e (left unamended, per instructions); this ticket-completion commit adds the cycle guards, the extra tests, the doc refinements and the backlog state.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: lua/conv gained a dependency-free reflection decoder (Decode/DecodeWith, DecodeOption/IgnoreUnknown) with lua tags, a case-insensitive field-name fallback, "-" skips, embedded-struct flattening, pointers-as-absent, exact numeric integral/range checks and path-aware errors, plus Call.Decode/DecodeWith/OptDecode/OptDecodeWith in lua. conv.ToGo, conv.Decode and conv.ToLua now carry a path-scoped visited set: a self-referential Lua table returns "conv: cyclic table" (with the field path from Decode) and a cyclic Go slice/map returns "conv: cyclic slice"/"conv: cyclic map" instead of recursing to OOM; structFields also refuses to unroll pointer-embedded recursive types. Docs: conv and lua package docs, a Call.Decode example, and a new Decode entry in CONTEXT.md.
Why: bindings could only accept *lua.LTable/map[string]any, so every options table was hand-read, and a self-referential table killed the process. TASK-104 will use this decoder when migrating db/ai option tables; Teal records derived from Go structs remain a gen-lua decision (TASK-105).
Verification: gofmt -l . (empty), go build ./..., go vet ./..., go test -race ./... (all packages), just examples, just lua-check, go run ./cmd/hex gen-man with no docs/man drift, GOTOOLCHAIN=go1.26.11 just lint (golangci-lint v2.15.0, 0 issues). go test ./lua/conv -count=1 under GOMEMLIMIT=256MiB: ~102 MiB max RSS for the go tool run, ~11.9 MiB for the standalone test binary, 0.1-0.2s wall. Reviews: two independent reviewers, 5/5 ACs PASS, 0 blocking findings, VERDICT: SHIP.
Risks: new exported API (pre-1.0, no compat surface yet); allocation stays linear in the Lua table's own array part, with no artificial length cap by owner decision; ToLua rejects cyclic Go containers rather than erroring lazily in Lua.
<!-- SECTION:FINAL_SUMMARY:END -->
