---
id: TASK-78
title: >-
  site serve/build: resolve theme and assets from siblings and site.toml
  (zero-flag preview)
status: To Do
assignee: []
created_date: '2026-12-06T15:44:00Z'
labels:
  - feature
  - cli
  - site
milestone: m-3
dependencies: []
ordinal: 78000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Serving a site currently needs three explicit inputs and a Node build to look right: `hex site serve docs/wiki/content --theme docs/wiki/theme --assets docs/wiki/public --dev`. Without --theme it errors (theme is a sibling of content/), and without --assets the page renders 200 but /assets/css/app.css 404s (the stylesheet is the built frontend). Make the zero-flag path work.

1) Sibling fallbacks in `sitecfg`/serve: --theme unset → try <content>/theme, then <content>/../theme; --assets unset → try <content>/../public (and maybe <content>/public). Same resolution for `hex site build`. Explicit flags always win; if nothing resolves, the current clear error stays.
2) `site.toml` config keys so a project declares its own layout: e.g. `theme = "../theme"` and `assets = "../public"` (paths relative to the content dir), read by both serve and build; CLI flags override config; sibling fallbacks are the last resort. Update the embedded site.toml/cue defaults (commented examples), provider config struct, and sitecfg.SiteFile.
3) Behaviour notes: --watch must also watch the resolved assets/theme? No — theme/assets are still restart-only (already documented); only content rebuilds. Keep that boundary explicit in long.md.
4) Docs: docs/wiki/content/site.toml gains theme/assets keys (dogfood), its README and the root README/justfile recipes simplify (just docs can drop the flags), examples/wiki too.
5) Tests (black-box): resolution precedence tests (flag > config > sibling fallback), serve integration proving css 200 with zero flags for a temp project laid out like docs/wiki, build equivalent, and an error case when nothing resolves. Manpage regen if flags/help text changes.

Scope: wiki-feature CLI/provider surface only (no hex/web changes, no engine rendering changes). Names post-TASK-77 (hex/site, hex site serve|build). golangci-lint absent locally — lint deferred to CI.
<!-- SECTION:DESCRIPTION:END -->
