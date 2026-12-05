---
id: TASK-43
title: 'hex/wiki: domain + Site build on hex/content and hex/search'
status: In Progress
assignee: []
created_date: '2026-12-05T01:07:00Z'
updated_date: '2026-12-05T02:49:00Z'
labels:
  - feature
  - wiki
milestone: m-3
dependencies:
  - TASK-42
ordinal: 43000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Per ADR-0022. Port zine core (source: ../zine/{domain,site,source,enrich,search}): domain model (Entry, Section, SiteInfo, tags, owners, verification, stats), Site facade (Entry/Search/Tags/Lexicon/Stats/Backlinks), Build = hex/content Loader.Scan → wikilink resolver (TASK-42) → Render → indexes (backlinks inverted, tags, lexicon, freshness from Modified). Built Site is immutable, read-concurrent-safe, and handler-free — data, not routes (ADR-0022 layering rule). Indexing opens one hex/search index from []content.Page (plaintext, title-weighted schema); no Searcher/Indexer reimplementation. Enricher seam ported as-is (app-specific live data). Source = fs.FS directly (zine/source's Dir/Embed wrappers collapse into hex/content's Source). Tests against testdata content trees.
<!-- SECTION:DESCRIPTION:END -->
