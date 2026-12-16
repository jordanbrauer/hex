---
id: TASK-112
title: 'site/lua: filter/action bridge + generated stub (decision-14, module shape)'
status: Done
assignee: []
created_date: '2026-12-07T01:19:00Z'
updated_date: '2026-12-07T21:29:00Z'
labels:
  - lua
  - site
  - feature
milestone: m-8
dependencies:
  - TASK-102
  - TASK-111
  - TASK-123
ordinal: 112000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Lua half of decision-14, on top of TASK-111 (Go hooks registry) and the decision-18 module descriptor (TASK-102/123 ADR). Model site/lua as a module with installer semantics: `site.block` (existing), `site.filter(name, fn, priority?)`, `site.action(name, fn, priority?)`, with explicit Lua context tables (page/site) documented in the stub. Strict content-filter failures fail the build; action failures log and continue. Generate the `site` Teal stub via hex gen-lua (no hand-written stub). Load scripts from the same Source FS as blocks; keep the registry frozen after Boot.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 site/lua exposes block/filter/action through the decision-18 module shape; installer semantics documented.
- [x] #2 Lua filter registered in a fixture changes build output; failing filter fails the build; failing action logs and continues (tests).
- [x] #3 Context table shapes match decision-14 and are covered by Teal type-checking against the generated stub.
- [x] #4 Hex gen-lua emits the site stub; no hand-written .d.tl remains; docs/man regenerated.
- [x] #5 Depends on TASK-111 (Go registry), TASK-102 (module shape) and TASK-123 (ADR); no new dependencies. The simple-modules migration (TASK-104) is not a prerequisite.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Migrate site/lua to New(bindings) *lua.Module with block/filter/action, explicit page/site context tables, docs + generated stub.
2. Add the hooks bridge (value/context conversion, strict filters, tolerant actions, priority) in site/lua.
3. Choose order (a): site/provider binds site.hooks in Register and defers site.blocks resolution to Boot; site/lua/provider registers after it. Document in both providers and docs/wiki.
4. Add gen-lua catalog entry and regenerate site/lua/site.d.tl + docs/man.
5. Tests: black-box Lua filters/actions/blocks, failure policy, priority/tie-break, invalid name/kind, provider ordering, Teal stub positive/negative.
6. Verify: gofmt, build, vet, test -race, examples, lua-check, gen-man, lint.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented. site/lua is now a decision-18 module descriptor (New(Bindings) *lua.Module, module name site) exposing block/filter/action, with module.md + docs/*.md and a generated site.d.tl from the genlua catalog. Bindings{Hooks *hooks.Registry, Blocks *Blocks}; New never dereferences them.

Bridge (site/lua/hooks.go): registers dynamic filters/actions into site/hooks with priority (default 10 via Call) and explicit table<->context conversion for every v1 hook value (bool, string, []TOCItem, []string, Frontmatter, Page, Document). Filters are strict (wrong type or Lua error fails the build; optional second return is a reported error); actions are tolerant (Lua error is logged by hooks.Perform and remaining actions run). Unknown hook name / wrong kind / non-integer priority / missing registry / post-freeze registration all return the (value, err) tuple with a clear message. Context tables follow decision-14: page{slug,title,summary,source_path,section,meta,flags,html,plaintext,toc} with artifacts only for the hook that owns them, site_context{info,entries}. meta omits title/summary per decision-14 (they are page fields); verified_until is RFC 3339 or "". Record-shaped values merge onto the incoming value; scalar/list values replace.

Ordering (option a from the ticket notes): site/provider still binds site.hooks in Register and freezes at Boot, but resolves the soft site.blocks binding and attaches the block extension in Boot instead of Register. site/lua/provider must now register AFTER site/provider; its Register resolves site.hooks (optional), installs the module and loads scripts, so filters/actions land before the freeze. Go-only apps keep the default empty registry; site.block still works without site.hooks (the filter/action functions report the missing binding). Documented in both provider packages, site/lua package docs, module.md and docs/wiki/content/hooks.md.

Teal: genlua now catalogs site; site.d.tl declares page/page_meta/page_section/page_flags/toc_item/frontmatter/infobox_field/site_context/site_info/entry_summary/document/block_context records. Callback parameters are typed (function(ctx: any): string / function(value: any, context: any): any / function(context: any)) because Teal does not contextually type anonymous callbacks and a requiring script cannot name a module's local records; the bridge's tables are asserted field-by-field from Lua and the records are type-checked by splicing testdata fixtures into the generated stub (stubWithFixture), with a negative read-drift fixture. That nested-function-with-return-type parameter needs parentheses in the stub (Teal parser).

Tests: site/lua (blocks preserved; filters/actions/priority/tie-break/context shapes/invalid names/frozen/missing registry; Teal positive+negative), site/lua/provider (blocks still bind; filters reach a bound registry; missing registry reported), site/provider (first served build and post-Reload carry a Lua block + filter, registry frozen, serve.started once, Go-only default registry). Evidence: gofmt/build/vet clean, go test -race ./... green, just examples, just lua-check, gen-man diff empty, GOTOOLCHAIN=go1.26.11 just lint 0 issues, ./hex site build smoke test.

Review: independent subagent, round 1 found two blocking findings (Teal record coverage, block-through-provider coverage) - both fixed and re-verified in round 2: 5/5 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Migrated site/lua to a decision-18 module descriptor (block/filter/action) and bridged Lua into the site/hooks registry with decision-14 context tables. site/provider now resolves site.blocks at Boot so site/lua/provider registers after it and Lua hooks land before the freeze; documented in providers and docs/wiki. site.d.tl is generated via the genlua catalog (no hand-written stub), hex.3 regenerated. Verification: gofmt/build/vet/race green, examples, lua-check, gen-man, lint 0 issues. Risks: provider order is a breaking change for apps that registered site/lua/provider first (filters now report a missing site.hooks binding); Teal callbacks cannot be annotated with the context records (local to the stub), so record shapes are Teal-checked via spliced fixtures and asserted from Lua at runtime.
<!-- SECTION:FINAL_SUMMARY:END -->
