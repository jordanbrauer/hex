---
id: TASK-11
title: Reduce tui/markup parse complexity
status: Done
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-06T20:49:00Z'
labels:
  - tech-debt
milestone: m-0
dependencies: []
references:
  - tui/markup/markup.go
modified_files:
  - tui/markup/markup.go
  - tui/markup/markup_test.go
ordinal: 11000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
tui/markup/markup.go parse function has cognitive complexity 109 per .backlog/docs/doc-4 - Static-Analysis-Audit.md — refactor into smaller stages.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 parse is decomposed into named stages (e.g. scanning/tokenising, element+attribute resolution, styled output emission), each with cognitive complexity ≤ 25; parse itself is ≤ 25.
- [x] #2 Rendered output is byte-identical to the pre-refactor implementation: existing black-box tests pass unchanged, plus added table-driven cases for nesting, self-closing tags, malformed/unclosed tags, attribute styles and escaping where coverage was missing.
- [x] #3 Public API unchanged (Parse/SetColorProfile), no new exported symbols, no test-only seams; gofmt clean, go vet, go test -race ./... green.
- [x] #4 Before/after gocognit scores measured with the pinned throwaway tool (go run github.com/uudashr/gocognit/cmd/gocognit@v1.2.1 -over 15 tui/markup) and recorded in ticket notes; no tool becomes a module dependency.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add table-driven package markup_test cases with byte-exact expectations for nesting, self-closing elements, malformed/unclosed input, attribute styles, XML entities (escaping), and table emission; confirm they pass on the pre-refactor code (parity harness).
2. Decompose parse into a parser value with named stages: token dispatch (scan/tokenise), start/end element + attribute resolution, and styled output emission (charData/writeStyled/writeCell/self-closing/badge); preserve every branch and ordering decision bug-for-bug.
3. Measure gocognit v1.2.1 before/after for tui/markup, confirm parse and every extracted helper <= 25.
4. Verify gofmt -l ., go build ./..., go vet ./..., go test -race ./...; record evidence and notes in TASK-11.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Baseline measured 2026-12-06 by the orchestrator: gocognit v1.2.1 -over 15 tui/markup → parse 109, (*tableBuilder).render 26, styleFromElement 24. Scope is parse only; table.go and styleFromElement stay for TASK-24.

After (pinned command, same working tree): go run github.com/uudashr/gocognit/cmd/gocognit@v1.2.1 -over 15 tui/markup -> parse 109 -> 8; only (*tableBuilder).render 26 and styleFromElement 24 remain above 15, both left untouched for TASK-24 (scope boundary). Full -over 1 listing: parse 8, (*parser).startTableElement 7, (*parser).endTableElement 7, (*parser).charData 5, (*parser).startElement 4, (*parser).endElement 4, (*parser).pushBadge 3, (*parser).endBadge 2; token/emitSelfClosing/emitBadge/pushStyle/popStyle/writeCell/writeStyled/currentStyle/topIs/inCell <= 1. No module dependency added; go.mod and go.sum unchanged (throwaway go run only).

Stages: parse owns the fast path and the XML decode loop (EOF completes, any other error returns the input unchanged); (*parser).token dispatches tokens; startElement/endElement resolve self-closing elements, table structure, <tag> badges and style tags, with startTableElement/endTableElement/pushStyle/pushBadge/endBadge doing per-family resolution; charData/emitSelfClosing/emitBadge/writeCell/writeStyled emit styled runs. The parser value carries buf/stack/table, so no globals, seams or exported symbols were added.

Parity: added 54 byte-exact table-driven subcases in package markup_test covering nesting (compose/restore, unknown tags, structural tags outside tables), self-closing elements (icons, hr, composed styles, table cells, styled text after), malformed/unclosed input (identity), attribute styles (fg/bg/ansi/tag, truthy/false/invalid/duplicate attributes, badge whitespace), XML entity escaping, and table emission. All passed on pre-refactor commit 055c215 before any production edit, and again after the refactor. A temporary, uncommitted differential harness also compared the old and new parse over 5605 inputs (including 5000 randomized token streams): zero byte mismatches; harness deleted, no test-only seam committed.

Verification: gofmt -l . prints nothing; go build ./...; go vet ./...; go test -race ./... -> 83 packages ok, 0 failures. golangci-lint is not installed locally, so just lint/just check could not run; lint deferred to CI.

Round-2 review addendum: the full -over 1 output also lists (*tableBuilder).endCell 2 (table.go); it is out of scope (TASK-24) and below the 15 threshold, so the markup.go production listing above covers every function in this ticket. The reviewer suggested two extra parity cases (structural whitespace inside a table, duplicate badge color attribute order), which were added: the suite is now 56 byte-exact subcases.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Refactored the tui/markup parse function from one 109-complexity body into named parser stages: token scan/dispatch, element+attribute resolution, and styled output emission. parse is now 8 and every extracted helper is <= 7; table.go and styleFromElement are untouched for TASK-24. Output is byte-identical: 56 byte-exact table-driven black-box cases passed on the pre-refactor commit and after, plus a temporary 5605-input old-vs-new differential harness with zero mismatches. Public API and exported surface unchanged, no new dependencies, no test-only seams or globals. Verification: gofmt clean, go build, go vet, go test -race ./... (83 packages ok); lint deferred to CI because golangci-lint is unavailable locally. Risk: byte-exact expectations encode lipgloss v1.1.0 ANSI output and will need updating on a lipgloss bump.
<!-- SECTION:FINAL_SUMMARY:END -->
