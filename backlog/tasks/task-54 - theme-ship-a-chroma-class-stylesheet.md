---
id: TASK-54
title: 'theme: ship a chroma class stylesheet'
status: In Progress
assignee: []
created_date: '2026-12-05T16:42:00Z'
updated_date: '2026-12-05T16:45:00Z'
labels:
  - bug
  - wiki
milestone: m-3
dependencies:
  - TASK-53
ordinal: 54000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
content.Markdown.Highlight emits class-based chroma spans (WithClasses), but the default theme theme.css has zero .chroma rules, so even with highlighting enabled code blocks render unstyled. Add a chroma github class stylesheet to wiki/theme/assets (light + dark values) and verify a go code fence in the dogfood docs renders colored spans. Depends on TASK-52 (highlight must be on to see it).
<!-- SECTION:DESCRIPTION:END -->
