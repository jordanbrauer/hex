---
id: TASK-158
title: 'asset: add disk-backed Source and URLBase resolution'
status: To Do
assignee: []
created_date: '2026-12-11T20:02:00Z'
labels:
  - asset
  - frontend
milestone: m-11
dependencies: []
type: feature
ordinal: 158000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
hex/asset currently requires an fs.FS and examples use os.DirFS directly, bypassing hex/disk and the container. Add a narrow read Source that disk.Disk satisfies, retain an fs.FS adapter for embedded/theme files, and make URL resolution deterministic with Prefix plus an optional URLBase.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 asset.New accepts a Source with Get/Reader/Size/LastModified plus an fs.FS adapter; disk.Disk can be used without os.DirFS.
- [ ] #2 URL resolves URLBase + Prefix + manifest-or-passthrough path deterministically; there is no implicit disk.URL fallback.
- [ ] #3 Handler preserves cache, MIME, HEAD, traversal and manifest behavior using the new Source.
- [ ] #4 Manifest resolution and prefix/immutable behavior are covered by tests.
- [ ] #5 gofmt, vet, build, race tests and docs for the asset contract are green.
<!-- AC:END -->
