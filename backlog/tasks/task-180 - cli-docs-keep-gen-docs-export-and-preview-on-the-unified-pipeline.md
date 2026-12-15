---
id: TASK-180
title: 'cli/docs: keep gen docs, export and preview on the unified pipeline'
status: Done
assignee: []
created_date: '2026-12-15T17:43:00Z'
updated_date: '2026-12-15T18:41:00Z'
labels:
  - cli
  - docs
  - site
  - feature
milestone: m-13
dependencies:
  - TASK-178
  - TASK-179
type: feature
ordinal: 180000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Adapt hex gen docs, site/export and site/preview to the unified view/docs profile. The pipeline is a mechanism and is not tied to a repository directory: consumer docs can live anywhere. Preserve existing CLI defaults, flags, staged asset preservation, preview reload, and hook/block parity between served app and static export per TASK-176.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex gen docs preserves its existing CLI defaults and artifact contract while the unified pipeline remains path-agnostic for consumer docs.
- [x] #2 Export and preview use the unified view/docs profile and agree on Markdown/frontmatter/theme/hook/block behavior; preview watches the relevant source files.
- [x] #3 hex make docs scaffold and frontend embed patterns are updated where the source layout changes; no path-specific exceptions are added to the pipeline.
- [x] #4 Tests cover export/preview parity, hooks/blocks in artifact/serve paths, asset preservation, flags/defaults and existing docs/example fixtures.
- [x] #5 go test -race, just docs-site, just example-site, just lint/man-check and CI docs gates pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add shared docs-profile resolution in site/sitecfg (source FS, site.toml config, theme/assets precedence, markdown, hooks, Lua blocks/scripts, site/render options).
2. Route site/export through the shared profile (keep staged swap, asset preservation, CLI defaults/flags).
3. Route site/preview (and site/provider profile mode) through the same profile with watcher coverage for content/site.toml/theme/assets/scripts.
4. Add black-box tests for profile script loading/explicit registries, export/preview parity, hooks/blocks in artifact and serve paths, watcher coverage, and existing fixture/scaffold behavior.
5. Run gofmt, vet, build, race, just docs-site, just example-site, man-check; independent review; update TASK-180 and commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented the unified docs profile in site/sitecfg.ResolveProfile (source/fs.FS, site.toml identity/sections/redirects/markdown/search/asset_prefix, theme/layout/asset precedence, fresh or explicit hook registry, Lua block registry, script loading from Scripts defaulting to the content source FS, goldmark extensions, site/render options). Routed site/export and site/preview through it; gen docs passes through Source/Hooks/Blocks/Scripts while preserving defaults/flags/artifact contract. site/provider gained Profile mode for preview with profile rebuilds on Reload, dynamic snapshot assets, and cloned caller Hooks/Blocks per resolve so scripts re-register into a fresh writable registry while Go hooks survive reloads. Preview watcher now fingerprints content pages/site.toml/scripts, theme templates/assets, and project frontend roots and reloads through the same profile builder. Added hooks.Registry.Clone and lua.Blocks.Clone. No scaffold layout changes were required (source layout unchanged) and no path-specific docs/man/docswiki/distwiki exceptions were added.

Evidence: black-box tests in site/sitecfg/profile_test.go, site/export/profile_test.go, site/preview/profile_test.go, site/hooks/clone_test.go, site/lua/clone_test.go, gen/docs_test.go cover write-time config/identity/markdown/search/scripts, explicit hooks/blocks/scripts, fs.FS source, bad script paths, byte-for-byte served-vs-exported entry/search parity, hooks/blocks in artifact and serve paths, watcher reloads (content/site.toml/script/theme template/tokens/project asset/theme asset), asset preservation/flags/defaults existing tests, and docs/example/scaffold fixtures. Gates: gofmt clean, go build ./..., go vet ./..., go test -race ./... pass; just docs-site, just example-site, just man-check, just lua-check pass. golangci-lint on changed packages reports only the pre-existing site/sitecfg/sitecfg_test.go:379 gocognit finding present at baseline 24daec6; full just lint still has the same 4 pre-existing baseline findings (site/hooks_build_test.go:633, site/build.go:260, site/sitecfg/sitecfg_test.go:379, view/loader.go:163), no new TASK-180 findings. Independent reviewer round 2: 5/5 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added site/sitecfg.Profile/ResolveProfile as the single docs-profile construction path; refactored site/export, site/preview, site/provider Profile mode, and gen docs pass-through; expanded preview watcher roots; added Clone to hooks.Registry and lua.Blocks; added profile/parity/watcher/script fixtures and tests.

Why: ADR-0028 requires gen docs, export, and preview to agree on Markdown/frontmatter/theme/config/hooks/Lua blocks and remain path-agnostic, with preview watching profile sources and reloading through the same builder (closing the old preview config/script gap).

Verification: gofmt clean; go build ./...; go vet ./...; go test -race ./...; just docs-site; just example-site; just man-check; just lua-check. golangci-lint on changed packages is clean apart from one pre-existing baseline finding; full just lint has only the four pre-existing baseline findings, unchanged from 24daec6.

Risks: explicit in-memory Scripts/Source fs.FS outside OS content/theme/assets roots cannot be polled by the preview watcher; default same-source scripts and on-disk roots are covered. No user-facing docs updates (deferred to TASK-181).
<!-- SECTION:FINAL_SUMMARY:END -->
