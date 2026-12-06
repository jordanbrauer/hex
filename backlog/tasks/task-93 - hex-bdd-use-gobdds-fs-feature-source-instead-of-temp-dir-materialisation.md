---
id: TASK-93
title: 'hex/bdd: use gobdd''s fs feature source instead of temp-dir materialisation'
status: To Do
assignee: []
created_date: '2026-12-06T21:16:00Z'
updated_date: '2026-12-06T21:18:00Z'
labels:
  - icebox
  - bdd
milestone: m-1
dependencies: []
references:
  - docs/adr/0015-bdd-wraps-gobdd.md
  - bdd/bdd.go
type: chore
ordinal: 93000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Raised by TASK-83 (ADR consequence sweep). gobdd v1.1.4 exports `WithFeaturesFS(fs fs.FS, patterns ...string)` (gobdd_go1_16.go), so ADR-0015's temp-dir bridge is no longer required: the remaining work is hex-side. Point `NewSuiteFS` straight at the consumer's `fs.FS` and delete the `t.TempDir()` materialisation. Two details to keep: gobdd's fs source silently yields zero features when nothing matches, so NewSuiteFS must retain an explicit glob/no-match check to preserve today's `Fatalf`; and `materialiseFeatures`' `filepath.Base` flattening (which silently overwrote colliding leaf names for nested globs such as `features/*/*.feature`) disappears with the extraction. Add a nested-glob regression test since none exists.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 NewSuiteFS passes the fs.FS to gobdd via WithFeaturesFS; no temp-dir materialisation remains.
- [ ] #2 NewSuiteFS still fails the test explicitly when the glob matches nothing (gobdd's fs source silently yields zero features).
- [ ] #3 The fs option is re-exported (or documented) so consumers can hand an fs.FS to the standard constructor too; TestingTB narrows back to gobdd.TestingT.
- [ ] #4 Tests cover embedded features and a nested glob (none exists today); bdd package docs and ADR-0015 state features are read from the fs.FS directly.
<!-- AC:END -->
