---
id: TASK-99
title: 'model: Echo HTTP adapter + programmatic OpenAPI 3.1'
status: Done
assignee: []
created_date: '2026-12-07T00:12:00Z'
updated_date: '2026-12-16T22:54:00Z'
labels:
  - web
  - openapi
  - feature
milestone: m-14
dependencies: []
ordinal: 99000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
After the hex/model core and consumer vertical slice, add the HTTP/OpenAPI projection over model actions on Echo v5. Register model actions (index/show/store/update/destroy and custom actions) on the same *echo.Echo/middleware stack; bind path/query/header/body fields from httpx tags; validate with hex/validate; map errors to RFC 9457 problem+json; programmatically generate OpenAPI 3.1 at a configurable spec path (default /openapi.json). No Huma dependency, no external operation/DTO framework, no Go DTO codegen in the model path; raw Echo routes remain the escape hatch.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The model HTTP adapter registers selected model actions on web.Server and serves a valid OpenAPI 3.1 document at a configurable path (default /openapi.json).
- [x] #2 Schema-driven binding/validation covers path/query/header params and JSON bodies using httpx/model tags; validation failures return 422 problem+json; typed errors are documented per operation.
- [x] #3 Raw Echo routes and middleware coexist on the same server; auth middleware can wrap model routes; no Huma or Huma docs UI/route is present.
- [x] #4 Black-box tests cover spec shape (paths/components/params), validation failure, error response, and coexistence with a raw Echo route.
- [x] #5 ADR/docs are updated: model HTTP/OpenAPI adapter contract, Huma removal, and make controller guidance.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add model/internal/httpfield tag+struct reflection shared by OpenAPI projection and HTTP binding.
2. Add model/openapi OpenAPI 3.1 document/schema builder over cached ModelSchema/actions and custom action types (components, refs, required/enum/format/relations/readonly/transient/Problem).
3. Add model/http Echo v5 adapter with options (prefix/spec path/title/version/description/servers/model+action selection), route planning/registration, schema-driven path/query/header/body binding, httpx-name response encoding, RFC 9457 problem+json errors (validation 422).
4. Add optional dispatcher reuse, middleware mount, raw Echo coexistence, no Huma/docs route.
5. Write black-box tests in model/http (and openapi if useful) with testdata fixtures: spec shape, binding, validation 422, typed errors, middleware/auth context, raw route coexistence, visibility, action disabling/selection, no Huma dependency/route.
6. Update ADR-0030 (model HTTP/OpenAPI adapter contract, Huma removal), ADR-0006/0029 references, wiki web/make controller guidance and controller long help + regenerated manpage.
7. Verify gofmt/build/vet/race/arch/lint; run independent reviewer subagent, address findings, check ACs, commit once.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented package-only HTTP/OpenAPI model projection on Echo v5: hex/model/http (Adapter, Options, Mount over the Server Echo() interface, raw Echo coexistence, middleware wrapping) and hex/model/openapi (programmatic OpenAPI 3.1 document/schema builder with components, refs, required/enum/format/readonly/transient/relations and Problem/FieldError). Added hex/model/internal/httpfield for shared custom-input httpx tag reflection (body + query:/header:/path: prefixes). Requests bind path primary (httpx name), index query limit/offset, and JSON body from visible writable model fields; responses encode via httpx names/visibility and ignore json tags. All actions dispatch through model.Dispatcher; validation failures return 422 application/problem+json; typed hex/model errors map to RFC 9457 status codes with model/action/fields. Options cover dispatcher, prefix, spec path (default /openapi.json, '-' disables), title/version/description/servers, and Models/Actions selection. Encoding metadata is precomputed at New (cache.go) to avoid per-request reflection. No Huma dependency, docs UI/route, provider, or DTO codegen. Docs: ADR-0030 plus ADR-0006/0029 updates, wiki web/make/guide guidance, controller long help + regenerated manpage. Evidence: gofmt clean, build/vet, go test -race ./model/... and ./..., just lint (golangci 0 issues), just arch; black-box tests cover spec shape/refs/errors, binding, validation 422, typed errors, auth/middleware/context, raw coexistence, visibility, action disabling/selection, SpecPath '-', model whitelist, custom path binding, malformed JSON, and no Huma dependency/docs route.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added model/http Echo v5 adapter, model/openapi OpenAPI 3.1 builder, model/internal/httpfield reflection helper, black-box tests + embedded testdata fixtures, ADR-0030 and wiki/controller guidance/manpage updates. Why: project model actions onto HTTP with schema-driven binding/validation, RFC 9457 errors, and programmatic OpenAPI 3.1 on the existing Echo stack without Huma, external operation/DTO frameworks, or Go DTO codegen. Verification: gofmt clean, go build ./..., go vet ./..., go test -race ./..., just lint (0 issues incl fmt/lua/man), just arch; independent reviewer rounds 1 and 2: 5/5 ACs PASS, 0 blocking findings. Risks: custom action query/header/path binding uses httpx location prefixes (documented in ADR-0030); adapter is package-only so apps wire it in their own provider; raw Echo controllers remain escape hatch.
<!-- SECTION:FINAL_SUMMARY:END -->
