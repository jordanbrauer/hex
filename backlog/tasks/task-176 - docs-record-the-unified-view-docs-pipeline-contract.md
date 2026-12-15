---
id: TASK-176
title: 'docs: record the unified view/docs pipeline contract'
status: To Do
assignee: []
created_date: '2026-12-15T17:43:00Z'
updated_date: '2026-12-15T17:52:00Z'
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
- [ ] #1 A design record/ADR states which layer owns Markdown, frontmatter, Page model, templates/themes, hooks/blocks, and docs export, and explicitly supersedes/amends ADR-0019 where needed.
- [ ] #2 The .md template-expression rule is settled: literal {{ in Markdown code/examples remains literal by default, while app .md pages can use template expressions only under a documented rule.
- [ ] #3 Frontmatter strictness, Markdown option defaults (Unsafe/WithAttribute/highlighting), and map-root/struct data behavior are settled with migration consequences.
- [ ] #4 Site build hooks/blocks and export/preview parity (including whether gen docs applies hooks/blocks) are defined without path-specific pipeline exceptions.
- [ ] #5 The implementation sequence and what stays in m-12 (directory-scoped Lua scripts) are explicit; doc-10/doc-11 links are updated.
<!-- AC:END -->
