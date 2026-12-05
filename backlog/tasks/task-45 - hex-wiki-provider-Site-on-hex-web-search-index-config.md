---
id: TASK-45
title: 'hex/wiki: provider (Site on hex/web, search-index, config)'
status: In Progress
assignee: []
created_date: '2026-12-05T01:07:00Z'
updated_date: '2026-12-05T02:52:00Z'
labels:
  - feature
  - wiki
milestone: m-3
dependencies:
  - TASK-43
  - TASK-44
ordinal: 45000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Per ADR-0022. wiki/provider: Register builds Site from config-declared content source + sections (content FS supplied by consumer, like content/provider), binds as "wiki". Boot mounts theme-rendered routes on hex/web (resolved as "http"): page routes by slug, section indexes, /search-index.json (4000-byte body budget — OPEN-9), static theme assets via web.Static (ADR-0018, immutable cache for hashed). Embedded wiki.toml/wiki.cue via Configs(). Depends on TASK-43 (Site) + TASK-44 (theme).
<!-- SECTION:DESCRIPTION:END -->
