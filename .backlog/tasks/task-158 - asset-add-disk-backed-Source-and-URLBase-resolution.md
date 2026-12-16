---
id: TASK-158
title: 'asset: add disk-backed Source and URLBase resolution'
status: Done
assignee: []
created_date: '2026-12-11T20:02:00Z'
updated_date: '2026-12-11T20:11:00Z'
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
- [x] #1 asset.New accepts a Source with Get/Reader/Size/LastModified plus an fs.FS adapter; disk.Disk can be used without os.DirFS.
- [x] #2 URL resolves URLBase + Prefix + manifest-or-passthrough path deterministically; there is no implicit disk.URL fallback.
- [x] #3 Handler preserves cache, MIME, HEAD, traversal and manifest behavior using the new Source.
- [x] #4 Manifest resolution and prefix/immutable behavior are covered by tests.
- [x] #5 gofmt, vet, build, race tests and docs for the asset contract are green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add asset.Source (Get/Reader/Size/LastModified) and an fs.FS adapter; make Options.Source the required built-output seam.
2. Load the manifest through Source and serve through Source while preserving cache, MIME, HEAD, traversal and 404/directory behavior.
3. Add deterministic URLBase + normalized prefix URL resolution with no disk.URL fallback.
4. Update in-repo call sites (sitecfg assets loader, site provider test) to the Source contract.
5. Add black-box tests: disk.Disk satisfies Source, FromFS adapter, URLBase/manifest/prefix/immutable, handler behavior.
6. Update asset reference docs, package doc and CONTEXT vocabulary; verify gofmt, vet, build, race.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented asset.Source (Get/Reader/Size/LastModified) as the built-output seam, with asset.FromFS for embedded/theme/merged fs.FS trees. Successor to Options.FS; sitecfg.LoadAssets and the site provider test now adapt via FromFS, and asset does not import hex/disk or storage config. URL is deterministic: URLBase (trailing slashes trimmed) + normalized Prefix + manifest-or-passthrough path, with no disk.URL fallback. The handler reads through Source, uses Size as the file-vs-directory/404 check, loads the manifest via Source.Get, and preserves cache, MIME, HEAD and rooted path cleaning. Evidence: asset_test.go has a compile-time disk.Disk Source assertion plus a local-disk manifest/serve test and a disk-backed directory 404; URLBase/prefix/manifest/immutable cases; gofmt clean, go build, go vet, go test -race ./... all pass; just lint reports 0 issues; just docs-site builds and verifies dist/wiki. asset reference docs, package doc, CONTEXT Asset definition updated.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: hex/asset now accepts a narrow read Source instead of a raw fs.FS, adds FromFS for embedded/theme files, and resolves URLs as optional URLBase + normalized /assets/ prefix + manifest-or-passthrough path. Handler behavior is preserved through Source.Size/Reader, including directory 404s, cache headers, MIME, HEAD and traversal protection. Options.FS was removed (pre-1.0) and the two in-repo call sites adapt with FromFS. Why: generated apps should resolve a configured hex/disk disk through the container rather than hard-coding os.DirFS, and a CDN/object-storage base must be explicit rather than inferred from disk.URL. Verification: gofmt clean, go build, go vet, go test -race ./..., just lint 0 issues, just docs-site green. Risks: Options.FS removal is a breaking API change for external consumers; web/site provider wiring, scaffolder and gen docs remain TASK-159+; ADR-0023/decision-11 still describe the seam as an fs.FS (the frontend design doc-10 section 6.4 records the Source contract).
<!-- SECTION:FINAL_SUMMARY:END -->
