---
id: TASK-144
title: 'docs: guide — configuration and environments'
status: To Do
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T00:07:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 144000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
How config layering works in practice: env vars, TOML/CUE, provider embedded defaults, secrets boundaries, environment taxonomy/aliases, and per-environment examples (local/test/CI/staging-like). Link to config/env/featureflag reference.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Guide covers layering order, env overrides, validation and pitfalls with verified examples.
- [ ] #2 Includes a worked local/test/production example without implying staging is a canonical environment.
- [ ] #3 Links/style/build/search correct.
- [ ] #4 Independent reviewer verifies claims.
<!-- AC:END -->
