---
id: TASK-221
title: 'web: shared HTTP error boundary, recovery, mapping, and reporting'
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-17T20:33:00Z'
labels:
  - web
  - model
  - http
  - feature
milestone: m-19
dependencies:
  - TASK-218
ordinal: 221000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Implement the shared HTTP error boundary from ADR-0036/doc-15: hex/web default error handler/middleware normalizes returned errors and recovered panics to RFC 9457 application/problem+json with status/title from kind/mapping, safe rendered detail, instance, code/kind, fields, and public attrs/details; no cause/stack/internal leak. Replace/wrap Echo stock recovery so panics and returned errors follow one path with request/trace correlation. Support app/provider custom code->status/title mapping and reporter/HTML renderer hooks (site provider HTML 500 override, model/http reuse shared writer instead of duplicate problem format). Raw Echo controllers and model routes share behavior; existing error shapes for model validation remain compatible/better. Add provider mapping/reporter configuration, black-box HTTP tests for returned errors, panics, custom mapping, visibility/fields/attrs, and docs updates.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex/web installs one default hex error/recovery boundary for all routes: returned errors and recovered panics become RFC 9457 problem+json with correct status/title/detail/instance/code/kind/fields/public attrs; no cause/stack/internal data leaks.
- [ ] #2 Echo recovery is replaced/wrapped so panics and returned errors share normalization/reporting with request/trace correlation; app/provider configuration supports custom code->status/title mapping and reporter/renderer hooks.
- [ ] #3 model/http uses the shared problem writer/normalization instead of owning a separate format; site/provider HTML 500 rendering delegates normalization/reporting while keeping HTML output; raw Echo controllers get the same problem behavior.
- [ ] #4 Black-box tests cover built-in kinds, custom mapping, validation fields/attrs/visibility, panics, raw/model/site routes, HEAD/no-content behavior, correlation/reporting once, and compatibility; docs/wiki HTTP/error reference updated.
- [ ] #5 No new dependencies; gofmt/vet/build/race/arch/lint/man-check/docs-site checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Define web error handler/recovery/mapping/reporter hooks and RFC 9457 writer using canonical errors. 2. Wire default middleware/handler and refactor model/http + site/provider to reuse normalization/rendering. 3. Add mapping/reporter config and black-box tests for errors/panics/visibility/correlation/site/model routes. 4. Update docs and run gates, review, commit.
<!-- SECTION:PLAN:END -->
