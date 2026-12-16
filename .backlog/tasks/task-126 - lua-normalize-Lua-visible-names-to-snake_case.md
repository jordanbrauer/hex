---
id: TASK-126
title: 'lua: normalize Lua-visible names to snake_case'
status: Done
assignee: []
created_date: '2026-12-07T19:46:00Z'
updated_date: '2026-12-07T19:59:00Z'
labels:
  - lua
  - breaking
milestone: m-8
dependencies:
  - TASK-104
ordinal: 126000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Owner direction (2026-12-07): Lua/Teal-visible identifiers are snake_case, not camelCase (Go names stay idiomatic). Current exceptions: config.stringSlice (migrated TASK-104) and db.queryOne (still old-style; TASK-124 must land it as query_one). Audit every Lua-visible function, module field, parameter and record field; rename to snake_case with a clean break (no shims). Extend the generator/tests to reject camelCase Lua-visible names so this cannot regress, and update docs/wiki plus the ADR-0026 naming rule.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Every Lua-visible function, module field, parameter and record field is snake_case; config.string_slice replaces stringSlice and the db migration uses query_one.
- [x] #2 The generator or a test rejects camelCase Lua-visible names (with a documented escape only if a genuine exception exists).
- [x] #3 Generated stubs + hex.3 + Teal samples updated; just lua-check clean.
- [x] #4 Migration notes record the renames; no shims; docs/ADR naming rule updated.
- [x] #5 No new dependencies; gofmt/vet/race/examples/lint green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Audit every descriptor-backed module (cache, config, disk, env, events, i18n, log, queue, search) for camelCase Lua-visible identifiers; only config.stringSlice violates it (db is TASK-124, left alone).
2. Add lua.Module.Validate enforcing snake_case on module, function, field, param, record and record-field names; call it from genlua.Render and Module.Install. Unit tests in lua/naming_test.go and genlua_test.go (function/param/field/record violations, plus accepted names like i18n/is_test/string_slice/query_one).
3. Rename config.stringSlice -> config.string_slice: descriptor Func + FuncDoc, docs/string_slice.md, tests, Teal sample; regenerate config.d.tl and hex.3.
4. Document the rule: ADR-0026 Decision, docs/wiki/content/lua-bindings.md, hex.3 intro; record old->new mapping in ticket notes.
5. Verify: gofmt, go build, go vet, go test -race, just examples, just lua-check, go run ./cmd/hex gen-man, GOTOOLCHAIN=go1.26.11 just lint; independent review, one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
## Migration: old -> new

| Before | After |
| --- | --- |
| `config.stringSlice` (Lua function) | `config.string_slice` |
| `config/lua/docs/stringSlice.md` | `config/lua/docs/string_slice.md` |
| no naming rule (any identifier accepted) | `lua.Module.Validate` requires `^[a-z][a-z0-9]*(?:_[a-z0-9]+)*$` for module, function, module field, parameter, auxiliary record and record field names; `genlua.Render` and `Module.Install` both call it |

Audit: the descriptor-backed modules (cache, config, disk, env, events, i18n,
log, queue, search) had exactly one violation — `config.stringSlice`. Module
names, function names, parameters, the one module field (`env.name`), and
search's auxiliary records (`document`, `query`, `hit`, `results`) with their
fields were already snake_case. No escape hatch exists because no module needs
one; a camelCase or PascalCase name is a descriptor bug.

The regex accepts `i18n`, `t`, `tnc`, `is_test`, `string_slice`, `query_one`,
`ttl_seconds`, `last_insert_id`; it rejects `stringSlice`, `queryOne`,
`QueryOne`, `_private`, `fetch_`, `fetch__one`, `fetch-one`.

Out of scope by design: the hand-written `db` module (TASK-124) still exposes
`db.queryOne` and PascalCase auxiliary record names in its hand-written stub
(`Result`, `Executor`, `Module`). The new validation only covers
descriptor-backed modules; TASK-124 must land `query_one` and snake_case
records. `lua/repl` completion fixtures and `docs/wiki/content/repl.md`
mention `db.queryOne` because they document the current db API — TASK-124
updates them with the rename (this ticket left them alone).

## Evidence

- `gofmt -l .` clean; `go build ./...`; `go vet ./...`; `go test -race ./...`
  all packages ok; `just examples`; `GOTOOLCHAIN=go1.26.11 golangci-lint run
  ./...` -> 0 issues.
- `go run ./cmd/hex gen-lua` is idempotent and regenerated
  `config/lua/config.d.tl`; `go run ./cmd/hex gen-man` regenerated
  `docs/man/hex.3.md` (intro naming rule + `config.string_slice`).
  `just lua-check` and `man-check` diff against HEAD, so they are green only
  after the ticket commit — verified there.
- Teal: `config/lua/testdata/config_sample.tl` calls `config.string_slice` and
  type-checks against the generated stub; `config/lua/stub_test.go` also
  rejects the mistyped sample.
- New tests: `lua/naming_test.go` (accepted corpus, all six identifier kinds,
  aggregate reporting, Install rejects and leaves nothing registered) and
  `cmd/hex/app/command/genlua/genlua_test.go` (Render rejects module name,
  function, parameter, module field, record and record field).
- Docs: ADR-0026 Decision + Consequences + Tracker,
  `docs/wiki/content/lua-bindings.md` "Naming" section, hex(3) intro;
  `CONTEXT.md` untouched (it makes no naming statement).

## Review

Two independent subagent review rounds (fresh reviewer each round). Final verdict: 5/5 ACs PASS, 0 blocking findings. Round 1 raised three non-blocking nits that were fixed (test doc-comment name, a missing module-name case in the Render table, and manpage/ADR wording that over-claimed while db is still hand-written); remaining nits left as-is: an empty parameter name reports the naming error before gen-lua's structural message, Render propagates Validate's `lua:` prefix rather than `gen-lua:`, and the hex(3) intro does not list record field names separately.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: renamed the one Lua-visible camelCase identifier, `config.stringSlice` -> `config.string_slice` (descriptor Func + FuncDoc, docs/string_slice.md, tests, Teal sample, generated config.d.tl and hex(3)). Added `lua.Module.Validate`, which enforces snake_case on every Lua-visible identifier (module, function, module field, parameter, auxiliary record, record field) with regex `^[a-z][a-z0-9]*(?:_[a-z0-9]+)*$`; both `genlua.Render` and `Module.Install` call it, so a violating descriptor fails stub generation and boot. Audited all nine descriptor-backed modules: no other violations, and no escape hatch is needed. Documented the rule in ADR-0026 (Decision, Consequences, Tracker), docs/wiki/content/lua-bindings.md ("Naming") and the hex(3) intro. The hand-written db module (db.queryOne) stays for TASK-124, as directed.

Why: the Lua/Teal surface was accidentally mixing Go naming (camelCase) with the framework's snake_case convention, and nothing prevented a regression.

Verification: gofmt clean, go build, go vet, go test -race ./... (all packages ok), just examples, GOTOOLCHAIN=go1.26.11 golangci-lint run ./... 0 issues, go run ./cmd/hex gen-lua and gen-man idempotent; just lua-check and just man-check clean on the committed tree.

Risks: the rename is a clean break (no shim) for scripts calling config.stringSlice - intended while pre-1.0; Install now rejects a non-snake_case custom module at boot, which is the point of the rule.
<!-- SECTION:FINAL_SUMMARY:END -->
