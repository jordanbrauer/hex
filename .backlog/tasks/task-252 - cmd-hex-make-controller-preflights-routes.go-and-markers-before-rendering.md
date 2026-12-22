---
id: TASK-252
title: 'cmd/hex: make controller preflights routes.go and markers before rendering'
status: Done
assignee: []
created_date: '2026-12-21T19:55:00Z'
updated_date: '2026-12-22T21:55:00Z'
labels:
  - cli
  - generators
milestone: m-25
dependencies: []
type: bug
ordinal: 252000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
cmd/hex/app/command/make/controller/cmd.go runs svc.Run before wireControllerRoutes, so a missing routes.go/marker leaves a rendered controller file behind on failure (TASK-12 non-transactional note). Preflight the routes file and marker presence before rendering.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A failing make controller validation leaves no controller file behind (transactional failure).
- [x] #2 controller_test.go updated to pin the new behaviour; docs reflect the failure guarantee.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Controller preflights routes.go marker/import via PreflightWire before rendering; added missing marker test with tree unchanged; docs updated.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: controller preflight before render, shared routes wiring helpers, tests, make.md. Verification: gofmt, go build, go vet, go test -race, just check, git diff --check, reviewer AC pass.
<!-- SECTION:FINAL_SUMMARY:END -->
