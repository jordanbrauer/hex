---
id: TASK-200
title: 'tui/markup: add slot-based XML layout DSL'
status: To Do
assignee: []
created_date: '2026-12-17T01:26:00Z'
updated_date: '2026-12-17T01:26:00Z'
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
- [ ] #1 hex/tui/markup parses/validates/renders a slot-based layout tree using fixed screen/region/component tags and static attributes; unknown tags/attributes and malformed layouts fail with clear errors.
- [ ] #2 Existing inline styling/tags/table/badge rendering remains compatible and can be used inside segment/text content; no template expressions, loops, conditionals, or generic component registry are added.
- [ ] #3 Layout component constraints (width/height/focus/slot content) are represented cleanly for hex/repl and embeddable TUI consumers; no REPL/Lua/model/transport imports in tui/markup.
- [ ] #4 Black-box tests/fixtures under testdata cover parsing, nested regions/slots, component attributes, malformed input, and inline markup compatibility; gofmt/vet/build/race/lint/arch pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Define layout tree types + parse/validate API around existing XML markup parser. 2. Add fixed layout/component tags and static attributes with deterministic rendering/constraints. 3. Preserve inline style/table compatibility. 4. Add black-box fixtures/tests and architecture checks.
<!-- SECTION:PLAN:END -->
