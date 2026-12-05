---
id: TASK-52
title: >-
  wiki/provider: wire the markdown pipeline (GFM, footnotes, highlight,
  typographer)
status: To Do
assignee: []
created_date: '2026-12-05T16:42:00Z'
labels:
  - bug
  - wiki
milestone: m-3
dependencies: []
ordinal: 52000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Found while checking dogfood usability: wiki/provider never sets Options.Mark, so every site built through the provider (serve, build, apps) renders with content.Markdown's ZERO value — no GFM tables/task lists, no footnotes, no typographer, no linkify, no syntax highlighting. Fix: add markdown.* keys to the embedded wiki.toml/cue defaults (docs-friendly set, mirroring content/provider), map them into wiki.Options.Mark, and add provider tests asserting a GFM table + highlighted fence render through the mounted routes.
<!-- SECTION:DESCRIPTION:END -->
