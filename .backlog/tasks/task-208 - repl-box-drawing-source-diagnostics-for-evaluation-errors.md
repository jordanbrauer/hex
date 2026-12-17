---
id: TASK-208
title: 'repl: box-drawing source diagnostics for evaluation errors'
status: To Do
assignee: []
created_date: '2026-12-17T02:14:00Z'
labels:
  - icebox
  - repl
  - lua
  - dx
dependencies: []
ordinal: 208000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Future REPL UX idea: render evaluation errors as nicely formatted diagnostics using box-drawing lines and arrows, showing the source line/span, a pointer/caret to the offending code, and concise error text/hints (including Teal/Fennel compile/eval errors). Could build on existing lua/repl error trimming/Teal hints; needs design for multi-line spans, ANSI/style handling, width constraints, embedded component vs standalone output, and error payload shape for Lua callbacks. Tracked only; discuss/design before implementing; not part of m-15.
<!-- SECTION:DESCRIPTION:END -->
