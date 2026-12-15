---
id: TASK-171
title: 'view: add directory-scoped template sets'
status: To Do
assignee: []
created_date: '2026-12-15T17:15:00Z'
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
- [ ] #1 view builds a directory scope tree from the template filesystem and preserves the existing single-scope behavior when no child scopes exist.
- [ ] #2 Root scope funcs/data are inherited; child scopes shadow parent names; sibling scopes are isolated; same-scope duplicate names are load-time errors.
- [ ] #3 Render and Partial select the template scope by template path; inherited templates/partials and Pug include/extends caller-scope behavior are documented and tested.
- [ ] #4 Tests use Go funcs/data only and cover inheritance, shadowing, duplicate errors, sibling isolation and partials.
- [ ] #5 gofmt, vet, build and race tests pass; no Lua dependency is added to the core view engine.
<!-- AC:END -->
