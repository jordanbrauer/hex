---
id: TASK-133
title: 'docs: migrate the existing pages into the new sections'
status: To Do
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T00:07:00Z'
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
- [ ] #1 All five pages are placed in their new sections (or superseded by a rewritten page) with aliases so old slugs still resolve.
- [ ] #2 Internal links, wikilinks, tags and backlinks are updated; no duplicate/orphan pages remain.
- [ ] #3 Content follows the docs style guide and links to relevant reference/guides where useful.
- [ ] #4 just docs-site builds; the pages are in the search index and graph.
<!-- AC:END -->
