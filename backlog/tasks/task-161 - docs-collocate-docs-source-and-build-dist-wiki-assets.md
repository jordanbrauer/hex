---
id: TASK-161
title: 'docs: collocate docs source and build dist/wiki/assets'
status: To Do
assignee: []
created_date: '2026-12-11T20:02:00Z'
updated_date: '2026-12-11T20:56:00Z'
labels:
  - docs
  - frontend
milestone: m-11
dependencies:
  - TASK-162
type: feature
ordinal: 161000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Move the docs project to the agreed collocated shape: docs/wiki/{content,theme,resources,package.json} next to docs/man. The docs frontend builds directly into dist/wiki/assets; docs/wiki/public disappears. Keep the final docs artifact at dist/wiki and update CI/release paths.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 docs/wiki contains content, theme, resources and frontend config; docs/wiki/public is gone.
- [ ] #2 The docs frontend emits dist/wiki/assets and the docs site builds to dist/wiki without a separate frontend intermediate directory.
- [ ] #3 Site CI, release packaging, site.toml and just recipes use the new paths.
- [ ] #4 docs/wiki and examples/wiki follow the same layout where applicable.
- [ ] #5 docs-site/example-site builds, artifact assertions, gofmt/vet/race tests and docs checks are green.
<!-- AC:END -->
