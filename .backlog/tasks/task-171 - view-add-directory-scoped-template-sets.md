---
id: TASK-171
title: 'view: add directory-scoped template sets'
status: Done
assignee: []
created_date: '2026-12-15T17:15:00Z'
updated_date: '2026-12-15T19:17:00Z'
labels:
  - view
  - frontend
milestone: m-12
dependencies: []
type: feature
ordinal: 171000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The template engine currently has one global html/template set and FuncMap. Add the lexical directory-scope foundation for Lua/template scripts: root scripts/funcs/data inherited by descendants, child shadowing, sibling isolation, same-scope duplicate errors, and per-scope template compilation/dispatch for Render and Partial. This task is Go-only; no Lua loader.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 view builds a directory scope tree from the template filesystem and preserves the existing single-scope behavior when no child scopes exist.
- [x] #2 Root scope funcs/data are inherited; child scopes shadow parent names; sibling scopes are isolated; same-scope duplicate names are load-time errors.
- [x] #3 Render and Partial select the template scope by template path; inherited templates/partials and Pug include/extends caller-scope behavior are documented and tested.
- [x] #4 Tests use Go funcs/data only and cover inheritance, shadowing, duplicate errors, sibling isolation and partials.
- [x] #5 gofmt, vet, build and race tests pass; no Lua dependency is added to the core view engine.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add ScopeTree/Bundle.Scopes/WithScopes Go seams for per-directory funcs and data defaults with duplicate detection.
2. Build a directory scope tree from the template FS and per-scope html/template sets with inheritance, shadowing, sibling isolation, and root-only single-set compatibility.
3. Dispatch Render/Partial/Lookup by template path, merge map-root scope data defaults, and preserve struct-root and existing Engine APIs.
4. Add black-box testdata fixtures/tests for inheritance, shadowing, sibling isolation, duplicate errors, inherited partials, Render/Partial dispatch, Pug include/extends caller scope, and no-child-scope compatibility.
5. Document directory scopes and Pug include/extends behavior in view package docs and docs/wiki view reference; verify gofmt, vet, build, race tests.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented the Go-only directory-scope foundation in hex/view.

- Added ScopeTree/NewScopeTree/Add (view/scope.go) with per-directory funcs/data, shared lexical name space, duplicate detection naming both sources, and validation.
- Added Bundle.Scopes and WithScopes; buildEngineScopes builds the directory tree from the template FS and resolves one html/template set per scope branch, preserving the single root set when no child scopes exist.
- Render/Partial/Lookup dispatch by template path; inherited templates/partials work; map[string]any roots merge inherited data defaults with handler values winning and struct roots keep funcs only.
- Added black-box view/scope_test.go plus testdata/scopes fixtures covering inheritance, child shadowing, sibling isolation, duplicate errors, inherited partials, Render/Partial dispatch, root-only compatibility, and Pug include/extends caller scope.
- Documented scopes and Pug include/extends behavior in view package docs, bundle docs, and docs/wiki/content/reference/view.md.

Evidence: gofmt -l . (empty); go build ./...; go vet ./...; go test -race ./... all pass; no go.mod/go.sum change or Lua dependency in view.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added lexical directory template scopes to hex/view (ScopeTree, Bundle.Scopes, WithScopes, per-scope template sets, path-based Render/Partial/Lookup dispatch, map-root data defaults) with black-box tests/fixtures and reference docs.
Why: TASK-171 foundation for m-12 Lua template scripts without adding any Lua loader/dependency.
Verification: gofmt clean, go vet, go build, go test -race ./...; targeted view scope tests cover inheritance/shadowing/isolation/duplicates/partials/Pug caller scope.
Risks: none blocking; cross-scope template name overrides and script loading are deferred to TASK-172+
<!-- SECTION:FINAL_SUMMARY:END -->
