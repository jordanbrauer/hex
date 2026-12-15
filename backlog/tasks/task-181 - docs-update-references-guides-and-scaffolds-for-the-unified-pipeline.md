---
id: TASK-181
title: 'docs: update references, guides and scaffolds for the unified pipeline'
status: To Do
assignee: []
created_date: '2026-12-15T17:43:00Z'
updated_date: '2026-12-15T17:52:00Z'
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
- [ ] #1 Reference pages describe the unified view Page/Markdown/frontmatter/template pipeline and distinguish pipeline mechanism from repository source/output layout.
- [ ] #2 Site hooks/blocks, template expressions in .md, frontmatter rules, map-root data and migration notes are documented without stale duplicate-pipeline claims.
- [ ] #3 Existing docs-site search/graph/index links and example-site artifacts remain green; generated manpages are updated only when CLI help changes.
- [ ] #4 hex make docs/frontend and example scaffolds still produce the documented source layout.
<!-- AC:END -->
