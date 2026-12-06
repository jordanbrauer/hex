---
id: TASK-12
title: Command-layer tests for cmd/hex generators
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
labels:
  - tests
milestone: m-0
dependencies: []
references:
  - cmd/hex/app/command/
ordinal: 12000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Generator domain is well tested but the Cobra command layer is thin: controller/migration/provider/domain/adapter make-commands lack dedicated tests (init has 4 tests and make frontend 1; the other six make commands have none). Add end-to-end tests that run generators against a temp dir.
<!-- SECTION:DESCRIPTION:END -->
