---
id: TASK-37
title: 'hex/web: embedded static assets (fs.FS, cache headers, SPA fallback)'
status: In Progress
assignee: []
created_date: '2026-12-04T22:43:00Z'
updated_date: '2026-12-05T00:16:00Z'
labels:
  - feature
  - web
milestone: m-2
dependencies: []
references:
  - docs/adr/0018-hex-web-static-and-compression.md
ordinal: 37000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Per ADR-0018 §1 (docs/adr/0018-hex-web-static-and-compression.md, already landed). Server.Static(StaticOptions{FS, Prefix=/static/, Cache, SPAFallback}): serve assets from fs.FS (embed.FS single-binary deploys), immutable/no-cache Cache-Control, optional SPA fallback index. Existing OS-path PublicDir stays for dev. Enables cache busting for hashed assets; consumers must exclude sourcemaps from embedded FS. Sequencing step 1 — small, independent.
<!-- SECTION:DESCRIPTION:END -->
