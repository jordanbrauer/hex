---
id: TASK-9
title: Bring examples/* into CI
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-04T21:06:00Z'
labels:
  - ci
milestone: m-0
dependencies: []
references:
  - examples/
ordinal: 9000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
examples/swapi and bare-hex-app each have their own go.mod (ai-lua lives in the root module); examples/wiki is a node/Vite project and are not built by root CI — silent drift risk (bare-hex-app already needed a go.mod fix in ef27a1a). Add a CI job that builds/tests them, or adopt a go.work workspace.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Pending decision-2 (go.work vs CI job vs status quo).
<!-- SECTION:NOTES:END -->
