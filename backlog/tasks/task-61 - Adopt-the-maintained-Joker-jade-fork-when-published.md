---
id: TASK-61
title: Adopt the jade compiler fork once it has a compiler release
status: Done
assignee: []
created_date: '2026-12-05T17:10:00Z'
updated_date: '2026-12-15T22:28:00Z'
labels:
  - feature
  - wiki
  - view
  - icebox
milestone: m-3
dependencies:
  - TASK-114
ordinal: 61000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The fork is published at `github.com/jordanbrauer/jade` v0.2.0 and adoption is unblocked (owner update, 2026-12-15). This hex task is adoption only: pin the tagged fork in go.mod/go.sum, remove github.com/Joker/jade, update hex/view/jade to the v0.2.0 compiler API with an FS-aware adapter (`viewjade.New(fsys)`), keep package-level `Preprocess` compatible, integrate `site/render`/theme overlay FS with the FS-aware compiler so includes/extends resolve through the merged theme FS, and cover loops, attributes, `.jade` alias, and scoped Lua template scripts with `jade.RuntimeFuncMap`. Do not absorb fork parser/emitter work, add a Joker compatibility layer, add a component registry or path-specific docs/ exceptions, or convert the default theme off `html/template`.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A tagged jade compiler release is pinned in hex/go.mod and hex/view/jade uses it; dependency justification is recorded.
- [x] #2 Hex/view exposes an FS-aware adapter (for example viewjade.New(fsys)) while package-level Preprocess remains compatible.
- [x] #3 Site/render builds the compiler over the theme overlay FS and a loop-bearing .pug theme test passes; .jade remains alias coverage.
- [x] #4 HTMX/Alpine/Tailwind attribute fixtures pass through the hex integration.
- [x] #5 The default view engine remains html/template; decision-9 and the wrapped-libraries reference are updated only for the adoption contract.
- [x] #6 Scoped Lua template script functions are merged alongside jade.RuntimeFuncMap for Pug templates, and Pug calls to script functions are covered by integration tests.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Pin `github.com/jordanbrauer/jade v0.2.0` in go.mod/go.sum, drop `github.com/Joker/jade`, update examples/swapi module sums, and record dependency justification/version in decision-9 and wrapped-libraries.
2. Update `hex/view/jade` to the v0.2.0 API: delegate `Preprocess`/`RuntimeFuncMap`/`MergeFuncs`, add FS-aware `New(fsys, opts...)` and `WithDir`; wire `view/provider` through the FS-aware compiler.
3. Bind `site/theme.ViewBundle` preprocessors to the FS-aware compiler over the theme templates FS so `site/render` resolves includes/extends through the merged overlay FS.
4. Update Pug/Jade fixtures to v0.2.0 syntax and add black-box tests/fixtures for view/jade FS includes/extends/loops, HTMX/Alpine/Tailwind attributes, `.jade` alias, default html/template, and scoped Lua script funcs + `RuntimeFuncMap` in Pug across view/lua, view/provider, and site/render.
5. Update user-facing docs/examples for the adopted fork link/API/syntax; verify gofmt, vet, build, race tests, lua-check, docs-site, and example-site.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented against the published fork `github.com/jordanbrauer/jade` v0.2.0 (owner update 2026-12-15). The earlier fork-not-ready note is superseded.

What changed:
- `go.mod`/`go.sum` pin `github.com/jordanbrauer/jade v0.2.0`; `github.com/Joker/jade` is removed (including `examples/swapi`). Dependency justification/version recorded in decision-9, wrapped-libraries, and THIRD_PARTY_NOTICES.
- `hex/view/jade` delegates `Preprocess`, `RuntimeFuncMap`, and `MergeFuncs` to the fork and exposes `New(fsys, opts...)`, `WithDir(dir)`, and `Compiler`/`Option` aliases. Package-level `Preprocess` remains compatible (OS filesystem includes).
- `site/theme.ViewBundle` binds `.pug`/`.jade` preprocessors to the FS-aware compiler over the merged theme overlay FS; `site/render` uses that bundle, including for Lua template scripts. `view/provider` documents the FS-aware preprocessor option.
- Fixtures and docs use v0.2.0 Pug syntax (bare root identifiers, parenthesized calls), with `.pug` canonical and `.jade` as the alias. Added FS-aware include/extends/loop fixtures, an HTMX/Alpine/Tailwind attribute fixture, and script-func + `RuntimeFuncMap` Pug assertions.

AC evidence:
- #1: go.mod/go.sum pin v0.2.0; view/jade imports it; justification in decision-9/wrapped-libraries/THIRD_PARTY_NOTICES; no Joker/jade refs.
- #2: view/jade.New/WithDir + package Preprocess wrapper; `TestPreprocess_producesHTMLTemplateSource`, `TestNew_compilesIncludesAndExtendsThroughFS`, `TestEngine_rendersLoopsThroughFSCompiler`.
- #3: theme.ViewBundle builds FS-aware compiler over `th.Templates()`; `TestRenderer_compilesPugTemplatesOverMergedThemeOverlayFS` loops over sections/entries while extending base layout and overriding base partial, and `TestRenderer_loadsJadeAliasTemplatesThroughTheViewEngine` covers `.jade` pages/includes.
- #4: `TestEngine_rendersHTMXAlpineTailwindAttributes` parses rendered DOM from `view/jade/testdata/attrs/interop.pug` and asserts exact HTMX/Alpine/Tailwind attribute names/values.
- #5: default html/template untouched; decision-9 and wrapped-libraries updated for fork adoption only; existing html theme tests pass.
- #6: view/lua, view/provider, and site/render tests combine scoped Lua script funcs with `jade.RuntimeFuncMap` helpers in Pug (`pugGreeting("world")`, `greeting("world")`, `1 + 2`, `safeHTML`).

Verification: gofmt clean, go mod tidy -diff clean (root + examples/swapi), go build ./..., go vet ./..., go test -race ./... (all packages), just lua-check, just examples, just docs-site, just example-site, manual man-check (no docs/man diff). golangci-lint not installed locally; lint deferred to CI.
Review: independent subagent verdict 6/6 ACs PASS, 0 blocking findings; non-blocking findings addressed (runtime-helper test now uses arithmetic/safeHTML, mixed gotmpl fixture added, provider FS-aware Pug doc note, import grouping).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: adopted `github.com/jordanbrauer/jade` v0.2.0 in place of `Joker/jade`; added FS-aware `viewjade.New(fsys)`/`WithDir`, bound `site/theme.ViewBundle` Pug/Jade preprocessors to the merged theme overlay FS, updated Pug/Jade fixtures/docs to v0.2.0 syntax, and added coverage for FS includes/extends, loops, HTMX/Alpine/Tailwind attributes, `.jade` alias, and scoped Lua script funcs + `RuntimeFuncMap`.

Why: the fork provides working loops, FS-aware includes/extends, attribute preservation, and runtime helpers, unblocking TASK-61 adoption without a Joker compatibility layer or changing the html/template default.

Verification: gofmt clean, go mod tidy -diff clean, go build, go vet, go test -race ./..., just lua-check, just examples, just docs-site, just example-site, manual man-check; lint deferred to CI because golangci-lint is unavailable locally.

Risks: Pug/Jade templates now use the fork’s Go-expression subset and parenthesized calls (documented and migrated); package-level `viewjade.Preprocess` still resolves includes against the OS FS by design, so callers with embedded/overlay FS must use `viewjade.New(fsys).Preprocess`.
<!-- SECTION:FINAL_SUMMARY:END -->
