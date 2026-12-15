---
id: TASK-167
title: 'site: support site.toml redirect declarations'
status: Done
assignee: []
created_date: '2026-12-12T00:05:00Z'
updated_date: '2026-12-15T02:40:00Z'
labels:
  - site
  - feature
milestone: m-3
dependencies:
  - TASK-154
type: feature
ordinal: 167000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
TASK-154 added per-entry redirect_from and programmatic site.Options.Redirects, but not a config-file form. Add explicit [[redirects]] declarations to site.toml for moves that cannot live on the target entry (for example a section landing or generated page), and validate them with the same collision/target rules.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 site.toml supports a documented [[redirects]] declaration with source and target fields.
- [x] #2 Configured redirects go through the same normalization, collision, reserved-route and target validation as frontmatter redirects.
- [x] #3 Serve and static build produce the same 301/redirect artifacts for config and frontmatter mappings.
- [x] #4 Config redirects are excluded from content indexes and wikilink resolution.
- [x] #5 Tests cover valid config redirects, duplicate/collision/missing-target failures, serve and static build; docs updated.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add [[redirects]] (from/to) parsing to sitecfg.SiteFile + ResolveRedirects, and to the provider site config namespace (siteConfig + site.cue + defaults).
2. Merge content site.toml redirects into export.Options.Redirects and preview provider.Redirects; merge provider config redirects with Provider.Redirects so all paths reach site.Build Options.Redirects.
3. Update test fixtures: valid config redirects in export redirect-content + provider config fixture + gen docs fixture; invalid site.toml fixtures for duplicate/collision/missing-target; sitecfg parse test.
4. Add black-box tests for config redirect parsing, validation failures, provider serve 301s, preview serve 301s, export stubs, and gen docs artifact.
5. Update docs: reference/site/engine.md, docs-site guide, site.toml examples/defaults, CONTEXT/help text as needed.
6. Run gofmt, go build, go vet, go test -race ./..., just docs-site, just example-site, man/lua checks; spawn reviewer; finalize ticket + one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Added [[redirects]] (from/to) parsing to the content tree site.toml (sitecfg.SiteFile + ResolveRedirects) and to the provider site config namespace (siteConfig + site.cue + embedded defaults). Export merges content site.toml redirects into site.Options.Redirects; preview forwards them to site/provider; provider merges config namespace redirects with Provider.Redirects. All declarations flow through site.collectRedirects for shared normalization/validation. Tests cover parsing, valid config redirects alongside frontmatter, duplicate/frontmatter-collision/entry-collision/section-collision/reserved/missing-target failures, provider/preview 301s, static export stubs, gen docs artifact, exclusions from search/graph/lexicon/stats, and wikilink non-resolution. Docs updated in reference/site/engine.md, docs-site guide, style guide, CONTEXT, gen docs help, and site.toml examples.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: site.toml [[redirects]] declarations are now parsed in both the content tree config and provider site namespace, merged with programmatic redirects, and validated by the existing redirect pipeline for gen docs, preview, export, and provider serving. Tests/fixtures cover valid config mappings and duplicate/collision/reserved/missing-target failures plus serve/static artifact parity and index/wikilink exclusion; docs and config examples updated. Why: moves that cannot live on a target entry (section landings, generated pages) keep retired URLs working through config. Verification: gofmt -l clean, go build, go vet, go test -race ./..., just lint (fmt/lua/man + golangci-lint 0 issues), just docs-site, just example-site, and manual ./hex gen docs export + --serve curl (301 to /guides/ and /guides/install). Risks: preview watch reload still resolves site.toml once at startup, matching existing site.toml section behavior.
<!-- SECTION:FINAL_SUMMARY:END -->
