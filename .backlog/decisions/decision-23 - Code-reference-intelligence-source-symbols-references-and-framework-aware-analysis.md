---
id: decision-23
title: >-
  Code reference & intelligence: source symbols, references and framework-aware
  analysis
date: '2026-12-07T20:51:00Z'
status: proposed
---

## Context

Decision-22 covers reference documentation generated from **data the app
already models**: the CLI tree, Lua module descriptors, OpenAPI operations,
and the site content graph. That produces command/module/operation pages and
a vim-wiki-like link structure.

It does not cover the **application's source code**: packages, types,
interfaces, functions, methods, doc comments, and the relationships between
them. Users still read Go source (or `go doc`/godoc) to understand a
controller, middleware, command or provider, and there is no "find
references" view, no cross-link from an API operation to its handler, and no
code-level pages in the site graph.

Owner direction (2026-12-07): eventually add a godoc/phpdoc-like code
reference layer that renders application symbols — controllers,
middlewares, commands, providers, and so on — into the same site/wikilink
structure, with reference relationships similar to GitHub's "go to
reference / view references", plus baked-in code analysis. This is
explicitly far ahead: it comes after decision-22's introspect is up to speed
and the rendered artifacts already discussed have proven themselves.

## Proposed direction (draft — not yet accepted)

- **Build-time symbol index.** Use the Go toolchain (`go/packages`,
  `go/doc`, `go/types`, AST) to index the application module: packages,
  exported types/interfaces/functions/methods, doc comments, signatures,
  positions, build tags, and references/uses. A `go/packages`-based index is
  the Go-native equivalent of godoc; no runtime reflection and no source
  shipped at runtime.
- **Framework-aware classification.** Identify the things that matter to a
  hex app — controllers, middlewares, commands, providers, routes, event
  subscribers, queue jobs — from existing conventions (interfaces, marker
  comments, provider registrations) rather than a hard-coded package list.
- **Reference graph.** Record symbol-to-symbol references at minimum
  (imports, type uses, calls, interface implementations, route registration)
  and expose "referenced by" / "uses" lists. Call-graph or dataflow analysis
  is a later depth question, not v1.
- **Code pages.** Render package and symbol pages with doc comments,
  signatures, source snippets and repository/commit line links; deterministic
  anchors; cross-links to CLI/Lua/OpenAPI pages from decision-22 and back.
  The pages join the site graph, search index and backlinks like any other
  entry.
- **Opt-in and scoped.** Code reference generation is a build-time,
  consumer-controlled feature: an app may publish its public API, its whole
  codebase, or nothing. Source snippets must never leak secrets or private
  symbols by default; a public docs site and an internal docs site may
  differ.
- **Later depth.** Lua/Teal symbol pages (from descriptors/stubs), richer
  route/controller graphs, and possibly language-server-style features
  (hover, references) built on the same index.

## Open questions

- **Scope:** hex's own framework code vs a consumer app vs both; exported-only
  first or all symbols; Go-only v1 or Lua/Teal alongside?
- **Analysis depth:** references only, call graph, interface-implementation
  graph, or dataflow? How precise can it be with interfaces, reflection,
  build tags and generated code?
- **Classification:** which conventions identify controllers/middlewares/
  commands/providers, and how to avoid hard-coding package paths?
- **Rendering:** a `/code` section or per-package pages; docs comments vs
  source snippets; how much source is shown; anchors and line links.
- **Source hosting:** GitHub/commit URL vs relative paths; how versions map
  to releases; what happens for private repositories.
- **Security/privacy:** opt-in filtering of private symbols, secrets in
  snippets, internal vs public docs builds.
- **Build cost/caching:** `go/packages` type-checking a large app is not
  free; incremental/cached index? generated artifacts committed or built in
  CI?
- **Manifest integration:** does the code index extend decision-22's manifest
  (one schema/version) or ship as a separate code manifest consumed by the
  same renderers?
- **Link scheme:** symbol slugs (`/code/<pkg>/<symbol>`), anchors, aliases,
  collisions with hand-written pages; how CLI/Lua/API pages link to symbols.
- **Tooling:** pure `go/packages`/`go doc` vs a doc renderer; tree-sitter or
  other parsers for non-Go; any LSP reuse.

## Consequences

- No code lands now; this is intentionally after decision-22 is accepted,
  implemented, and proven on CLI/Lua/OpenAPI reference pages.
- When accepted, work splits into: symbol index/analysis, framework
  classification, reference graph, code-page renderer, site integration
  (virtual entries), source-link/privacy policy, and opt-in configuration.
- Build-time analysis becomes part of the docs pipeline for apps that opt in;
  the manifest and slug/link scheme from decision-22 should be reused rather
  than duplicated.
- Code pages will be only as complete as the analysis: interface dispatch,
  reflection, generated code and build-tag variants remain honest gaps.
