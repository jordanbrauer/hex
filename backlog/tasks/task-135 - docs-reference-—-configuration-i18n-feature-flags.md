---
id: TASK-135
title: 'docs: reference — configuration, i18n, feature flags'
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
ordinal: 135000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Breadth-first reference batch: config (TOML/CUE layering, namespaces, env overrides, embedded provider configs), i18n (translator/locales/domains/fallback), and featureflag (GOFF wrapper, OpenFeature recipe, read-only boundaries). Same reference page contract as the core runtime batch.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Pages cover all three packages with accurate config keys, API and failure behavior.
- [ ] #2 Examples are runnable and links point to GoDoc/ADRs/guides.
- [ ] #3 Cross-links and aliases follow the style guide; build/search clean.
- [ ] #4 Independent reviewer verifies claims against source.
<!-- AC:END -->
