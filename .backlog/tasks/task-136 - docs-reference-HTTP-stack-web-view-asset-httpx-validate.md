---
id: TASK-136
title: 'docs: reference — HTTP stack (web, view, asset, httpx, validate)'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T02:10:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 136000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Breadth-first reference batch: web (Echo wrapper, middleware, static/compression, health, server lifecycle), view (templates, md/jade), asset (manifest-aware asset serving), httpx (client/retries) and validate. Include config keys, middleware ordering, error handling, and the asset/frontend boundary.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Pages cover every package, including middleware order, static/asset resolution and Escape hatches.
- [x] #2 At least one runnable HTTP example (or existing swapi snippet) is verified.
- [x] #3 Links to GoDoc/ADRs/guides and cross-links are correct; build/search clean.
- [x] #4 Independent reviewer verifies claims against source.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Research web/view/asset/httpx/validate source, tests, ADRs, CONTEXT vocabulary.
2. Write reference/web.md (Echo wrapper, options, middleware order, static, compression, health, lifecycle, config).
3. Write reference/view.md (engine, extensions, md/jade preprocessors, provider, render API).
4. Write reference/asset.md, reference/httpx.md, reference/validate.md.
5. Verify every Go snippet in a scratch module with replace to the repo; paste real output.
6. Build with just docs-site; check pages in index/search/graph and zero red wikilinks.
7. Review by fresh subagent, address findings, commit once.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Wrote five reference pages: web.md (Echo v4 wrapper, Options/defaults, middleware order RequestID→logger→[CORS]→[compression]→Recover, Static/SPA, compression commit rule, health/ready paths and '-' sentinel, lifecycle, server.* config mapping incl. boolean OR precedence and the un-mapped Compression option), view.md (engine, file naming, layout composition, md/jade preprocessors, Render/Partial/Lookup, provider), asset.md (fs.FS serving, Vite manifest, prefix/cache rules, asset() wiring, decision-11/ADR-0023 boundary), httpx.md (defaults, retry/backoff, body replay, result semantics, error types, Underlying), validate.md (zog re-exports, Parse/Validate, issue shapes, ToError, 400 mapping). Verified every Go snippet in a scratch module with a replace directive: 17 blocks gofmt-clean, 10 full programs vet-clean; pasted real run output for all demos. Reviewer round 1 found 4 blocking claims (provider precedence, Names() order/transcript, shape-key/input-key); round 2 found 1 (json tag does not rename map input keys) — all fixed and re-verified. Source-doc drift found but out of scope for this docs-only ticket (web.Options comments say CORS defaults true and '' disables health; view.Names docstring says sorted; httpx package doc claims Retry-After + request-ID + idempotent-only retries): worth a separate docs-sync ticket.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added docs/wiki/content/reference/{web,view,asset,httpx,validate}.md, the breadth-first HTTP-stack reference batch. Each page has style-guide frontmatter, purpose/when-to-use, mental model, API and config tables, verified runnable examples, failure modes, threading/ownership notes, and GoDoc/ADR/guide references. Verification: just docs-site (21 entries, 76 links, 0 red links; all five slugs in the section index, search index and graph), just man-check, just lua-check, gofmt -l ., go build ./..., go vet ./..., go test -race ./... all clean. golangci-lint is not installed locally, so just lint/check were not run end to end. Review: independent reviewer round 1 (4 blocking findings) and round 2 (1 blocking finding) — all fixed; round 2 closed with 130/131 claims verified and the remaining one corrected and probe-verified.
<!-- SECTION:FINAL_SUMMARY:END -->
