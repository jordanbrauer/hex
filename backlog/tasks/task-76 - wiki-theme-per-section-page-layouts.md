---
id: TASK-76
title: 'wiki/theme: per-section page layouts'
status: To Do
assignee: []
created_date: '2026-12-05T19:19:00Z'
labels:
  - feature
  - wiki
milestone: m-3
dependencies: []
ordinal: 76000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Port the idea behind ../wiki's guide/integration/service/entry template split: allow a theme to provide per-section page templates (pages/<section>.html) that the renderer selects by Entry.Section.Name, falling back to the generic entry template. Engine/render change plus theme conventions documented; docs/wiki and examples/wiki demonstrate at least one specialised section template.
<!-- SECTION:DESCRIPTION:END -->
