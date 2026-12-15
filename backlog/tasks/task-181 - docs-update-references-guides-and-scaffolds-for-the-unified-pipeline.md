---
id: TASK-181
title: 'docs: update references, guides and scaffolds for the unified pipeline'
status: Done
assignee: []
created_date: '2026-12-15T17:43:00Z'
updated_date: '2026-12-15T18:55:00Z'
labels:
  - docs
  - feature
milestone: m-13
dependencies:
  - TASK-180
type: feature
ordinal: 181000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Update user-facing documentation and generated scaffolds after the unified pipeline lands: view reference (Page model, Markdown/frontmatter, template expressions), site engine/render/hooks references, content reference, docs-site guide, CLI gen docs docs, CONTEXT/README, docs and example sites, and hex make docs/frontend templates where the source layout changed.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Reference pages describe the unified view Page/Markdown/frontmatter/template pipeline and distinguish pipeline mechanism from repository source/output layout.
- [x] #2 Site hooks/blocks, template expressions in .md, frontmatter rules, map-root data and migration notes are documented without stale duplicate-pipeline claims.
- [x] #3 Existing docs-site search/graph/index links and example-site artifacts remain green; generated manpages are updated only when CLI help changes.
- [x] #4 hex make docs/frontend and example scaffolds still produce the documented source layout.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Research ADR-0028 and TASK-177..180 code to confirm actual view/content/site/CLI behavior.
2. Rewrite docs/wiki/content/reference/view.md and content.md for the unified view page/Markdown/frontmatter/bundle pipeline and migration.
3. Update site engine/render/hooks references and the docs-site guide for view bundle, map-root data, profile parity, hooks/blocks/scripts, watch/config behavior.
4. Update CLI gen docs reference, CONTEXT/README vocabulary and package rows, example/wiki docs only where behavior changed.
5. Verify `hex make docs`/`frontend` layouts unchanged; run docs-site/example-site gates, gofmt/vet/build/race, and re-run any changed guide commands.
6. Independent reviewer pass, check off ACs, record evidence, one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented docs/scaffold refresh for the unified view/docs pipeline: rewrote view and content references (Page model, Scan/Render loader, strict frontmatter, shared Markdown defaults/migration, literal {{ default + WithMarkdownTemplates opt-in, map-root vs struct, view.Bundle seam); updated site engine/render/hooks/asset/guide/CLI gen docs references for ResolveProfile export/preview parity, profile hooks/blocks/scripts, watcher roots, view bundle/theme map roots and asset prefix ownership; updated CONTEXT/README vocabulary; verified make docs/frontend source layouts unchanged.

Verification: gofmt clean; go build, go vet, go test -race ./... pass; just docs-site and just example-site pass; docs artifact has 0 red links, 59 search docs, 60 graph nodes; manpages unchanged after gen man (hidden gen docs help wording corrected); scratch export + preview verified colocated site.lua blocks/filter run and literal {{ braces }} stays literal; make docs/frontend trees match documented layouts.

Review: two independent review rounds. Round 1 found 5 accuracy findings (extension registration rule, example transcript blank line, profile hook applicability, transform error prefixes, broken-edit log level); fixed all. Round 2 found 2 doc findings (Markdown table pipe escaping, legacy view/md raw HTML opt-in wording) plus minor precision notes; fixed all and re-ran docs-site/man/gofmt. Two-round cap reached before a third pass.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Updated references, guides, CONTEXT/README, docs/example site notes and the gen docs help text for the unified view/docs pipeline. Reference pages now describe view's Page/Markdown/frontmatter/loader/bundle pipeline and the docs profile mechanism (including strict frontmatter, literal {{ defaults + WithMarkdownTemplates opt-in, Markdown defaults/migration, map-root vs struct data, view bundle seam, export/preview hook/block/script and config parity, and watcher coverage) without duplicate-pipeline claims. Verified docs-site/example-site, zero red links, search/graph coverage, unchanged manpages, make docs/frontend layouts, colocated Lua block/filter parity in export and preview, gofmt/build/vet/race.
<!-- SECTION:FINAL_SUMMARY:END -->
