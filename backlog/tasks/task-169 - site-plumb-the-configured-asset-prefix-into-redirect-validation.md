---
id: TASK-169
title: 'site: plumb the configured asset prefix into redirect validation'
status: Done
assignee: []
created_date: '2026-12-12T00:05:00Z'
updated_date: '2026-12-15T02:54:00Z'
labels:
  - site
  - feature
milestone: m-3
dependencies:
  - TASK-154
type: feature
ordinal: 169000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Redirect validation currently reserves the default /assets/ prefix, so a site configured with a custom asset prefix could allow or reject the wrong routes. Pass the actual asset prefix into site build/export validation and the served route guard.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Redirect source validation uses the configured asset prefix rather than the hardcoded default.
- [x] #2 Serve and static build behave consistently for the configured prefix.
- [x] #3 Tests cover a custom prefix with a colliding redirect and a non-colliding route.
- [x] #4 Default-prefix behavior is unchanged; docs/config comments updated.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add asset prefix normalization in hex/asset and an AssetPrefix option to site.Options; use it in redirect validation instead of the hardcoded /assets/ prefix.
2. Plumb the resolved prefix through site/provider (resolved asset set), site/export (site.toml asset_prefix + Options.AssetPrefix, asset output dir/URLs), site/preview (site.toml asset_prefix + Options.AssetPrefix, LoadAssets).
3. Add black-box tests: site.Build custom/default prefix collision + allowed routes; export custom prefix redirect rejection/acceptance + asset output/URLs; provider custom asset set redirect validation/serve; preview custom prefix serve + rejection.
4. Update docs/config comments (engine reference, docs-site guide, asset reference, site.toml comments, CONTEXT).
5. Verify gofmt, vet, build, go test -race ./..., just docs-site, just example-site, man-check; independent review; one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented: asset.NormalizePrefix (shared URL prefix canonicalization); site.Options.AssetPrefix used by collectRedirects so validation reserves the configured prefix subtree/bare route instead of hardcoded /assets/; site/provider.Provider uses the resolved asset set's Prefix() (falling back to Provider.AssetPrefix when no asset set resolves, then /assets/); content site.toml asset_prefix plus sitecfg.ResolveAssetPrefix/ValidateAssetPrefix; export.Options.AssetPrefix and preview.Options.AssetPrefix overrides; static export writes/preserves the asset tree under the configured prefix and renders template asset URLs through it. ValidateAssetPrefix rejects root/dot/dotdot/empty/backslash prefixes so an export cannot escape its output root. Docs/config comments updated in CONTEXT, engine/cli/asset references, docs-site guide, gen docs help, site/provider config, and hand-authored hex.7.

Review: round 1 found preview dropped asset_prefix when LoadAssets returned nil (serve validated /assets/ while export reserved the configured prefix); fixed by adding Provider.AssetPrefix fallback and a no-asset preview collision test. Round 2 found export mapped unvalidated asset_prefix into filesystem paths; fixed with sitecfg.ValidateAssetPrefix + export/preview rejection tests. Two-review cap reached; final fix verified by gofmt/build/vet/race/lint/docs-site/example-site rather than a third review.

Evidence: gofmt -l . clean; go build ./...; go vet ./...; go test -race ./... (all packages, 0 FAIL); just lint (golangci-lint 0 issues, man-check clean with staged docs/man/hex.7.md hand edit); just docs-site + just example-site green. Runtime CLI: custom asset_prefix=/static/ export wrote static/chroma.css, rendered href=/static/chroma.css, wrote assets/legacy redirect stub to /guides/install/; collision fixture failed with site: redirect declaration: redirect source "/static/legacy" collides with the asset tree.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: redirect validation now reserves the configured asset prefix (default /assets/) instead of a hardcoded /assets/ tree. Added AssetPrefix plumbing across site.Options, site/provider.Provider (resolved asset set prefix, with explicit fallback when no asset set exists), site/export (Options.AssetPrefix + content site.toml asset_prefix, asset output directory and template asset URLs follow the prefix), site/preview (Options.AssetPrefix + site.toml asset_prefix), and sitecfg (ResolveAssetPrefix/ValidateAssetPrefix). Added asset.NormalizePrefix. Validation rejects unsafe export prefixes (root, dot/dotdot, duplicate slashes, backslashes). Why: custom-prefix sites could accept or reject the wrong routes, and serve/static build could disagree. Verification: gofmt, go build, go vet, go test -race ./... all green; just lint (0 issues, man-check clean), just docs-site, just example-site green; runtime CLI custom-prefix export + collision rejection verified. Risks/limits: no CLI flag for asset_prefix (content site.toml/options only); TASK-168 Lua bridge untouched.
<!-- SECTION:FINAL_SUMMARY:END -->
