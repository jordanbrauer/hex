---
id: TASK-134
title: 'docs: reference — core runtime (app, container, provider, build, env, log)'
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
ordinal: 134000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Breadth-first reference batch: app/kernel and boot, container/DI (bindings, singletons, cycle errors, scopes), providers and lifecycle (Register/Boot/Shutdown, ordering), build metadata, env environment taxonomy, and log. One page per package (or a tight grouped page where the surface is small) with purpose, when to use, key API, config keys, lifecycle/threading notes, examples and links to GoDoc/ADRs/tests. Source: package docs, tests, ADRs, README/manpages; do not invent APIs.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Pages cover every listed package with accurate exported API/config/lifecycle details and at least one runnable example per package.
- [ ] #2 Each page links to GoDoc, the governing ADR(s), relevant guide(s) and tests; cross-links use the site wikilink/alias conventions.
- [ ] #3 Examples compile/run (or are verified against existing tests/examples) and follow the docs style guide.
- [ ] #4 just docs-site builds; pages appear in search/graph; an independent reviewer checks claims against source.
<!-- AC:END -->
