---
id: TASK-265.7
title: Implement Laravel-style app-owned seeders and factories
status: Done
assignee: []
created_date: '2026-12-22T02:51:00Z'
updated_date: '2026-12-22T19:26:00Z'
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
Implement decision-36 as a reference app-owned implementation in examples/widgets plus docs/tests: Laravel-style factories in database/factories, seeders in database/seeders composed by DatabaseSeeder, a seed command wired above // hex:commands that boots the app and runs DatabaseSeeder after migrations, factories using gofakeit/v7 for realistic deterministic defaults, and no framework runtime package. cmd/hex generators and init scaffolding are TASK-268.2; this ticket proves the concrete app pattern and API they generate.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 examples/widgets gains a typed app-owned widget factory under database/factories exposing Definition(), State/mutator, Count(n), Make(), and Create(ctx) through the domain repository; defaults use gofakeit/v7 with a seeded deterministic Faker/seed option and unique helpers/sequences; black-box tests cover all operations.
- [x] #2 examples/widgets gains concrete seeders under database/seeders with Run(ctx, deps), a DatabaseSeeder that composes child seeders explicitly, and a seed command wired above // hex:commands that boots the app, resolves repositories, and runs after migrations; widget tests/fixtures use the same seeder/factory code directly.
- [x] #3 Reference/guides document factories, gofakeit defaults/seed overrides, seeders, deterministic test data, and the seed command; no framework runtime package is added; gofakeit dependency is wired in examples/widgets; just check passes.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add typed database/factories widget factory with gofakeit seeded defaults, states, count, make/create and black-box tests
2. Bind widget_repository in ModelsProvider, add database/seeders (WidgetSeeder, DatabaseSeeder), seed command wired above // hex:commands, and tests using same seeder/factory code
3. Update examples/widgets README and guides for factories, seeders, gofakeit seed overrides, deterministic test data, seed command
4. Run go mod tidy in examples/widgets and all gates (gofmt, build, vet, race, just examples, just check, git diff --check)
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Added reference app-owned widget factory, seeders, DatabaseSeeder, and seed command in examples/widgets with gofakeit/v7 seeded defaults, repository persistence, deterministic tests, and guides/README documentation; no framework runtime package.
<!-- SECTION:NOTES:END -->

## Comments

<!-- COMMENTS:BEGIN -->
created: 2026-12-22T19:18:00Z

---

Driver scope clarification: TASK-265.7 delivers the concrete reference implementation in examples/widgets + docs/tests; TASK-268.2 turns this pattern into cmd/hex generators and init scaffolding.

---
<!-- COMMENTS:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: examples/widgets gains database/factories widget factory, database/seeders widget+DatabaseSeeder, app/command/seed.go wired above // hex:commands, lazy widget_repository binding, gofakeit/v7 dependency, tests using same factory/seeder code, and docs. Why: decision-36 reference implementation for app-owned fixtures. Verification: gofmt clean, go build, go vet, go test -race, just examples, just check, git diff --check, widgets module tests. Risks/follow-ups: Create persists per row without transaction; repeated seed runs against persistent DB collide deterministic IDs unless seed/explicit IDs vary; cmd/hex generators/init are TASK-268.2.
<!-- SECTION:FINAL_SUMMARY:END -->
