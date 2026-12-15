---
id: TASK-180
title: 'cli/docs: keep gen docs, export and preview on the unified pipeline'
status: To Do
assignee: []
created_date: '2026-12-15T17:43:00Z'
updated_date: '2026-12-15T17:52:00Z'
labels:
  - cli
  - docs
  - site
  - feature
milestone: m-13
dependencies:
  - TASK-178
  - TASK-179
type: feature
ordinal: 180000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Adapt hex gen docs, site/export and site/preview to the unified view/docs profile. The pipeline is a mechanism and is not tied to a repository directory: consumer docs can live anywhere. Preserve existing CLI defaults, flags, staged asset preservation, preview reload, and hook/block parity between served app and static export per TASK-176.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex gen docs preserves its existing CLI defaults and artifact contract while the unified pipeline remains path-agnostic for consumer docs.
- [ ] #2 Export and preview use the unified view/docs profile and agree on Markdown/frontmatter/theme/hook/block behavior; preview watches the relevant source files.
- [ ] #3 hex make docs scaffold and frontend embed patterns are updated where the source layout changes; no path-specific exceptions are added to the pipeline.
- [ ] #4 Tests cover export/preview parity, hooks/blocks in artifact/serve paths, asset preservation, flags/defaults and existing docs/example fixtures.
- [ ] #5 go test -race, just docs-site, just example-site, just lint/man-check and CI docs gates pass.
<!-- AC:END -->
