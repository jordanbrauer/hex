---
id: TASK-160
title: 'scaffolder: collocate web frontend and build dist/web'
status: Done
assignee: []
created_date: '2026-12-11T20:02:00Z'
updated_date: '2026-12-11T20:56:00Z'
labels:
  - scaffolder
  - frontend
milestone: m-11
dependencies:
  - TASK-159
type: feature
ordinal: 160000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The generated app should own one web source tree: web/views, web/resources and web/public, with package.json and Vite config beside them. Frontend source builds to dist/web; public/ is never generated output; templates use /assets via asset().
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Generated apps contain web/{views,resources,public,package.json,vite.config.js} and no root resources/public output tree.
- [x] #2 build-fe emits dist/web; dist/ is generated and ignored; web/public is hand-authored and served at / by web.Static.
- [x] #3 Generated provider wiring uses the configured disk source and asset() rather than PublicDir or hardcoded /css,/js,/vendor URLs.
- [x] #4 A fresh scaffold builds, boots and renders its home page with frontend assets; generator tests cover the tree.
- [x] #5 Examples, guides and scaffold fixtures are updated; gofmt, vet, build, race and generator tests are green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Collocate the frontend template set under web/ (package.json, biome, vitest, vite, tsconfig, resources/, views/, public/), build to dist/web with stable asset paths, and generate config/disk.toml + app/provider/disk.go so the built tree is a configured hex/disk disk.
2. Wire the generated web provider to mount the disk as the "assets" set (AssetsFrom) and serve hand-authored web/public at / via web.Static; resolve the disk provider before the web provider in init and make frontend boot wiring.
3. Point the generated views at asset() (/assets/...) instead of /css,/js,/vendor; update justfile, gitignore, air, README/AGENTS templates.
4. Migrate examples/swapi to the same layout and add generator/init tests for the tree, build output, and wiring (including idempotence).
5. Update docs/wiki CLI reference + guides and regenerate manpages; verify gofmt, vet, build, race, examples, a fresh scaffold build/boot/frontend build, then independent review and one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented the collocated web tree and dist/web output. Templates (cmd/hex/infrastructure/embedfs/templates/init/frontend) now target web/{package.json,biome.json,vitest.config.js,resources/**,views/**,public/.gitkeep} plus web/{tsconfig.json,vite.config.js,resources/js/app.ts} for --ts; nothing lands in a root resources/ or public/ tree. Vite runs from web/ with outDir ../dist/web + emptyOutDir + publicDir:false, so web/public stays hand-authored; the no-build js flavour builds with the Tailwind CLI plus cpy copies of resources/js/app.js and the vendored htmx/alpine into dist/web/{css,js,vendor} and empties dist/web first. .gitignore always carries /dist/ (frontend build + goreleaser share it) and never ignores web/; air watches web/views and skips dist/node_modules; clean removes dist/.

Wiring: config/disk.toml configures an app-owned local disk (disk.web, root dist/web) and app/provider/disk.go binds it; app/provider/frontend.go holds the two hooks (assetsFromDisk -> container.Make[disk.Disk](app,"disk.web") + asset.New, publicFiles -> web.Static over os.DirFS("web/public") at /). The web provider gains AssetsFrom/Configure above a new // hex:web-provider marker, and boot.go registers provider.Disk() before provider.Web() because the web provider resolves the disk during its own Register. Layouts reference asset("css/app.css"), asset("js/app.js") and asset("vendor/*") — no PublicDir and no hardcoded /css,/js,/vendor URLs remain. Disk config is app-owned rather than layered on hex/disk's framework defaults, so a frontend app does not boot with an unused storage/ disk; the cost is that the disk namespace has no framework CUE schema and an existing config/disk.toml is kept (add [disks.web] yourself).

Generator domain: added Service.WireBefore (inserts above a bare code-line anchor for order-sensitive wiring, sharing WireMarker's implementation/error shape; // hex:providers sits at the end of the list so no marker can express the disk-before-web order) and made WireMarker gofmt .go targets after insertion (best effort) so wired struct fields do not leave a scaffold's fmt-check dirty. insertAboveLine now de-dupes whitespace-insensitively so gofmt re-alignment cannot duplicate an inserted field. init renders the same tree and calls shared makefrontend.Wire/AppendGitignore, so a scaffold and a later adoption cannot drift.

hex make frontend: same file set + wiring into an existing app, preflighted before any write (needs app/provider/web.go and both markers; a pre-existing config/disk.toml is kept). Re-running with --force leaves app/boot.go and app/provider/web.go byte-identical.

examples/swapi migrated to web/{package.json,pnpm-lock.yaml,biome,tsconfig,vite,vitest,resources/,public/} with dist/web build, config/disk.toml, provider.Disk() before Web(), and the frontend hooks. Docs: docs/wiki guides/reference (build-your-first-web-app, build-and-style-a-docs-site, cli/init, cli/make), regenerated docs/man/hex.1.md, hand-authored docs/man/hex.7.md (web/ layout + marker), AGENTS.md, CONTEXT.md, add-generator SKILL/markers.md, scaffold README/AGENTS/justfile/gitignore/air templates, make/frontend long.md.

Evidence: fresh --web --frontend ts and js scaffolds are gofmt-clean, go build/vet clean, boot on :8097/:8099 and serve / (200, asset() URLs), /assets/css/app.css, /assets/js/app.js and /assets/vendor/htmx.min.js (all 200) after just install-fe && just build-fe; an unbuilt dist/web degrades to 404s without crashing; make frontend --ts on a --web scaffold builds and boots and is idempotent across --force runs; swapi's vite build writes dist/web/{css,js}; gofmt -l empty, go build, go vet, go test -race ./... (102 ok, 0 FAIL), just examples, just docs-site, GOTOOLCHAIN=go1.26.11 just lint (0 issues) and gen man idempotent.

Known limits (documented, not scope creep): --frontend js has no vite.config.js (documented no-build flavour, unchanged from before); hex make frontend brings no justfile recipes (run pnpm --dir web ... or copy them); an app scaffolded before this change lacks // hex:web-provider and is refused with an upgrade hint; web/public is served via os.DirFS, so it stays working-directory relative (publicFiles is deliberately the web.Static path per doc-10 4.1); the disk provider creates dist/web on boot, so tests leave an empty ignored dist/web.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: the frontend scaffold is one collocated web/ tree (package.json, biome, vitest, tsconfig/vite for --ts, resources/, views/, public/) that builds to dist/web and is served under /assets from a configured hex/disk disk, with web/public hand-authored and served at / via web.Static. Generated templates use asset() instead of /css,/js,/vendor URLs; init and make frontend share the file set and the wiring (provider.Disk() before provider.Web(), AssetsFrom/Configure above // hex:web-provider, provider.View() above // hex:providers). Why: doc-10 settling puts built output under dist/ and the source under web/, with one built-asset contract. Verification: gofmt clean, go build, go vet, go test -race ./... (102 ok), just examples, just docs-site, GOTOOLCHAIN=go1.26.11 just lint 0 issues, gen man idempotent; fresh ts/js scaffolds build, boot and serve home + /assets files (curl 200s), make frontend is idempotent, swapi builds to dist/web. Risks: new // hex:web-provider marker (older scaffolds must add it before adopting the frontend); generator gained WireBefore + gofmt-on-wire; config/disk.toml is app-owned so framework disk defaults/schema are not layered; dist/web is created on boot by the disk provider. Review: two independent subagent rounds, final verdict 5/5 ACs PASS with 0 blocking findings.
<!-- SECTION:FINAL_SUMMARY:END -->
