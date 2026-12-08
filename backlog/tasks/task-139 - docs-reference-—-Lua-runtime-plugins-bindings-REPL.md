---
id: TASK-139
title: 'docs: reference — Lua runtime, plugins, bindings, REPL'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T15:02:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 139000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Breadth-first reference batch for Lua. Pages: runtime/environment, plugin discovery (.hex/command), binding descriptors/ADR-0026 (module shape, Call/Decode, stubs, LuaDoc), and the REPL (modes, history, completion, Teal). Source of truth for module surfaces: lua.Module descriptors, generated .d.tl stubs and hex.3; pages are hand-written now, generated reference is later (decision-22). Document trust model/sandbox posture (decision-6) and require/error tuples.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Pages cover runtime/plugin/bindings/REPL accurately, including the descriptor and stub workflow and trust model.
- [x] #2 Module reference tables/snippets are sourced from descriptors/stubs/hex.3 and current require names (ai, not agent).
- [x] #3 Examples/Teal snippets are verified; links to ADRs/guides and cross-links correct; build/search clean.
- [x] #4 Independent reviewer verifies claims against source.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Survey lua runtime, plugin, bindings, REPL sources (module.go/call.go/conv, plugin discover+runtime, gen/framework, hex.3, generated stubs) and the existing reference/lua pages.
2. Verify load-bearing snippets: Environment compile/exec, plugin discovery + run.lua, REPL modes/history/completion, Teal stub typecheck.
3. Write reference/lua/runtime.md (Environment API, languages, conv, tuple convention, lifetimes/threading).
4. Write reference/lua/plugin.md (.hex/command, manifest, entrypoints, runtime globals, trust model/decision-6/ADR-0017).
5. Refactor reference/lua/bindings.md into a descriptor/Call/API reference + generated-stub/catalogue workflow, cross-linked to runtime and plugin.
6. Refresh reference/lua/repl.md against current behaviour (modes, precedence, history, completion, Teal, embedding) and cross-link.
7. Verify: just docs-site, routes/index/search/graph, zero red links, just lua-check, just man-check; gofmt/build/vet/test-race untouched.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built (2026-12-08): four breadth-first reference pages under docs/wiki/content/reference/lua/.
- runtime.md (new): Environment/New/options, PreloadModule/SetType/Types/SetGlobal/GetGlobal, Compile/LoadString/Exec/Check, Lua/Teal/Fennel, lua/conv in both directions plus Decode, the (value, err) convention, lifetimes/threading, failure table. Documents the non-obvious behaviour: SetType stubs are consumed by Teal *sessions* (REPL) and are not loaded by plain LoadString/ExecFile Teal scripts, so `hex run script.tl` cannot type-check require of a Go module.
- plugin.md (new): .hex/command discovery, config.toml manifest/flags, run/args entrypoints, per-invocation runtime globals and disk/log modules, the trusted repo-local posture (SECURITY.md, ADR-0017, tripwire, no sandbox), plugin-vs-binding table, loader API and embedding, failure table. Notes that Teal entrypoints must declare plugin globals (verified: without them Teal errors on `cmd`).
- bindings.md (refactored): descriptor API tables (Module/options/types), Call accessor table, naming, tuple, typed tables, variadic, fields, records, a dedicated Raw section, stub/LuaDoc workflow, catalogues (framework Catalog/ReadOnly, app catalogue, LuaOnly gen lua), just lua-check, provider install/soft no-op, failure/concurrency, end-to-end consumer flow.
- repl.md (refreshed): fixed the installed-module wiring (db/cache/queue/policy/i18n from their own providers; ai/search/site via lua/provider by hand; no init flag wires disk), documented the shipped config/repl.toml default (`mode = "fennel"`) vs the Teal code fallback, Lua `local` semantics, 1000-entry history cap, Console.Mode/Eval/Completer/history APIs, and the Teal-session-only stub caveat.
Sources of truth: lua/{lua,module,call,naming,docs}.go, lua/conv, lua/teal, lua/fennel, lua/plugin, lua/repl, lua/provider, gen/framework, generated .d.tl stubs, hex(3)/hex(7), ADR-0007/0017/0026, SECURITY.md.
Decisions: (1) documented the actual scaffold default (fennel) instead of the stale "Teal default" comments, and the exact fallback path after deleting the app key (provider Configs stays layered); (2) kept decision-record paths out of published pages per the style guide, relying on SECURITY.md + ADR-0017 for the trust model; (3) no wikilink to the TASK-148 Lua scripting guide yet — it does not exist, and a forward link would be a red link; TASK-148 should add the reciprocal link.
Verification: just docs-site green; all four routes + reference index + search-index.json + graph.json; zero red wikilinks; just lua-check and just man-check exit 0 with no drift; gofmt clean, go build, go vet, go test -race ./... green (docs-only diff). Examples executed with the freshly built ./hex from /tmp: hello plugin (Hello, Alice!/HELLO, ALICE!), Teal entrypoint declarations, Fennel entrypoint, REPL teal/lua/fennel transcripts, hex run report.tl -> report	42, --check silent, Teal require of a Go module failing outside a session, and a full hex init -> make lua payment --provider -> gen lua -> repl flow against a local replace.
Reviews: round 1 (fresh reviewer) 3/4 ACs, one blocking finding (repl mode-deletion fallback) plus 8 non-blocking; all fixed. Round 2 (fresh reviewer) 4/4 ACs pass, 0 blocking findings; 3 wording nits fixed.
Out of scope, recorded not fixed: gen/stub.go's generated header still says "hex gen-lua" (the pages never use that spelling); lua/provider/config/repl.toml's comment still says "Teal by default" while the value is fennel; lua/provider/repl.go's --mode help lists only teal|lua though fennel works.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added docs/wiki/content/reference/lua/runtime.md and plugin.md; refactored bindings.md into a descriptor/Call/stub-catalogue reference; refreshed repl.md. Updated the TASK-139 record.
Why: TASK-139 is the Lua breadth-first reference batch. The pages are hand-written from the descriptors, generated .d.tl stubs, hex(3)/hex(7), ADR-0007/0017/0026 and SECURITY.md, with no custom block syntax and no stale "agent"/"gen-lua" spellings.
Verification: just docs-site green; /reference/lua/{runtime,plugin,bindings,repl} in the section index, search-index.json and graph.json; zero red wikilinks; just lua-check and just man-check exit 0; gofmt -l clean, go build, go vet, go test -race ./... green. Examples run with the freshly built ./hex: .hex/command hello and Teal/Fennel entrypoints, REPL modes/history/Teal transcripts, hex run report.tl and --check, and a full hex init -> make lua --provider -> gen lua -> repl flow.
Risks: the TASK-148 Lua scripting guide does not exist yet, so the reference pages cross-link runtime/bindings/plugin/REPL and TASK-148 should add the guide reciprocal link; gen/stub.go's "hex gen-lua" header, the fennel/Teal comment mismatch in lua/provider/config/repl.toml, and the --mode help text are pre-existing out-of-scope nits recorded in the notes.
<!-- SECTION:FINAL_SUMMARY:END -->
