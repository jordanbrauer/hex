---
id: TASK-89
title: 'Engine build outputs: sitemap.xml + RSS/Atom feed (icebox)'
status: To Do
assignee: []
created_date: '2026-12-06T20:07:00Z'
labels:
  - icebox
  - site
milestone: m-1
dependencies: []
ordinal: 89000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
From decision-14 open item 1 (settled 2026-12-06). Feeds and sitemaps are build outputs, not hooks: the provider should emit `/sitemap.xml`, `/feed.xml` (and per-tag/per-section feeds if warranted) during serve and build, driven by site entries + config (base URL required), with URL rewriting applied. Do not route this through the hooks catalogue.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 serve and build emit sitemap.xml and feed.xml with absolute URLs from configured base URL.
- [ ] #2 Static build writes them to the output root; link rewriting applies.
- [ ] #3 Tests cover escaping, entry inclusion/exclusion (drafts), and absence when base URL is unset.
<!-- AC:END -->
