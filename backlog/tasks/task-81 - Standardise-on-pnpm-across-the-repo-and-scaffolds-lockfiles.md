---
id: TASK-81
title: Standardise on pnpm across the repo and scaffolds (lockfiles)
status: To Do
assignee: []
created_date: '2026-12-06T19:21:00Z'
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
- [ ] #2 The generated project and examples/swapi track a lockfile.
- [ ] #3 Fresh clone + `just frontend` installs reproducibly.
<!-- AC:END -->
