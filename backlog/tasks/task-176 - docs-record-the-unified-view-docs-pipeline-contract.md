---
id: TASK-176
title: 'docs: record the unified view/docs pipeline contract'
status: Done
assignee: []
created_date: '2026-12-15T17:43:00Z'
updated_date: '2026-12-15T18:00:00Z'
labels:
  - docs
  - view
  - site
milestone: m-13
dependencies: []
type: feature
ordinal: 176000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The current split is real: hex/view/md and hex/content each build goldmark/frontmatter; hex/site owns content plus a second markdown pipeline; site/render builds its own view engine; site hooks/blocks are separate from view. Resolve the audit conflicts and record the target contract before code: one Page model and Markdown/frontmatter pipeline in view, site as a docs profile, template-action policy for .md bodies (existing Markdown examples with literal {{ must remain compatible), strict vs tolerant frontmatter, Unsafe/WithAttribute defaults, map vs struct template data, hooks/blocks stages, theme bundle ownership, export hook parity, and script-scope boundary for later m-12 work. Amend/supersede ADR-0019 as needed and update doc-10/doc-11.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A design record/ADR states which layer owns Markdown, frontmatter, Page model, templates/themes, hooks/blocks, and docs export, and explicitly supersedes/amends ADR-0019 where needed.
- [x] #2 The .md template-expression rule is settled: literal {{ in Markdown code/examples remains literal by default, while app .md pages can use template expressions only under a documented rule.
- [x] #3 Frontmatter strictness, Markdown option defaults (Unsafe/WithAttribute/highlighting), and map-root/struct data behavior are settled with migration consequences.
- [x] #4 Site build hooks/blocks and export/preview parity (including whether gen docs applies hooks/blocks) are defined without path-specific pipeline exceptions.
- [x] #5 The implementation sequence and what stays in m-12 (directory-scoped Lua scripts) are explicit; doc-10/doc-11 links are updated.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Inspect view/md, content, site build/render/theme/export/preview, gen docs, hooks/blocks, ADR-0019, doc-10, doc-11 to ground the contract.
2. Record the unified view/docs pipeline contract as ADR-0028 (ownership, .md template-expression rule, frontmatter/Markdown defaults, map-root vs struct data, theme bundle/assets, hook/block stages and export/preview parity, m-13 sequence and m-12 boundary) and supersede ADR-0019.
3. Update doc-10 and doc-11 links/contract, and amend ADR-0019/ADR-0022 references.
4. Verify docs-only diff (gofmt/vet/build/test, link/path checks) and review with a fresh subagent.
5. Check off ACs, write notes/final summary, commit once with TASK-176 subject.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Recorded the unified view/docs pipeline contract as docs/adr/0028-unified-view-docs-pipeline.md and superseded ADR-0019 (amended ADR-0022). Settled: view owns the Page model, loader, strict frontmatter parser, shared goldmark builder and template/theme bundle seam; content becomes a compatibility facade; site is the docs profile (sections/entries/indexes/hook catalogue/Lua blocks/theme renderer/export+preview, gen docs CLI facade in hex/gen). .md bodies are content by default (literal {{ preserved; docs corpus has 213 literal occurrences) with explicit engine-level opt-in for app template expressions; legacy view/md.Preprocess stays action-evaluating but uses shared strict frontmatter and safe defaults. Frontmatter is strictly parsed when present (fence/YAML/mapping errors name the path; unknown keys remain Meta/Extra). Shared Markdown defaults: GFM/footnotes/typographer/linkify/class-based chroma/auto heading IDs on; definition lists, Unsafe and WithAttribute off, with migration notes. Map-root vs struct: view Render/Partial keep any and no reflection; script values merge only into map roots; site/render builds an explicit map root mirroring view-model fields. Themes are view bundles; asset precedence/prefix resolved once with asset ownership. Hook/block stage order fixed (frontmatter before include; source->render->html/toc/plaintext->finalized->rendered->site.entries->search.document->build.after) and export/preview/gen docs share one profile with hooks/blocks and site.toml markdown/search overrides applied identically. m-13 sequence TASK-177..181; m-12 stays directory-scoped Lua template scripts only; no docs/ layout hard-coding or path-specific exceptions. Updated doc-10 and doc-11 contract/links. Verification: link targets checked, git diff --check clean, gofmt clean, go build ./..., go vet ./..., go test -race ./... all pass (no Go changes); golangci-lint unavailable locally (CI lint deferred). Independent subagent review: 5/5 ACs PASS, 0 blocking findings; non-blocking nits about gen docs facade wording, legacy Preprocess defaults clarification, map-root key list, DefinitionList migration note and literal {{ count were addressed.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added ADR-0028 (unified view/docs pipeline contract), marked ADR-0019 superseded, amended ADR-0022, and updated doc-10/doc-11 ownership, template-expression, frontmatter/Markdown defaults, map-root, theme bundle/asset, hook/block stage, export/preview parity and m-12 boundary sections. Why: the repo had duplicate view/md vs content Markdown/frontmatter pipelines, a second site/render view engine, divergent defaults, .md action/literal {{ conflict, structs vs map-first template data, and exported docs skipping hooks/blocks. Verification: git diff --check, gofmt -l ., go build ./..., go vet ./..., go test -race ./... (all pass; docs-only diff), relative link targets verified; lint deferred to CI because golangci-lint is not installed locally. Risks: behavior-changing targets (strict frontmatter, Unsafe/WithAttribute/DefinitionList off, legacy view/md defaults) and export/preview hook/block parity are documented for TASK-177..181 to implement with tests.
<!-- SECTION:FINAL_SUMMARY:END -->
