---
id: TASK-99
title: 'hex/api: typed operations + generated OpenAPI via Huma'
status: To Do
assignee: []
created_date: '2026-12-07T00:12:00Z'
updated_date: '2026-12-16T21:13:00Z'
labels:
  - web
  - openapi
  - feature
milestone: m-7
dependencies: []
ordinal: 99000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Decision-17. After the Echo v5 upgrade (TASK-98), add a thin hex/api wrapper over Huma (github.com/danielgtaylor/huma/v2, v2.41+ which ships the echo/v5 adapter and huma/mcp). It registers typed operations on the same *echo.Echo as web.Server so existing middleware (compression, auth, rate limiting, tracing) applies, and Huma derives OpenAPI 3.1 from input/output structs.

Surface: construct from *web.Server; a registration helper (operation metadata + typed handler); config for title/version/servers/spec path; validation errors as RFC 9457 problem+json; Huma docs UI disabled by default (the site theme owns the UI per TASK-100). Keep it thin — no hand-rolled generator, no swag annotations.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex/api registers typed operations on web.Server and serves a valid OpenAPI 3.1 document at a configurable path.
- [ ] #2 Schema generation covers path/query/header params and JSON bodies; request validation returns 422 problem+json; typed errors are documented per operation.
- [ ] #3 Raw Echo routes and middleware coexist on the same server; Huma docs UI is off unless explicitly enabled.
- [ ] #4 Black-box tests: spec shape (paths/components/params), validation failure, error response, coexistence with a raw echo route.
- [ ] #5 ADR records the Huma wrap (dependency justification, version pin, migration of make controller guidance) and wrapped-libraries/AGENTS are updated.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Paused pending decision-28 (transport-neutral operations across Go/Lua/HTTP/OpenAPI/MCP/REPL/CLI/templates). Agreed so far: hex/api package-only, Huma docs UI never exposed, /openapi.json default, no auth layer; settle holistic controller/Lua model before implementation.

Reshaped by ADR-0029/doc-13 (2026-12-16): Huma is the HTTP/OpenAPI projection adapter over model actions, not a separate operation/controller layer. `hex/api` remains thin/package-only on Echo v5, no Huma docs UI, `/openapi.json`; implement after the hex/model core and consumer vertical slice.
<!-- SECTION:NOTES:END -->
