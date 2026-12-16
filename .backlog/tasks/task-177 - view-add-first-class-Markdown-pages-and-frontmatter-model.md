---
id: TASK-177
title: 'view: add first-class Markdown pages and frontmatter model'
status: Done
assignee: []
created_date: '2026-12-15T17:43:00Z'
updated_date: '2026-12-15T18:09:00Z'
labels:
  - view
  - feature
milestone: m-13
dependencies:
  - TASK-176
type: feature
ordinal: 177000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Move page loading and Markdown/frontmatter compilation into hex/view. A .md page must produce a shared Page model with parsed frontmatter, rendered HTML, TOC, plaintext, and path/slug data; app templates and docs consumers must use the same Markdown pipeline. Keep view.Engine Render/Partial/Echo renderer compatibility and preserve view/md.Preprocess as an adapter where possible.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 view exposes a Page/page-loader seam carrying frontmatter, HTML, TOC, plaintext, path and slug; .md is a first-class page type alongside .gotmpl/.pug.
- [x] #2 There is one frontmatter parser and one goldmark builder shared with content/site (no duplicate view/md vs content markdown implementations).
- [x] #3 Markdown output preserves the settled template-expression rule and literal {{ examples; malformed/unterminated frontmatter errors are enforced consistently.
- [x] #4 Existing view.New/Render/Partial and view/md.Preprocess/New APIs remain compatible or have a documented migration; tests cover frontmatter, invalid frontmatter, TOC/plaintext, mixed .gotmpl/.md/.pug, and literal {{.
- [x] #5 gofmt, vet, build and race tests pass; view/content fixtures are updated.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Move Page/Heading/Loader, strict frontmatter parser, and shared Markdown builder into hex/view; alias content facade over view.
2. Add native .md page loading to view.Engine with literal {{ default, WithMarkdown/WithMarkdownTemplates opt-ins, and mixed extension support.
3. Reduce view/md to a compatibility adapter over the shared parser/builder; update docs/deprecations.
4. Add black-box fixtures/tests in view, view/md, and content for frontmatter, malformed frontmatter, TOC/plaintext, defaults, mixed gotmpl/md/pug, literal {{, and opt-in templates.
5. Verify gofmt, build, vet, race tests; run independent review; check ACs and commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented the view-owned page/Markdown/frontmatter core per ADR-0028. Added view.Page/Heading and view.Loader (Scan/Render/Load/RenderInline + body transform, slug derivation, duplicate-slug rejection, ContextPath/PagePath) and moved the strict frontmatter parser and shared goldmark builder into hex/view. view.Engine now loads .md natively alongside templates: content by default with literal {{ preserved, frontmatter strictly parsed and stripped, WithMarkdown config override, and explicit WithMarkdownTemplates opt-in for html/template actions. view/md is a compatibility adapter over view.ParseFrontmatter and view.DefaultMarkdown().Build() with deprecated Preprocess/New/Default docs; content is a compatibility facade aliasing view Page/Heading/Loader/Markdown while keeping Unmarshal and PagePath. Removed goldmark-meta. Added black-box fixtures/tests in view, view/md, and content covering frontmatter, malformed YAML/non-mapping/unterminated errors naming the file, TOC/plaintext, settled defaults, mixed gotmpl/md/pug, literal {{, opt-in template expressions, and content facade compatibility.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: hex/view now owns the Page model, two-phase page loader, strict frontmatter parser, shared goldmark builder/defaults, and first-class .md loading with explicit template-expression opt-in; hex/content and hex/view/md delegate to it and keep their public APIs (legacy adapter deprecated); removed unused goldmark-meta dependency; updated fixture coverage and wrapped-libraries reference. Why: ADR-0028 makes view the single page/Markdown/frontmatter pipeline so app views, content, and docs cannot drift. Verification: gofmt -l . clean; go build ./...; go vet ./...; go test -race ./... (plus uncached -count=1 for view/content/site packages); independent reviewer 5/5 ACs PASS, 0 blocking findings; golangci-lint unavailable locally so CI lint deferred. Risks: site.Build/hooks/blocks/theme/renderer/CLI export migration remains intentionally for TASK-178/179/180; raw HTML with Unsafe off uses goldmark's existing omission behavior rather than escaping (matches prior content/site defaults).
<!-- SECTION:FINAL_SUMMARY:END -->
