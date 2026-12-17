---
id: TASK-200
title: 'tui/markup: add slot-based XML layout DSL'
status: Done
assignee: []
created_date: '2026-12-17T01:26:00Z'
updated_date: '2026-12-17T01:41:00Z'
labels:
  - tui
  - markup
  - feature
milestone: m-15
dependencies: []
ordinal: 200000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Extend hex/tui/markup with a small slot-based XML layout/component tree DSL for TUI layouts. Fixed layout tags (screen/header/body/footer/row/col/slot) and fixed component tags (console/hud/keyhints, extensible later for panel/list/table) with static attributes only; no expression language or generic component registry. Existing inline styling markup/table/badges continue to work inside text/segments. Generic tui package stays free of REPL/Lua/model knowledge; include layout parse/validation/render helpers and tests/fixtures.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex/tui/markup parses/validates/renders a slot-based layout tree using fixed screen/region/component tags and static attributes; unknown tags/attributes and malformed layouts fail with clear errors.
- [x] #2 Existing inline styling/tags/table/badge rendering remains compatible and can be used inside segment/text content; no template expressions, loops, conditionals, or generic component registry are added.
- [x] #3 Layout component constraints (width/height/focus/slot content) are represented cleanly for hex/repl and embeddable TUI consumers; no REPL/Lua/model/transport imports in tui/markup.
- [x] #4 Black-box tests/fixtures under testdata cover parsing, nested regions/slots, component attributes, malformed input, and inline markup compatibility; gofmt/vet/build/race/lint/arch pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Define layout tree types (Layout/Node/Kind/Constraints/Dimension) and strict ParseLayout/Validate API in tui/markup wrapping encoding/xml for the fixed screen/header/body/footer/row/col/slot and console/hud/keyhints tags with static id/name/width/height/focus attributes.
2. Add deterministic Layout.Render content/constraint helper (component and slot content lookup, width/height/fill, body fill, focus preserved on tree) that renders inline markup via existing Parse.
3. Add embedded testdata layout/malformed/inline-markup fixtures and black-box tests covering parsing, nested regions/slots, attributes/constraints, malformed input, rendering, inline markup compatibility, and package import boundary.
4. Run gofmt, go build, go vet, go test -race, architecture test, and fix review findings.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built generic slot-based layout DSL in tui/markup. layout.go adds Layout/Node/NodeKind/Dimension/Constraints plus strict ParseLayout/Validate for fixed layout tags (screen/header/body/footer/row/col/slot), fixed component tags (console/hud/keyhints), and static id/name/width/height/focus attributes with clear markup: layout: errors for unknown tags/attributes, malformed XML, bad nesting, duplicate ids/slot names/regions, non-leaf components, and invalid dimensions/focus. layout_render.go adds LayoutContent and Layout.Render with ID/tag/slot content lookup, slot fallback children, width/height/fill and screen-body fill layout, ANSI-safe truncation/padding, and inline markup rendered through existing Parse so styling tags, tables, badges, and icons keep working. markup.go package docs updated; inline Parse behavior unchanged; no hex/repl changes. Added embedded testdata fixtures and black-box package markup_test coverage for parse tree/nested slots, malformed inputs, constraint mutation validation, render geometry/truncation/slot override, inline markup compatibility, and a tui/markup import-boundary architecture test. Verification: gofmt -l . empty; go build ./...; go vet ./...; go test -race ./... all packages pass; TestArchitecture_couplingAndBoundaries and TestArchitecture_markupStaysFreeOfInternalApplicationImports pass. golangci-lint is not installed locally; lint deferred to CI. Review: fresh reviewer round 1 verdict 4/4 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added tui/markup layout DSL (layout.go, layout_render.go), updated package docs, added embedded testdata fixtures and black-box layout/architecture tests. Why: TASK-200 provides fixed-tag slot-based TUI layout parsing, validation, constraints, and deterministic rendering for upcoming hex/repl consumers while keeping tui/markup free of REPL/Lua/model/transport imports. Verification: gofmt clean, go build ./..., go vet ./..., go test -race ./..., architecture tests pass; lint deferred to CI (golangci-lint unavailable locally). Risks: semantic validation errors omit line numbers; Layout.Render assumes a validated tree.
<!-- SECTION:FINAL_SUMMARY:END -->
