---
id: TASK-72
title: 'wiki/theme: random-entry shuffle button'
status: Done
assignee: []
created_date: '2026-12-05T19:19:00Z'
updated_date: '2026-12-05T19:46:00Z'
labels:
  - feature
  - wiki
milestone: m-5
dependencies: []
ordinal: 72000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
SITE-LEVEL ONLY (no Go, no engine change): a small JS module in docs/wiki/resources/js (mirrored in examples/wiki) — any anchor with data-random-entry fetches /search-index.json and navigates to a randomly picked page URL, silently no-oping on failure. Add the header/footer affordance in those themes.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add `docs/wiki/resources/js/random.js`: a dependency-free module exporting `pickEntry(docs)` (random `url` from the index docs) and `randomEntry()` (wires every `[data-random-entry]` anchor to fetch `/search-index.json`, pick, and `location.assign`; preventDefault, silent no-op on fetch/JSON/empty failure, one shared in-flight fetch).
2. Wire `randomEntry()` into `docs/wiki/resources/js/app.js` initWidgets alongside codeCopy/tocActive.
3. Mirror the module + `app.js` wiring in `examples/wiki/resources/js`.
4. Add the affordance: `<a data-random-entry href="/lexicon">Random</a>` in the docs theme header nav (Tailwind classes) and the example theme header nav (brand CSS classes).
5. Verify: `npm ci && npm run build` in both frontends; `go run ./cmd/hex wiki build` for docs/wiki and examples/wiki; assert built HTML carries the anchor, built `js/app.js` carries the handler + `/search-index.json`, the index payload exposes `docs[].url`; exercise `randomEntry()`/`pickEntry()` under a node DOM/fetch stub (success, and silent no-op on failure).
6. Gates: `gofmt -l .`, `go build ./...`, `go vet ./...`, `go test -race ./...` (lint deferred to CI).
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built: `docs/wiki/resources/js/random.js` (mirrored byte-for-byte in `examples/wiki/resources/js/random.js`) — dependency-free ES module exporting `pickEntry(docs)` and `randomEntry()`; `randomEntry()` wires every `[data-random-entry]` anchor, preventDefaults, shares one fetch of `/search-index.json`, and navigates via `window.location.assign` to a random `docs[].url`. Network/HTTP/JSON/empty-payload failures are silent no-ops; a failed load resets the cache so the next click retries. Wired into both `app.js` `initWidgets()`.
Affordance: `<a href="/lexicon" data-random-entry title="Open a random page">Random</a>` in the header nav of both themes (Tailwind classes in docs/wiki, brand CSS classes in examples/wiki); `/lexicon` is the real no-JS fallback page. Docs updated (docs/wiki/README tree, examples/wiki/README tree + widgets bullet, root README example feature list).
Decisions: no Go, no engine/theme-contract change, no new dependencies (decision-11: frontend is site-owned scaffolding). No committed JS test: the repo has no JS test suite and CI does not run `npm test`; behaviour was proven with a throwaway node DOM/fetch stub harness instead.
Evidence: `node` harness (success, cache reuse, concurrent/double click dedupe, network reject, HTTP 500, empty/malformed index, no anchors, retry-then-navigate) all pass; `npm ci && npm run build` clean in both frontends (`data-random-entry` present in each `public/js/app.js`); `just bin` + `hex wiki build` for docs/wiki → `/tmp/wiki-docs` and examples/wiki → `/tmp/wiki-example`, both emit the anchor and a `search-index.json` with navigable `docs[].url` (docs: /welcome/ /release/ /repl/; example: 4 urls); `hex wiki serve` returned the anchor in `/` and 3 docs on `/search-index.json`. Review: two independent subagent rounds, 11/11 criteria pass, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added the random-page shuffle widget to both wiki frontends and the "Random" header link to both themes, plus matching README notes.
Why: milestone m-5 docs-site polish — give readers a way to stumble through the docs corpus, site-level only (no Go, no engine change, no new deps, per decision-11).
Verification: gofmt clean, go build, go vet, go test -race ./... (83 packages, 0 failures); npm ci + npm run build in docs/wiki and examples/wiki; hex wiki build for both sites emits the anchor and a search index with docs[].url; node DOM/fetch stub harness covers success, dedupe, retry, and failure no-op paths; hex wiki serve smoke-tested the page anchor and /search-index.json.
Risks: the shuffle can pick the current page (spec-conformant; no effort made to exclude it); a broken index degrades to a silent no-op by design; no committed JS regression test because the repo/CI has no JS test runner wired.
<!-- SECTION:FINAL_SUMMARY:END -->
