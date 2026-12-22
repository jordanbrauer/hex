---
id: TASK-21
title: Config source-prefix routing
status: Done
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-22T19:55:00Z'
labels:
  - feature
  - config
milestone: m-25
dependencies: []
references:
  - .backlog/docs/doc-2 - Follow-ups-and-Ideas.md
ordinal: 21000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
config.String("hex:database.dsn") per-source reads — the most fleshed-out design sketch in .backlog/docs/doc-2 - Follow-ups-and-Ideas.md; deferred until the config-publish flow is proven.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 config.String("hex:database.dsn") per-source reads per the doc-2 sketch, implemented over the existing config loader without changing unprefixed keys.
- [x] #2 Precedence rules (source prefix vs env overrides) documented; unknown source prefix returns a validation error instead of silently zero.
- [x] #3 Tests plus reference/config docs update; doc-2 deferral note removed.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add config.Source named layer type over Config.Sources []fs.FS and per-source Store views loaded from raw TOML layers.
2. Route source-prefixed lookups (first-colon split) to per-source views, add Lookup validation error API, preserve unprefixed merged behavior.
3. Add black-box tests with embedded testdata fixtures for per-source reads, precedence, errors, nested/colon values, ordering/collisions.
4. Update reference/config docs, guide note, and remove doc-2 deferral section.
5. Run gofmt, build, vet, race, just check, diff check.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Added config.Source named layers and per-source raw TOML routing (hex:/app:/vendor:) over existing Sources order and loader; merged unprefixed behavior preserved. Added Get* error-returning typed accessors with prefix validation errors; legacy accessors preserved as documented zero-on-error wrappers. Tests/fixtures, reference/guide docs, and doc-2 cleanup included.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: config.Source{Name,FS}, per-source Store views, prefixed lookup routing, Get* error-returning accessors, validation errors for unknown/malformed prefixes, tests/testdata, docs, doc-2 deferral removal. Why: TASK-21 source-prefix routing. Verification: gofmt clean, go build, go vet, go test -race, just check, git diff --check. Risks/follow-ups: legacy String/Int/etc remain zero-on-error for compatibility; source-prefixed reads are raw source layers bypassing env/UserDir/merged Set.
<!-- SECTION:FINAL_SUMMARY:END -->
