---
id: TASK-88
title: 'docs/wiki + examples/wiki theme: surface stats (index + /stats)'
status: To Do
assignee: []
created_date: '2026-12-06T20:05:00Z'
labels:
  - site
  - docs
  - frontend
milestone: m-5
dependencies: []
ordinal: 88000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
From decision-12: dogfood the provider /stats route. docs/wiki index shows reader-facing signals (freshness meter, wanted/red links, counts) with empty-state hiding; /stats renders full detail (freshness, expired + staleness, owners, wanted). examples/wiki mirrors the same arrangement.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 docs/wiki index renders the reader-facing stats; empty corpora hide the sections.
- [ ] #2 docs/wiki /stats page renders the full detail from Stats.
- [ ] #3 examples/wiki mirrors both, with theme/render tests.
<!-- AC:END -->
