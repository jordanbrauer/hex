---
id: TASK-164
title: 'cmd/hex: add gen docs serve/watch and retire the site CLI'
status: Done
assignee: []
created_date: '2026-12-11T20:02:00Z'
updated_date: '2026-12-11T22:14:00Z'
labels:
  - cli
  - docs
  - frontend
milestone: m-11
dependencies:
  - TASK-163
  - TASK-165
type: feature
ordinal: 164000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add gen docs --serve and --serve --watch for development parity, reusing the site library/provider. Retire the generic hex site serve and hex site build commands, then update manpages, CI, just recipes, docs and examples to use gen docs.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 gen docs --serve and --serve --watch serve and rebuild the docs site with the same behavior as the retired hex site commands.
- [x] #2 hex site serve and hex site build are removed from the CLI; no alias is added; hex/site remains a library/provider.
- [x] #3 Manpages, commands tests, just recipes, CI, docs and examples use gen docs.
- [x] #4 Docs-site and example-site artifact checks still pass.
- [x] #5 gofmt, vet, build, race tests and lint/man-check are green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Move the site serve kernel + watcher out of cmd/hex into a reusable hex/site/preview package.
2. Add --dir/--serve/--watch/--addr/--dev/--mcp to gen docs, dispatching to preview.Serve or export.Export; validate serve-only flags.
3. Retire cmd/hex/app/command/site and unwire the site group in root.go; update command tests and add gen docs serve/watch tests.
4. Update justfile, CI/release comments, manpages, hex.7/CLI wiki pages, README/AGENTS/CONTEXT, examples/wiki, and site package doc comments; record the migration.
5. Verify gofmt, vet, build, race, docs-site, example-site, gen docs --serve smoke, man-check/lint, help/manpage cleanliness; independent review; one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built gen docs preview mode on a reusable site/preview package and removed the hex site CLI group.

Key decisions:
- Moved the retired site serve kernel, memfs config source and content watcher from cmd/hex/app/command/site/serve into hex/site/preview (preview.Options + preview.Serve). gen docs --serve dispatches to it; the site/provider snapshot swap still makes reloads atomic. Error prefix is now site preview:/gen docs:.
- gen docs gained --dir (replaces the retired positional [dir] and gives docs-only projects/examples a source override), --serve, --watch, --addr, --dev and --mcp, plus --title/--theme/--assets flags over DocsOptions. --watch/--addr/--dev/--mcp require --serve; --dev turns watching on unless --watch=false; --out is documented as ignored with --serve, which writes no artifact. The artifact default (docs/wiki/content -> dist/wiki) and gen.Options.Docs seam are unchanged.
- Deleted cmd/hex/app/command/site entirely and unwired it from root.go with no alias. hex/site remains the library/provider behind the preview and export.
- Documented the breaking removal: renamed the wiki CLI page to hex publish with a retired->replacement table, added a DOCUMENTATION section to hex(7), updated the gen/CLI/engine/content/hooks/render/mcp/releasing/guides pages, README/AGENTS/CONTEXT, site doc comments, justfile (docs-site, example-site, docs-serve), CI comments, examples/wiki, and the ship-backlog-task evidence examples.
- Tests: preview_test.go now owns the kernel/watch/MCP/layout suites (black-box, shared export fixtures); gen/docs_test.go adds --serve, --serve --watch, --dev-implies-watch, --dev --watch=false, requires---serve, --dir and flag-default coverage. The broken-edit test now polls the failure log (waitForLog) instead of sleeping 3s; no new fixed sleeps.

Evidence:
- ./hex site -> unknown command (exit 1); ./hex --help has no site; ./hex gen docs --help lists the preview flags.
- ./hex gen docs --serve --verbose --addr 127.0.0.1:18099 -> / and /reference/app 200, startup line names dir/title/sections/theme/assets, shutdown signalled on SIGTERM; default level is silent (documented).
- gofmt clean, go build, go vet (incl. -tags=integration), go test -race ./... (128 packages), golangci-lint 0 issues, just fmt-check, just lua-check.
- Manpage parity: gen man to /tmp then diff against docs/man/hex.{1,3}.md clean; hex.1 has no site sections. Note just man-check compares against HEAD, so it only passes after this commit.
- just docs-site and just example-site both built and verified the full artifact set.
- Review: round 1 5/5 ACs pass + one blocking docs finding (log-level claim) and non-blocking notes; round 2 5/5 ACs pass + one residual hex(7) --dev caching claim. All fixed; round-2 non-blocking notes (export-only markdown overrides, site/preview in engine references) were also addressed.

Follow-ups (not done here): decision-13 is still an accepted record naming hex site serve|build and would need a superseding decision; sitecfg.SiteConfig/LoadAssets still accept an inert dev parameter.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added live docs preview to the app-facing gen docs command and retired the generic hex site CLI group.

Changed: the site serve kernel and watcher moved into hex/site/preview; gen docs gained --serve/--watch/--addr/--dev/--mcp plus --dir/--title/--theme/--assets flags, with --dev defaulting watch on and serve-only flags rejected without --serve. cmd/hex/app/command/site is deleted and unwired; hex/site remains the library/provider and gen docs the single docs command. Manpages, handwritten hex(7), wiki pages (including a hex publish migration table), README/AGENTS/CONTEXT, justfile, CI comments, examples/wiki and the ship-backlog skill now use gen docs.

Why: doc-10 settled gen docs as the app-facing docs command with --serve/--watch parity and the removal of hex site serve|build (breaking, recorded in the wiki and hex.7).

Verification: gofmt, go build, go vet (+integration tag), go test -race ./... all green; golangci-lint 0 issues; just fmt-check/lua-check; generated manpages match docs/man; just docs-site and just example-site build and verify their artifacts; ./hex gen docs --serve serves / and /reference/app with --verbose startup/shutdown logging.

Risks: the preview boots site/provider and therefore follows provider config defaults, while the static export also applies the content tree's [markdown]/[search] overrides (now documented); decision-13 still records the old accepted command group and needs a superseding decision during grooming.
<!-- SECTION:FINAL_SUMMARY:END -->
