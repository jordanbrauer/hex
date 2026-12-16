---
id: TASK-189
title: 'model: add schema, tags, reflection, naming, and catalog provider'
status: Done
assignee: []
created_date: '2026-12-16T21:58:00Z'
updated_date: '2026-12-16T22:15:00Z'
labels:
  - model
  - feature
milestone: m-14
dependencies:
  - TASK-187
  - TASK-188
ordinal: 189000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Build the transport-neutral hex/model core schema foundation: struct reflection into immutable cached ModelSchema, model/httpx/lua/cli/db/validate tag contract, declarative primary ID, field/relation/transient validation, and inflection-backed Laravel naming. Add model.Define[T]() default definitions plus hex/model/provider (app catalog provider and contribution seam). No transport imports, no descriptors required.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex/model reflects exported struct fields once into an immutable cached ModelSchema using standard reflect practices (no unsafe/runtime codegen/global mutable state); embedded fields, pointers, slices/maps, deterministic order, duplicate/invalid tag errors at registration.
- [x] #2 Tags follow the settled contract: model primary/readonly/transient/relations/skip; httpx/lua/cli/db surface names and - visibility; validate rules parsed into hex/validate/zog; json/yaml/toml untouched and never read.
- [x] #3 Exactly one ID field is declared with model:"primary" (no implicit ID/auto sugar); v1 persisted types (basic scalars, time.Time, []byte, nullable pointers, named string/int enum types) and slice rules (relations or transient only) reject unsupported kinds with clear errors.
- [x] #4 Laravel naming conventions via hex/str + jinzhu/inflection: plural snake_case tables/collections, singular snake_case foreign keys, singular alphabetical many-to-many pivots, explicit overrides; relation tag keys validated.
- [x] #5 model.Define[T]() with no descriptor works; hex/model/provider provides an app-level model catalog provider plus contribution helper; black-box tests cover reflection, tags, naming, relations/transients, invalid schemas, and provider registration; hex/model imports no web/lua/cli/mcp/provider adapters.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add hex/model schema metadata, tag parser, and reflection/caching.
2. Implement naming via hex/str/inflection and relation validation.
3. Add model.Define[T] and options/stubs.
4. Add hex/model/provider catalog provider and contribution helper.
5. Add black-box tests with testdata fixtures; run gofmt/vet/build/race/lint/architecture.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built hex/model core schema foundation and hex/model/provider catalog provider.

Key decisions/evidence:
- Standard reflect only, no unsafe/codegen/mutable globals; SchemaCache caches immutable schemas and build errors by reflect.Type; Definition caches via sync.Once; Catalog shares cache and preserves order. Embedded structs flatten deterministically with cycle detection; accessors return deep copies.
- Settled tags: model primary/readonly(immutable alias)/transient/relations/skip; httpx/lua/cli/db surface names and - visibility; validate rules parsed into ordered rules plus zog schemas through hex/validate. json/yaml/toml are never read (regression test). ValidationShape is keyed by Go field names for zog Struct parsing; pointer and named string/int enum schemas work via zog.Ptr and a runtime named-schema adapter.
- Exactly one model:"primary" string/integer ID required. Persisted v1 kinds (scalars, time.Time, []byte, single nullable pointers, named string/int enums) and transient slices/maps enforced; unsupported kinds, bad tags, duplicate field/surface names, invalid relations and unsupported validation rules fail registration with field-qualified errors.
- Naming via hex/str + jinzhu/inflection with embedded testdata/naming.json covering plural snake_case tables/collections, default singular FKs, singular alphabetical pivots, and explicit table/collection/pivot overrides. belongs_to FK keys must exist as persisted string/int fields.
- model.Define[T] works with no descriptor; Define options WithTable/WithCollection validate snake_case overrides. hex/model/provider binds *model.Catalog under "models" (custom Binding supported) and Contribute/ContributeTo append models during Boot regardless of registration order, with no container.Make in Register.
- Tests are black-box package model_test / provider_test, fixture under model/testdata/naming.json with //go:embed. hex/model imports only str/validate plus stdlib/zog; architecture test passes.

Verification: gofmt clean, go build ./..., go vet ./..., go test -race ./..., just lint (0 issues), architecture test pass. Independent reviewer round 2: 5/5 ACs pass, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added hex/model (schema metadata, tag parsing, reflection/caching, naming, validation integration, Define/catalog) and hex/model/provider (catalog provider + contribution helper) with black-box tests and testdata fixture.
Why: establishes the transport-neutral model schema/catalog foundation for ADR-0029 and unlocks TASK-190 actions/repository work.
Verification: gofmt clean, go build ./..., go vet ./..., go test -race ./..., just lint 0 issues, root architecture test passes; independent review 5/5 ACs, 0 blockers.
Risks: minimal options/action metadata left for TASK-190 by scope; user-facing docs/CONTEXT updates left to TASK-196; named-schema adapter relies on zog experimental schema API for runtime named types.
<!-- SECTION:FINAL_SUMMARY:END -->
