---
id: TASK-80
title: 'Dependabot: pnpm/npm entries for the frontend projects'
status: To Do
assignee: []
created_date: '2026-12-06T19:21:00Z'
labels:
  - ci
milestone: m-6
dependencies: []
ordinal: 80000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Groom finding F25. `.github/dependabot.yml` covers gomod + github-actions only; docs/wiki, examples/wiki and examples/swapi frontends (alpinejs, htmx, flexsearch, tailwind, vite, vitest, biome) are never updated or alerted. Add weekly `npm` ecosystem entries for each frontend dir (dependabot reads pnpm-lock.yaml under the npm ecosystem).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Dependabot entries exist for each frontend project directory.
- [ ] #2 A no-op run/weekly check produces PRs/alerts for frontend deps.
<!-- AC:END -->
