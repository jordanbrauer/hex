---
id: TASK-78
title: >-
  site serve/build: resolve theme and assets from siblings and site.toml
  (zero-flag preview)
status: Done
assignee: []
created_date: '2026-12-06T15:44:00Z'
updated_date: '2026-12-06T23:26:00Z'
labels:
  - feature
  - cli
  - site
milestone: m-3
dependencies: []
ordinal: 78000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Serving a site currently needs three explicit inputs and a Node build to look right: `hex site serve docs/wiki/content --theme docs/wiki/theme --assets docs/wiki/public --dev`. Without --theme it errors (theme is a sibling of content/), and without --assets the page renders 200 but /assets/css/app.css 404s (the stylesheet is the built frontend). Make the zero-flag path work.

1) Sibling fallbacks in `sitecfg`/serve: --theme unset → try <content>/theme, then <content>/../theme; --assets unset → try <content>/../public (and maybe <content>/public). Same resolution for `hex site build`. Explicit flags always win; if nothing resolves, the current clear error stays.
2) `site.toml` config keys so a project declares its own layout: e.g. `theme = "../theme"` and `assets = "../public"` (paths relative to the content dir), read by both serve and build; CLI flags override config; sibling fallbacks are the last resort. Update the embedded site.toml/cue defaults (commented examples), provider config struct, and sitecfg.SiteFile.
3) Behaviour notes: --watch must also watch the resolved assets/theme? No — theme/assets are still restart-only (already documented); only content rebuilds. Keep that boundary explicit in long.md.
4) Docs: docs/wiki/content/site.toml gains theme/assets keys (dogfood), its README and the root README/justfile recipes simplify (just docs can drop the flags), examples/wiki too.
5) Tests (black-box): resolution precedence tests (flag > config > sibling fallback), serve integration proving css 200 with zero flags for a temp project laid out like docs/wiki, build equivalent, and an error case when nothing resolves. Manpage regen if flags/help text changes.

Scope: wiki-feature CLI/provider surface only (no hex/web changes, no engine rendering changes). Names post-TASK-77 (hex/site, hex site serve|build). golangci-lint absent locally — lint deferred to CI.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 --theme resolves flag > site.toml `theme` > <content>/theme > <content>/../theme; explicit flags always win.
- [x] #2 --assets resolves flag > site.toml `assets` > <content>/../public (then <content>/public).
- [x] #3 serve and build share the resolution; nothing resolving keeps the current clear error.
- [x] #4 docs/wiki and examples/wiki declare theme/assets in their site.toml; just docs/docs-site no longer pass them.
- [x] #5 Black-box tests: precedence matrix, zero-flag serve (stylesheet 200), zero-flag build, unresolved error; manpages regenerated if flags/help change.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add site.toml `theme`/`assets` keys to sitecfg.SiteFile plus one shared ResolveLayout (flag > config > sibling fallback) and thread it through LoadTheme/LoadAssets.
2. Point both `hex site serve` and `hex site build` at ResolveLayout (no duplicated resolution); update flag help text.
3. Update long.md for both commands: precedence + theme/assets remain restart-only under --watch.
4. Dogfood: docs/wiki/content/site.toml + examples/wiki/content/site.toml declare theme/assets; drop --theme/--assets from justfile docs/docs-site and the READMEs; update site/provider/config/site.{toml,cue} commented defaults.
5. Tests (black-box): sitecfg precedence matrix (flag/config/sibling for theme and assets), serve zero-flag stylesheet 200 for a docs/wiki-shaped temp project, serve/build config-declared layout, zero-flag build, unresolved-theme error.
6. Verify: gofmt, go vet, go test -race, manpage regen, real zero-flag build+serve of docs/wiki; then review.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built: sitecfg.Layout + ResolveLayout(contentDir, siteFile, themeFlag, assetsFlag) is the single resolution path both `hex site serve` and `hex site build` call. Precedence = explicit flag (returned verbatim, validated by LoadTheme/LoadAssets) > content site.toml key (relative to the content dir, absolute honoured) > sibling layout (<content>/theme then <content>/../theme; <content>/../public then <content>/public). Config/sibling candidates only win by existing dir, so a gitignored, unbuilt frontend is skipped instead of failing; assets stay optional ("" = theme assets only), and when no theme resolves the layout names <content>/theme so the error stays conventional. SiteFile gained theme/assets; flag help, long.md (precedence + restart-only boundary) and manpages were updated; docs/wiki and examples/wiki site.toml declare theme/assets, and `just docs`/`docs-site`, both READMEs, the example content pages and the vite comments dropped the flags.

Decision (deviation from ticket item 2): theme/assets were NOT added to the app `site` config namespace (site/provider/config/site.{toml,cue}, site/provider/provider.go). That namespace already uses `theme` as a table — sitecfg.SiteConfig generates `[theme] dev`, and a scalar `theme?: string` in site.cue fails every serve with `config: site: schema validation failed (site.cue) - theme: conflicting values string and {dev:false}` (reproduced). The layout keys belong to the content site.toml, which only the CLI reads; site/provider/config/site.toml now carries a comment saying so and that the provider is handed the loaded theme/assets.

Tests (black-box, exported API): sitecfg precedence matrix (flag/config/sibling for theme and assets, content-vs-parent sibling, absolute config paths, declared-but-missing theme/assets fall-through, optional assets, LoadAssets not-a-directory), serve zero-flag sibling layout (/assets/css/app.css 200 + theme chroma.css 200 for a docs/wiki-shaped project), serve zero-flag site.toml layout (non-standard dirs), serve unresolved-theme error, build zero-flag sibling layout, build site.toml layout, build unresolved-theme error. The docs/wiki and examples/wiki build tests now pass no --theme, so they dogfood the declared keys.

Evidence: gofmt -s -l . clean; go vet ./... clean; go test -race ./... green; `go run ./cmd/hex gen-man` stable (docs/man/hex.1.md updated, hex.3.md untouched). Real flow: `just bin` then `./hex site build docs/wiki/content --out /tmp/zeroflag` -> /tmp/zeroflag/assets/css/app.css (tailwind bundle) with /assets/css/app.css referenced from index.html; `./hex site serve docs/wiki/content --addr 127.0.0.1:18099` -> /assets/css/app.css 200 (18817 bytes), / 200, /assets/chroma.css 200; `./hex site build examples/wiki/content --out /tmp/zeroflag-example` -> assets/css/app.css; a temp content tree with no theme -> `error: site build: site: theme "/tmp/notheme/content/theme" (pass --theme, set theme in site.toml, or add a theme/ dir next to your content): ...`, exit 1. golangci-lint cannot typecheck on this machine, so lint is deferred to CI.

Review: independent subagent round 1 = 5/5 ACs PASS, 0 blocking findings; round 2 on the post-review polish (restart wording, LoadAssets IsDir guard + test, provider config comment, manpage regen) = committable, 0 blocking findings.

Left out: .github/workflows/release.yml's commented-out docs-site block still shows --theme/--assets (TASK-79 owns that job); a theme directory inside content/ is still discovered as a content section (pre-existing behaviour, unchanged and not claimed otherwise).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added sitecfg.Layout/ResolveLayout as the one theme+assets resolution both `hex site serve` and `hex site build` use (flag > content site.toml key relative to the content dir > conventional siblings), with SiteFile theme/assets keys, an optional-assets rule so an unbuilt frontend is skipped instead of failing, and the conventional clear error when no theme resolves. Both docs sites declare their layout, so `just docs`/`docs-site` and the READMEs drop --theme/--assets. Verified by black-box precedence/serve/build tests, the real zero-flag build+serve of docs/wiki, gofmt/vet/test -race, and regenerated manpages.

Risk: theme/assets were deliberately not added to the app `site` config namespace, because `theme` is already a settings table there (a scalar theme key collides with the generated `[theme] dev` in site.cue); the split is documented in site/provider/config/site.toml instead. golangci-lint was unavailable locally, so lint is deferred to CI.
<!-- SECTION:FINAL_SUMMARY:END -->
