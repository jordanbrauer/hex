---
id: TASK-120
title: 'disk: Lua multi-disk selection'
status: Done
assignee: []
created_date: '2026-12-07T18:39:00Z'
updated_date: '2026-12-07T23:46:00Z'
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
- [x] #1 Disk and container APIs are unchanged: disk.<name>, default disk, and disk.Disk stay as they are; provider still builds every configured disk at Register.
- [x] #2 Provider binds a mount resolver with Default/Disk(name)/Resolve(dsn); DSNs use <driver>://<disk-name>/<path>, validate the disk and driver, reject unknown/mismatched/escaping refs, and plain paths use the default disk.
- [x] #3 Lua keeps the default-disk functions and adds disk.mount(name) handles for named disks; generated stub documents the handle; unknown mounts return the (nil, message) tuple.
- [x] #4 Tests: multiple configured disks (local roots via Backend or fixtures), DSN resolution/mismatch/escape, unknown mount, Lua handle operations, provider soft no-op without a shared lua env; Teal type-check.
- [x] #5 Generated stub + hex.3/lua-check clean; docs updated. No new dependencies; gofmt/vet/race/lint green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add disk.Mount/Mounts resolver in hex/disk (Default, Disk(name), Resolve(dsn) -> disk+path; NewMounts validates the config) with sentinel errors, and black-box tests for resolution/mismatch/unknown/escape/default-path.
2. Wire disk/provider: bind "disk.mounts" from the same [disks.*] config (driver per disk), install the Lua module with the default + mounts, keep disk.<name>/disk bindings unchanged; add provider tests (two disks, driver mismatch, unknown, escape, reserved name, CUE layering, soft no-op).
3. Extend hex/disk/lua: disk.mount(name) returns a handle table (same 7 ops) via a handle-scoped descriptor, unknown mount -> (nil, message); module.md + docs/mount.md + docs/disk_handle.md; Lua + Teal tests.
4. Regenerate disk.d.tl and hex.3, update provider/package docs and CONTEXT, run gofmt/build/vet/race/just examples/lua-check/man-check/lint.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built: hex/disk/mounts.go (Mount, Mounts; NewMounts validates default/name/driver/disk/duplicates; Default/Disk/Resolve; DSN <driver>://<mount>/<path> with case-insensitive scheme match, ErrUnknownMount/ErrDriverMismatch/ErrInvalidPath, plain path -> default, no fallback, no runtime remounting). disk/provider binds "disk.mounts" from the same [disks.*] config and records each entry's driver (default "local"); "mounts" is a reserved disk name; disk.<name>/disk bindings and disk.Disk unchanged. disk/lua keeps the seven default-disk functions and adds disk.mount(name) via a scoped descriptor reloaded as a handle table (same seven ops, no mount member); generated disk_handle record + mount function in the stub/catalog, no hand-written .d.tl. Widened disk.cue driver to string so Backend-supplied s3/minio drivers validate. Docs: package docs, module.md, docs/mount.md, docs/disk_handle.md, CONTEXT.md Mount entry, hex.3.

Tests: disk/mounts_test.go (DSN success/cleaning, unknown/mismatch/absolute/traversal/empty path, nil+zero-value resolver, concurrent use), provider_test.go (two configured disks with different drivers via Backend + real config, disk.mounts binding, DSN table, reserved name, CUE layering with s3 driver, Lua named handle isolation, soft no-op without lua env), disk/lua/lua_test.go (handle ops/url/list optional/delete per disk, default API unchanged, unknown mount, no-resolver tuple, handle error tuple, handle has no mount, record mirrors module signatures), Teal sample exercises all handle ops. Stub/man regenerated.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: new disk.Mounts resolver over configured disks with <driver>://<disk>/<path> DSNs; provider binds disk.mounts and installs disk.mount handles; generated Teal stub/manpage updated; docs and CONTEXT vocabulary added.
Why: Go and Lua callers can address any configured disk by name/DSN without hard-coding container keys or reconfiguring at runtime, and driver mismatches cannot silently route writes to the wrong backend.
Verification: gofmt clean; go build/vet; go test -race (100 packages); just examples; go run ./cmd/hex gen lua/gen man idempotent (lua-check/man-check clean after commit); GOTOOLCHAIN=go1.26.11 golangci-lint 0 issues. Independent reviewer: two rounds, all 5 ACs PASS, 0 blocking findings (round 1 found the CUE driver schema, fixed and regression-tested).
Risks: a disk named "mounts" is now a boot error (reserved binding); mount names case-sensitive while DSN schemes are not; zero-value Mounts is unusable by design.
<!-- SECTION:FINAL_SUMMARY:END -->
