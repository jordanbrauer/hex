---
id: TASK-205
title: >-
  docs: document REPL/TUI architecture, markup layout, Lua UI hooks, and
  provider wiring
status: Done
assignee: []
created_date: '2026-12-17T01:26:00Z'
updated_date: '2026-12-17T03:28:00Z'
labels:
  - docs
  - repl
  - tui
milestone: m-15
dependencies:
  - TASK-201
  - TASK-202
  - TASK-203
  - TASK-204
ordinal: 205000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Update user-facing docs for the REPL/TUI surface: first-class react/embedded component API, standalone command/provider lifecycle/generated app wiring, tui/markup slot layout DSL, app/repl embedded scripts and require("repl") keymap/command/hud/on/colon-command API, HUD/full-screen keys, model/action panel, and architecture boundaries. Update CONTEXT/README/AGENTS/scaffold docs, examples if relevant, CLI reference/manpages; keep TASK-198/TASK-199 future notes accurate.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 docs/wiki includes REPL/TUI reference/guides covering embeddable component API, standalone surface/provider lifecycle, markup layout DSL/static slots, colon commands, HUD segments/full-screen toggle, Lua UI hooks/script loading, and model/action panel.
- [x] #2 CONTEXT/README/AGENTS/scaffold docs describe hex/repl vs hex/tui vs tui/console boundaries and provider wiring; no stale lua/repl-as-owner or dot-command claims remain in active docs.
- [x] #3 Lua hook examples show require("repl") keymap/command/hud/on + embedded app/repl scripts and shared-env trust/UI-only boundary; examples compile/render where docs claim.
- [x] #4 CLI reference/manpages regenerated; docs-site/example-site/search/graph/link checks green; gofmt/vet/build/race/lint/arch pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Audit active docs/scaffold/manpage references to old REPL/lua/repl/tui owners.
2. Add docs/wiki REPL, TUI/markup, and REPL Lua hooks reference pages plus the embed/extend guide.
3. Update CONTEXT/README/AGENTS, CLI reference docs, scaffold README/AGENTS/provider comments, examples READMEs, and manpage sources; regenerate docs/man.
4. Verify Go/Lua/Teal/Fennel examples, docs-site/example-site artifact/search/graph/red-link checks, and repo gates (gofmt/vet/build/race/arch/lint/lua-check/man-check).
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented docs-only coverage for the first-class REPL/TUI surface (ADR-0034). Added docs/wiki reference/repl.md, reference/tui.md, guides/repl-and-tui.md; rewrote reference/lua/repl.md as reference/lua/repl-hooks.md with redirect_from /reference/lua/repl to avoid the [[REPL]] wikilink slug-tail collision. Documented component/provider lifecycle, generated app/boot/root wiring, colon commands, HUD segments, compact/full keys, model/action browser, markup layout DSL, require("repl") API + app/repl script loading/no generation + shared-env trust/UI-only boundary, and boundaries between hex/repl, hex/tui, hex/tui/console, hex/lua/repl, and providers. Updated CONTEXT/README/AGENTS/CONTRIBUTING, .agents marker reference, scaffold README/AGENTS/provider templates (including fixing the incorrect //go:embed app/repl example so a package at app/repl exports Files and provider.WithHooks receives it), example READMEs, CLI reference pages, and docs/man sources (hex.3 intro regenerated; hex.7 hand-authored REPL/TUI section). Verified Go snippets compile in a temp module; Lua/Teal/Fennel hook scripts load and execute through repl/lua Scope (Teal uses a local Ctx record to typecheck against repl.d.tl).,
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: docs/wiki REPL/TUI/Lua-hooks references and embed guide; CONTEXT/README/AGENTS/CONTRIBUTING; scaffold docs/templates comments; CLI reference docs; examples READMEs; manpage sources/regenerated hex.3; path-only updates in site dogfood/export tests and lua/repl comment. Why: make the REPL/TUI architecture, markup layout DSL, require("repl") UI hooks, embedded app/repl scripts, and provider wiring accurate and remove stale lua/repl-as-owner, tui/components/repl, ReplCommand, activator, and dot-command claims. Verification: gofmt clean; go build ./...; go vet ./...; go test -race ./...; architecture tests; golangci-lint run ./... 0 issues; just lua-check; go run ./cmd/hex gen man (intended docs/man changes only); just docs-site and just example-site green with new pages in search/graph and 0 red links; just examples; temp compile/run verification of Go snippets and Lua/Teal/Fennel hooks. Risks: docs-only plus comment/path test updates; no REPL behavior/API changes. Reviewer: round 1 found embed pattern mismatch (fixed); round 2 found [[REPL]] wikilink routing collision (fixed by moving hooks page to repl-hooks.md with redirect), non-blocking wording/link fixes applied and verified (inbound links /reference/repl=19, /guides/repl-and-tui=2, 0 red links).
<!-- SECTION:FINAL_SUMMARY:END -->
