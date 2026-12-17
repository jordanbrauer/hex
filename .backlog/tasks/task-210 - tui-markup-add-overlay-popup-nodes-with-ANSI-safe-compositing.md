---
id: TASK-210
title: 'tui/markup: add overlay popup nodes with ANSI-safe compositing'
status: To Do
assignee: []
created_date: '2026-12-17T14:11:00Z'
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
- [ ] #1 Layout DSL accepts fixed popup/overlay nodes with static anchor/placement/align/width/height/max-height/border attributes and nested layout/components/slots, rejects malformed/unknown attributes or missing/unknown anchors with clear errors, and preserves existing layout compatibility.
- [ ] #2 Layout.Render renders popups as overlays after flow layout: anchored regions are computed from named flow components, overlays do not consume flow height/width or shift transcript/input/footer, empty popup content is omitted, and popup border/content sizing respects viewport clamping and max-height.
- [ ] #3 Overlay compositing is ANSI-width-aware and preserves underlying lines/styles outside the popup rectangle; markup remains free of REPL/Lua/model/transport imports.
- [ ] #4 Black-box tests/fixtures cover parse/validation errors, above/below/start/center/end anchors, viewport/max-height/border behavior, hidden empty popup, no-flow-reflow geometry, and ANSI overlay; tui markup reference docs updated.
- [ ] #5 gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Extend layout AST/parser/validation with a fixed overlay popup node and static placement/geometry attributes (anchor, placement, align, width/height/max-height, border) while keeping existing tags/rules intact. 2. Track flow component rectangles during layout render and add a post-flow overlay pass that renders popup subtrees and composites ANSI-safe lines over the anchored region without changing flow dimensions. 3. Omit popups whose dynamic subtree renders empty; add fixtures/tests for parsing/validation, placement/alignment/anchor regions, borders/geometry, ANSI-safe overlay, hidden popup, and no flow reflow; update tui markup reference docs. 4. Run gofmt/build/vet/race/arch/lint/docs checks, review, commit.
<!-- SECTION:PLAN:END -->
