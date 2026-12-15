---
id: TASK-175
title: 'docs: document Lua template scripts and directory scopes'
status: Done
assignee: []
created_date: '2026-12-15T17:15:00Z'
updated_date: '2026-12-15T20:01:00Z'
labels:
  - docs
  - lua
  - view
milestone: m-12
dependencies:
  - TASK-174
type: feature
ordinal: 175000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Document the Lua/Teal/Fennel template script feature end-to-end: arbitrary files, global exports, local privacy, shared directory scopes, inheritance/shadowing/collision rules, map-first data, embedding, function bridges, and component conventions without a component registry.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Reference documentation covers script discovery, globals/local, scopes, map-first data, embedding, Lua/SafeHTML errors and RuntimeFuncMap merging.
- [x] #2 A guide shows a colocated template + script helper/component-style directory and a clear migration note for data.lua-style files.
- [x] #3 docs/wiki search/graph/index links and site build stay green; no stale data-file-only wording remains.
- [x] #4 Examples cover .gotmpl and at least one preprocessor; docs-site/example-site and link checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Audit view/lua, view/scope, provider/theme/preview wiring, scaffold docs, and existing docs for stale embed/data.lua wording.
2. Add reference page for Lua/Teal/Fennel template scripts covering discovery, exports, scopes, map data, embedding, bridge, SafeHTML/errors, Jade RuntimeFuncMap, wiring, limits, and no registry/browser execution.
3. Add guide with colocated template+script/component directory, .gotmpl and Pug examples, .lua/.tl/.fnl coverage, and data.lua migration note.
4. Update docs/wiki view/site/guides/scaffold references and add working examples/wiki script/template demonstration.
5. Run docs-site/example-site, link/index/search/graph checks, grep for stale wording, review diff, commit once.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Documented Lua/Teal/Fennel template scripts end to end: new reference docs/wiki/content/reference/view/lua.md (discovery, globals/local, scopes, map-first vs typed structs, embedding, bridge/(value,err)/errors, SafeHTML + Teal declaration, Jade RuntimeFuncMap/MergeFuncs, provider/theme/preview/export wiring, no browser execution, no component registry, per-pooled-state mutable state limitation), new guide docs/wiki/content/guides/template-scripts.md (colocated helper + component directory, .gotmpl + Pug, .lua/.tl/.fnl, data.lua migration), and examples/wiki template scripts/templates rendered live through .gotmpl and .pug partials. Updated view/site/lua/CLI/scaffold docs and fixed stale //go:embed layouts pages wording in view and web-app guides. Updated site/export/export_test.go example-site stats and added template-script render assertions. Evidence: just docs-site, just example-site, gofmt clean, go build ./..., go vet ./..., go test -race ./...; docs/example built artifacts contain new pages in search/graph/index and zero wikilink--missing; independent review round 1 and round 2: 4/4 ACs PASS, 0 blocking findings; golangci-lint not part of local gate (reviewer reported 0 issues on site/export).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added reference and guide documentation for Lua/Teal/Fennel template scripts and directory scopes, updated related docs/wiki and scaffold docs, fixed stale embed wording, added working theme scripts/.gotmpl/.pug examples to examples/wiki, and updated the example-site export assertions. Why: TASK-175 documents the TASK-171..174 feature end to end and keeps examples/search/graph/docs builds green. Verification: just docs-site, just example-site, gofmt -l ., go build ./..., go vet ./..., go test -race ./...; built docs and example artifacts contain new pages in indexes/search/graph with no missing wikilinks. Review: independent subagent round 1 and round 2 verdict 4/4 ACs PASS, 0 blocking findings. Risks: none; feature code unchanged.
<!-- SECTION:FINAL_SUMMARY:END -->
