---
id: TASK-133
title: 'docs: migrate the existing pages into the new sections'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T01:16:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 133000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Move/rewrite the five existing pages into the IA: welcome -> start here; repl -> guides/lua (plus reference/lua/repl); release -> operations/releasing; hooks -> reference/site/hooks; lua-bindings -> reference/lua/bindings. Preserve aliases/backlinks, update cross-links and site.toml/section placement, and rewrite for the new audience (no internal backlog references). Do not leave duplicate pages.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 All five pages are placed in their new sections (or superseded by a rewritten page) with aliases so old slugs still resolve.
- [x] #2 Internal links, wikilinks, tags and backlinks are updated; no duplicate/orphan pages remain.
- [x] #3 Content follows the docs style guide and links to relevant reference/guides where useful.
- [x] #4 just docs-site builds; the pages are in the search index and graph.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Move and rewrite the five root pages into their IA homes: welcome -> start/overview, repl -> reference/lua/repl, release -> operations/releasing, hooks -> reference/site/hooks, lua-bindings -> reference/lua/bindings; refresh examples/links against current code and drop backlog references.
2. Leave minimal legacy stubs at the five old slugs (/welcome, /repl, /release, /hooks, /lua-bindings) linking to the canonical pages, since aliases are not HTTP routes and the site has no redirects.
3. Update wikilinks/aliases/tags/backlinks plus the style guide, docs/wiki/README and the moved-path references in CONTRIBUTING/README.
4. Verify: just docs-site (routes, section indexes, search-index.json, graph.json, zero wikilink--missing), just lua-check, just man-check, go test ./cmd/hex/app/command/site/build (dogfood layout test).
5. Independent reviewer subagent over the diff; fix findings; one commit.

6. Amendment: `/lua-bindings` has no legacy stub. Its slug normalizes to the canonical page title, and the resolver is seeded in scan order with first-registration-wins, so a stub would shadow every `[[Lua bindings]]` link and orphan the canonical page. The old URL 404s and the trade-off is recorded in the style guide and docs/wiki/README (the ticket allows option b).
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Owner decision (2026-12-07): legacy stubs removed. Docs are unpublished; old URLs intentionally 404. Aliases cover wikilinks/search; site redirects are tracked as TASK-154.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: moved the five root docs pages into the information architecture — welcome content merged into start/overview ("This site" + refreshed next links), repl -> reference/lua/repl, release -> operations/releasing, hooks -> reference/site/hooks, lua-bindings -> reference/lua/bindings — with each page rewritten for the reference audience against current code (REPL modes/precedence/installer table/embedding API, descriptor/validate/variadic/typed-table/record flows with real ai.ask examples, full hook catalogue and contexts, GoReleaser/docs-site/release pipeline incl. signed-off Gatekeeper note and build.Version behavior). Legacy stubs at /welcome, /repl, /release and /hooks link to the canonical pages; /lua-bindings deliberately 404s because its slug shadows the canonical title in the wikilink resolver and a stub would orphan the page, recorded in the style guide and docs/wiki/README. Style guide, docs/wiki/README, CONTRIBUTING/README/AGENTS, the cut-release/groom-backlog skills, release.yml, and lua/repl/tabulate.go now reference the new paths. Why: TASK-131/132 left the site with a five-page root and empty sections; this lands the legacy content in start/reference/operations with working backlinks, search and graph. Verification: just docs-site green (all new routes, section indexes, search-index.json, graph.json, zero red links, documented /lua-bindings 404); just lua-check and just man-check exit 0; gofmt/build/vet and go test -race ./... green with the one comment-only Go change; REPL and release-pipeline claims re-run/spot-checked against the tree. Risks: the scaffolded repl.toml ships mode="fennel" while docs/provider say Teal default (out-of-scope bug, page tells readers to check the file); the stale // hex:repl template promise and the --mode help text are recorded as follow-ups; the site has no redirect route, so one old URL is a documented 404 until hosting/redirects land.
<!-- SECTION:FINAL_SUMMARY:END -->
