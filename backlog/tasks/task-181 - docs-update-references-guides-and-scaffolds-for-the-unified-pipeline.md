---
id: TASK-181
title: 'docs: update references, guides and scaffolds for the unified pipeline'
status: To Do
assignee: []
created_date: '2026-12-15T17:43:00Z'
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
Update user-facing documentation and generated scaffolds after the unified pipeline lands: view reference (Page model, Markdown/frontmatter, template expressions), site engine/render/hooks references, content reference, docs-site guide, CLI gen docs docs, CONTEXT/README, docs/wiki and examples/wiki examples, and hex make docs/frontend templates where the source layout changed.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Reference pages describe the unified view Page/Markdown/frontmatter/template pipeline and clearly separate docs/man from docs/wiki and dist/wiki artifacts.
- [ ] #2 Site hooks/blocks, template expressions in .md, frontmatter rules, map-root data and migration notes are documented without stale duplicate-pipeline claims.
- [ ] #3 docs/wiki search/graph/index links and docs-site/example-site artifacts remain green; generated manpages are updated only for CLI help changes.
- [ ] #4 hex make docs/frontend and example scaffolds still produce the documented source layout.
<!-- AC:END -->
