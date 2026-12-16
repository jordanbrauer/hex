---
id: TASK-161
title: 'docs: collocate docs source and build dist/wiki/assets'
status: Done
assignee: []
created_date: '2026-12-11T20:02:00Z'
updated_date: '2026-12-11T21:13:00Z'
labels:
  - docs
  - frontend
milestone: m-11
dependencies:
  - TASK-162
type: feature
ordinal: 161000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Move the docs project to the agreed collocated shape: docs/wiki/{content,theme,resources,package.json} next to docs/man. The docs frontend builds directly into dist/wiki/assets; docs/wiki/public disappears. Keep the final docs artifact at dist/wiki and update CI/release paths.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 docs/wiki contains content, theme, resources and frontend config; docs/wiki/public is gone.
- [x] #2 The docs frontend emits dist/wiki/assets and the docs site builds to dist/wiki without a separate frontend intermediate directory.
- [x] #3 Site CI, release packaging, site.toml and just recipes use the new paths.
- [x] #4 docs/wiki and examples/wiki follow the same layout where applicable.
- [x] #5 docs-site/example-site builds, artifact assertions, gofmt/vet/race tests and docs checks are green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Point the docs and example Vite builds at ../../dist/wiki[/-example]/assets and declare the same paths in each site.toml; drop the public/ ignore entries and stale local output (AC #1, #2, #4).
2. Update justfile recipes/comments, the CI docs-site job comment, release packaging notes and every README/guide that states the old public/ intermediate layout (AC #3, #4).
3. Delete docs/wiki/public and examples/wiki/public, rebuild from a clean dist/ with just docs-site and just example-site to prove Vite writes dist/wiki/assets and hex site build preserves it (AC #2, #5).
4. Run gofmt, go build, go vet, go test -race ./... and the generated-man check (AC #5).
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implementation:
- docs/wiki and examples/wiki are now source-only projects: content/, theme/, resources/, package.json, pnpm-lock.yaml, vite.config.js. The Vite builds write straight into the artifacts at ../../dist/wiki/assets and ../../dist/wiki-example/assets (outside the project root, so emptyOutDir: true is explicit). docs/wiki/public and examples/wiki/public are gone; .gitignore drops both entries and keeps the /dist/ tree.
- Both site.toml files declare the matching artifact path relative to the content directory: assets = "../../../dist/wiki/assets" and "../../../dist/wiki-example/assets". ResolveLayout treats that as the project frontend, TASK-162's checkFrontendLocation allows it (it is exactly <out>/assets), and the staged swap preserves it while replacing pages.
- just recipes/comments (frontend, frontend-example, frontend-watch, docs-site, example-site), the CI docs-site job comment and both READMEs describe the new flow; the build-and-style guide, the example welcome page and stale "shape docs/wiki uses" test comments were corrected. Release packaging already tars dist/wiki, which is the new path, so it needed no change.
- Verified the path arithmetic by hand and at runtime: docs/wiki/content/../../../dist/wiki/assets and docs/wiki/../../dist/wiki/assets both resolve to <repo>/dist/wiki/assets. A clean checkout (no dist/) still builds because ResolveLayout's firstDir treats the missing declared assets dir as "no frontend".

Evidence: gofmt -l . clean; go build ./...; go vet ./...; go test -race ./... (102 packages ok, 0 failures); just lint (fmt-check + lua-check + man-check + golangci-lint v2.15.0, 0 issues); just docs-site and just example-site both green after rm -rf dist, with dist/wiki/assets containing css/app.css, js/app.js plus the theme assets (chroma.css, favicons, manifest), and no docs/wiki/public or examples/wiki/public anywhere.

Risks/observations (non-blocking): a frontend build empties <artifact>/assets, so a site build must follow to restore theme files (documented in both READMEs); preserved assets are not pruned (TASK-162 behavior); .goreleaser.yaml dist: ./dist already overlapped dist/web from TASK-160 and now also overlays dist/wiki, so a local goreleaser --clean wipes the docs artifact (release runs docs-site in a separate job on a fresh checkout).

Out of scope (deliberate): gen docs (TASK-163), site CLI retirement (TASK-164), site provider asset union (TASK-165), gen docs scaffold (TASK-166).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: docs/wiki and examples/wiki now keep only source (content, theme, resources, package.json, pnpm-lock.yaml, vite.config.js); their Vite builds write straight into <repo>/dist/wiki/assets and <repo>/dist/wiki-example/assets, and each content/site.toml declares that artifact path. docs/wiki/public disappears, .gitignore drops the public entries, and the just recipes, CI docs-site comment, READMEs, docs guide and example page describe one artifact with no frontend intermediate.

Why: the agreed layout puts docs source next to docs/man and the built frontend inside the release artifact, so `hex site build --out dist/wiki` (TASK-162) preserves the frontend rather than needing a separate public/ copy step.

Verification: gofmt clean, go build, go vet, go test -race ./... (102 packages, 0 failures), just lint (0 issues), just docs-site and just example-site from a clean dist/ with artifact assertions, plus path resolution checks for both site.toml/vite pairs and a clean-checkout build (missing declared assets dir is treated as no frontend). Subagent review: 5/5 ACs pass, 0 blocking findings.

Risks: a frontend rebuild empties the artifact's assets dir until the next site build restores theme files (documented); preserved assets are not pruned (TASK-162); goreleaser's dist workspace overlaps dist/wiki for local --clean runs.
<!-- SECTION:FINAL_SUMMARY:END -->
