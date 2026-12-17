---
id: TASK-204
title: 'repl: add hidden model/action browser panel and provider HUD segments'
status: To Do
assignee: []
created_date: '2026-12-17T01:26:00Z'
updated_date: '2026-12-17T01:26:00Z'
labels:
  - repl
  - tui
  - model
  - feature
milestone: m-15
dependencies:
  - TASK-201
  - TASK-202
  - TASK-203
ordinal: 204000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Second REPL slice after the core surface: use markup panel slots/keybindings to add a hidden model/action browser panel backed by the optional model catalog/interfaces (no hardcoded model imports in repl core), plus provider-contributed HUD segments/status counters beyond app/env/mode/model counts. Keep compact default and hidden-by-default panels; no DB polling per render.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A keybinding toggles a hidden model/action browser panel in the full markup layout; panel lists model/action metadata from optional catalog interfaces (and custom provider registrations) without direct model package imports in repl core.
- [ ] #2 Provider HUD segment/status registry supports contributions from framework/app providers and Lua hooks with deterministic ordering/alignment/update behavior; no DB queries on every render.
- [ ] #3 Panel navigation/help/keyhints work in the embeddable component and standalone runner while compact mode remains unchanged; hidden-by-default behavior verified.
- [ ] #4 Black-box tests cover panel open/close, model/action metadata rendering, provider segments, window sizing, embedding/standalone views, and architecture boundaries.
- [ ] #5 gofmt/vet/build/race/lint/arch pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add panel slot/keybinding coordination in repl layout/component. 2. Add model/action browser data provider over interfaces/catalog. 3. Add generalized HUD/status provider contributions. 4. Tests/fixtures and gates.
<!-- SECTION:PLAN:END -->
