---
id: TASK-64
title: 'hex/asset: thin asset serving + template asset() resolution'
status: In Progress
assignee: []
created_date: '2026-12-05T18:09:00Z'
updated_date: '2026-12-05T18:11:00Z'
labels:
  - feature
  - asset
milestone: m-4
dependencies:
  - TASK-63
ordinal: 64000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
New package distinct from hex/web. Serves an app-chosen fs.FS (os.DirFS in dev, app-supplied embed/disk in prod — both optional, framework never assumes embedding) with dev (no-cache) / prod (immutable) cache modes, and provides asset(name) resolution for templates that follows the bundler's standard output (e.g. Vite manifest shape when present). Explicitly NO hex-defined manifest format, NO hashing implementation of its own, NO build orchestration.

Tests: dev vs prod cache headers, unknown asset behavior, manifest-shape resolution with a fixture, traversal safety. Black-box (_test package).
<!-- SECTION:DESCRIPTION:END -->
