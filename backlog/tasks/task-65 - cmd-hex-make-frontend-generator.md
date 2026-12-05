---
id: TASK-65
title: 'cmd/hex: make frontend generator'
status: In Progress
assignee: []
created_date: '2026-12-05T18:09:00Z'
updated_date: '2026-12-05T18:11:00Z'
labels:
  - feature
  - scaffolder
milestone: m-4
dependencies:
  - TASK-63
  - TASK-64
ordinal: 65000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
New generator mirroring make controller's shape (Blueprint/FileSpec/WireSpec, long.md + example.sh, golden-file tests). Emits a generic app frontend project into --dir (default .): package.json (pinned deps per chosen options; scripts build/watch), esbuild config, Tailwind input wired to hex theme tokens, web/assets/js entry, web/views templates for the chosen engine, vitest (default) or jest config, .gitignore for dist/, and provider wiring for hex/asset + web static serving via marker comments.

Prompts/options: styling (tailwind; later scss), interactivity (alpine+htmx; later react/vue), templating (go html, pug/jade), testing (vitest default, jest). Must be idempotent and marker-driven like every other generator; no wiki-specific content.
<!-- SECTION:DESCRIPTION:END -->
