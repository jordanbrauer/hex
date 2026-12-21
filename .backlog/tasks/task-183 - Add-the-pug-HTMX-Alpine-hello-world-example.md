---
id: TASK-183
title: Add the pug HTMX + Alpine hello-world example
status: Done
assignee: []
created_date: '2026-12-16T00:04:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - examples
  - pug
  - htmx
  - alpine
  - docs
dependencies: []
ordinal: 183000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add a simple fullstack Pug example without Lua: Pug layout/page and feature mixin, a self-updating HTMX time component template included on the page and rendered directly by /time, Alpine counter/toggle, and a Vite-bundled htmx/alpine frontend.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 examples/pug is a self-contained Go module that builds/vets/tests through just examples.
- [x] #2 The page uses server-rendered Pug with a parameterized feature mixin, an Alpine counter/toggle, and an included time component template.
- [x] #3 /time renders the time component Pug template directly and HTMX swaps it via hx-target="#time-component" + outerHTML; no wrapper template or Lua scripts.
- [x] #4 Vite bundles htmx.org + alpinejs into dist/web served under /assets with asset(); tests cover the page, HTMX/Alpine attributes, and /time; README/docs link the example.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Create examples/pug module with providers, Pug layout/page, feature mixin, routable time component template, Alpine/HTMX markup, Vite frontend, controller routes, README, and webtest; link from README/docs; verify examples/lint/docs-site.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Added examples/pug: Pug layout/page, feature mixin, self-updating time component template rendered by /time, Alpine counter/toggle, Vite htmx/alpine/CSS frontend; README and docs links. Verified go test, example lint, pnpm frozen-lockfile/build, just examples, docs-site.

Moved Alpine state/methods into Alpine.data("helloDemo", ...) in web/resources/js/app.js; Pug references x-data="helloDemo" and @click methods increment/toggle.

Switched the Alpine demo from an object literal to a HelloDemo class instance returned by Alpine.data("helloDemo", () => new HelloDemo()); public fields stay reactive and methods live on the prototype.

Converted the pug example frontend to TypeScript: resources/js/app.ts, tsconfig.json, typescript + @types/alpinejs dev deps, typed HelloDemo class; Vite input updated; pnpm typecheck/build and frozen lockfile pass.

Split HelloDemo class into web/resources/js/hello-demo.ts; app.ts imports and registers it with Alpine.data.

Groom 2026-12-21: ACs verified against examples/pug (module + main_test.go + web/ + README/docs links) and ticked.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added the simple Pug + HTMX + Alpine hello-world example with no Lua, including a self-updating component template and Vite frontend.
<!-- SECTION:FINAL_SUMMARY:END -->
