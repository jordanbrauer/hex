---
id: TASK-178
title: 'content/site: build the docs corpus from view pages'
status: To Do
assignee: []
created_date: '2026-12-15T17:43:00Z'
updated_date: '2026-12-15T17:52:00Z'
labels:
  - site
  - content
  - feature
milestone: m-13
dependencies:
  - TASK-177
type: feature
ordinal: 178000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Refactor content and site.Build to consume the unified view Page model instead of owning a second goldmark/frontmatter pipeline. Preserve the public Site/Entry/Frontmatter/Stats/Graph/Redirect/Search APIs, sections/lexicon/search/backlinks, and the existing hook catalogue while moving page compilation and hooks/blocks stages onto the shared pipeline.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 content/site no longer parse Markdown or frontmatter independently; site.Build consumes view pages and exposes the same entries, tags, graph, search, stats, redirects and section behavior.
- [ ] #2 Site hooks (entry.frontmatter, markdown.source/html, page.toc/plaintext, entry.finalized, page.rendered, site.entries, search.document, build.before/after) run on the unified page stages with ordered strict/tolerant semantics and existing context shapes.
- [ ] #3 Lua :::block extensions attach to the shared Markdown/page pipeline and run consistently for served and exported pages (or the export decision from TASK-176 is implemented).
- [ ] #4 Existing content/site tests and fixtures pass with intentional behavior changes documented; existing docs and example corpora still build.
- [ ] #5 gofmt, vet, build, race tests and site/docs-site gates pass.
<!-- AC:END -->
