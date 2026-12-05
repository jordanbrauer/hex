---
id: TASK-48
title: 'cmd/hex: hex wiki serve (P0)'
status: To Do
assignee: []
created_date: '2026-12-05T01:07:00Z'
updated_date: '2026-12-05T01:10:00Z'
labels:
  - feature
  - wiki
  - cli
milestone: m-3
dependencies:
  - TASK-45
ordinal: 48000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Per ADR-0022: the framework becomes a documentation generator. hex wiki serve [dir] boots a hex app in-process (web + content + wiki providers), serving ./content (or [dir]) with the default theme, live-rebuild on file change if cheap (poll mtime; skip if it balloons scope — note in task when picked up). long.md/example.sh per cmd/hex convention; manpage regen (regen-manpages skill). This is P0 of the CLI pair. Depends on TASK-45.
<!-- SECTION:DESCRIPTION:END -->
