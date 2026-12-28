---
id: TASK-274
title: 'Epic: CLI custom generator core'
status: To Do
assignee: []
created_date: '2026-12-28T19:50:00Z'
updated_date: '2026-12-28T19:53:00Z'
labels:
  - scaffolder
milestone: m-26
dependencies: []
references:
  - docs/adr/0038-cli-only-generators-and-unified-hex-discovery.md
  - cmd/hex/domain/generator
  - cmd/hex/app/command/make
  - cmd/hex/infrastructure/embedfs
documentation:
  - doc-19
  - decision-37
priority: high
type: feature
ordinal: 289000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Outcome epic for CLI-only custom generator discovery, blueprint.toml manifest and invocation surface, static generation plan preflight/application, and text/view template dispatch. Implements decision-37, ADR-0038, doc-19.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 All child tasks are Done: discovery + manifest/invocation surface, static plan preflight/apply, template pipeline dispatch, and docs/skill/manpage reconciliation.
- [ ] #2 Project and user .hex/generator/<id>/ blueprints list/invoke via hex make with validated args/flags, collision/malformed handling, and no Repository Store/Delete custom set; built-ins unchanged.
- [ ] #3 Static files/wires preflight fully in memory before writes and support dry-run/force/gofmt/marker/no-partial; plain text and built-in view template paths are covered by fixtures/tests.
<!-- AC:END -->
