---
id: TASK-81
title: Standardise on pnpm across the repo and scaffolds (lockfiles)
status: To Do
assignee: []
created_date: '2026-12-06T19:21:00Z'
updated_date: '2026-12-07T00:47:00Z'
labels:
  - ci
  - tooling
  - frontend
milestone: m-3
dependencies: []
ordinal: 81000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Groom finding F26. The scaffolder emits `packageManager: pnpm@9.15.0` and pnpm scripts, but the repo's justfile/CI use npm, and neither the scaffold nor examples/swapi commits a lockfile (docs/wiki and examples/wiki do commit npm lockfiles). Owner call: pnpm is the standard. Convert repo recipes/CI and docs/wiki + examples/wiki to pnpm, emit/commit pnpm-lock.yaml in the scaffold and examples, and make `just frontend`/CI install reproducibly.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Repo justfile + CI use pnpm consistently; npm lockfiles replaced by pnpm-lock.yaml.
- [ ] #2 Fresh clone + `just frontend` installs reproducibly.
- [ ] #3 docs/wiki and examples/wiki commit pnpm-lock.yaml (npm lockfiles removed) and declare packageManager; the scaffolder keeps emitting pnpm + packageManager and documents `pnpm install` (a generated lockfile can only exist after the first install; examples/swapi has no frontend and is out of scope).
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
AC corrected 2026-12-06: original #2 demanded a lockfile in the generated project and examples/swapi, but a generator cannot precompute a lockfile for every frontend flavour, and swapi is a Go-only example. pnpm is not installed globally on this machine; Node 22 corepack (0.36.0) is available, so use `corepack pnpm` locally and pnpm/action-setup in CI.
<!-- SECTION:NOTES:END -->
