---
id: TASK-120
title: 'disk: Lua multi-disk selection'
status: To Do
assignee: []
created_date: '2026-12-07T18:39:00Z'
updated_date: '2026-12-07T23:34:00Z'
labels:
  - lua
  - disk
  - feature
milestone: m-8
dependencies:
  - TASK-106
ordinal: 120000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Design (2026-12-07): the Disk interface and container bindings do not change. hex/disk/provider already reads [disks.*] and dynamically registers disk.<name> plus the default disk; this ticket adds a mount/resolver registry built from the same config and Lua access to named disks.

DSN: <driver>://<disk-name>/<path>, e.g. s3://media/avatars/42.png (MinIO locally, S3 in prod via the same driver/config), local://uploads/backup.zip. The authority is the configured disk/mount name, the scheme must match that disk's configured driver, and unknown disks/driver mismatches/path escapes are errors. A plain relative path keeps using the default disk. Provider binds a resolver (e.g. disk.mounts) with Default()/Disk(name)/Resolve(dsn) -> (Disk, relative path); no runtime remounting. The Lua module keeps its default-disk API and gains disk.mount(name) returning a handle table (get/put/delete/exists/list/url/size) backed by the named disk; generated stub records the handle. Provider install remains Register-time and soft no-op without a shared lua env.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Disk and container APIs are unchanged: disk.<name>, default disk, and disk.Disk stay as they are; provider still builds every configured disk at Register.
- [ ] #2 Provider binds a mount resolver with Default/Disk(name)/Resolve(dsn); DSNs use <driver>://<disk-name>/<path>, validate the disk and driver, reject unknown/mismatched/escaping refs, and plain paths use the default disk.
- [ ] #3 Lua keeps the default-disk functions and adds disk.mount(name) handles for named disks; generated stub documents the handle; unknown mounts return the (nil, message) tuple.
- [ ] #4 Tests: multiple configured disks (local roots via Backend or fixtures), DSN resolution/mismatch/escape, unknown mount, Lua handle operations, provider soft no-op without a shared lua env; Teal type-check.
- [ ] #5 Generated stub + hex.3/lua-check clean; docs updated. No new dependencies; gofmt/vet/race/lint green.
<!-- AC:END -->
