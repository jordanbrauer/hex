---
id: TASK-59
title: 'hex wiki: --theme flag and content-dir wiki.toml config'
status: In Progress
assignee: []
created_date: '2026-12-05T16:58:00Z'
updated_date: '2026-12-05T16:59:00Z'
labels:
  - feature
  - wiki
milestone: m-3
dependencies: []
ordinal: 59000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Make serve and build honour a directory theme (--theme dir → theme.FromDirectory + Overlay over the default) and a content/wiki.toml (site identity + explicit sections, flags override; auto-derived sections remain the zero-config default). Also add a root fallback section (Prefix "/") so top-level content files can belong to a section with a real title instead of being unsectioned. Applies to both CLI commands and keeps provider behaviour unchanged.
<!-- SECTION:DESCRIPTION:END -->
