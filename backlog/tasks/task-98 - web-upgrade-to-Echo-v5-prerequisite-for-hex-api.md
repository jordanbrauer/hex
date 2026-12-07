---
id: TASK-98
title: 'web: upgrade to Echo v5 (prerequisite for hex/api)'
status: To Do
assignee: []
created_date: '2026-12-07T00:12:00Z'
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
- [ ] #1 go.mod uses echo/v5; no echo/v4 imports remain anywhere in the module (including templates and site/provider).
- [ ] #2 hex/web (Server, middleware, provider, webtest), site/provider routes, and all scaffolded/generated code compile against v5 with behaviour preserved by the existing test suite.
- [ ] #3 Echo() exposes the v5 server; webtest/new and integration helpers still work; just examples passes.
- [ ] #4 ADR-0006 records the v5 decision (or is superseded) with a consumer migration note; wrapped-libraries table updated.
- [ ] #5 gofmt clean, go vet (default and -tags=integration), go test -race ./... green; manpages regenerated if help/docs text changes.
<!-- AC:END -->
