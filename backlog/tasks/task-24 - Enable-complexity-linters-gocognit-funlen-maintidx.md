---
id: TASK-24
title: Enable complexity linters (gocognit, funlen, maintidx)
status: To Do
assignee: []
created_date: '2026-12-04T20:53:00Z'
updated_date: '2026-12-05T21:56:00Z'
labels:
  - ci
  - tech-debt
milestone: m-6
dependencies:
  - TASK-11
references:
  - backlog/docs/doc-4 - Static-Analysis-Audit.md
ordinal: 24000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Static-analysis audit row 4: requires per-function //nolint triage for known outliers first (tui/markup/markup.go:parse at 109 cognitive — TASK-11, repl Update at 51, config.Load at 32). Depends on TASK-11.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Moved with its dependencies to the static-analysis milestone; dependency on TASK-11 (markup refactor) is cross-milestone and still applies — TASK-11 stays in m-0.
<!-- SECTION:NOTES:END -->
