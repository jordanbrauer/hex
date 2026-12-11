---
id: TASK-162
title: 'site build: preserve dist/wiki assets with temp-and-swap'
status: Done
assignee: []
created_date: '2026-12-11T20:02:00Z'
updated_date: '2026-12-11T21:06:00Z'
labels:
  - site
  - frontend
milestone: m-11
dependencies: []
type: feature
ordinal: 162000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
hex site build currently wipes its output directory, which would destroy a docs frontend output already written to dist/wiki/assets. Change the exporter to build into a temporary tree, preserve/copy assets as needed, and atomically replace dist/wiki without leaving stale pages.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 site build preserves dist/wiki/assets and removes stale HTML/JSON from previous runs.
- [x] #2 A failed build leaves the previous output tree intact; temporary output is cleaned up.
- [x] #3 Tests cover first build, rebuild with stale pages, preserved assets and build failure.
- [x] #4 No separate docs frontend output directory is required.
- [x] #5 gofmt, vet, build, race tests, docs-site and example-site are green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Replace the wipe/render-in-place flow in site build Export with a same-parent staging tree, a preserve step for <out>/assets, and a backup-swap that restores the prior tree on rename failure; clean the staging tree on every failure path (AC #1, #2).
2. Keep the theme-then-project-frontend asset copy order and document precedence: preserved assets are the base layer, theme assets refresh their own files, the configured project frontend (--assets/site.toml) wins (AC #1).
3. Update the flag help, long.md, regenerated docs/man/hex.1.md, the site-publish/build-and-style docs pages and the justfile comment to describe replace-and-preserve instead of wipe (AC #4, #5).
4. Add black-box tests in build_test.go: first build, rebuild with stale pages + preserved assets, configured assets precedence, failure leaving the prior tree intact with no staging dirs left (AC #3).
5. Verify gofmt, go vet, go build, go test -race ./..., go run ./cmd/hex gen man + man-check, just docs-site and just example-site (AC #5).
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implementation:
- Export renders into a hidden staging tree beside --out (stageOutputDir, chmod 0755 so the published root is traversable), carries an existing <out>/assets over (preserveOutputAssets), then swaps the tree in with a backup rename that restores the previous output if the install rename fails (swapOutputDir). The staging tree is removed on every failure path.
- Asset layers copy base-first: preserved <out>/assets, then this run's theme assets (which refresh files the theme owns), then the configured project frontend from --assets/site.toml, which wins. Documented in writeAssets, long.md, the manpage and the site docs.
- checkFrontendLocation refuses a project frontend inside --out but outside <out>/assets (the swap would delete the source); <out>/assets itself stays allowed (the post-TASK-161 docs layout). Missing frontend/theme inputs are reported by path, not a bare `stat .`.
- Docs/help updated from "wiped" to replace-and-preserve: --out flag help, Options.Out, long.md, regenerated docs/man/hex.1.md, docs/wiki/content/reference/cli/site-publish.md, docs/wiki/content/guides/build-and-style-a-docs-site.md, justfile docs-site comment.

Tests (black-box, package build_test): first build + root mode, rebuild with stale pages/payloads + preserved frontend assets, page deleted from content drops its slug, asset-layer precedence (project > theme > preserved, theme refreshes a stale preserved copy, preserved-only files survive), failure before staging and after pages rendered leaves the prior tree byte-identical with no staging/backup dirs, guard refusal and both allowed layouts (sibling frontend, <out>/assets). Verified the preserve/failure tests fail against the old wipe-based implementation.

Evidence: gofmt -l . clean; go build ./...; go vet ./...; go test -race ./... (102 packages ok, 0 failures); go run ./cmd/hex gen man deterministic (re-run is byte-identical; just man-check only trips on the uncommitted docs/man diff); golangci-lint run ./cmd/hex/app/command/site/... = 0 issues; just docs-site and just example-site both build and assert green, dist/wiki root now drwxr-xr-x; runtime check planted dist/wiki/assets/js marker survived a rebuild, planted stale page/JSON vanished, failed --assets rebuild left index.html byte-identical with no staging dir left.

Out of scope (deliberate): TASK-161 docs collocation, TASK-163 gen docs, TASK-165 site provider asset union.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: cmd/hex/app/command/site/build now stages pages/JSON beside --out, preserves <out>/assets, and swaps the tree in via a backup rename; assets copy base-first (preserved, theme, project frontend) with the project frontend winning; a project frontend inside --out but outside its assets/ tree is refused. Flag help, long.md, docs/man/hex.1.md, the site docs pages and the justfile comment now describe replace-and-preserve instead of a wipe.

Why: the docs frontend builds straight into dist/wiki/assets (TASK-161), so wiping --out would destroy it; stale pages must still disappear and a failed build must not damage the previous artifact.

Verification: gofmt, go build, go vet, go test -race ./... (102 packages), deterministic gen man, golangci-lint (0 issues on the site packages), just docs-site, just example-site, plus runtime rebuild/failure checks. Subagent review round 2: 5/5 ACs pass, 0 blocking findings (round 1 found the staging dir mode 0700 issue, fixed with chmod 0755 and a test).

Risks: preserved assets are not pruned (documented); the swap has a brief out-absent window (documented in swapOutputDir); a symlinked frontend resolving inside --out is not caught (lexical path guard).
<!-- SECTION:FINAL_SUMMARY:END -->
