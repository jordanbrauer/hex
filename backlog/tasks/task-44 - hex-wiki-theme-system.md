---
id: TASK-44
title: 'hex/wiki: theme system'
status: In Progress
assignee: []
created_date: '2026-12-05T01:07:00Z'
updated_date: '2026-12-05T02:51:00Z'
labels:
  - feature
  - wiki
milestone: m-3
dependencies:
  - TASK-43
ordinal: 44000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Per ADR-0022 + zine theme spec (backlog/docs/zine theme material moved to wiki/plan/theme.md — port from ../zine/theme). Templates + partials (stdlib html/template, engine-owned per resolved OPEN-7), design tokens, overlay/fallback (default theme provides all, overlays replace subsets), engine-side asset hashing with theme.toml asset_manifest escape hatch (OPEN-5), Dev mode disabling hashes + no-cache (OPEN-8), view models (SectionView passes full Entries, no Grid hint — OPEN-6). Consumed by the provider for page rendering and by hex wiki build for static export.
<!-- SECTION:DESCRIPTION:END -->
