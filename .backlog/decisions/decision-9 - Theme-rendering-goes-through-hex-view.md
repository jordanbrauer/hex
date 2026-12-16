---
id: decision-9
title: 'Theme rendering goes through hex/view (Pug/Jade supported, default theme stays html/template)'
date: '2026-12-05T00:00:00Z'
status: accepted
---
> **Renamed (decision-13, TASK-77):** `hex/wiki` → `hex/site`, `hex wiki` → `hex site`,
> `wiki.toml` → `site.toml`, `--wiki-*` → `--hex-*`; this record keeps its original names.
> **Amended (TASK-61, 2026-12-15):** adopted the maintained fork
> `github.com/jordanbrauer/jade` v0.2.0 in place of `Joker/jade`.

## Context

The docs-engine plan locked "the engine owns stdlib html/template for
themes, not hex/view" (doc-6, resolved during design). That rule existed
because the engine had to stay framework-agnostic — a constraint ADR-0022
dissolved by folding the engine into hex.

Re-examining it: hex/view is the framework's template seam (an
html/template engine with extension→preprocessor mapping), and hex/view/jade
transpiles Jade/Pug to html/template source. Using it would let theme authors
pick a syntax and give real layout inheritance via Pug's extends/block.

Probing Joker/jade v1.1.3 (then latest release) showed `each` was unusable: it
emitted `{{ range .List }}` with the loop-variable assignment commented out,
and raw template actions could not be smuggled through (`- {{ … }}` became an
HTML comment). Loops are mandatory for a docs theme (nav sections, entry lists,
tags, TOC, backlinks, search hits), so Jade could not carry the default theme.
The maintained fork `github.com/jordanbrauer/jade` v0.2.0 later fixed loops
(`each`/`for`, scope binding, `each ... else`), added FS-aware
includes/extends, preserved HTMX/Alpine/Tailwind attributes, exposed
`RuntimeFuncMap()`, and shipped source-located diagnostics.

## Decision

Accepted (2026-12-05; amended 2026-12-15 for fork adoption): wiki/render loads
theme templates through hex/view.Engine rather than html/template.ParseFS
directly:

- `.html` and `.gotmpl` load as plain templates; `.pug` (canonical) and
  `.jade` (compatibility alias) load via hex/view/jade's preprocessor bound to
  an FS-aware compiler over the view or merged theme-overlay filesystem. A
  brand theme may ship any mix, and Pug include/extends resolve through the
  same FS as the page templates.
- The default theme stays in html/template — portable, loop-capable, and not
  coupled to one template dialect.
- hex/view/jade wraps `github.com/jordanbrauer/jade` v0.2.0 (a maintained fork
  of Joker/jade) and exposes `New(fsys)` for FS-aware compilation while keeping
  package-level `Preprocess` compatible with the upstream preprocessor shape.
- `hex/view/jade.RuntimeFuncMap()` supplies the compiler helpers emitted
  Pug/Jade source relies on; `hex/view/jade.MergeFuncs(layers...)` merges them
  with app, theme, and scoped Lua template-script funcs. Script funcs and
  runtime helpers are available together to Pug templates.

## Consequences

> Note (2026-12-06): after decision-11/TASK-67 the engine ships no default
> theme at all. The "default theme stays html/template" rule now applies to the
> two site projects (`docs/wiki/theme`, `examples/wiki/theme`), not to
> `hex/site`.

- doc-6's "engine owns stdlib html/template, not hex/view" resolution is
  superseded (annotated there).
- wiki/render depends on hex/view (+ hex/view/jade) — intra-module for the
  adapter; the compiler dependency is `github.com/jordanbrauer/jade` v0.2.0,
  replacing `github.com/Joker/jade`.
- `site/theme.ViewBundle` binds the Pug/Jade preprocessors to the FS-aware
  compiler over the merged theme overlay FS, so includes/extends follow the
  same overlay precedence as page templates; `.jade` remains an alias for
  `.pug`.
- Pug/Jade templates use the fork's single Go-expression subset and runtime
  helper map; there is no compatibility layer for Joker/jade syntax.
- Cross-syntax overrides are last-walk-wins; overriding a page in the same
  extension as the default is the reliable path. Documented in the theme docs.
