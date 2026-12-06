---
id: TASK-85
title: 'Icebox: generator option matrix (scss, react, vue, jade, jest)'
status: To Do
assignee: []
created_date: '2026-12-06T19:21:00Z'
labels:
  - icebox
  - scaffolder
milestone: m-1
dependencies: []
ordinal: 85000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Groom finding F30 / decision-11 §3. The frontend generator currently supports tailwind + alpine-htmx + gohtml + vitest. Future axes named in decision-11 but untracked: styling (scss), interactivity (react, vue), templating (pug/jade, blocked on TASK-61), testing (jest), bundler (vite). Icebox until a consumer needs one; each lands as a FileSpecs/validation extension plus golden tests.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Promoted to a real task only when a consumer demands a specific option.
- [ ] #2 Path noted: makefrontend.FileSpecs + Options.Validate extension points.
<!-- AC:END -->
