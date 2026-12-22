---
id: TASK-266.1
title: 'Web: generic Echo rate-limit middleware'
status: Done
assignee: []
created_date: '2026-12-22T02:51:00Z'
updated_date: '2026-12-22T19:46:00Z'
labels: []
milestone: m-25
dependencies: []
references:
  - ratelimit
  - web
documentation:
  - doc-18
parent_task_id: TASK-266
priority: medium
type: feature
ordinal: 279000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Split the rate-limit half of TASK-19 into standalone generic Echo middleware backed by hex/ratelimit; JWT verification stays with the excluded auth-adapter track.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Echo route middleware maps hex/ratelimit policies to requests with documented keying/response behavior and tests.
- [x] #2 Reference docs updated; no JWT/JWKS work is included and TASK-19 is narrowed to auth JWT wiring only.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add standalone hex/web/ratelimit generic Echo middleware over ratelimit.KeyedLimiter with KeyByIP default key, Retry-After, 429, config validation.
2. Add black-box tests (limit/reject, independent keys, custom key, route attachment, Retry-After, headers, invalid config, bare Echo) plus architecture boundary test.
3. Update reference docs (new web/ratelimit page, ratelimit/web/deploy guide) and verify TASK-19 remains narrowed to JWT wiring.
4. Run gofmt, build, vet, race, just check, just arch, git diff --check.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Added web/ratelimit generic Echo middleware over ratelimit.KeyedLimiter with documented keying (IP/default, KeyFunc), 429 problem response, Retry-After, fail-open unlimited/nil validation; tests, architecture guard, reference/guide docs updated. No JWT work.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: new webratelimit middleware package and black-box tests; reference and deploy docs updated; TASK-19 remains narrowed to JWT wiring. Why: complete generic web rate-limit surface per TASK-266. Verification: gofmt clean, go build, go vet, go test -race, just check, just arch, git diff --check. Risks/follow-ups: duplicate wiki alias across ratelimit pages; Retry-After reservation race; docs snippet cosmetic mismatch.
<!-- SECTION:FINAL_SUMMARY:END -->
