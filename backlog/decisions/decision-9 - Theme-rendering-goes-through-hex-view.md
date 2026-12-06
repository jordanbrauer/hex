---
id: decision-9
title: 'Theme rendering goes through hex/view (jade supported, default theme stays html/template)'
date: '2026-12-05T00:00:00Z'
status: accepted
---
> **Renamed (decision-13, TASK-77):** `hex/wiki` → `hex/site`, `hex wiki` → `hex site`,
> `wiki.toml` → `site.toml`, `--wiki-*` → `--hex-*`; this record keeps its original names.

## Context

The docs-engine plan locked "the engine owns stdlib html/template for
themes, not hex/view" (doc-6, resolved during design). That rule existed
because the engine had to stay framework-agnostic — a constraint ADR-0022
dissolved by folding the engine into hex.

Re-examining it: hex/view is the framework's template seam (an
html/template engine with extension→preprocessor mapping), and hex/view/
jade transpiles Jade/Pug to html/template source. Using it would let
theme authors pick a syntax and give real layout inheritance via Jade's
extends/block.

Probing Joker/jade v1.1.3 (latest release) showed `each` is unusable: it
emits `{{ range .List }}` with the loop-variable assignment commented
out, and raw template actions cannot be smuggled through (`- {{ … }}`
becomes an HTML comment). Loops are mandatory for a docs theme (nav
sections, entry lists, tags, TOC, backlinks, search hits), so Jade cannot
carry the default theme.

## Decision

Accepted (2026-12-05): wiki/render loads theme templates through
hex/view.Engine rather than html/template.ParseFS directly:

- `.html` and `.gotmpl` load as plain templates; `.jade`/`.pug` load via
  hex/view/jade's preprocessor. A brand theme may ship any mix.
- The default theme stays in html/template — portable, loop-capable, and
  not hostage to an unmaintained parser's codegen bugs.
- Theme authors can use Jade today for loop-free markup; when upstream (or
  a maintained alternative) fixes `each`, converting the default theme is
  purely additive — the seam is already in place.

## Consequences

> Note (2026-12-06): after decision-11/TASK-67 the engine ships no default
> theme at all. The "default theme stays html/template" rule now applies to
> the two site projects (`docs/wiki/theme`, `examples/wiki/theme`), not to
> `hex/site`.

- doc-6's "engine owns stdlib html/template, not hex/view" resolution is
  superseded (annotated there).
- wiki/render now depends on hex/view (+ hex/view/jade) — intra-module,
  no new external dependency.
- Cross-syntax overrides are last-walk-wins; overriding a page in the same
  extension as the default is the reliable path. Documented in the theme
  docs.
- If Jade loops are ever needed, the honest path is vendoring + patching
  Joker/jade (NOTICE.md) — a separate decision, not done here.
