---
id: TASK-163
title: 'cmd/hex: add gen docs full-artifact command'
status: Done
assignee: []
created_date: '2026-12-11T20:02:00Z'
updated_date: '2026-12-11T21:29:00Z'
labels:
  - cli
  - docs
  - frontend
milestone: m-11
dependencies:
  - TASK-162
type: feature
ordinal: 163000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add the app-facing gen docs command. It should read the app docs source, generate reference entries when available, render the site and write the complete dist/wiki artifact. Keep hex/site as the library and site provider for live serving; do not add a separate hex docs build command.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex gen docs --out dist/wiki produces the complete static docs artifact, including index, entries, assets, search-index.json and graph.json.
- [x] #2 gen docs is hidden in the hex CLI and available to consumer apps through the reusable gen group.
- [x] #3 The command composes the site renderer and docs source without a second generic docs pipeline.
- [x] #4 Tests build a fixture site and assert the artifact; installed-binary/repo-only behavior is documented.
- [x] #5 gofmt, vet, build, race tests, docs-site and example-site are green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Extract the static export pipeline from `hex site build` into a reusable `site/export` package and move layout/config resolution to `site/sitecfg`, so `gen docs`, `site build` and `site serve` share one pipeline.
2. Add `gen.DocsOptions` + `gen docs` composing `site/export`, defaulting to docs/wiki/content -> dist/wiki and opt-in through `gen.Options.Docs`.
3. Mount `gen docs` hidden in the hex CLI and document the consumer wiring + working-directory contract in the gen reference page.
4. Add fixture-driven gen docs tests (full artifact, defaults, --out, missing source, visibility) and a repo docs artifact test.
5. Verify gofmt/vet/build/race, just lint, just docs-site, just example-site, and runtime artifacts.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built `hex gen docs` as the app-facing docs artifact command, sharing one pipeline with the site commands.

Key decisions:
- Moved the static export pipeline out of cmd/hex/app/command/site/build into framework package hex/site/export (site.Build + site/render + staging/preserve/swap + static search page). `hex site build` is now a thin cobra wrapper (Options alias + Export delegate), so there is no second docs pipeline; its pipeline tests and fixtures moved to site/export/export_test.go + site/export/testdata.
- Moved sitecfg from cmd/hex/app/command/site/sitecfg to hex/site/sitecfg so gen docs and the site commands resolve theme/assets/sections the same way.
- gen.DocsOptions is opt-in via gen.Options.Docs (nil omits the subcommand; LuaOnly ignores it). Defaults: DefaultDocsDir=docs/wiki/content, DefaultDocsOut/-out=dist/wiki. Paths resolve against the working directory, so repo and consumer apps share the contract; wiring passes strings, never os.DirFS.
- Mounted gen docs hidden in the hex CLI (root.go) and documented the consumer seam, working-directory/installed-binary behavior in the gen reference page; hidden commands stay out of hex(1).
- Out of scope per ticket: --serve/--watch, retiring hex site serve/build, site provider asset union (TASK-164/165). just recipes still use hex site build until TASK-164.

Evidence:
- `go run ./cmd/hex gen docs --out /tmp/task163-final` -> index, 404, entry/section/tag/tags/lexicon/stats/search pages, search-index.json, graph.json, theme+frontend assets all present and non-empty.
- `go run ./cmd/hex gen docs` (default) rebuilt dist/wiki and preserved dist/wiki/assets (css/js/chroma/manifest byte-identical).
- `hex --help` shows no gen/docs; `docs/man/hex.1.md` has no gen docs section.
- Tests: gen/docs_test.go fixture site (full artifact, zero-option defaults + asset preservation, --out, missing source, Title/AssetsDir passthrough, nil/visible/hidden/LuaOnly mounting); cmd/hex/app/command/docs_test.go repo artifact + hidden wiring; site/export/export_test.go pipeline suite (moved).
- gofmt clean, go build, go vet, go test -race ./... (102 ok), just lint (0 issues; fmt/lua/man checks clean), just docs-site, just example-site.
- Review: round 1 5/5 ACs pass + 2 doc findings fixed; round 2 5/5 ACs pass + 2 stale-path/fixture-comment findings fixed after the two-round cap and re-verified by the gates above.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added `hex gen docs`, which renders an app's collocated docs source into the complete static artifact at dist/wiki by default (configurable --out). The command is hidden on the hex CLI and opt-in for consumers through gen.Options.Docs, and it composes the same site.Build + site/render + temp-and-swap pipeline as the site commands because that pipeline now lives in hex/site/export (with layout resolution in hex/site/sitecfg). `hex site build` remains as a thin wrapper until TASK-164 retires it.

Verification: gofmt/build/vet/race (102 packages), just lint (0 issues), just docs-site and just example-site, plus runtime gen docs artifacts to /tmp and dist/wiki with preserved assets. Pipeline tests moved to site/export; new gen docs fixture and repo-level tests assert the artifact, defaults, --out, error and visibility behavior. Docs (gen reference, CLI overview, docs guide sample, CONTEXT, README) now describe the command and its working-directory contract. Risks/follow-ups: TASK-164 should switch justfile/CI to gen docs, move/rename the site build wrapper error prefix, and consider a docs-only mount mode.
<!-- SECTION:FINAL_SUMMARY:END -->
