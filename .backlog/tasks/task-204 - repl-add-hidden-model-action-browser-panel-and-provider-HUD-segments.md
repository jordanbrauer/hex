---
id: TASK-204
title: 'repl: add hidden model/action browser panel and provider HUD segments'
status: Done
assignee: []
created_date: '2026-12-17T01:26:00Z'
updated_date: '2026-12-17T02:42:00Z'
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
- [x] #1 A keybinding toggles a hidden model/action browser panel in the full markup layout; panel lists model/action metadata from optional catalog interfaces (and custom provider registrations) without direct model package imports in repl core.
- [x] #2 Provider HUD segment/status registry supports contributions from framework/app providers and Lua hooks with deterministic ordering/alignment/update behavior; no DB queries on every render.
- [x] #3 Panel navigation/help/keyhints work in the embeddable component and standalone runner while compact mode remains unchanged; hidden-by-default behavior verified.
- [x] #4 Black-box tests cover panel open/close, model/action metadata rendering, provider segments, window sizing, embedding/standalone views, and architecture boundaries.
- [x] #5 gofmt/vet/build/race/lint/arch pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Extend hex/tui/markup with the fixed panel component tag (validation + render + fixtures) and add the hidden browser panel slot to the embedded REPL default layout.
2. Add repl core ModelMetadata/ActionMetadata catalog interface, ModelCatalog optional metadata capability, and BrowserRegistry for custom provider registrations; implement hidden-by-default browser panel rendering, Ctrl+B toggle, Up/Down/Left/Right/Enter/Esc navigation, inline help, keyhints, sizing, and host/embedded APIs.
3. Generalize HUDRegistry segments with Order, Align (left/center/right), and Update (on-change cached vs every-render), deterministic sorting/alignment rendering, Invalidate/Update APIs, and component invalidation on lifecycle events.
4. Extend require("repl").hud with optional options table (order/align/update), update embedded Lua docs/stub and Teal/Fennel fixtures, and have repl/provider adapt cached model.Catalog metadata + expose Browser registry binding for Go provider contributions.
5. Add black-box tests for panel open/close, model/action metadata, custom provider metadata, navigation/help/keyhints, sizing, embedding/standalone, HUD ordering/alignment/caching/update, Lua HUD options, provider contributions, and architecture boundaries; run gofmt/build/vet/race/arch/man-check/reviewer gates.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented hidden-by-default model/action browser panel and generalized provider/Lua HUD segments. Extended hex/tui/markup with the fixed panel leaf component (validation + render + fixtures) and added <panel id="browser"/> to the embedded full layout (zero lines when hidden). Added repl core ModelMetadata/ActionMetadata, optional ModelCatalog metadata capability, BrowserRegistry for custom provider contributions with deterministic in-place overrides, and panel rendering with Ctrl+B toggle in full view only, Up/Down navigation, Left/Right/Enter collapse/expand, Esc close, inline help, state-dependent keyhints, viewport row scrolling, and window-size clipping. Added SetViewMode closing panel in compact; compact remains unchanged and does not read catalog metadata. Generalized HUDRegistry with Order, Align (left/center/right), Update (on-change cached vs on-render), deterministic sort/alignment composition, Update/Invalidate APIs, generation-guarded render cache, and lifecycle invalidation in the component; built-ins app/mode/catalog remain overridable. Extended require("repl").hud with optional options table (order/align/update) + validation, updated embedded docs/stub and Teal/Fennel fixtures. repl/provider now adapts cached *model.Catalog via repl.ModelCatalog.Models() and binds *.browser registry without container.Make in Register, preserving lifecycle/reload behavior. Added black-box tests/fixtures for panel hidden/open/close/navigation/help/keyhints, metadata override order, empty/sizing/scrolling, embedded host, standalone runner, HUD ordering/alignment/cache/invalidation, Lua HUD options, Go provider contributions, and architecture boundaries. Evidence: gofmt -l . clean; go build ./...; go vet ./...; go test -race ./... all green; go test -run '^TestArchitecture_' ./... green; golangci-lint run ./... 0 issues; just examples green; go run ./cmd/hex gen man/gen lua match working tree (manpage only updated for Ctrl+B help; docs/wiki remain TASK-205).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added markup panel component, repl model/action browser panel and metadata registries, generalized ordered/aligned/cached HUD registry, Lua repl.hud options, provider catalog metadata adapter + browser binding, and black-box tests/fixtures. Why: TASK-204 delivers the hidden browser panel and provider-contributed HUD/status segment slice of ADR-0034/doc-14 without model/Lua/provider imports in repl core or DB polling per render. Verification: gofmt/build/vet/race ./..., architecture tests, golangci-lint 0 issues, just examples, man/lua generation stable; reviewer rounds 1 and 2 both 5/5 ACs PASS with 0 blocking findings. Risks: docs/wiki/reference updates remain TASK-205; merged browser rows recompute in memory per open-panel render (cached catalog metadata, no DB); custom layouts without a panel node still reserve open panel key state.
<!-- SECTION:FINAL_SUMMARY:END -->
