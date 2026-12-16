---
id: TASK-75
title: 'docs/wiki: favicons and web manifest'
status: Done
assignee: []
created_date: '2026-12-05T19:19:00Z'
updated_date: '2026-12-05T19:57:00Z'
labels:
  - docs
  - wiki
milestone: m-5
dependencies: []
ordinal: 75000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
SITE-LEVEL ONLY (static files): favicon.ico/svg + 32/192/512 PNGs, apple-touch-icon, manifest.webmanifest for docs/wiki — hex-made hexagon mark, no borrowed artwork. Referenced from the theme header, served as theme assets.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 docs/wiki/theme/assets ships a self-drawn hexagon mark as favicon.ico (16/32/48), favicon.svg, favicon-32x32.png, favicon-192x192.png, favicon-512x512.png, apple-touch-icon.png (180×180, opaque), and manifest.webmanifest — no borrowed artwork, no new dependency.
- [x] #2 docs/wiki/theme/templates/partials/header.html links the set with rel=icon (ico + svg + 32px png), apple-touch-icon, and manifest through the asset helper, so they resolve under /assets/ in both build and serve.
- [x] #3 manifest.webmanifest is valid JSON declaring name/short_name/start_url/display/theme_color/background_color and 192/512/svg icon entries that all exist on disk.
- [x] #4 hex wiki build docs/wiki/content --theme docs/wiki/theme --assets docs/wiki/public copies every icon + the manifest into <out>/assets/, the built HTML links them, and a Go test asserts the links and referenced files so drift fails CI.
- [x] #5 No Go engine/renderer change, no new dependency, no committed generator; gofmt/go build/go vet/go test -race stay green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add docs/wiki/theme/assets/favicon.svg by hand: a pointy-top hexagon-nut mark (outer accent polygon with a same-centre knock-out), 512 viewBox, currentColor-free solid #3056d3.
2. Rasterise that exact geometry from a throwaway /tmp Go program (stdlib image/png + hand-rolled ICO container, 4x supersampled polygon fill) into favicon-32x32.png, favicon-192x192.png, favicon-512x512.png, favicon.ico (16/32/48), and an opaque apple-touch-icon.png (180, accent field, white mark). No generator committed.
3. Author manifest.webmanifest (name/short_name/start_url/display/theme_color/background_color/icons for 192, 512, svg).
4. Wire the header partial: rel=icon ico/svg/32png, apple-touch-icon, manifest, all through {{asset ...}}.
5. TestExport_docsSiteShipsFaviconSet in cmd/hex/app/command/wiki/build/build_test.go: build docs/wiki, assert the five head links, every referenced /assets/ file exists, manifest parses and its icon sizes match the PNG headers.
6. Verify: hex wiki build of docs/wiki (npm ci + npm run build first) into /tmp, inspect HTML + assets, od magic bytes; gofmt, go build, go vet, go test -race.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built: docs/wiki/theme/assets gains a self-drawn hexagon-nut mark in seven files — favicon.svg (hand-written path, viewBox 0 0 512 512: outer pointy-top hexagon r=240, same-centre knock-out hexagon r=139.2, fill #3056d3, fill-rule evenodd, role="img" + title/desc), favicon-32x32.png, favicon-192x192.png, favicon-512x512.png (transparent RGBA), favicon.ico (16/32/48 PNG-payload Vista container), apple-touch-icon.png (180×180, opaque accent field + white mark, RGB so iOS composites cleanly), manifest.webmanifest. No new dependency: the SVG was drawn by hand and the rasters came from a throwaway stdlib-only Go program in /tmp (image/image-png + hand-rolled 16-byte ICO directory entries, 8×8/4×4 supersampled point-in-polygon) that is NOT committed; the committed files are source assets.
Header: docs/wiki/theme/templates/partials/header.html now links rel=icon (favicon.ico sizes 16/32/48), rel=icon image/svg+xml, rel=icon 32x32 PNG, apple-touch-icon 180x180, and rel=manifest — all through {{asset …}}, i.e. /assets/* in build and serve (theme assets are copied to <out>/assets by wiki build and served under /assets by sitecfg.LoadAssets).
Manifest: name "hex" (docs/wiki/content/wiki.toml site title), short_name "hex", description from the site description, start_url "/", scope "/", display "minimal-ui" (docs site, keeps browser back/forward), theme_color #3056d3 (theme.toml accent), background_color #ffffff (theme light bg), icons 192/512 PNG + the SVG, srcs manifest-relative so they resolve under /assets/ wherever the manifest is served; purpose "any" only — no maskable variant (would need a safe-zone inset; deliberately out of this ticket).
Test: cmd/hex/app/command/wiki/build/build_test.go, TestExport_docsSiteShipsFaviconSet (black-box package build_test, exported build.Export only): builds docs/wiki, asserts the five head links, decodes every PNG header against its advertised size, walks the ICO directory (3 entries 16/32/48, PNG magic per payload), parses the manifest JSON, asserts the six metadata fields, and resolves each icon src beside the manifest. Mutation-checked: dropping the manifest link, deleting favicon.svg, shrinking apple-touch-icon to 32px, dropping theme_color, and corrupting an ICO entry size each fail the test; restored and re-run green. Shared pngSize helper reads dimensions via png.DecodeConfig.
Evidence: `just bin` then `./hex wiki build docs/wiki/content --theme docs/wiki/theme --assets docs/wiki/public --out /tmp/wiki-docs-icons` puts all six icons + manifest in <out>/assets next to chroma.css and the vite bundle, and every page (index/welcome/repl/404) carries the five links; `file`/`od` confirm PNG signature 89 50 4e 47, ICO header 00 00 01 00 03 00 with 16/32/48 entries, apple-touch-icon 180x180 RGB (fully opaque), manifest parses (python3 -m json.tool); `./hex wiki serve … --addr 127.0.0.1:8791` returns 200 for all five asset URLs with image/x-icon, image/svg+xml, image/png. docs/wiki/README.md tree comment now says the theme holds favicons + web manifest. examples/wiki deliberately untouched (its header/tokens are its own brand; no mirroring rule applies to icons).
Known limitations (recorded, not fixed here): (1) hex/asset contentType has no .webmanifest mapping, so `hex wiki serve` sends the manifest as text/plain; sniffed — the static release artifact is served by a real host whose MIME table handles .webmanifest, and fixing it is an engine change AC5 forbids (suggested follow-up: `case ".webmanifest": return "application/manifest+json"` in asset/asset.go plus an asset_test.go assertion). (2) Theme assets are served immutable in prod, so an icon rotation needs a cache bust like any other theme asset (pre-existing behaviour, shared with chroma.css; --dev avoids it). (3) At 16px the nut hole collapses to ~2×4px — the mark still reads as a hexagon; an optical 16px variant would be sharper if it ever matters. (4) No <meta name="theme-color"> and no maskable icon — both optional and outside the ticket.
Gates: gofmt -l . clean, go build ./..., go vet ./..., go test -race ./... (83 packages ok, 0 failures). golangci-lint is not installed locally — lint is CI's job; just man-check/fmt-check pass and the cobra tree was not touched (no gen-man needed).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: docs/wiki/theme/assets now ships a self-drawn hexagon-nut mark (favicon.svg, 32/192/512 PNGs, a 16/32/48 favicon.ico, an opaque 180px apple-touch-icon, and manifest.webmanifest); the docs theme header links all five through the asset helper; TestExport_docsSiteShipsFaviconSet builds docs/wiki and asserts the links, image dimensions, ICO layout, and manifest metadata/icons.
Why: milestone m-5 docs-site polish — the docs site now has a tab icon, an iOS home-screen icon, and installable metadata instead of browser defaults, using hex's own artwork and nothing new in go.mod (rasters came from a throwaway /tmp stdlib program).
Verification: gofmt clean, go build, go vet, go test -race ./... (83 packages, 0 failures); hex wiki build copies all six icons + manifest into <out>/assets and every page links them; magic bytes/dimensions checked (PNG 89 50 4e 47, ICO 00 00 01 00 03 00 with 16/32/48 entries, apple-touch-icon 180x180 opaque); manifest parses as JSON; hex wiki serve returns 200 for each asset; the new test fails on five separate mutations.
Risks: `hex wiki serve` sends .webmanifest as text/plain because hex/asset has no mapping for the extension (engine change out of scope; hosts serving the release artifact set MIME by extension); theme assets are cached immutable in prod, so rotating the artwork needs a cache bust; 16px ICO hole is cosmetic only. No engine/renderer, dependency, generator, or examples/wiki change.
<!-- SECTION:FINAL_SUMMARY:END -->
