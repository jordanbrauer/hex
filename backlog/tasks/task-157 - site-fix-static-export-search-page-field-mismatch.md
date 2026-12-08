---
id: TASK-157
title: 'site: fix static export search page field mismatch'
status: Done
assignee: []
created_date: '2026-12-08T19:33:00Z'
updated_date: '2026-12-08T20:35:00Z'
labels:
  - site
  - bug
milestone: m-3
dependencies: []
ordinal: 157000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Follow-up from m-9 docs QA (TASK-149/TASK-152 notes). The static export’s built-in `/search/` page reads legacy `d.t`/`d.s` fields while `/search-index.json` emits `title`/`url`/`summary`/... so search returns nothing on exported sites. Fix the engine/theme glue (field names and escaping), add a black-box test that builds a site and asserts search finds a known term, and confirm the served palette and search index contract are unchanged. Docs guide already avoids claiming exported search works; update it if the fix changes the workflow.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A static site built with `hex site build` returns matching results from its `/search/` page for a known term.
- [x] #2 The search-index contract (`title`/`url`/`summary`/...) is unchanged; the served palette still works.
- [x] #3 Black-box test covers build + search behavior; no unrelated site changes.
- [x] #4 gofmt/build/vet/test-race, just docs-site/lua-check/man-check/lint green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Replace the static search page's legacy d.t/d.d/d.s/d.x/d.g reads with the renderer's search-index contract (id/url/title/summary/aliases/tags/infobox/body), rendering results with safe textContent + url links and a clear empty state.
2. Add a black-box build test: export a fixture site with a unique term, parse the emitted search-index.json, extract the page's FIELDS contract, and assert the emitted page finds the known term and links its directory-style URL; assert no legacy field access and the index fields are unchanged.
3. Verify the served palette/index contract is untouched and refresh the docs guide only if the workflow changed.
4. Run gofmt/go build/go vet/go test -race/just docs-site/lua-check/man-check/lint, then independent review and one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented the static-export search fix.

Changed:
- staticSearchPage (cmd/hex/app/command/site/build/cmd.go) now declares FIELDS = title/aliases/summary/tags/infobox/body, matching render.searchIndexDoc and the served palette weights; it builds the haystack from those fields with an empty fallback, renders each hit's title/summary through textContent, links the exported directory-style url, clears results for an empty query, and keeps the no-results message. The legacy d.t/d.d/d.s/d.x/d.g reads are gone.
- New black-box test TestExport_staticSearchPageFindsIndexedEntries builds the real fixture site at cmd/hex/app/command/site/testdata/search-content (unique term quuxfinder), parses the emitted search-index.json, extracts the emitted page's FIELDS list, and asserts: all eight index fields are present; searching the payload through the page's field contract finds exactly the Deep dive page; its title and /guides/deep-dive/ URL are correct and the URL resolves to an exported page; no legacy accessor remains; the page filters via FIELDS.map(f => doc[f] || ''), haystack(d), and terms.every(...); results use textContent and no innerHTML; the site title is escaped; the empty state exists.
- Updated one paragraph in docs/wiki/content/guides/build-and-style-a-docs-site.md to name the fields the exported page searches and the url it links. The workflow is unchanged (export still writes search/index.html plus search-index.json).

Contract guard: no files under site/ and no palette changes; site/render/render.go still emits id/url/title/summary/aliases/tags/infobox/body and site/provider's /search plus docs/wiki/resources/js/palette.js are untouched. site/render and site/provider tests pass.

Evidence: just bin then ./hex site build cmd/hex/app/command/site/testdata/search-content --theme cmd/hex/app/command/site/testdata/theme --out /tmp/task157-site produced search/index.html with the FIELDS contract and search-index.json with the quuxfinder document. gofmt -l . empty; go build ./...; go vet ./...; go test -race ./... (all packages pass); just docs-site; just lua-check; just man-check; GOTOOLCHAIN=go1.26.11 just lint (v2.15.0, 0 issues).

Review: two independent subagent rounds. Round 1 4/4 ACs PASS, 0 blocking, flagged test-strength (the Go harness could pass if the page haystack were narrowed); fixed by pinning the page's actual filter expressions and the exported hit page. Round 2: 4/4 ACs PASS, 0 blocking, previous concern resolved.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Fixed the static export's search page so it consumes the real search-index.json contract instead of legacy d.t/d.s fields, and locked the behaviour with a black-box build test.

Changed: staticSearchPage field list, haystack, result rendering (text nodes, directory-style url), and empty-query handling; new TestExport_staticSearchPageFindsIndexedEntries plus testdata/search-content fixture; one docs-guide paragraph naming the searched fields.

Verification: gofmt clean, go build, go vet, go test -race ./... all pass; just docs-site, just lua-check, just man-check, and GOTOOLCHAIN=go1.26.11 just lint (0 issues) pass; real ./hex site build output inspected (quuxfinder found, /guides/deep-dive/ linked).

Risks: none beyond the static page itself; the search-index contract and served palette are untouched, and no unrelated site rendering changed. Two independent review rounds: 4/4 ACs pass, 0 blocking findings.
<!-- SECTION:FINAL_SUMMARY:END -->
