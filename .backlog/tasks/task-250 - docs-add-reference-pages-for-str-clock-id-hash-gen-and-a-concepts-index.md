---
id: TASK-250
title: 'docs: add reference pages for str, clock, id, hash, gen and a concepts index'
status: To Do
assignee: []
created_date: '2026-12-21T19:55:00Z'
updated_date: '2026-12-22T02:51:00Z'
labels:
  - docs
  - wiki
milestone: m-25
dependencies: []
type: docs
ordinal: 250000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
docs/wiki/content/reference/style-guide.md promises one page per package and a concepts section, but reference/{str,clock,id,hash,gen}.md and content/concepts/ are missing (the empty concepts section was dropped from site.toml in the 2026-12-21 grooming). Add the five reference pages and a concepts index, then restore the concepts section.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 docs/wiki/content/reference/{str,clock,id,hash,gen}.md exist with accurate API coverage, cross-linked into the site graph.
- [ ] #2 content/concepts/ index page exists (covering App, Container, Binding, Provider, Bootstrap) with the concepts section restored in site.toml and the style-guide/README promises updated.
- [ ] #3 just docs-site and just example-site build with all links resolving.
<!-- AC:END -->
