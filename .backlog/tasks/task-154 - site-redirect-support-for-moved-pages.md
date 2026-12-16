---
id: TASK-154
title: 'site: redirect support for moved pages'
status: Done
assignee: []
created_date: '2026-12-08T01:15:00Z'
updated_date: '2026-12-11T23:52:00Z'
labels:
  - site
  - feature
milestone: m-3
dependencies: []
ordinal: 154000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Owner decision (2026-12-07): docs are not published yet and there are no users, so moved docs URLs may simply 404; legacy compatibility stubs were removed. Track redirect support as a real site-engine feature so future moves keep working.

Design/implement redirects for hex/site: decide the declaration shape (per-entry frontmatter `redirect_from`/aliases-as-routes vs site.toml `[[redirects]]`), status codes (301/308), and how serve vs static build behave. Static build should emit redirect artifacts (e.g. HTML meta-refresh/canonical pages or host-native redirect files) without indexing them as content; serve should return real redirects. Redirects must not appear in search/graph/lexicon/stats, must not shadow wikilink resolution, and must validate targets/collisions. Document the syntax and add tests for serve/build/static artifacts.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A documented redirect declaration syntax exists for moved pages (per-entry and/or site.toml), with validation for collisions/missing targets.
- [x] #2 serve returns real redirect responses and site build emits static redirect artifacts for the same mappings.
- [x] #3 Redirects are excluded from content indexes (search/graph/stats/lexicon/sitemap-like outputs) and do not shadow wikilinks.
- [x] #4 Black-box tests cover serve, static build, collisions/missing targets, and a moved page example.
- [x] #5 No new dependencies; gofmt/vet/race/lint green; docs updated.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add `redirect_from` to site.Frontmatter (and hooks.Frontmatter mirror) with normalization + validation in a new site/redirects.go: normalized extensionless routes, duplicate sources, source != entry/section/reserved route, target resolves to a published entry or section, no self-redirect.
2. Expose `site.Redirect`, `Site.Redirects`, `Site.Redirect(from)`; exclude redirects from entries/tags/lexicon/stats/search/graph by construction.
3. Serve: catch-all resolves entry, section, then a 301 to the target (query preserved); reserved routes never redirect.
4. Static export: emit `<from>/index.html` meta-refresh + canonical + noindex artifacts, directory-style target URLs, not themed content pages.
5. Docs: engine reference (frontmatter key, redirect rules, API, export tree, failure modes), docs-site guide (aliases vs redirects).
6. Tests (black-box, testdata fixtures): site redirect validation/lookup + index exclusion + wikilink non-shadowing; provider serve 301/query/normalization/404; export artifacts + search/graph exclusion; moved-page example.
7. Verify gofmt/vet/build/`go test -race ./...`, just docs-site, just example-site, man-check; independent reviewer; one commit.

8. Design addendum: `redirect_from` targets the declaring entry by construction, so a "missing target" cannot be authored that way. Added a minimal `site.Options.Redirects` declaration (normalized From/To, same validation) so targets are explicit, section landing pages are reachable, and unknown-target validation is testable — no site.toml form, no provider config key.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Round-1 review found lint red (4 new golangci-lint issues) and Options.Redirects unreachable from shipped entry points; fixed by extracting export.writeArtifacts, splitting the index test, tagged switch, adding Provider.Redirects + export.Options.Redirects pass-through (with tests). Round-2 review: AC 1-5 PASS, 0 blocking findings. Final gates: gofmt clean, go build, go vet, go test -race ./... (all packages), just lint 0 issues (golangci-lint v2.15.0 present locally), just man-check clean, just docs-site + just example-site verified, just examples green. Deliberate omissions: no site.toml [[redirects]] form (not required); Lua page_meta bridge not extended (authored redirects survive Lua hooks via merge, but Lua cannot read/set redirect_from — parity follow-up); reserved /assets/ prefix is the default (a custom asset.Options.Prefix would need plumbing).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added per-entry `redirect_from: [paths...]` frontmatter plus a programmatic `site.Options.Redirects` (also `site/provider.Provider.Redirects`, `site/export.Options.Redirects`), validated in site/redirects.go: normalized extensionless routes, no empty/root/reserved/section/entry collisions, no duplicates, no self-redirects, target must resolve to a published entry or configured section. `Site.Redirects()`/`Site.Redirect()` expose the mappings; the provider catch-all answers 301 with the query preserved after entry/section resolution; the static export writes a standalone `<source>/index.html` meta-refresh + canonical + noindex stub with directory-style targets. Redirects never enter entries/tags/lexicon/stats/search/graph and never seed the wikilink resolver. Docs: site engine reference (new Redirects section, frontmatter/API/failure-mode tables, export tree, routes), docs-site guide, style guide, hooks PageContext, CONTEXT glossary, gen docs help.

Verification: gofmt/build/vet/race clean; just lint 0 issues; man-check clean; docs-site and example-site build+assert green; manual export + serve curl evidence (301 / 200 / 404, query preserved, retired routes absent from search-index.json and graph.json); black-box tests for serve, static build, collisions/duplicates/missing targets/reserved sources/self/extension/query/root, a moved-page example, hook-declared redirects, and index exclusion (mutation-checked by reviewers).

Risks/limits: no site.toml redirect form; Lua page_meta cannot read/set redirect_from; reserved asset prefix is the default `/assets/`. No new dependencies.
<!-- SECTION:FINAL_SUMMARY:END -->
