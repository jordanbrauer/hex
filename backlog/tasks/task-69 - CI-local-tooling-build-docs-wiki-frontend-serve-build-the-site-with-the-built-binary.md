---
id: TASK-69
title: >-
  CI + local tooling: build docs/wiki frontend, serve/build the site with the
  built binary
status: To Do
assignee: []
created_date: '2026-12-05T18:09:00Z'
updated_date: '2026-12-05T18:09:00Z'
labels:
  - ci
  - wiki
milestone: m-4
dependencies:
  - TASK-68
ordinal: 69000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
CI: npm ci + npm run build inside docs/wiki; then run the freshly built hex binary against docs/wiki to produce the site artifact (build; serve for smoke checks). Local: justfile recipes (frontend / frontend-watch / docs-site) that do the same, replacing anything pointing at wiki/frontend. Drift discipline like man-check — no generated frontend output committed anywhere in hex.

Also update AGENTS.md build/test notes and any workflows referencing the old asset embedding.
<!-- SECTION:DESCRIPTION:END -->
