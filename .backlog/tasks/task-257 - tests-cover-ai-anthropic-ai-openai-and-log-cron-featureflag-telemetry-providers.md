---
id: TASK-257
title: >-
  tests: cover ai/anthropic, ai/openai, and log/cron/featureflag/telemetry
  providers
status: Done
assignee: []
created_date: '2026-12-21T19:55:00Z'
updated_date: '2026-12-22T01:36:00Z'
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
- [x] #1 Black-box tests cover ai/anthropic and ai/openai constructor/config/registration.
- [x] #2 Black-box tests cover provider lifecycle/config wiring for log, cron, featureflag, and telemetry providers; go test ./... green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add black-box tests + testdata fixtures for ai/anthropic (Factory key/config errors, env fallback, config→request wiring via httptest, registration through ai/provider).
2. Add black-box tests + testdata fixtures for ai/openai (Factory key/config errors, env fallback, config→request wiring via httptest, registration through ai/provider).
3. Add black-box tests + fixtures for log/provider (Configs, Register-time level/caller/timestamp, invalid/default/custom namespace, missing config).
4. Add black-box tests for cron/provider (Register binds only, Boot starts with options, custom binding, Shutdown).
5. Add black-box tests + flags fixture for featureflag/provider (Boot FS/Path wiring, bindings, default/skip default, missing source, Shutdown).
6. Add black-box tests + fixtures for telemetry/provider (Configs, Boot config→resource/service/version/env/attrs, custom namespace/binding/override, missing config/ServiceName, Shutdown).
7. Verify with gofmt -l ., go build ./..., go vet ./..., go test -race ./....
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implementation notes: added black-box tests and embedded testdata fixtures for ai/openai, ai/anthropic, log/provider, featureflag/provider, and telemetry/provider; added black-box lifecycle tests for cron/provider. Config->request wiring for ai adapters asserted via httptest servers (api key precedence, base_url, org/project for openai; api key/base_url for anthropic) and registration through ai/provider. Provider tests cover Register/Boot/Shutdown timing, config wiring, custom bindings/namespaces, error paths, and idempotent/nil shutdown.
Verification (START 60ffa21): gofmt -l . clean; go build ./...; go vet ./...; go test -race ./... green.

Review: independent reviewer verdict 2/2 ACs PASS, 0 blocking findings. Final verification: gofmt -l . clean, go build ./..., go vet ./..., go test -race ./... green. golangci-lint/just check deferred to CI (tool unavailable locally).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added black-box tests and embedded testdata fixtures for ai/anthropic, ai/openai, log/provider, featureflag/provider, telemetry/provider, plus black-box lifecycle tests for cron/provider.
Why: these adapters/providers had no tests; regression coverage now proves factory config/error/env fallback/registration behavior and provider Register/Boot/Shutdown config wiring.
Verification: gofmt -l . clean; go build ./...; go vet ./...; go test -race ./... green. golangci-lint/just check deferred to CI.
Risks: provider tests mutate process-global log/featureflag/OTel state, restored via t.Cleanup and kept non-parallel.
<!-- SECTION:FINAL_SUMMARY:END -->
