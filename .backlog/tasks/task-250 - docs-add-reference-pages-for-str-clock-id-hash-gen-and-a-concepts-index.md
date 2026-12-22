---
id: TASK-250
title: 'docs: add reference pages for str, clock, id, hash, gen and a concepts index'
status: Done
assignee: []
created_date: '2026-12-21T19:55:00Z'
updated_date: '2026-12-22T22:09:00Z'
labels:
  - docs
  - wiki
milestone: m-25
dependencies: []
type: docs
ordinal: 250000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
docs/wiki/content/reference/style-guide.md promises one page per package and a concepts section, but reference/{str,clock,id,hash,gen}.md and content/concepts/ are missing (the empty concepts section was dropped from site.toml in the 2026-12-21 grooming). Add the five reference pages and a concepts index, then restore the concepts section.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 docs/wiki/content/reference/{str,clock,id,hash,gen}.md exist with accurate API coverage, cross-linked into the site graph.
- [x] #2 content/concepts/ index page exists (covering App, Container, Binding, Provider, Bootstrap) with the concepts section restored in site.toml and the style-guide/README promises updated.
- [x] #3 just docs-site and just example-site build with all links resolving.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Added str/clock/id/hash/gen reference pages and concepts index, restored concepts section in site.toml, updated style-guide/README promises and cross-links; docs-site/example-site pass with zero broken wiki links.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: five package reference pages, concepts index, site.toml concepts section, site/style/README/CONTRIBUTING/overview docs and reciprocal links. Verification: gofmt, go build, go vet, go test -race, just docs-site, just example-site, just check, git diff --check; reviewer fixes applied (clock nil, hash base64, gen snippets/template path).
<!-- SECTION:FINAL_SUMMARY:END -->
