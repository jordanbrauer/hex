---
id: TASK-189
title: 'model: add schema, tags, reflection, naming, and catalog provider'
status: To Do
assignee: []
created_date: '2026-12-16T21:58:00Z'
updated_date: '2026-12-16T21:58:00Z'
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
- [ ] #1 hex/model reflects exported struct fields once into an immutable cached ModelSchema using standard reflect practices (no unsafe/runtime codegen/global mutable state); embedded fields, pointers, slices/maps, deterministic order, duplicate/invalid tag errors at registration.
- [ ] #2 Tags follow the settled contract: model primary/readonly/transient/relations/skip; httpx/lua/cli/db surface names and - visibility; validate rules parsed into hex/validate/zog; json/yaml/toml untouched and never read.
- [ ] #3 Exactly one ID field is declared with model:"primary" (no implicit ID/auto sugar); v1 persisted types (basic scalars, time.Time, []byte, nullable pointers, named string/int enum types) and slice rules (relations or transient only) reject unsupported kinds with clear errors.
- [ ] #4 Laravel naming conventions via hex/str + jinzhu/inflection: plural snake_case tables/collections, singular snake_case foreign keys, singular alphabetical many-to-many pivots, explicit overrides; relation tag keys validated.
- [ ] #5 model.Define[T]() with no descriptor works; hex/model/provider provides an app-level model catalog provider plus contribution helper; black-box tests cover reflection, tags, naming, relations/transients, invalid schemas, and provider registration; hex/model imports no web/lua/cli/mcp/provider adapters.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Define ModelSchema/field/relation/action metadata and tag parser in hex/model. 2. Implement cached reflection validation and naming via hex/str/inflection. 3. Implement model.Define[T] default definition and settings. 4. Add hex/model/provider catalog + contribution seam. 5. Black-box tests/fixtures and architecture check; docs sync later.
<!-- SECTION:PLAN:END -->
