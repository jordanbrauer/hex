---
id: TASK-192
title: 'model: add make model generator and basic SQL adapter scaffolding'
status: Done
assignee: []
created_date: '2026-12-16T21:58:00Z'
updated_date: '2026-12-16T23:35:00Z'
labels:
  - model
  - cli
  - generator
  - feature
milestone: m-14
dependencies:
  - TASK-190
  - TASK-191
ordinal: 192000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add code-first hex make model generation matching Laravel/Rails/Phoenix conventions and the hexagonal layout: domain/<model> struct+tags/hooks and repository port, raw SQL up/down migrations, basic SQL adapter in infrastructure/<dialect> (via flag or make adapter integration), and app/provider/models.go catalog registration. Generated code is editable source; no query DSL/filtering/relations DSL; naming uses hex/str/inflection.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex make model <name> generates domain/<name>/<name>.go and repository.go, raw SQL migrations, and app/provider/models.go registration (idempotent marker-safe) using inflection naming and declarative primary tag.
- [x] #2 Adapter generation (flag and/or existing make adapter integration) emits infrastructure/<dialect>/<name>_repository.go with basic CRUD mapping db tags; generated code compiles and uses repository port only (no adapter in domain).
- [x] #3 Generated migrations are raw SQL files (create/drop table with columns/PK/timestamps/FK basics where relations exist), standalone and hand-editable; no runtime model introspection for migrations.
- [x] #4 Generator supports basic options (fields/relations or clear prompts/flags, migration/table overrides, dry-run/format/force via existing generator conventions) and does not add a descriptor-only runtime; existing make domain/adapter behavior remains compatible.
- [x] #5 Unit/golden tests cover generated files, compilation, marker wiring, rollback/force/dry-run, naming, and command help/manpages updated; just examples/race/lint gates pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add model generator spec/parser (fields, relations, table/dialect/adapter/migration options) with naming/inflection and validation.
2. Add embedded templates for domain model/port, raw SQL migrations, provider catalog, and SQL adapter; add model blueprint metadata.
3. Wire `hex make model` command with preflight, marker-safe catalog/boot wiring, force/dry-run/json reporting, and register it in make group.
4. Add black-box tests in cmd/hex/app/command/make covering generated files, compile/runtime schema, naming/pivots/migrations, adapter placement, dry-run/force/preflight/markers, and help flags; update make_test generator list and markers reference.
5. Regenerate docs/man and update CLI man intro/docs tests; run gofmt, vet, build, targeted + race tests, lint/man-check/arch.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built code-first `hex make model <name>` generator with repeatable --field/--relation parsing, --table/--adapter/--dialect/--migration toggles, shared --dry-run/--force/--format, preflight conflict/marker validation, and idempotent marker wiring (app/provider/models.go // hex:models and app/boot.go // hex:providers).

Key decisions/evidence:
- Generated domain/<pkg>/<pkg>.go uses model:"primary" ID, explicit db column tags, validate rules validated against field kinds mirroring hex/model/validation.go, relation tags, and readonly timestamps; repository.go defines the CRUD Repository port and hex/errors CodeNotFound ErrNotFound.
- Raw SQL up/down migrations emit columns, PK, timestamps, belongs_to FK references, and many_to_many pivot tables with composite PKs and drop ordering; no runtime model introspection/imports. Migration versions bump past existing database/migrations prefixes so sequential models generated in the same second stay unique and golang-migrate compatible.
- Optional --adapter sqlite|postgres emits infrastructure/<dialect>/<pkg>_repository.go implementing basic CRUD with dialect placeholders, nested/nullable scan handling, and the domain port assertion; no SQL/adapter imports in the domain. Existing make domain/adapter/controller behavior untouched.
- Model catalog is created on first use or updated above // hex:models with aliased domain imports for collisions (e.g. model package named model), and provider.Models() is wired above // hex:providers. Missing markers degrade to printed snippets; unwireable markers fail preflight before any writes.
- Tests in cmd/hex/app/command/make/model_test.go (black-box make_test) cover files/format, generated-project compile + runtime model.Define, SQLite migration up/down + adapter CRUD via embedded testdata/model/generated_check_test.go, naming/inflection/table override, relations/pivots/FKs, duplicate timestamps, marker idempotency/snippets/preflight, dry-run/force/conflicts/invalid options, toggles, and help/flags. make_test generator list and manpage docs updated.
- Verification: gofmt clean, go build ./..., go vet ./..., go test -race ./... all pass; golangci-lint run ./... 0 issues; just arch pass; just examples pass; generated docs/man matches go run ./cmd/hex gen man (just lint man-check only diffs the intentional uncommitted docs/man during verification).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added hex make model generator command, field/relation/validation spec parsing, embedded templates for model/port/raw SQL migrations/provider catalog/SQLite+Postgres CRUD adapter, preflight/marker wiring, tests + testdata runtime fixture, make group/docs/man updates.
Why: provides ADR-0029 code-first model scaffolding with hexagonal domain/port/infrastructure layout, raw SQL migrations, and marker-safe catalog registration for TASK-195/196.
Verification: gofmt clean, go build ./..., go vet ./..., go test -race ./... pass; golangci-lint 0 issues; just arch + just examples pass; manpages regenerated and verified; generated projects compile and run model.Define/migrations/SQLite CRUD in temp modules.
Review: round 2 reviewer verdict 5/5 ACs PASS, 0 blocking findings. Risks: generated adapter is not auto-bound into a provider (left to consumer slice); user-facing model docs/CONTEXT/example app deferred to TASK-196/195.
<!-- SECTION:FINAL_SUMMARY:END -->
