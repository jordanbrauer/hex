---
id: TASK-92
title: 'hex/content: disk-backed content source (icebox)'
status: To Do
assignee: []
created_date: '2026-12-06T21:13:00Z'
updated_date: '2026-12-06T21:18:00Z'
labels:
  - icebox
  - content
milestone: m-1
dependencies: []
references:
  - docs/adr/0019-hex-content.md
type: feature
ordinal: 92000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Follow-up consequence of ADR-0019 (untracked until TASK-83). Today `content.Loader.Source` is an `fs.FS` and `content/provider.Provider.Source` is a provider field, so a consumer whose content lives on a named `hex/disk` Disk has to bridge it to an `fs.FS` itself — and the `Disk` interface (disk/disk.go) exposes no root/FS view, so every driver, present or future, inherits that. Add a read-only disk-backed content source so a configured Disk can feed a Loader directly, without new fs.FS plumbing in the app. Only disk/local exposes `Root()` today; that is the one existing anchor, not the shape to build toward.

Trigger: a consumer needs content read from a `hex/disk` Disk and its own FS bridge would be bespoke. Do not build a write path, authoring flow, or disk-specific section model — `content` stays read-only loading and parsing (ADR-0019); embed.FS and os.DirFS remain first-class.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A content Loader can read a tree from a named hex/disk Disk without the consumer building its own fs.FS.
- [ ] #2 embed.FS and os.DirFS remain first-class Loader.Source inputs; the disk source is additive.
- [ ] #3 Tests cover loading a tree from a disk-backed source and the missing-disk/missing-path error paths.
- [ ] #4 ADR-0019 (or a superseding record) and the content package docs describe the disk source as additive, still read-only.
<!-- AC:END -->
