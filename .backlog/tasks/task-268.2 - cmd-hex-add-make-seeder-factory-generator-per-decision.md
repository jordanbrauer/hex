---
id: TASK-268.2
title: >-
  cmd/hex: add Laravel-style make factory/seeder generators and seed command
  scaffold
status: To Do
assignee: []
created_date: '2026-12-22T02:51:00Z'
updated_date: '2026-12-22T02:55:00Z'
labels: []
milestone: m-25
dependencies:
  - TASK-265.7
references:
  - cmd/hex
documentation:
  - decision-36
parent_task_id: TASK-268
priority: medium
type: enhancement
ordinal: 283000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Generate app-owned Laravel-style database fixtures per decision-36: hex make factory (using gofakeit/v7 defaults), hex make seeder, hex init DatabaseSeeder, and the generated seed command wired above // hex:commands.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex make factory <name> --model=<model> generates a typed factory under database/factories supporting Definition, State/mutator, Count, Make, and Create with gofakeit/v7 seeded defaults; generator tests cover output, markers, and compile.
- [ ] #2 hex make seeder <name> generates a seeder under database/seeders and registers it with DatabaseSeeder; hex init scaffolds database/seeders/database_seeder.go and app/command/seed.go wired above // hex:commands.
- [ ] #3 Generated files compile and pass example/scaffolder tests including gofakeit dependency wiring; help text, docs, and regenerated manpages stay in sync under just check.
<!-- AC:END -->
