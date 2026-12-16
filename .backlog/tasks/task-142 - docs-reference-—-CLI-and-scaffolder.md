---
id: TASK-142
title: 'docs: reference — CLI and scaffolder'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T16:18:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 142000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Breadth-first reference for the CLI: command tree/groups, init prompts, make generators (domain/adapter/provider/controller/command/migration/frontend/lua), gen man/lua, publish/version, site commands, plugin commands. Link to generated manpages and generator marker conventions; note which surfaces are generated later by decision-22.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Command reference covers every command/group and flags accurately, including hidden gen commands and marker wiring.
- [x] #2 Examples are verified against the current binary; no stale gen-man/gen-lua spellings.
- [x] #3 Links to guides (first app, CLI) and manpages; build/search clean.
- [x] #4 Independent reviewer verifies claims against source.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Verify the current CLI surface against ./hex: command tree/help, global flags, hidden gen/completion, plugins, exit codes; run init/make/site/publish in temp dirs and record real output.
2. Write docs/wiki/content/reference/cli/overview.md (CLI: groups, global flags, help/version, hidden commands, plugins, errors/exit).
3. Write reference/cli/init.md (flags/prompts, generated tree, markers, post-init steps, traps).
4. Write reference/cli/make.md (every generator: usage, flags, emitted files, marker wiring, shared flags).
5. Write reference/cli/gen.md (gen man/lua, drift gates, generated vs hand-authored manpages, consumer gen lua mounting).
6. Write reference/cli/site-publish.md (site serve/build, publish, repl/run rows, what each reads/writes).
7. Cross-link: guides/install-and-init.md (drop shadowed hex init alias, link reference pages), start/overview.md; no red wikilinks.
8. Verify: just docs-site builds and asserts; new routes in dist/wiki/reference/cli, present in reference index + search-index.json + graph.json; zero missing wikilinks; just man-check and just lua-check clean; gofmt/vet/test-race (docs-only, no Go changes expected).
9. Reviewer subagent against ACs, fix findings, one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built the breadth-first CLI/scaffolder reference as five pages under docs/wiki/content/reference/cli/: overview (command tree, global flags, help/version, hidden gen+completion, .hex/command plugins and the 'Additional Commands:' retitle, error/exit behaviour), init (all 25 flags, the prompt matrix, every generated path per component/tooling/frontend, markers, post-init tidy/data/serve, and verified traps: version pinning incl. @latest, defer+os.Exit skipping provider Shutdown, --force re-render, SQLite data dir, --frontend requires --web), make (all eight generators with flags/emitted files/marker wiring, shared --dry-run/--format/--force text+json shapes, marker contract incl. the reserved // hex:repl, plus verified failure ordering: frontend .gitignore refusal and missing-marker failure after writes, controller without routes.go, make command --group --dry-run), gen (hidden gen man/lua, outputs hex.1/hex.3 and 13 framework stubs, consumer-visible <app> gen lua via make lua, generated-vs-hand-authored table, drift gates), and site-publish (site serve/build flags, theme/assets resolution, build output listing, publish components/overwrite/--all rules, repl/run read-write table). Every transcript was re-run against the repo-built ./hex in temp dirs; every claim was traced to cmd/hex, gen, cli, or the templates. Cross-linked from guides/install-and-init.md (also dropped its now-shadowed 'hex init' alias so [[hex init]] resolves to the reference page), start/overview.md, reference/lua/bindings.md, and reference/site/engine.md; no stale gen-man/gen-lua spellings remain.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added docs/wiki/content/reference/cli/{overview,init,make,gen,site-publish}.md — a breadth-first, hand-authored reference for the hex CLI and scaffolder (command tree/groups, global flags, hidden gen and completion, plugin commands, exit codes; init flags/prompts/files/markers/post-init/traps; all eight make generators with flags, emitted files, marker wiring and failure ordering; gen man/lua and generated-vs-hand-authored artifacts; site serve/build and publish, plus repl/run). Linked the new pages from the install guide, start/overview, reference/lua/bindings, and reference/site/engine, and removed the guide's now-shadowed 'hex init' alias so the wikilink resolves unambiguously. Why: the reference section had no CLI/scaffolder coverage, so every package page and guide pointing at 'the CLI reference' was a dead end. Verification: just docs-site green (five /reference/cli routes, listed in reference index/search-index/graph, zero red wikilinks site-wide); just man-check and just lua-check exit 0; gofmt clean, go build/vet, go test -race ./... 100 packages ok; every transcript re-run against the repo-built ./hex. Review: two independent rounds; round 1 found 2 blocking claims (frontend lacks --dry-run/--format; site serve provider order), round 2 found 2 stale transcripts (make lua second run, gen lua first line) — all four fixed and re-verified; lint deferred to CI (golangci-lint not installed locally). Risks: docs describe current pre-1.0 behaviour including known warts (defer+os.Exit shutdown gap, SQLite-flavoured migration DDL in Postgres projects, frontend partial writes); decision-22 page generation is noted as proposed, not current.
<!-- SECTION:FINAL_SUMMARY:END -->
