---
id: TASK-177
title: 'view: add first-class Markdown pages and frontmatter model'
status: To Do
assignee: []
created_date: '2026-12-15T17:43:00Z'
updated_date: '2026-12-15T17:52:00Z'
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
- [ ] #1 view exposes a Page/page-loader seam carrying frontmatter, HTML, TOC, plaintext, path and slug; .md is a first-class page type alongside .gotmpl/.pug.
- [ ] #2 There is one frontmatter parser and one goldmark builder shared with content/site (no duplicate view/md vs content markdown implementations).
- [ ] #3 Markdown output preserves the settled template-expression rule and literal {{ examples; malformed/unterminated frontmatter errors are enforced consistently.
- [ ] #4 Existing view.New/Render/Partial and view/md.Preprocess/New APIs remain compatible or have a documented migration; tests cover frontmatter, invalid frontmatter, TOC/plaintext, mixed .gotmpl/.md/.pug, and literal {{.
- [ ] #5 gofmt, vet, build and race tests pass; view/content fixtures are updated.
<!-- AC:END -->
