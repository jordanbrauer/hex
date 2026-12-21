---
id: TASK-13
title: Custom user blueprints (.hex/generator/)
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - feature
  - scaffolder
milestone: m-1
dependencies: []
references:
  - cmd/hex/domain/generator/
ordinal: 13000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Generator Repository Store/Delete currently error out — user-defined blueprints are stubbed. ADR-0017 explicitly deferred .hex/generator/. Implement discovery + registration of repo-local blueprints alongside .hex/command/ plugins.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Discovery + registration of repo-local blueprints under .hex/generator/ alongside .hex/command/ plugins, loaded at app boot with documented precedence over embedded generator blueprints.
- [ ] #2 Generator Repository Store/Delete operate against the discovered blueprint set (no error stubs), with tests for load, override, and missing.
- [ ] #3 A malformed blueprint returns a canonical error naming the file and leaves no partial scaffold.
- [ ] #4 Docs reference page plus testdata blueprint fixtures; generated app templates unchanged unless the blueprint format requires it.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Groom 2026-12-06: under-specified — write acceptance criteria before starting (policy: no implementation without ACs).

Groom 2026-12-21: ACs written and approved.
<!-- SECTION:NOTES:END -->
