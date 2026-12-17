---
id: TASK-221
title: 'web: shared HTTP error boundary, recovery, mapping, and reporting'
status: Done
assignee: []
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-17T22:09:00Z'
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
- [x] #1 hex/web installs one default hex error/recovery boundary for all routes: returned errors and recovered panics become RFC 9457 problem+json with correct status/title/detail/instance/code/kind/fields/public attrs; no cause/stack/internal data leaks.
- [x] #2 Echo recovery is replaced/wrapped so panics and returned errors share normalization/reporting with request/trace correlation; app/provider configuration supports custom code->status/title mapping and reporter/renderer hooks.
- [x] #3 model/http uses the shared problem writer/normalization instead of owning a separate format; site/provider HTML 500 rendering delegates normalization/reporting while keeping HTML output; raw Echo controllers get the same problem behavior.
- [x] #4 Black-box tests cover built-in kinds, custom mapping, validation fields/attrs/visibility, panics, raw/model/site routes, HEAD/no-content behavior, correlation/reporting once, and compatibility; docs/wiki HTTP/error reference updated.
- [x] #5 No new dependencies; gofmt/vet/build/race/arch/lint/man-check/docs-site checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add shared hex/web normalization, RFC 9457 problem writer, custom error mapping, reporter/renderer hooks, correlation context, and panic recovery replacing Echo Recover.
2. Wire web.Options/new Server hooks, web/provider mapping/reporter/renderer configuration, and remove duplicate request-log error details.
3. Refactor model/http to use shared web problem normalization/writer and alias Problem; refactor site/provider to install a shared error renderer for themed HTML 500 while defaulting to problem+json.
4. Add black-box tests in web, model/http, site/provider, and web/provider covering kinds, mapping, fields/attrs/visibility, panics, HEAD/no-content, correlation/reporting once, site/model/raw routes, and provider wiring; add embedded testdata fixtures.
5. Update web/errors/model-http/site docs and package docs; run gofmt/build/vet/race/arch/lint/man-check/lua-check/docs-site; independent review; one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented shared hex/web HTTP error boundary in web/error.go: canonical normalization (hex/errors), RFC 9457 Problem with code/kind/retryable/fields/public attrs/details/model/action/request_id/trace_id, kind/custom code->status/title mapping, single per-error ErrorReporter (default hex/log reporter), ErrorRenderer override hook, request/trace correlation, and WriteError/WriteProblem shared writer. Replaced Echo stock Recover with recoverPanic returning canonical internal panic errors with local stack; DisableRecover still skips recovery while returned errors keep problem+json. Server/Options expose ErrorMapping, ErrorReporter, ErrorRenderer plus SetError*/ErrorRenderer; web/provider Provider fields layer over ExtraOptions. Request logger now resolves access-log status through the boundary mapping (no duplicate error detail logging). model/http now aliases web.Problem, removes its duplicate problem writer, returns errors to the shared boundary (web.WriteError fallback for bare Echo), and updates OpenAPI Problem schema; architecture test records the ADR-0036 model/http -> web edge. site/provider installs a shared-boundary ErrorRenderer chaining any previous renderer: themed HTML 500 for theme pages, problem+json fallback for non-5xx/missing/broken templates, with one report via the boundary. Added black-box tests in web/error_test.go (+ embedded problem_internal.json fixture), model/http/http_test.go, site/provider/provider_test.go, web/provider/provider_test.go covering kinds, mapping, validation fields/attrs/visibility, panics, HEAD/204, correlation/once reporting, bare Echo, raw/model/site routes, provider wiring, and request-log status mapping. Updated docs/wiki web/errors/model-http/site/validate/model/guides references. Evidence: gofmt clean, go build ./..., go vet ./..., go test -race -count=1 ./... (passed; docs/wiki browser smoke timed out only when run concurrently with docs-site, passed alone and sequential), go test -run TestArchitecture_ ./..., golangci-lint run ./... (0 issues), just lua-check, just man-check, just examples, just docs-site. Reviewer round 1 found request-logger status misclassification; fixed with regression test. Reviewer round 2: 5/5 ACs PASS, no blocking findings. Post-round-2 minor hardening: suppressed model/action extraction from recovered panic values with test + docs validate summary tweak.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: hex/web now owns one shared HTTP error/recovery boundary rendering RFC 9457 problem+json for returned errors and recovered panics with mapping, reporting, renderer, and correlation hooks; model/http and site/provider reuse it; web/provider wires hooks; docs updated. Why: ADR-0036/doc-15 require one canonical HTTP projection and single reporting seam without duplicated formats or leaked causes/stacks/internal data. Verification: gofmt, build, vet, race tests, architecture tests, golangci-lint (0 issues), lua-check, man-check, examples, docs-site; reviewer 5/5 ACs PASS, 0 blocking findings. Risks/notes: site/provider themed 500 renderer takes precedence for 5xx but chains a previously configured renderer as fallback; model/http specializes *web.Server for configured hooks and uses shared default writer on bare Echo; full log/telemetry reporter and other projections remain TASK-222/TASK-223.
<!-- SECTION:FINAL_SUMMARY:END -->
