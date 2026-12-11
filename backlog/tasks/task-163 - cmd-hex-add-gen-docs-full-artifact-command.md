---
id: TASK-163
title: 'cmd/hex: add gen docs full-artifact command'
status: To Do
assignee: []
created_date: '2026-12-11T20:02:00Z'
updated_date: '2026-12-11T20:02:00Z'
labels:
  - cli
  - docs
  - frontend
milestone: m-11
dependencies:
  - TASK-162
type: feature
ordinal: 163000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add the app-facing gen docs command. It should read the app docs source, generate reference entries when available, render the site and write the complete dist/wiki artifact. Keep hex/site as the library and site provider for live serving; do not add a separate hex docs build command.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex gen docs --out dist/wiki produces the complete static docs artifact, including index, entries, assets, search-index.json and graph.json.
- [ ] #2 gen docs is hidden in the hex CLI and available to consumer apps through the reusable gen group.
- [ ] #3 The command composes the site renderer and docs source without a second generic docs pipeline.
- [ ] #4 Tests build a fixture site and assert the artifact; installed-binary/repo-only behavior is documented.
- [ ] #5 gofmt, vet, build, race tests, docs-site and example-site are green.
<!-- AC:END -->
