---
id: TASK-148
title: 'docs: guide — Lua scripting and REPL'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T18:10:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 148000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Worked path for embedding Lua: shared environment/provider setup, module descriptors and generated Teal stubs, require/error tuples, struct args via Decode, REPL modes/history/completion, plugin commands, and trust/sandbox posture. Link to Lua reference.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Guide takes a reader from `lua/provider` to a working custom module and REPL usage with verified commands.
- [x] #2 Explains descriptor→stub→Teal check workflow and consumer-local generation.
- [x] #3 Links/style/build/search correct.
- [x] #4 Independent reviewer verifies claims.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Verify every claim in a temp scaffold (/tmp/luaguide/demo): init, build, REPL modes, make lua payment --provider, gen lua, run scripts, plugin discovery.
2. Write docs/wiki/content/guides/lua-scripting-and-repl.md (embedding, REPL, app-owned module + stub loop, plugins/trust, pitfalls, next links).
3. Add reciprocal links from reference/lua/{runtime,bindings,plugin,repl}.md (and ai if useful).
4. Verify: just docs-site; page at /guides/lua-scripting-and-repl in index, search-index.json, graph.json; zero red wikilinks; just lua-check and just man-check unchanged.
5. Independent reviewer subagent; then one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Evidence: every command and transcript ran in /tmp/luaguide/demo (hex init demo --module example.com/demo --db sqlite --cache --yes, replace to the checkout, go build) and /tmp/luaguide/proj for the CLI plugin run, using the repo-built ./hex only. Verified: payment.greet success/options/typo, farewell stale-stub error then regenerated success, camelCase descriptor rejected at register, local-vs-global Teal hint, cache.get miss (nil,nil), require caching true, Teal script module-not-found + traceback, plugin hello via CLI and via wired app, probe showing db/payment not found in a plugin environment. Docs gates: just docs-site passes (page at /guides/lua-scripting-and-repl, in the guides index, search-index.json and graph.json, 11 outbound + 5 inbound edges, 0 dangling site-wide, 0 missing-link markup, all in-page anchors resolve); just lua-check and just man-check pass unchanged; gofmt -l empty, go build ./... OK, no Go changes. Review: two rounds; round 1 found 4 blocking transcript/link/snippet issues (all fixed), round 2: 4/4 ACs pass, 0 blocking findings.

Built docs/wiki/content/guides/lua-scripting-and-repl.md (14 sections): shared environment and boot order, modules at the prompt plus the Teal-globals vs Lua-require rule, driving the REPL (modes, config/repl.toml fennel default, activators, history, completion, non-TTY), live exploration of db/cache/config with the production warning, an app-owned module via `hex make lua payment --provider` (descriptor, handler, Call.OptDecode, (value, err)), the descriptor -> gen lua -> rebuild -> Teal-check loop including the stale embedded stub rejection, `<app> run` for Lua/Fennel/inline/stdin and the verified Teal-script limitation, repo-local command plugins (manifest, entrypoint, app wiring, environment isolation, ADR-0017/decision-6 trust posture and the untrusted-Lua tripwire, plugin-vs-binding table), five pitfalls, and next links. Reciprocal links added in reference/lua/{runtime,bindings,plugin,repl}.md and reference/ai.md.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added a task-oriented Lua scripting and REPL guide (docs/wiki/content/guides/lua-scripting-and-repl.md) and linked it from the four Lua reference pages and reference/ai.md. Why: the guides section had no worked path from hex/lua/provider to a working app-owned module, the descriptor -> gen lua -> Teal-check loop and its consumer-local stub generation were only reference-shaped, and the REPL/plugin surfaces had no guided walkthrough. Verification: just docs-site builds and verifies the site (page at /guides/lua-scripting-and-repl, listed in the guides index, search-index.json and graph.json with 11 outbound + 5 inbound edges, zero dangling wikilinks site-wide, zero missing-link markup, all in-page anchors resolve); just lua-check and just man-check pass unchanged; gofmt -l empty and go build ./... OK (no Go changes). Every command and transcript was re-run in a scratch scaffold and a temp plugin repo with the repo-built CLI, and an independent reviewer re-ran them across two rounds (4/4 ACs pass, 0 blocking findings). Risks: docs only, no production changes.
<!-- SECTION:FINAL_SUMMARY:END -->
