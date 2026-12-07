---
id: TASK-125
title: 'lua: migrate the ai bindings to a module descriptor (agent -> ai)'
status: Done
assignee: []
created_date: '2026-12-07T19:28:00Z'
updated_date: '2026-12-07T21:06:00Z'
labels:
  - lua
  - breaking
milestone: m-8
dependencies:
  - TASK-102
  - TASK-103
  - TASK-115
  - TASK-123
ordinal: 125000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Split out of TASK-104 (2026-12-07). Migrate hex/ai/lua to the decision-18 descriptor: New(bindings) *lua.Module, rename the Lua module from `agent` to `ai` (no compatibility alias; clean break), functions ask/tools/forget with options tables decoded via Call.Decode, conversation Store, mutex/context behavior preserved, uniform (value, err) tuple. No LSP/Loader/TypeStub triples; generated stub + catalog entry; provider install in Register soft no-op without a shared lua environment. Update docs and tests; Teal type-check; hex.3.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 ai/lua exposes New(bindings) *lua.Module; require("ai") works and require("agent") is removed (no alias).
- [x] #2 ask/tools/forget preserve their behavior except the documented tuple/error convention; options use Call.Decode.
- [x] #3 Generated stub via catalog; just lua-check clean; Teal check; black-box tests.
- [x] #4 Provider installs at Register and no-ops without a shared lua env; docs updated.
- [x] #5 gofmt/vet/race/examples/lint green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Rewrite ai/lua as a lua.Module descriptor: New(bindings) *lua.Module, module name "ai", ask/tools/forget handlers on the (value, err) tuple, opts via Call.OptDecodeWith(conv.IgnoreUnknown) into a typed struct, store load/save + Mutex/Context preserved, save failure logged via hex/log.
2. Add embedded module.md + docs/{ask,tools,forget,ai_response,ai_usage}.md, embed the generated ai.d.tl, and cite ADR-0026 in the package doc.
3. Add ai/lua to the genlua catalog and regenerate ai/lua/ai.d.tl; add black-box stub tests (valid Teal, positive + negative Teal scripts under testdata/).
4. Rewrite ai/lua/provider: default ModuleName "ai", install the descriptor in Register, soft no-op without a shared lua env; update provider tests (default name, install, no-op).
5. Rewrite ai/lua tests: require("ai"), agent removed, tuples, opts decoding incl. unknown keys, history load/save, tools, forget, save-failure logging, mutex/context.
6. Update ADR-0025 name/examples + rename note, examples/ai-lua scripts/README/main.go, README, init ai config template comment.
7. Regenerate docs/man (gen-man) and verify: gofmt, go build, go vet, go test -race, just examples, just lua-check, lint.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built (2026-12-07): ai/lua is now a lua.Module descriptor (New(bindings) *lua.Module, module name "ai"). ask/tools/forget are typed handlers on the (value, err) tuple; opts decode via Call.OptDecodeWith(3, ..., conv.IgnoreUnknown()) into *float64 temperature/top_p, *int64 max_tokens and []string tools. Store/Mutex/Context semantics preserved (mutex spans Generate as before); a save failure logs hexlog.Warn("ai.ask: save history", ...) and still returns the response. tools() -> (table, nil) (empty table without a registry); forget() -> (true, nil)/(nil, message), true when no store is configured. Embedded module.md + docs/{ask,tools,forget,ai_response,ai_usage}.md; ai/lua/ai.d.tl generated via the genlua catalog (auxiliary records ai_usage, ai_response); package doc cites ADR-0026. Provider: default ModuleName "ai", installs the same descriptor in Register via module.Install(env), soft no-ops without a shared *hexlua.Environment (still errors when the agent binding is missing). Renamed references in ADR-0025 (name/examples + short TASK-125 note), examples/ai-lua scripts/README/main.go, README, ai/provider/config/ai.toml, init config template, and regenerated docs/man/hex.3.md. Documented tuple tightenings from typed decoding: a non-table opts, a mis-typed recognised key, non-integral max_tokens and non-string tools entries now error instead of being silently ignored/truncated. Evidence: gofmt clean, go build/vet, go test -race ./... green (all packages), just examples, just lua-check, GOTOOLCHAIN=go1.26.11 golangci-lint (v2.15.0) 0 issues, hex gen-lua byte-identical, hex gen-man idempotent. Review: two independent subagent rounds, 5/5 ACs pass, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: ai/lua migrated to the ADR-0026 module descriptor and renamed agent -> ai (no alias); typed opts decoding, uniform (value, err) tuples, warning-on-save-failure; provider installs the descriptor in Register (default name ai, soft no-op without a shared lua env); generated Teal stub + catalog entry + manpage; ADR-0025/examples/README/config docs renamed. Why: completes the decision-18 migration for the last descriptor-backed binding except site. Verification: gofmt/build/vet/race/examples/lua-check/lint all green; gen-lua and gen-man idempotent; two review rounds with 0 blocking findings. Risks: breaking Lua API change (require("agent") removed, tuples unified) accepted pre-1.0 by decision-18; custom ModuleName keeps the ai-named Teal record (cosmetic); the mutex test is behavioural, not a mutation proof.
<!-- SECTION:FINAL_SUMMARY:END -->
