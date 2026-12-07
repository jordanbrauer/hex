---
id: TASK-80
title: 'Dependabot: pnpm/npm entries for the frontend projects'
status: To Do
assignee: []
created_date: '2026-12-06T19:21:00Z'
updated_date: '2026-12-07T15:01:00Z'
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
- [ ] #1 dependabot.yml has one npm-ecosystem entry per frontend project directory (docs/wiki, examples/wiki, examples/swapi), weekly, with the existing repo conventions (open-pull-requests-limit, minor/patch grouping where it matches the gomod entry).
- [ ] #2 Entries point at pnpm lockfiles (directory-based detection), use the npm ecosystem as GitHub requires for pnpm, and do not reference npm-only artifacts (package-lock.json) that no longer exist.
- [ ] #3 Config is valid YAML in Dependabot v2 shape; docs (AGENTS/CONTRIBUTING or the file comments) note that frontend deps are covered. State explicitly that PR generation is only verifiable on GitHub after merge.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Written at pickup (2026-12-07). All three frontends now commit pnpm-lock.yaml (TASK-81), which Dependabot handles under the npm ecosystem. AC "produces PRs" cannot be exercised locally — verify config shape and say so; GitHub only runs Dependabot on the default branch schedule.
<!-- SECTION:NOTES:END -->
