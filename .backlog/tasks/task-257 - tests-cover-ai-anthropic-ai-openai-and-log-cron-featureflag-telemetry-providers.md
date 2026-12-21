---
id: TASK-257
title: >-
  tests: cover ai/anthropic, ai/openai, and log/cron/featureflag/telemetry
  providers
status: To Do
assignee: []
created_date: '2026-12-21T19:55:00Z'
labels:
  - testing
  - ai
  - providers
milestone: m-1
dependencies: []
type: chore
ordinal: 257000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
ai/anthropic and ai/openai adapters and the log, cron, featureflag, and telemetry provider packages have no tests at all.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Black-box tests cover ai/anthropic and ai/openai constructor/config/registration.
- [ ] #2 Black-box tests cover provider lifecycle/config wiring for log, cron, featureflag, and telemetry providers; go test ./... green.
<!-- AC:END -->
