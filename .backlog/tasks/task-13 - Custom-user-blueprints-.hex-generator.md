---
id: TASK-13
title: Custom user blueprints (.hex/generator/)
status: Done
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-28T19:53:00Z'
labels:
  - feature
  - scaffolder
  - superseded
milestone: m-1
dependencies: []
references:
  - cmd/hex/domain/generator/
  - docs/adr/0038-cli-only-generators-and-unified-hex-discovery.md
documentation:
  - doc-19
  - decision-37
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
Superseded by decision-37 / ADR-0038 / doc-19. Implementation split into TASK-273 (root resolver + binary ownership), TASK-274 (blueprint.toml CLI discovery/static plan), TASK-275 (Lua script/console stage), TASK-276 (make generator), TASK-277 (remove CLI command plugins pre-1.0). Rejected model: app-boot-loaded repo-local blueprints, Repository Store/Delete custom set, app-provided generator precedence.
<!-- SECTION:NOTES:END -->

## Comments

<!-- COMMENTS:BEGIN -->
created: 2026-12-28T19:53:00Z

---

Closed as superseded by decision-37 / ADR-0038 / doc-19 (m-26 TASK-273..276, TASK-277). Old ACs are historical and remain unchecked.

---
<!-- COMMENTS:END -->
