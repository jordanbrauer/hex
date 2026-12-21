---
id: TASK-121
title: 'lua: derive Teal record types from Go structs (decision + implementation)'
status: To Do
assignee: []
created_date: '2026-12-07T18:39:00Z'
updated_date: '2026-12-21T19:54:00Z'
labels:
  - lua
  - icebox
  - needs-decision
milestone: m-24
dependencies:
  - TASK-115
references:
  - decision-32
ordinal: 121000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Deferred from TASK-115/TASK-105. Typed table arguments are decoded into Go structs, but the Teal side must spell the record type manually in Param.Type, so the stub and the Go struct can drift. Decide whether genlua should derive record declarations from the struct types used by Call.Decode (and how: explicit schema metadata, struct tags, or a manual record field on Module). This is a design ticket: write the decision first, then split implementation only if accepted.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A decision records derive-vs-manual for Teal records, with the drift trade-off and metadata implications.
- [ ] #2 If accepted, a follow-up implementation ticket exists; if declined, the manual convention is documented in the bindings docs.
- [ ] #3 No production code changes under this ticket beyond the decision record.
<!-- AC:END -->
