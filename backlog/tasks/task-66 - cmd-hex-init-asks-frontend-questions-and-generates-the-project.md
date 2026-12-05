---
id: TASK-66
title: 'cmd/hex: init asks frontend questions and generates the project'
status: In Progress
assignee: []
created_date: '2026-12-05T18:09:00Z'
updated_date: '2026-12-05T18:12:00Z'
labels:
  - feature
  - scaffolder
milestone: m-4
dependencies:
  - TASK-65
ordinal: 66000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
hex init --web (or the web flavour generally) asks the same four question groups as `hex make frontend` (styling, interactivity, templating, testing; defaults tailwind + alpine/htmx + go-html + vitest), then runs the same generation machinery so init and make cannot drift. Scaffolded app boots with assets wired. Tests: golden scaffold trees for the option matrix (at least the defaults plus jade/jest variants).
<!-- SECTION:DESCRIPTION:END -->
