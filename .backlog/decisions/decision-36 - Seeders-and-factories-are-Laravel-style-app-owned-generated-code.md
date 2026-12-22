---
id: decision-36
title: Seeders and factories are Laravel-style app-owned generated code
date: '2026-12-22T02:54:00Z'
status: accepted
---
## Context

Typical-app parity needs deterministic database fixtures for development and tests. The model layer has domain repository ports, generated SQL infrastructure adapters, and raw SQL migrations, but no seeding or factory convention. Hex's generator-first ethos and Laravel's database layer point to the obvious placement: app-owned generated Go code in `database/factories` and `database/seeders`, not a hidden framework ORM runtime.

Laravel factories rely on Faker for realistic default values. Go has a mature equivalent, `github.com/brianvoe/gofakeit/v7`; use it rather than hand-rolling fake-data generators.

`TASK-265.6` tracked the open placement question from doc-18. The owner settled it as Laravel style with gofakeit.

## Decision

Adopt Laravel-style app-owned seeders and factories generated into the consumer app's `database/` tree; no new framework runtime package.

- **Placement:** factories live in `database/factories` and seeders in `database/seeders`. `hex make factory <name>` and `hex make seeder <name>` generate app-owned Go files; `hex init` scaffolds `database/seeders/database_seeder.go`. The code imports the app's domain models/ports and existing `hex` packages directly. Do not add a `hex/model/factory`, `hex/db/seed`, or similar runtime package.
- **Factories:** a generated factory is a concrete typed builder for one model. It exposes defaults via `Definition()`, named/fluent states (`State`/mutators), `Count(n)`, `Make()` for unpersisted values, and `Create(ctx)` for persistence through the model's repository port or an injected create function. Realistic default values use gofakeit (`github.com/brianvoe/gofakeit/v7`); the factory owns a seeded `gofakeit.Faker`/seed option so tests are deterministic, while explicit `Definition()` values and states override generated values. Unique fields use gofakeit unique helpers or a factory sequence.
- **Seeders:** a generated seeder is a concrete app-owned type with a `Run(ctx, deps)` entry point. Seeders compose through a generated `DatabaseSeeder` that calls child seeders explicitly, mirroring Laravel's `DatabaseSeeder`; seeders use factories and repositories, never raw ad-hoc SQL unless they choose to.
- **Running:** the generated app exposes a `seed` command wired above the existing `// hex:commands` marker; it boots the app container, resolves the database/repositories, and runs `DatabaseSeeder`. It runs after migrations and does not seed automatically on boot. Tests invoke the same seeder or factory code directly (`hextest` harness may help, but no separate test-only factory implementation).
- **Generator wiring:** `hex make factory` requires or infers `--model` and scaffolds the typed factory; `hex make seeder` scaffolds a seeder and registers it with `DatabaseSeeder`; `hex make model` does not silently create factories/seeders. The app's `seed` command and seeder files are first-class generated code, not framework-hidden magic.
- **Scope:** gofakeit is the single added fixture-data dependency; no custom Faker implementation, no automatic seeding on boot, no factory/seeder framework runtime package, and no relation-write magic beyond the repository write methods. Relation writes remain separate.

## Consequences

- Typical apps get Laravel-familiar `database/factories` and `database/seeders` with Go-native generated structs and explicit repository dependencies.
- Factories and seeders stay app-owned and debuggable; upgrading hex does not hide database fixture behavior in a framework package.
- The scaffolder grows `make factory`, `make seeder`, the `hex init` database seeder stub, and the generated `seed` command. Generator tests and docs must cover markers and generated output.
- The parity fixture app seeds through the same generated pattern and proves the path end to end; `hextest` can invoke seeders for isolated test databases.
- Generated factories import gofakeit directly; the dependency is justified by Laravel-style DX, pure Go, and avoiding hand-rolled fake-data generators. Apps can edit generated factories or replace gofakeit with explicit values/states.
- Factory/seeder API remains concrete app code; apps can edit generated files freely and bypass factories with direct repository/SQL code when needed.

## Links

- [doc-18 Typical-app parity scope](../docs/specs/typical-app-parity/doc-18%20-%20Typical-app-parity-scope.md)
- [decision-35](decision-35%20-%20Persistence-reads-use-a-chainable-model-query-builder-over-repository-ports.md) — repository ports and model read builder
- `TASK-265.6` — placement spike (resolved by this record)
- `TASK-265.7` — seeder/factory implementation
- `TASK-268.2` — seeder/factory generators
- Laravel database seeding and model factories conventions
- [gofakeit](https://github.com/brianvoe/gofakeit) — Go fake-data generator used by generated factories

