---
id: TASK-167
title: 'site: support site.toml redirect declarations'
status: To Do
assignee: []
created_date: '2026-12-12T00:05:00Z'
labels:
  - site
  - feature
milestone: m-3
dependencies:
  - TASK-154
type: feature
ordinal: 167000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
TASK-154 added per-entry redirect_from and programmatic site.Options.Redirects, but not a config-file form. Add explicit [[redirects]] declarations to site.toml for moves that cannot live on the target entry (for example a section landing or generated page), and validate them with the same collision/target rules.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 site.toml supports a documented [[redirects]] declaration with source and target fields.
- [ ] #2 Configured redirects go through the same normalization, collision, reserved-route and target validation as frontmatter redirects.
- [ ] #3 Serve and static build produce the same 301/redirect artifacts for config and frontmatter mappings.
- [ ] #4 Config redirects are excluded from content indexes and wikilink resolution.
- [ ] #5 Tests cover valid config redirects, duplicate/collision/missing-target failures, serve and static build; docs updated.
<!-- AC:END -->
