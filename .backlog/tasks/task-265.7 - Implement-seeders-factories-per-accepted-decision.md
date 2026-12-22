---
id: TASK-265.7
title: Implement Laravel-style app-owned seeders and factories
status: To Do
assignee: []
created_date: '2026-12-22T02:51:00Z'
updated_date: '2026-12-22T02:55:00Z'
labels: []
milestone: m-25
dependencies:
  - TASK-265.5
documentation:
  - decision-36
parent_task_id: TASK-265
priority: medium
type: feature
ordinal: 278000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Implement decision-36 in apps and testing: Laravel-style app-owned factories in database/factories and seeders in database/seeders, composed by DatabaseSeeder and run by a generated seed command after migrations; factories use gofakeit/v7 for realistic deterministic defaults; no framework runtime package.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Generated factories provide typed Definition(), State/mutator, Count, Make, and Create through the domain repository or injected create function; default fields use gofakeit/v7 with seeded deterministic instances and unique helpers/sequences, and black-box tests cover all of them.
- [ ] #2 Seeders expose Run, DatabaseSeeder composes child seeders explicitly, and the generated seed command boots the app, resolves repositories, and runs after migrations; hextest/fixture tests use the same seeder code.
- [ ] #3 Reference/guides document factories, gofakeit defaults/seed overrides, seeders, deterministic test data, and the seed command; no framework runtime package is added; just check passes.
<!-- AC:END -->
