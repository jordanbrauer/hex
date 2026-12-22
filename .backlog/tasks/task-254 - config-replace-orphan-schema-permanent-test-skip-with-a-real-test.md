---
id: TASK-254
title: 'config: replace orphan-schema permanent test skip with a real test'
status: Done
assignee: []
created_date: '2026-12-21T19:55:00Z'
updated_date: '2026-12-22T01:37:00Z'
labels:
  - config
  - testing
milestone: m-1
dependencies: []
type: chore
ordinal: 254000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
config/schema_test.go TestSchema_orphanCueFailsLoad is a permanent t.Skip placeholder while config/schema.go documents that unknown/orphaned namespaces fail load.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 testdata schema for an unknown namespace makes config.Load fail with a canonical error; the t.Skip is removed.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add testdata/orphan-schema fixtures: a known namespace TOML plus an orphan.cue for an unknown namespace.
2. Replace TestSchema_orphanCueFailsLoad t.Skip in config/schema_test.go with a real black-box test asserting config.Load fails with the canonical orphan-schema error.
3. Verify with gofmt, go build, go vet, and go test -race ./...
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Replaced TestSchema_orphanCueFailsLoad's permanent t.Skip with a real black-box test. Added embedded fixtures config/testdata/orphan-schema/server.toml and orphan.cue (unknown namespace "orphan"); config.Load now asserted to fail with exact canonical error: config: schema orphan.cue references namespace "orphan" with no matching TOML file. No production code change required — existing loadSchemasFromSources already rejects schemas with no matching TOML namespace. Verification: gofmt -l . clean, go build ./..., go vet ./..., go test -race ./... all pass; lint/just check deferred to CI.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: config/schema_test.go; added config/testdata/orphan-schema/{server.toml,orphan.cue}. Why: remove permanent t.Skip placeholder and prove orphan schema rejection at config.Load. Verification: gofmt clean, go build, go vet, go test -race ./... all pass. Risks: none; asserts exact error string.
<!-- SECTION:FINAL_SUMMARY:END -->
