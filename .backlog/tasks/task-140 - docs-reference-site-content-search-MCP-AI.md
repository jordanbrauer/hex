---
id: TASK-140
title: 'docs: reference — site, content, search, MCP, AI'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T15:30:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 140000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Breadth-first reference batch: site (Site model, sections, themes, build outputs, hooks), content (loader/frontmatter), search (indexes/drivers), MCP (tools/resources/transport), and AI (agent/provider/drivers/Lua). Document config keys, data shapes and generation boundaries.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Pages cover all packages with config/data shapes and provider wiring.
- [x] #2 Examples/snippets are verified (site build, content loader, MCP tools).
- [x] #3 Links to ADRs/guides and cross-links correct; build/search clean.
- [x] #4 Independent reviewer verifies claims against source.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Research site/content/search/mcp/ai APIs, providers, configs, CLI site commands and the named ADRs/decisions; confirm the package surfaces to document.
2. Build a scratch module against the working tree and run every Go/Lua/CLI example the pages will show; capture real output (site build/serve, content loader, search index, MCP tool, AI registry/store).
3. Write reference pages under docs/wiki/content/reference/: site/engine, site/render, content, search, mcp, ai — frontmatter, mental model, API/config tables, lifecycle/failure notes, verified examples, ADR/guide links.
4. Verify the docs artifact with just docs-site (pages in index/search-index.json/graph.json, no red wikilinks), plus gofmt/vet/test-race only if Go changes, and confirm lua-check/man-check unaffected.
5. Independent reviewer subagent checks every claim against source; fix findings, re-verify, then one commit for TASK-140.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Wrote six breadth-first reference pages: reference/site/engine.md (entry/section/tag/lexicon/graph/stats/search-index model, both site.toml surfaces, provider wiring/lifecycle, routes, static export), reference/site/render.md (render+theme view models, template contract, tokens/overlay, search-index and graph payloads), reference/content.md (two-phase loader, frontmatter, markdown pipeline, slugs/include/draft semantics, provider config), reference/search.md (contract, types, memory/sqlite drivers, provider, Lua module, site schema), reference/mcp.md (server/options, typed vs untyped tools, resources, transport, provider, client, site tools), reference/ai.md (wrapper scope, aliases, default agent, tools/registry, ConversationStore, factories/config, Lua module, ADR-0025). Cross-linked the new pages from asset.md, view.md and site/hooks.md.

Verified every Go snippet in a scratch module with a replace to this tree; ran the Lua search and ai snippets through their module descriptors; ran ./hex site build on a fixture and on docs/wiki/content, and ./hex site serve + curl for routes, /api/graph, and MCP initialize/tools/list/tools/call. just docs-site: 41 entries, 0 red links; all six pages in the reference index, search-index.json and graph.json. just lua-check and just man-check clean.

Two reviewer rounds found and fixed: search.delete returns true (not a count); tool-handler errors are critical in fantasy (Stream returns them, Generate ends the turn with nil error) and IsError is the recoverable path; Tag.Slug is the slug not a path; plus route-table duplication, ContextPath type, callout variants, . as a refused build output, and the Lua raw query argument.

Out of scope, not changed (docs-only ticket): ai/tool.go and site/domain.go carry doc comments that contradict their behaviour, and the exported static search page filters keys that search-index.json does not emit, so it always reports no results.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added six reference pages under docs/wiki/content/reference/ (site/engine, site/render, content, search, mcp, ai) and updated cross-links in asset.md, view.md and site/hooks.md. Why: TASK-140 is the breadth-first reference batch for the site/content/search/MCP/AI packages, documenting data shapes, config keys, provider wiring, lifecycle and failure modes with verified examples. Verification: just docs-site passes (41 entries, 0 red links, pages in index/search-index.json/graph.json); all Go snippets compiled/ran in a scratch module; Lua search and ai snippets ran; CLI build/serve routes and MCP tools exercised; gofmt clean, go build/vet clean, affected package tests pass, lua-check and man-check clean; no Go files changed. Risks: docs can drift if the surrounding packages change; two stale source doc comments and the static search page bug were observed but deliberately left out of this docs-only ticket.
<!-- SECTION:FINAL_SUMMARY:END -->
