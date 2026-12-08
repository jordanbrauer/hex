---
id: TASK-147
title: 'docs: guide — cache and disk'
status: To Do
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T00:07:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 147000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Worked path for state and files: cache get/set/TTL/delete and eviction semantics; disk drivers, mounts, DSNs (`<driver>://<mount>/<path>`), local vs S3/MinIO through the same interface, Lua handles, and testing with temp roots. Link to cache/disk reference.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Guide covers cache and disk end-to-end with verified local examples and the DSN/mount model.
- [ ] #2 Explains default disk vs named mounts and the Disk interface boundary.
- [ ] #3 Links/style/build/search correct.
- [ ] #4 Independent reviewer verifies claims.
<!-- AC:END -->
