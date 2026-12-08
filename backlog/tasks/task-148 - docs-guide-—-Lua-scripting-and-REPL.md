---
id: TASK-148
title: 'docs: guide — Lua scripting and REPL'
status: To Do
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T00:07:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 148000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Worked path for embedding Lua: shared environment/provider setup, module descriptors and generated Teal stubs, require/error tuples, struct args via Decode, REPL modes/history/completion, plugin commands, and trust/sandbox posture. Link to Lua reference.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Guide takes a reader from `lua/provider` to a working custom module and REPL usage with verified commands.
- [ ] #2 Explains descriptor→stub→Teal check workflow and consumer-local generation.
- [ ] #3 Links/style/build/search correct.
- [ ] #4 Independent reviewer verifies claims.
<!-- AC:END -->
