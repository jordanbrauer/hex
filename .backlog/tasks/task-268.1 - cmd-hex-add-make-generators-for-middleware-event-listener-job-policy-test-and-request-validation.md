---
id: TASK-268.1
title: >-
  cmd/hex: add make generators for middleware, event/listener, job, policy,
  test, and request validation
status: Done
assignee: []
created_date: '2026-12-22T02:51:00Z'
updated_date: '2026-12-22T20:55:00Z'
labels: []
milestone: m-25
dependencies: []
references:
  - cmd/hex
documentation:
  - doc-18
parent_task_id: TASK-268
priority: medium
type: enhancement
ordinal: 282000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Extend hex make generator coverage across existing seams only: middleware, event/listener, job, policy, test, and request validation. Seeder/factory generation is tracked with the seeder/factory decision.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Each listed generator scaffolds compilable code wired above the correct marker comments and has black-box generator tests.
- [x] #2 Generated output, help text, manpages, and generator docs stay in sync under just check.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Added hex make middleware/event/listener/job/policy/request/test generators with embedded templates, marker preflight/wiring, black-box and generated-project compile tests, docs, regenerated manpage; documented new // hex:events marker across generator skill/AGENTS/wiki/manpage.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: seven generator commands/templates/wiring/tests, embedfs blueprints, docs/manpage/AGENTS marker docs. Why: TASK-268.1 generator coverage for existing seams. Verification: gofmt clean, go build, go vet, go test -race, just check post-commit, git diff --check. Risks/follow-ups: job generator has no runner provider marker; policy targets typed auth seam; request helper consumed by controllers.
<!-- SECTION:FINAL_SUMMARY:END -->
