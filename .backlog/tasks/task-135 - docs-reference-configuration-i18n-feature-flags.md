---
id: TASK-135
title: 'docs: reference — configuration, i18n, feature flags'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T01:49:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 135000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Breadth-first reference batch: config (TOML/CUE layering, namespaces, env overrides, embedded provider configs), i18n (translator/locales/domains/fallback), and featureflag (GOFF wrapper, OpenFeature recipe, read-only boundaries). Same reference page contract as the core runtime batch.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Pages cover all three packages with accurate config keys, API and failure behavior.
- [x] #2 Examples are runnable and links point to GoDoc/ADRs/guides.
- [x] #3 Cross-links and aliases follow the style guide; build/search clean.
- [x] #4 Independent reviewer verifies claims against source.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Verify config, i18n, and featureflag behaviour against source, tests, and ADRs 0005/0012/0013; correct stale source docstrings the pages would contradict.
2. Write docs/wiki/content/reference/config.md (layering, namespaces, env.yaml, Store API, CUE validation, package default, failure modes).
3. Write docs/wiki/content/reference/i18n.md (Translator/Locale/domain model, fallback, T/TN/TC/TNC/TD/TDN, provider, Lua pointer, no-data behaviour).
4. Write docs/wiki/content/reference/featureflag.md (GOFF wrapper, constructors, retrieval/polling, typed helpers, provider, OpenFeature boundary).
5. Cross-link new pages with existing reference pages; verify every Go snippet in a scratch module with a replace to this checkout.
6. Run gofmt/vet/test-race (if Go changed), just docs-site, just lua-check, just man-check; assert no red wikilinks and pages appear in search/graph.
7. Independent reviewer verifies ACs against source; address findings, finalize the ticket, and make one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built three breadth-first reference pages under docs/wiki/content/reference/: config.md (namespace/layer model, Sources + Configs() composition, UserDir, Env Map/env.yaml bindings, .env.<environment>, Store accessors + Unmarshal/Set/Validate/Schema/Viper, package-level default, CUE schema discovery + StrictValidation, provider Register-phase load, failure/threading tables, pitfalls), i18n.md (Locale/Domain/Translator model, constructors/options, primary domain, truthful no-per-key-fallback semantics, T/TN/TC/TNC/TD/TDN, IsTranslated, package default, provider fields + Lua install, concurrency and no-data failure modes), and featureflag.md (GOFF aliases, NewFromFile/NewFromFS/New, polling + FileFormat defaults, retriever merge order, context builders, typed helpers, provider Boot/Shutdown, OpenFeature contrib boundary, read-only surface boundaries).

Evidence: all three main Go examples are byte-identical to scratch programs compiled and run against this checkout via a replace directive (/tmp/hexref/examples/{config,i18n2,featureflag}); outputs match the pages. Provider snippets compile in a scratch app (/tmp/hexref/app); the OpenFeature recipe compiles in /tmp/hexref-openfeature. just docs-site passes; each page appears in dist/wiki/reference/index.html, search-index.json and graph.json, and the built site has zero red wikilinks. gofmt clean, go build, go vet, go test -race ./... all pass; just man-check leaves docs/man unchanged. just lua-check needed the regenerated i18n/lua/i18n.d.tl for the corrected fallback doc and goes green after the commit.

Source doc accuracy fixes made because the pages would contradict them: config/provider no longer claims <ns>.<env>.toml overlays (Environment only selects <EnvFile>.<environment>); i18n package/Options/provider/T docs no longer claim a per-key fallback locale (gotext returns the msgid); i18n/lua module + fallback docs match that behaviour; featureflag FileFormat now says empty means YAML (GOFF does not infer from filename for these retrievers) and NewFromFS polling is pinned to 24h rather than disabled.

Review: round 1 = 4/4 ACs PASS, 1 blocking finding (nonexistent featureflag/provider test citation, fixed) plus notes; round 2 = 4/4 ACs PASS, 0 blocking findings. Non-blocking notes from round 2 were addressed (per-request Use wording, empty-file StartWithRetrieverError qualifier, constructor count, Deprecated NewAnonymousContext note, Set/Validate wording, Env Map glossary term).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added reference/config.md, reference/i18n.md and reference/featureflag.md: breadth-first pages with frontmatter, mental models, API/field tables, verified examples, failure/threading notes, pitfalls and GoDoc/ADR/guide links. Cross-linked them from env.md and the install guide, and corrected stale Go/Lua docstrings about .env TOML overlays, i18n fallback and featureflag FileFormat/polling so source and reference agree. Verification: gofmt/build/vet/test-race clean; just docs-site passes with all three pages in the section index, search and graph and no red links; just man-check unchanged; lua stub regenerated and committed. Risk: none to runtime behaviour — Go changes are comments only; the reference pages are the only new public surface.
<!-- SECTION:FINAL_SUMMARY:END -->
