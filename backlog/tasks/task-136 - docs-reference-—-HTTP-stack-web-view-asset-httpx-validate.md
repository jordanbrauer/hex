---
id: TASK-136
title: 'docs: reference — HTTP stack (web, view, asset, httpx, validate)'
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
ordinal: 136000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Breadth-first reference batch: web (Echo wrapper, middleware, static/compression, health, server lifecycle), view (templates, md/jade), asset (manifest-aware asset serving), httpx (client/retries) and validate. Include config keys, middleware ordering, error handling, and the asset/frontend boundary.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Pages cover every package, including middleware order, static/asset resolution and Escape hatches.
- [ ] #2 At least one runnable HTTP example (or existing swapi snippet) is verified.
- [ ] #3 Links to GoDoc/ADRs/guides and cross-links are correct; build/search clean.
- [ ] #4 Independent reviewer verifies claims against source.
<!-- AC:END -->
