---
id: TASK-210
title: 'tui/markup: add overlay popup nodes with ANSI-safe compositing'
status: Done
assignee: []
created_date: '2026-12-17T14:11:00Z'
updated_date: '2026-12-17T14:31:00Z'
labels:
  - tui
  - markup
  - feature
milestone: m-17
dependencies: []
ordinal: 210000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Extend the slot-based tui/markup layout DSL with a generic fixed popup/overlay node so markup can define popup geometry/anchoring/border/content slots while rendering as a post-flow overlay. Overlays must not consume or shift flow layout (transcript stays put), anchor relative to a named flow component (for example input, placement above/below, alignment), render children/slots/components through the same layout engine, omit empty/hidden popups, and composite ANSI-styled lines safely. Keep markup generic (no REPL/Lua/model imports).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Layout DSL accepts fixed popup/overlay nodes with static anchor/placement/align/width/height/max-height/border attributes and nested layout/components/slots, rejects malformed/unknown attributes or missing/unknown anchors with clear errors, and preserves existing layout compatibility.
- [x] #2 Layout.Render renders popups as overlays after flow layout: anchored regions are computed from named flow components, overlays do not consume flow height/width or shift transcript/input/footer, empty popup content is omitted, and popup border/content sizing respects viewport clamping and max-height.
- [x] #3 Overlay compositing is ANSI-width-aware and preserves underlying lines/styles outside the popup rectangle; markup remains free of REPL/Lua/model/transport imports.
- [x] #4 Black-box tests/fixtures cover parse/validation errors, above/below/start/center/end anchors, viewport/max-height/border behavior, hidden empty popup, no-flow-reflow geometry, and ANSI overlay; tui markup reference docs updated.
- [x] #5 gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Extend layout AST/parser/validation with the fixed <popup> overlay node and its static anchor, placement, align, max-height, and border attributes, rejecting malformed popups and unknown/non-component anchors.
2. Track absolute flow component rectangles during layout render and add the post-flow popup pass with viewport clamping, max-height, borders, empty-popup omission, and ANSI-width-aware overlay compositing.
3. Add embedded fixtures and black-box tests covering popup parsing/validation, above/below and start/center/end placement, viewport/max-height/border clamping, hidden empty popups, no-flow-reflow geometry, nested slots/components/rows, and ANSI/wide-cell style preservation; update tui markup docs and glossary.
4. Run gofmt, build, vet, race tests, architecture tests, golangci-lint, and docs-site checks, then independent review and commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented:
- Added fixed <popup> layout node (NodePopup/PopupSpec) allowed as a direct <screen> child with required id, anchor (existing flow component id), and placement (above/below), plus static align (start default), width/height, max-height, and border (none/single/rounded/double) attributes. Rejects unknown/invalid attrs, non-popup use of popup attrs, duplicate ids, nested/outside-screen popups, and unknown/non-component anchors; popup children reuse row/col/slot/components.
- Flow renderer threads absolute origins, records named flow component rectangles, filters popups out of flow, and composites popups post-flow anchored to component rects with viewport clamping, outer-dimension border/max-height semantics, blank/empty popup omission, and ANSI/wide-cell-safe overlay compositing that preserves base cells/styles outside the rectangle.
- Promoted existing transitive dependency github.com/charmbracelet/x/ansi v0.11.6 to direct (no new module dependency) for ANSI tokenization/display-cell widths.
- Added embedded popup fixtures and black-box tests for parsing/validation/defaults, above/below and start/center/end placement, viewport/max-height/border clamping including tiny 2x3, 4x2, and 1x1 bordered boxes, empty/whitespace omission, no-flow-reflow geometry, nested rows/components/slots, and ANSI/wide-grapheme/straddling-cell preservation; updated docs/wiki/content/reference/tui.md, CONTEXT.md, and package doc.
Evidence: gofmt -l . clean; go build ./...; go vet ./...; go test -race -count=1 ./...; go test -run ^TestArchitecture_ ./...; golangci-lint run ./... (0 issues); just docs-site built and verified dist/wiki. Round-1 reviewer blocking finding (bordered popup outer dims <=2 leaking content/dropping border) fixed and regression-tested; round-2 independent reviewer verdict 5/5 AC PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: tui/markup popup DSL/validation, flow component rect tracking, post-flow ANSI-safe overlay rendering with embedded fixtures/black-box tests; tui markup reference docs, CONTEXT.md, package doc; go.mod promotion of existing transitive github.com/charmbracelet/x/ansi v0.11.6 to direct.
Why: adds the generic declarative overlay popup node and safe compositing prerequisite for TASK-211 without consuming or reflowing flow layout.
Verification: gofmt clean; go build ./...; go vet ./...; go test -race -count=1 ./...; architecture tests; golangci-lint run ./... 0 issues; just docs-site built and verified dist/wiki. Independent review round 2: 5/5 ACs PASS, 0 blocking findings.
Risks: popup attributes are static-only, popups are direct screen children and omitted when their dynamic content is blank or an anchor component has no rendered rect; x/ansi v0.11.6 was already in the module graph as an indirect dependency (go.sum unchanged).
<!-- SECTION:FINAL_SUMMARY:END -->
