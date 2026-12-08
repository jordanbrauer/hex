---
id: TASK-134
title: 'docs: reference — core runtime (app, container, provider, build, env, log)'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T01:30:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 134000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Breadth-first reference batch: app/kernel and boot, container/DI (bindings, singletons, cycle errors, scopes), providers and lifecycle (Register/Boot/Shutdown, ordering), build metadata, env environment taxonomy, and log. One page per package (or a tight grouped page where the surface is small) with purpose, when to use, key API, config keys, lifecycle/threading notes, examples and links to GoDoc/ADRs/tests. Source: package docs, tests, ADRs, README/manpages; do not invent APIs.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Pages cover every listed package with accurate exported API/config/lifecycle details and at least one runnable example per package.
- [x] #2 Each page links to GoDoc, the governing ADR(s), relevant guide(s) and tests; cross-links use the site wikilink/alias conventions.
- [x] #3 Examples compile/run (or are verified against existing tests/examples) and follow the docs style guide.
- [x] #4 just docs-site builds; pages appear in search/graph; an independent reviewer checks claims against source.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Verify current APIs and behaviours in app.go, container, provider, build, env, log, plus ADR-0001/0016/0024 and tests.
2. Draft six reference pages under docs/wiki/content/reference/ (App, Container, Providers, Build metadata, Environments, Logging) with frontmatter, mental models, API tables, config keys, verified Go examples and cross-links.
3. Compile every Go snippet in a scratch module using a replace to the repo; confirm snippets match the documented APIs.
4. Run just docs-site; verify routes, search-index, graph and no missing wikilinks. Confirm lua-check/man-check unaffected.
5. Fix the stale site dogfood test that still expects the pre-migration /wiki/content/repl and /wiki/content/release paths, then run gofmt/vet/test-race.
6. Independent reviewer checks every AC against source; fix findings, then record evidence and commit once.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built six reference pages under docs/wiki/content/reference/: app.md (root hex package), container.md, provider.md, build.md, env.md, log.md. Each has frontmatter, purpose/when-to-use, mental model, API tables, failure/threading/ownership notes, at least one complete Go example, GoDoc/ADR/test/guide links, and wikilink cross-links.

Accuracy anchors: app.go (lifecycle, idempotent bootstrap, rollback, BootedAt), container package docs/tests (scoped resolution chain, transient vs singleton, cached errors, ErrCycle/CycleError), provider Registry (ordering, 5s rollback context, Shutdowner, joined errors), build (ldflags then debug.BuildInfo then dev/HEAD fallbacks, exact -X targets), env (only development/test/production; dev/local, testing/ci, prod/live aliases; staging rejected; HEX_ENV -> APP_ENV -> testing.Testing -> Development), log (Init defaults vs log/provider config, Fatal, opt-in ADR-0024 correlation limits).

Verification: every full Go example extracted verbatim and compiled/run in /tmp/hexdocs-verify (module replace to this repo); outputs match the docs text blocks, including the build ldflags recipe. just docs-site exits 0; all six routes render, appear in reference/index.html, search-index.json and graph.json; stats reports 0 red links. just lua-check and just man-check exit 0 with no generated drift. gofmt -s -l . clean, go build ./..., go vet ./..., go test -race ./... all pass, plus just examples.

Collateral: two pre-existing stale site tests still asserted the old pre-migration URLs removed by TASK-133 (site/dogfood_test.go expected /wiki/content/repl and /wiki/content/release; cmd/hex/app/command/site/build/build_test.go expected dist/repl/index.html). Updated them to /wiki/content/reference/lua/repl, /wiki/content/operations/releasing, and dist/reference/lua/repl/index.html so the race gate is green. No production code changed.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added breadth-first reference pages for the core runtime: App (hex), Container, Providers, Build metadata, Environments, and Logging. Documented current APIs/config/lifecycle from source/tests/ADRs, with verified runnable examples and cross-links. Verified just docs-site (all routes, search, graph, 0 red links), lua-check, man-check, gofmt, vet, race tests, and examples. Also repaired two stale site tests that still pointed at pre-TASK-133 URLs. Risks: docs are pre-1.0 and verified_until 2027-06-08; future API changes need page updates.
<!-- SECTION:FINAL_SUMMARY:END -->
