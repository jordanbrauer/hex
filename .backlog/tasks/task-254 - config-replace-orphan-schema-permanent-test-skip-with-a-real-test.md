---
id: TASK-254
title: 'config: replace orphan-schema permanent test skip with a real test'
status: To Do
assignee: []
created_date: '2026-12-21T19:55:00Z'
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
- [ ] #1 testdata schema for an unknown namespace makes config.Load fail with a canonical error; the t.Skip is removed.
<!-- AC:END -->
