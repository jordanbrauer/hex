---
id: TASK-98
title: 'web: upgrade to Echo v5 (prerequisite for hex/api)'
status: Done
assignee: []
created_date: '2026-12-07T00:12:00Z'
updated_date: '2026-12-15T03:08:00Z'
labels:
  - web
  - breaking
milestone: m-7
dependencies: []
ordinal: 98000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Decision-17 prerequisite. hex/web wraps echo/v4 (v4.15.4); Huma v2.39+ only ships an echo/v5 adapter, so Huma is unusable until this lands. Echo v5 changes the Context type and some middleware contracts, so this is a breaking change for hex consumers and for scaffolded apps.

Scope: bump go.mod to echo/v5; port web.Server, middleware (compression/static/error handling), web/provider, webtest server wiring, site provider routes, cmd/hex scaffold templates (init --web, make controller), examples; keep the Echo() escape hatch (now returning the v5 server); preserve behaviour covered by existing tests; update ADR-0006 (Echo wrap) and the wrapped-libraries table; add a consumer migration note (Context/type changes).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 go.mod uses echo/v5; no echo/v4 imports remain anywhere in the module (including templates and site/provider).
- [x] #2 hex/web (Server, middleware, provider, webtest), site/provider routes, and all scaffolded/generated code compile against v5 with behaviour preserved by the existing test suite.
- [x] #3 Echo() exposes the v5 server; webtest/new and integration helpers still work; just examples passes.
- [x] #4 ADR-0006 records the v5 decision (or is superseded) with a consumer migration note; wrapped-libraries table updated.
- [x] #5 gofmt clean, go vet (default and -tags=integration), go test -race ./... green; manpages regenerated if help/docs text changes.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Bump root and swapi modules from echo/v4 to echo/v5 and port web.Server (middleware, streaming compression, static, provider) plus web tests to the v5 Context/Response/Renderer APIs.
2. Port adjacent consumers: view renderer signature, site/provider error handling and routes, mcp/provider, webtest tests, and swapi example controllers.
3. Update scaffolder controller templates and expectations; update docs/wiki references, guides, ADR-0006, and the wrapped-libraries table with the v5 migration note.
4. Verify gofmt, build, vet (default + integration), go test -race ./..., just examples, just docs-site, lint/man-check, and a fresh scaffold build/test; then run the independent reviewer subagent before committing.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented Echo v5 upgrade across root module and examples/swapi: go.mod/go.sum now pin github.com/labstack/echo/v5 v5.5.0 with no echo/v4 imports in Go source, templates, go.mod, or go.sum. Ported web.Server (including its own *http.Server for Start/Shutdown), request logger, streaming compression response wrapping, static serving, web/provider, view.Engine.Render (v5 Renderer signature), site/provider error handler/routes, mcp/provider, webtest tests, swapi controllers, and cmd/hex controller/frontend templates. Updated docs/wiki references and guides to v5 imports, *echo.Context handlers, FormValues, and the new Renderer/error-handler contracts; updated ADR-0006 with the v5 decision and a consumer migration checklist; updated wrapped-libraries.md to labstack/echo/v5. Evidence: gofmt -l . clean; go build ./...; go vet ./...; go vet -tags=integration ./...; go test -race ./...; just examples; just docs-site; just lint (0 issues, incl. fmt/lua/man checks); fresh scaffold (hex init webapp --web --frontend js) go mod tidy/build/test and hex make controller notes --actions index,show then go build; examples/swapi build/vet/test. Independent reviewer round 1 found one stale docs Render example and a wording nit; both fixed. Round 2 verdict: 5/5 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: upgraded hex/web and all consumers/scaffolds to github.com/labstack/echo/v5 v5.5.0, preserving Server.Echo() as the v5 escape hatch and web.Server.Start/Shutdown via its own http.Server; updated view/site/mcp/webtest/swapi/templates/docs/ADR-0006/wrapped-libraries. Why: decision-17 prerequisite for Huma and hex/api (TASK-99); Echo v5 Context is a concrete struct and several middleware/renderer/error-handler contracts changed, so this is a deliberate breaking change with no alias layer. Verification: gofmt clean, build, vet default+integration, go test -race ./..., just examples, just docs-site, just lint, man-check, fresh scaffold build/test + make controller. Risks: breaking API change for existing hex consumers using v4 handlers/types; migration checklist documented in ADR-0006 and docs/wiki/content/reference/web.md.
<!-- SECTION:FINAL_SUMMARY:END -->
