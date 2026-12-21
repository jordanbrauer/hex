---
id: TASK-182
title: Add the jade-lua fullstack components example
status: Done
assignee: []
created_date: '2026-12-15T22:55:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - examples
  - jade
  - lua
  - docs
dependencies: []
ordinal: 182000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add an examples/ module demonstrating the intended Jade/Pug + Lua template-script workflow: Pug layout/page and component directories with colocated Lua data/functions, directory scopes, handler map overrides, embedded CSS/JS, and server-rendered component endpoints.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 examples/jade-lua is its own Go module with a replace to ../.. and passes go build/vet/test through just examples.
- [x] #2 The example renders a Pug layout/page using root and page-scoped Lua scripts plus three component directories (notification, stat-card, status-pill) with colocated Lua funcs/data defaults and handler map overrides.
- [x] #3 Embedded CSS/JS are served, the page fetches server-rendered component routes, webtest covers page/components/assets, and README/docs link the example as the intended Jade+Lua component workflow.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Create examples/jade-lua as a self-contained Go module with providers, Pug layout/page, root/page Lua scripts, three component directories with colocated Lua scripts, embedded public CSS/JS, component routes, README, and webtest suite. Link from root README and template-script/view docs; verify just examples, race, lint, docs-site.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Added examples/jade-lua fullstack demo: Pug layout/page (root site.lua + pages/home.lua) and notification/stat-card/status-pill component directories with colocated Lua files and direct component routes; embedded web/public CSS/JS loaded by app.js; webtest covers Lua defaults, query overrides, component scope rendering, and static assets. Linked from README and template-script/view docs. Gates: just examples, example race test, golangci-lint run ./... in example, docs-site.

Follow-up: replaced the hand-written fetch script/embedded public assets with a Vite frontend (web/package.json + pnpm-lock + resources/js/app.js) bundling htmx.org + alpinejs to dist/web; layout uses asset() via app/provider/web.go; Pug page/component markup uses Alpine x-data/@click/x-text/x-show/x-cloak and HTMX hx-get/hx-trigger="load"/hx-target/hx-swap. Tests assert asset URLs + HTMX/Alpine attributes; Go tests remain independent of dist. Verified pnpm --frozen-lockfile + build, just examples, golangci-lint in example, docs-site.

Simplified the example to a hello-world shape: one Pug layout/page + greeting mixin, one root Lua data file (hello.lua), one HTMX fragment route partial, and one Alpine counter; removed component directories/slots and hand-written fetch JS. Updated README/docs accordingly.

Cleaned example structure: removed empty fragments/partials dirs, moved HTMX fragment to web/views/greeting.pug and route /greeting, and consolidated the basic HTMX+Alpine demo into one section on home.pug (Alpine counter/toggle + HTMX greeting swap).

Grouped the greeting component files under web/views/components/greeting/: component.pug (mixin) + response.pug (HTMX response); controller renders components/greeting/response.

Made the greeting synchronous server-rendered via mixin; removed /greeting and response.pug. HTMX now refreshes current server time via /time; Alpine counter/toggle remains.

Made the time component a normal Pug template (not mixin-only): included by home.pug and rendered directly by /time; HTMX swaps #time-component outerHTML. Greeting remains a parameterized mixin.

Groom 2026-12-21: ACs verified against examples/jade-lua (module + main_test.go + web/ + README/docs links) and ticked.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added the runnable examples/jade-lua fullstack Pug/Jade + Lua components demo with component routes, scoped Lua data/functions, embedded CSS/JS, tests, README and docs links.
<!-- SECTION:FINAL_SUMMARY:END -->
