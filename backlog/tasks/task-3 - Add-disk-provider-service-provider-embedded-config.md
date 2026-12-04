---
id: TASK-3
title: Add disk/provider service provider + embedded config
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
labels:
  - bug
milestone: m-0
dependencies: []
references:
  - disk/
ordinal: 3000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
disk/ has no provider/ subpackage or embedded config, breaking the pattern set by cache/, queue/, web/, etc. Add a provider that binds the local disk driver with TOML/CUE config like its siblings.
<!-- SECTION:DESCRIPTION:END -->
