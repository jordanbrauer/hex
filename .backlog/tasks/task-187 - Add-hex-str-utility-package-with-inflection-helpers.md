---
id: TASK-187
title: Add hex/str utility package with inflection helpers
status: Done
assignee: []
created_date: '2026-12-16T21:11:00Z'
updated_date: '2026-12-16T21:58:00Z'
labels:
  - utility
  - str
  - scaffolder
dependencies: []
ordinal: 187000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add the stateless hex/str utility package (case conversion, slug, truncate, title, singular/plural via github.com/jinzhu/inflection), delegate generator/docs naming helpers to it, record the dependency, and test it as a purity-contract utility.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex/str provides stateless case helpers (Pascal/Camel/Snake/Kebab/Title), Slug, Truncate, and English Singular/Plural via github.com/jinzhu/inflection with no provider or container coupling.
- [x] #2 Generator/docs naming helpers delegate to hex/str and existing behavior/tests remain green.
- [x] #3 Dependency justification is recorded in wrapped-libraries.md and go.mod/go.sum are tidy.
- [x] #4 gofmt, go vet, race tests, examples and changed-package lint pass.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Added hex/str utility package with tests; delegated generator case/plural helpers and make docs humanize to it; added jinzhu/inflection v1.0.0 direct dependency and wrapped-libraries entry.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added hex/str naming/slug/truncate/inflection utility and reused it from generators/docs; tests and gates green.
<!-- SECTION:FINAL_SUMMARY:END -->
