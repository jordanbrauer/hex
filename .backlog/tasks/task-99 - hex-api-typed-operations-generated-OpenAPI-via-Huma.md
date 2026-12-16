---
id: TASK-99
title: 'model: Echo HTTP adapter + programmatic OpenAPI 3.1'
status: To Do
assignee: []
created_date: '2026-12-07T00:12:00Z'
updated_date: '2026-12-16T21:58:00Z'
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
- [ ] #1 The model HTTP adapter registers selected model actions on web.Server and serves a valid OpenAPI 3.1 document at a configurable path (default /openapi.json).
- [ ] #2 Schema-driven binding/validation covers path/query/header params and JSON bodies using httpx/model tags; validation failures return 422 problem+json; typed errors are documented per operation.
- [ ] #3 Raw Echo routes and middleware coexist on the same server; auth middleware can wrap model routes; no Huma or Huma docs UI/route is present.
- [ ] #4 Black-box tests cover spec shape (paths/components/params), validation failure, error response, and coexistence with a raw Echo route.
- [ ] #5 ADR/docs are updated: model HTTP/OpenAPI adapter contract, Huma removal, and make controller guidance.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Reshaped 2026-12-16 per ADR-0029/doc-13 and owner decision: Huma is removed entirely from the model/API direction. Implement an Echo v5 adapter over model actions with schema-driven binding, hex/validate validation, RFC 9457 errors, and programmatic OpenAPI 3.1 generation; no Huma dependency or codegen component.
<!-- SECTION:NOTES:END -->
