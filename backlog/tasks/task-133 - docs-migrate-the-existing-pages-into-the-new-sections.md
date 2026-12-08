---
id: TASK-133
title: 'docs: migrate the existing pages into the new sections'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T01:15:00Z'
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
Site constraint (2026-12-07): aliases resolve wikilinks/search only, not HTTP routes; there is no redirect feature. Move the canonical pages and either (a) keep a minimal legacy stub at the old slug linking to the new page, or (b) explicitly document the old URL 404 if the stub would duplicate content. Prefer (a) while the site is pre-hosting. Do not touch README/manpage canonical links.

Built: the five root pages moved into the IA. welcome -> merged into `start/overview.md` ("This site" + refreshed next links, `welcome`/`hex documentation` aliases); repl -> `reference/lua/repl.md` (modes/precedence, prompt activators, installer table for all 13 modules, Teal persistence, domain bindings, history, completion, multiline, embedding API, production caveat, limitations); release -> `operations/releasing.md` (GoReleaser before-hook manpages, archive naming incl. x86_64, docs-site job, cut/verify steps, Gatekeeper, build.Version/vdev, proxy ping, install); hooks -> `reference/site/hooks.md` (catalogue, Go/Lua registration, contexts, invocation order, semantics); lua-bindings -> `reference/lua/bindings.md` (descriptor shape, snake_case/Validate, (value,err), variadic, real ai.ask typed-table example, fields, records, catalogue/tests, provider wiring, end-to-end flow). Legacy stubs at /welcome, /repl, /release, /hooks link to the canonical pages; /lua-bindings deliberately 404s (slug shadows the canonical title in the resolver, seeded in scan order with first-registration-wins, so a stub would orphan [[Lua bindings]]; the trade-off is recorded in the style guide and docs/wiki/README). Style guide, docs/wiki/README, CONTRIBUTING/README/AGENTS, cut-release/groom-backlog skills, release.yml comment and lua/repl/tabulate.go now point at the new paths. Removed backlog/task/decision references and stale claims (hex make domain does NOT wire // hex:repl; verified with a fresh scaffold).

Evidence: `just docs-site` -> "dist/wiki built and verified"; dist/wiki has /start/overview, /reference/lua/repl, /reference/lua/bindings, /reference/site/hooks, /operations/releasing plus the four stub routes and no /lua-bindings; /start, /reference, /operations indexes and the landing section cards list the canonical pages; search-index.json has all five canonical slugs (11 docs total); graph.json has 12 nodes / 15 links with canonical backlinks from the stubs and start/overview; zero `wikilink--missing` across dist/wiki; all tag pages build. `just lua-check` and `just man-check` exit 0 with no drift. Go gates (comment-only change in lua/repl/tabulate.go): gofmt -l empty, go build ./..., go vet ./..., go test -race ./... green. REPL snippets re-verified against the built app REPL (teal banner/prompt, global persistence, unknown-variable hint, multiline greet) and the typed-table/decode examples against ai/lua and lua/conv; archive names checked against the published v0.0.8-alpha release assets.

Out-of-scope findings (not changed): (1) `lua/provider/config/repl.toml` ships `mode = "fennel"` although its own comment, the provider docs, and parseMode all say Teal is the default, so `hex init` scaffolds a Fennel REPL (a test asserts fennel); the page states the resolution order and tells readers to check the starter value rather than enshrining the value. (2) `templates/init/provider_repl_bindings.go.tmpl` still claims `hex make domain` inserts above `// hex:repl`; no blueprint wires that marker (the page now says by hand). (3) `lua/provider/repl.go` --mode help says "teal | lua" while fennel/fnl are accepted. (4) `site/wikilinks.go` says resolver keys are added "in title order" but site/build.go seeds them in scan order; the docs describe the actual first-registration-wins scan order.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: moved the five root docs pages into the information architecture — welcome content merged into start/overview ("This site" + refreshed next links), repl -> reference/lua/repl, release -> operations/releasing, hooks -> reference/site/hooks, lua-bindings -> reference/lua/bindings — with each page rewritten for the reference audience against current code (REPL modes/precedence/installer table/embedding API, descriptor/validate/variadic/typed-table/record flows with real ai.ask examples, full hook catalogue and contexts, GoReleaser/docs-site/release pipeline incl. signed-off Gatekeeper note and build.Version behavior). Legacy stubs at /welcome, /repl, /release and /hooks link to the canonical pages; /lua-bindings deliberately 404s because its slug shadows the canonical title in the wikilink resolver and a stub would orphan the page, recorded in the style guide and docs/wiki/README. Style guide, docs/wiki/README, CONTRIBUTING/README/AGENTS, the cut-release/groom-backlog skills, release.yml, and lua/repl/tabulate.go now reference the new paths. Why: TASK-131/132 left the site with a five-page root and empty sections; this lands the legacy content in start/reference/operations with working backlinks, search and graph. Verification: just docs-site green (all new routes, section indexes, search-index.json, graph.json, zero red links, documented /lua-bindings 404); just lua-check and just man-check exit 0; gofmt/build/vet and go test -race ./... green with the one comment-only Go change; REPL and release-pipeline claims re-run/spot-checked against the tree. Risks: the scaffolded repl.toml ships mode="fennel" while docs/provider say Teal default (out-of-scope bug, page tells readers to check the file); the stale // hex:repl template promise and the --mode help text are recorded as follow-ups; the site has no redirect route, so one old URL is a documented 404 until hosting/redirects land.
<!-- SECTION:FINAL_SUMMARY:END -->
