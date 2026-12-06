---
id: TASK-11
title: Reduce tui/markup parse complexity
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-06T20:42:00Z'
labels:
  - tech-debt
milestone: m-0
dependencies: []
references:
  - tui/markup/markup.go
ordinal: 11000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
tui/markup/markup.go parse function has cognitive complexity 109 per backlog/docs/doc-4 - Static-Analysis-Audit.md — refactor into smaller stages.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 parse is decomposed into named stages (e.g. scanning/tokenising, element+attribute resolution, styled output emission), each with cognitive complexity ≤ 25; parse itself is ≤ 25.
- [ ] #2 Before/after gocognit scores are measured with the pinned throwaway tool (go run github.com/uudshar/gocognit/cmd/gocognit@v1.2.1 -over 15 tui/markup) and recorded in the ticket notes; no tool becomes a module dependency.
- [ ] #3 Rendered output is byte-identical to the pre-refactor implementation: existing black-box tests pass unchanged, plus added table-driven cases for nesting, self-closing tags, malformed/unclosed tags, attribute styles and escaping where coverage was missing.
- [ ] #4 Public API unchanged (Parse/SetColorProfile), no new exported symbols, no test-only seams; gofmt clean, go vet, go test -race ./... green.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Baseline measured 2026-12-06 by the orchestrator: gocognit v1.2.1 -over 15 tui/markup → parse 109, (*tableBuilder).render 26, styleFromElement 24. Scope is parse only; table.go and styleFromElement stay for TASK-24.
<!-- SECTION:NOTES:END -->
