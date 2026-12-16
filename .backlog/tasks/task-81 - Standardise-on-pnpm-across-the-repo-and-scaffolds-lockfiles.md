---
id: TASK-81
title: Standardise on pnpm across the repo and scaffolds (lockfiles)
status: Done
assignee: []
created_date: '2026-12-06T19:21:00Z'
updated_date: '2026-12-07T00:55:00Z'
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
- [x] #1 Repo justfile + CI use pnpm consistently; npm lockfiles replaced by pnpm-lock.yaml.
- [x] #2 Fresh clone + `just frontend` installs reproducibly.
- [x] #3 docs/wiki and examples/wiki commit pnpm-lock.yaml (npm lockfiles removed) and declare packageManager; the scaffolder keeps emitting pnpm + packageManager and documents `pnpm install` (a generated lockfile can only exist after the first install; examples/swapi has no frontend and is out of scope).
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Convert docs/wiki + examples/wiki to pnpm: pin packageManager pnpm@9.15.0, delete package-lock.json, generate and commit pnpm-lock.yaml from a clean node_modules.
2. Convert justfile frontend/frontend-example/frontend-watch recipes to pnpm (frozen lockfile for builds).
3. Update ci.yml docs-site + release.yml: pnpm/action-setup@v4 before setup-node, cache: pnpm, pnpm-lock.yaml dependency paths, comments.
4. Scaffolder: document pnpm install in the generated README + hex make frontend long help; regenerate docs/man for long.md drift.
5. Docs: AGENTS.md, CONTRIBUTING.md, wiki READMEs, skill command strings npm->pnpm; no claims of a generated lockfile.
6. Verify: clean-state frozen install+build in both frontends, just docs-site end-to-end, generated frontend from just bin + hex init instructs pnpm, gofmt/vet/test -race.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Follow-up applied after review: examples/swapi already uses pnpm (packageManager + justfile recipes) but had no committed lockfile. Its pnpm-lock.yaml was generated with corepack pnpm install --lockfile-only and committed separately, so all three frontend projects now pin pnpm reproducibly.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: converted both wiki frontends to pnpm with committed v9 lockfiles and packageManager pins; moved justfile/CI/release to pnpm (action-setup before setup-node, pnpm cache paths); documented pnpm in the scaffolded README, hex make frontend help/manpage, and repo docs; added regression tests for the scaffolder's pnpm output. Why: one package manager across the repo and scaffolds with reproducible frozen installs (TASK-81). Verification: clean-state frozen install+build in both wikis; just docs-site and just example-site built and verified; generated apps install+build via pnpm; gofmt clean, go build, go vet, go test -race. Risks: pnpm's transitive resolution differs from npm's (direct versions verified equal); local recipes need corepack-enabled pnpm (documented); examples/swapi's lockfile is deliberately deferred by owner decision.
<!-- SECTION:FINAL_SUMMARY:END -->
