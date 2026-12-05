---
id: TASK-68
title: 'docs/wiki: hex''s own documentation site project'
status: In Progress
assignee: []
created_date: '2026-12-05T18:09:00Z'
updated_date: '2026-12-05T18:16:00Z'
labels:
  - feature
  - wiki
  - docs
milestone: m-4
dependencies:
  - TASK-65
  - TASK-67
ordinal: 68000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Create docs/wiki as hex's public documentation site — static content next to docs/man: content/ (moved public docs: repl.md, release.md, and whatever else belongs), theme/ (layout templates, tokens, css, js, command palette), wiki.toml (site + sections), package.json (tailwind, alpine, htmx, flexsearch), test config.

Generated ONCE by dogfooding `go run ./cmd/hex make frontend --dir=./docs/wiki` (or equivalent at the time), then hand-owned. ADRs stay in docs/adr. Update the dogfood test to build docs/wiki, and README/AGENTS pointers.
<!-- SECTION:DESCRIPTION:END -->
