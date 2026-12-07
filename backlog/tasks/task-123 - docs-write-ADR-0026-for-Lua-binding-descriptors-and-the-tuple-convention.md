---
id: TASK-123
title: 'docs: write ADR-0026 for Lua binding descriptors and the tuple convention'
status: Done
assignee: []
created_date: '2026-12-07T19:28:00Z'
updated_date: '2026-12-07T19:29:00Z'
labels:
  - lua
  - docs
  - adr
milestone: m-8
dependencies: []
ordinal: 123000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Decision-18 is accepted but has no ADR. Write docs/adr/0026-*.md (next free number) in past tense with Decision/Context/Consequences: the Cobra-shaped lua.Module descriptor as the single source of truth, generated Teal stubs + LuaDoc from metadata, lua/conv + Call.Decode, the uniform (value, err) tuple, LuaDoc/record metadata, and per-provider Register-time installation. It supersedes ADR-0007's "hex ships no bindings" section (the rest of ADR-0007 stands). Link decision-18, the migration tickets (TASK-104, TASK-124 db, TASK-125 ai, TASK-112 site) and the deferred follow-ups (TASK-117/121). Add the supersession pointer to ADR-0007. No code.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 docs/adr/0026-*.md exists with Decision/Context/Consequences in past tense and the accepted design.
- [x] #2 It supersedes ADR-0007's no-bindings clause; ADR-0007 links to 0026.
- [x] #3 It links decision-18 and the migration/deferred tickets, including the clean-break tuple migration (no shims).
- [x] #4 No code or behavior changes.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
ADR-0026 written at docs/adr/0026-lua-binding-descriptors.md (Decision/Context/Consequences, past tense): Cobra-shaped module descriptors as the single source of truth, generated stubs + LuaDoc, lua/conv + Call.Decode, uniform (value, err) with no shims, auxiliary records, Raw escape hatch, Register-time per-provider installation. ADR-0007 carries a "superseded in part" note; decision-18 links ADR-0026; hex/lua package doc cites it.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
ADR-0026 records the Lua binding descriptor design and supersedes ADR-0007 no-bindings clause; ADR-0007 marked in part, decision-18 linked, lua package doc cites it. No code changes.
<!-- SECTION:FINAL_SUMMARY:END -->
