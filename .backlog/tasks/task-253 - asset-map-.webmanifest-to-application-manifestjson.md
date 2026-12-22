---
id: TASK-253
title: 'asset: map .webmanifest to application/manifest+json'
status: To Do
assignee: []
created_date: '2026-12-21T19:55:00Z'
updated_date: '2026-12-22T02:51:00Z'
labels:
  - asset
milestone: m-25
dependencies: []
type: bug
ordinal: 253000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
asset/asset.go contentType has no .webmanifest case and falls back to text/plain, so served manifests are sent with the wrong content type (noted as a known limitation in TASK-75).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 asset.contentType(".webmanifest") returns application/manifest+json; asset_test.go asserts it.
<!-- AC:END -->
