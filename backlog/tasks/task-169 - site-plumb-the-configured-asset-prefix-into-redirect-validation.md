---
id: TASK-169
title: 'site: plumb the configured asset prefix into redirect validation'
status: To Do
assignee: []
created_date: '2026-12-12T00:05:00Z'
labels:
  - site
  - feature
milestone: m-3
dependencies:
  - TASK-154
type: feature
ordinal: 169000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Redirect validation currently reserves the default /assets/ prefix, so a site configured with a custom asset prefix could allow or reject the wrong routes. Pass the actual asset prefix into site build/export validation and the served route guard.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Redirect source validation uses the configured asset prefix rather than the hardcoded default.
- [ ] #2 Serve and static build behave consistently for the configured prefix.
- [ ] #3 Tests cover a custom prefix with a colliding redirect and a non-colliding route.
- [ ] #4 Default-prefix behavior is unchanged; docs/config comments updated.
<!-- AC:END -->
