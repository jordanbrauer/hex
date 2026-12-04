---
id: TASK-3
title: Add disk/provider service provider + embedded config
status: Done
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-04T21:41:00Z'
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

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built disk/provider mirroring cache/provider: named disks from the disk config namespace bound as disk.<name> + bare disk default alias; embedded disk.toml/disk.cuе defaults via Configs(); Backend hook for custom drivers (S3 etc.); strict errors on unknown driver / missing default / empty namespace. 7 tests + testdata fixtures. gofmt/vet/race green; golangci-lint not installed locally — CI is the lint gate.
<!-- SECTION:NOTES:END -->
