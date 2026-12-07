---
id: TASK-61
title: Adopt the maintained Joker/jade fork when published
status: To Do
assignee: []
created_date: '2026-12-05T17:10:00Z'
updated_date: '2026-12-07T17:12:00Z'
labels:
  - feature
  - wiki
  - view
  - icebox
milestone: m-3
dependencies:
  - TASK-114
ordinal: 61000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The maintainer forked github.com/Joker/jade to fix the v1.1.3 codegen bugs that block Jade themes (each never binds loop vars: {{/* _, s */}}{{ range .List }}; refs need $ prefixes; raw actions swallowed). When the fork is published: (1) swap the import in hex/view/jade (+ go.mod) and record the dependency justification per policy; (2) verify loops compile and round-trip (range var binding, $-prefixed refs, nested loops, if/else inside each); (3) convert the default wiki theme to Jade with extends/block layout inheritance replacing the {{define}} partials, keeping the same view models; (4) add a loop-bearing .jade theme test in wiki/render; (5) update decision-9 (its 'default theme stays html/template' clause is the part being superseded) and the wrapped-libraries reference. decision-9's view-engine seam is already in place, so this is additive.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Verified 2026-12-07: jordanbrauer/jade exists as a fork of Joker/jade, but its last push is 2023-12-25 and the visible commits are upstream merges only - no commits fixing the v1.1.3 each/ref bugs. Trigger not evidenced; stays parked until the maintained fork (or branch) with the fixes is confirmed.
<!-- SECTION:NOTES:END -->
