---
id: TASK-178
title: 'content/site: build the docs corpus from view pages'
status: Done
assignee: []
created_date: '2026-12-15T17:43:00Z'
updated_date: '2026-12-15T18:16:00Z'
labels:
  - site
  - content
  - feature
milestone: m-13
dependencies:
  - TASK-177
type: feature
ordinal: 178000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Refactor content and site.Build to consume the unified view Page model instead of owning a second goldmark/frontmatter pipeline. Preserve the public Site/Entry/Frontmatter/Stats/Graph/Redirect/Search APIs, sections/lexicon/search/backlinks, and the existing hook catalogue while moving page compilation and hooks/blocks stages onto the shared pipeline.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 content/site no longer parse Markdown or frontmatter independently; site.Build consumes view pages and exposes the same entries, tags, graph, search, stats, redirects and section behavior.
- [x] #2 Site hooks (entry.frontmatter, markdown.source/html, page.toc/plaintext, entry.finalized, page.rendered, site.entries, search.document, build.before/after) run on the unified page stages with ordered strict/tolerant semantics and existing context shapes.
- [x] #3 Lua :::block extensions attach to the shared Markdown/page pipeline and run consistently for served and exported pages (or the export decision from TASK-176 is implemented).
- [x] #4 Existing content/site tests and fixtures pass with intentional behavior changes documented; existing docs and example corpora still build.
- [x] #5 gofmt, vet, build, race tests and site/docs-site gates pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add generic view.Loader page-stage seams (source transform, independent artifact transforms, finalize, rendered) with black-box tests.
2. Refactor site to consume view.Page/view.Loader/view.Markdown directly; wire site hook catalogue (entry.frontmatter/include, markdown.source/html/toc/plaintext, entry.finalized, page.rendered, site.entries, search.document, build before/after) onto the unified stages preserving order/strict-tolerance/context.
3. Verify Lua :::block extensions attach through the shared Markdown builder and work on served and exported paths with a narrow export extension seam; add black-box tests/fixtures.
4. Add coverage for strict frontmatter, stage order/resolver seeding, blocks parity, docs/example corpora; verify gofmt, build, vet, race tests and available site gates.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented TASK-178 by making site consume hex/view directly (view.Page/view.Loader/view.Markdown across site, provider, export, sitecfg) and moving page-stage extension onto view.Loader. Added generic view page-stage seams after Markdown render: BodyTransform (source), HTMLTransform, TOCTransform, PlainTextTransform (independent artifacts), Finalize, and Rendered, with per-stage error wrapping. site.Build maps its hook catalogue onto these stages in decision-14/ADR-0028 order: build.before → scan/frontmatter → entry.frontmatter → entry.include → resolver seeding → markdown.source → shared goldmark+docs extensions+Lua blocks → markdown.html/page.toc/page.plaintext → entry.finalized → page.rendered → site.entries → redirects/backlinks/tags/lexicon/stats → search.document → build.after; provider retains serve.started/site.reloaded. Added export.Options.Extensions as the narrow extension seam so Lua :::block extensions attach through the same shared Markdown builder on exported pages; full standalone profile/script discovery and preview wiring remain TASK-180. sitecfg.MarkdownPipeline now derives from view.DefaultMarkdown. Kept Site/Entry/Frontmatter/Stats/Graph/Redirect/Search APIs and all existing behaviors. Tests: new view stage order/error tests; site strict-frontmatter tests; site hook-sequence+resolver-seeding fixture test; sitecfg markdown override test; Lua block served-vs-exported parity test. Evidence: gofmt -l . clean, go build ./..., go vet ./..., go test -race ./... pass; just docs-site and just example-site pass (built docs and example artifacts verified).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: hex/site now consumes hex/view pages/Markdown directly and wires the site hook catalogue onto new generic view.Loader page stages; export accepts the shared goldmark extension seam; sitecfg uses view.DefaultMarkdown. Why: ADR-0028 makes view the one page/Markdown/frontmatter pipeline and site a docs profile over it, so served and exported docs share compilation and Lua blocks. Verification: gofmt clean; go build; go vet; go test -race ./...; just docs-site and just example-site passed; independent reviewer verdict 5/5 ACs PASS, 0 blocking findings; golangci-lint unavailable locally so CI lint deferred. Risks: standalone export/preview script loading and hook/config parity remain intentionally for TASK-180; render/theme bundle remains TASK-179.
<!-- SECTION:FINAL_SUMMARY:END -->
