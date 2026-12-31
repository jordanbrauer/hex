---
id: TASK-149
title: 'docs: guide — build and style a docs site'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T18:26:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 149000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Worked path for using hex/site: init a content tree/site.toml, sections, theme/layouts, frontend assets, wikilinks/backlinks/search/graph, hooks/blocks, `hex site serve/build`, and CI/artifact publishing. Use docs/wiki itself as the dogfood example. Link to site/content/search reference.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Guide builds a small site and verifies serve/build outputs (index, search-index, graph, stats).
- [x] #2 Explains theme vs frontend scaffolding and the embedded-nothing boundary.
- [x] #3 Links/style/build/search correct.
- [x] #4 Independent reviewer verifies claims.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Draft the guide in docs/wiki/content/guides/ with a runnable mini-site walkthrough (content tree, site.toml, frontmatter/wikilinks/tags, theme + tokens + per-section layouts, assets/frontend boundary, serve/build/watch, pitfalls).
2. Verify every command and output against ./hex in a scratch temp project (build artifact list, graph/search payloads, route statuses, watch reload, budget, aliases, prefixes).
3. Add reciprocal [[Build and style a docs site]] links from the site reference pages and hex site/publish CLI page.
4. Verify `just docs-site`, guide route + guide index + search index + graph, zero red links; run just lua-check / just man-check.
5. Independent reviewer pass, fix findings, finalize TASK-149 and make one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built docs/wiki/content/guides/build-and-style-a-docs-site.md as a task-oriented walkthrough: content tree + site.toml (title/theme/assets/sections/markdown/search), frontmatter/wikilinks/aliases/tags/verification, a complete minimal theme (tokens, partials, page templates, per-section entry layouts), static export + serve + --dev watch, the theme/frontend boundary and `hex make frontend --ts`, hooks/blocks limits, and the release-artifact CI path. Added reciprocal [[Build and style a docs site]] links to reference/site/{engine,render,hooks}.md and reference/cli/site-publish.md.

Evidence: every guide block was executed against ./hex (just bin) in a fresh /tmp project. The exported file list, graph.json, search-index url pair, stats line, 17-route serve table, layout grep, `hex make frontend --ts` tree, theme-missing error, budget=400 output (367 bytes, one doc), and section-prefix output match the guide exactly. `just docs-site` builds dist/wiki with the page at /guides/build-and-style-a-docs-site, listed in the guides index, search-index.json, and graph.json; the site reports 0 red links and no rendered wikilink--missing span. `just lua-check` and `just man-check` pass. gofmt/build/vet clean.

Review: round 1 (fresh subagent) found one blocking error (`:::name` blocks do not run in the CLI builds) plus nits; fixed. Round 2 confirmed all fixes, found one wrong sentence about the docs theme's reference layout; fixed to match docs/wiki/theme/templates/entry.html.

Pre-existing, unrelated: `go test -race ./...` fails at HEAD in cmd/hex/app/command TestRepo_hasNoStaleGeneratorCommandReferences on the unmodified TASK-148 guide (docs/wiki/content/guides/lua-scripting-and-repl.md:442/810/812, gen-lua literals). Confirmed against a clean HEAD worktree.

Out-of-scope discovery for a follow-up ticket: the static export's built-in dist/search/index.html filters on d.t/d.s/d.d/d.x/d.g while render's payload emits title/url/summary/id/..., so exported-site search returns no results. The guide does not document that fallback as working.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added the "Build and style a docs site" guide plus reciprocal wikilinks from the four site/CLI reference pages.

Why: the worked path for hex/site (content tree, theme, frontend boundary, serve/build, pitfalls, artifact CI) was missing from the guides section, and the reference pages had no link into it.

Verification: guide's mini-site rebuilt from its own blocks with ./hex; expected outputs match (dist tree, graph.json, search urls, stats, serve statuses, make frontend tree, budget, prefixes). just docs-site green with the page in the guide index/search/graph and 0 red links; just lua-check and just man-check green; gofmt/build/vet clean. Two independent review passes.

Risks: docs-only, no production change. Known pre-existing red gate: TASK-148's lua guide trips the gen-lua reference sweep at HEAD (unrelated). Pre-existing static search-page payload mismatch noted for a separate engine ticket.
<!-- SECTION:FINAL_SUMMARY:END -->
