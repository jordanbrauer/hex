---
id: decision-17
title: 'HTTP APIs: adopt Huma on Echo v5, generated OpenAPI, custom site docs UI'
date: '2026-12-07T00:12:00Z'
status: superseded
---

> **Superseded by ADR-0029 and ADR-0030** (model and operation architecture,
> model HTTP OpenAPI adapter); decision-29 owns the site API tab. Huma is not
> used: OpenAPI 3.1 is generated programmatically by `model/http`.

## Context

`hex/web` wraps Echo (ADR-0006) and exposes `Server.Echo()`, but hex has no
typed HTTP-operation layer, so nothing can derive an OpenAPI document:
`make controller` emits plain `echo.HandlerFunc`s, which carry no request or
response schema. Echo itself has no OpenAPI generator; the ecosystem splits
into annotations (swaggo), spec-first (kin-openapi/oapi-codegen), and typed
handlers (Huma).

Owner direction (2026-12-06): automatic API docs are worth buying into, the
docs UI should be ours (a site tab, not a vendor page), and **Echo v5 comes
first** as a hard prerequisite.

Verified before recording:

- Huma v2.39+ moved its `humaecho` adapter to `github.com/labstack/echo/v5`;
  hex is on `echo/v4 v4.15.4`. The latest Echo-v4-compatible Huma is
  **v2.38.0**, so Huma is only worth wiring after the Echo v5 upgrade.
- Huma derives OpenAPI 3.1 at runtime from input/output structs plus tags
  (`path`, `query`, `header`, `cookie`, JSON body), validates requests
  (422 problem+json), and serves the spec and a docs UI at configurable
  paths. Its built-in renderers (Stoplight Elements, Scalar, Swagger UI) are
  CDN-hosted, which is exactly what the owner does not want for the docs
  surface.
- Huma v2.41 added `huma/mcp` (`mcp.Attach(api, Options)`), which turns
  selected Huma operations into MCP tools and executes them through the API.
  It is a REST→MCP bridge, not a general MCP SDK: it cannot replace
  `hex/mcp` for non-REST tools (site search/graph/content) or custom tool
  implementations.

## Decision

1. **Upgrade `hex/web` to Echo v5 first.** No Huma work lands before the
   adapter target matches. The upgrade is a breaking change to middleware and
   controller signatures (echo v5 changes the Context type); it gets its own
   ticket, ADR update for ADR-0006, and a migration note for consumers.
2. **Adopt Huma as the typed-operation layer**, wrapped thinly as `hex/api`
   on top of `web.Server` (registering on the same `*echo.Echo` so existing
   middleware applies). Huma owns schema derivation, validation,
   problem+json errors, and OpenAPI 3.1 generation. `hex/api` owns the
   hex-shaped surface: provider/`Configure` wiring, defaults, and the
   documentation contract. No hand-rolled OpenAPI generator and no swaggo
   annotations.
3. **The API-docs UI is ours**, rendered inside the site theme (a top-level
   "API" tab next to the wiki pages) rather than Huma's CDN docs page. The
   spec is a build artifact the site consumes; the page renders it with a
   UI library chosen by the site project (Scalar/Redoc/etc. as a frontend
   dependency), consistent with decision-11 (hex embeds nothing; the site
   project owns its assets).
4. **`hex/mcp` stays.** Huma's MCP bridge is evaluated later as an optional
   complement for REST-derived tools, not as a replacement for the general
   MCP surface (see open items).

## Open items

- **Whose spec does docs/wiki dogfood?** hex has no REST API of its own. The
  realistic options: (a) the API tab is a consumer-site feature and hex's
  docs only document the pattern, (b) hex commits an example spec (swapi) and
  dogfoods that, or (c) document the site's own JSON endpoints
  (`/search-index.json`, `/api/graph`). Decide when the theme ticket starts.
- **MCP relationship:** run both Huma-MCP and `hex/mcp` (two servers/toolsets),
  bridge an OpenAPI document into `hex/mcp` tools (one server), or defer.
  `huma/mcp` is echo/v5 + v2.41-only today.
- **Static spec artifact:** does `hex api`/`hex openapi` emit a committed or
  release spec for static docs builds, or does the site fetch the live
  `/openapi` at build time?
- **Security schemes:** Huma documents them but does not enforce; confirm the
  middleware story for scaffolded apps.
- **Generator impact:** does `make controller` keep emitting raw Echo
  handlers, gain a typed/`hex/api` mode, or both?

## Consequences

- Echo v5 migration is the gating ticket; until it lands, Huma stays at
  v2.38 in any recipe and no `hex/api` work starts.
- New milestone m-7 tracks the work: Echo v5 upgrade, `hex/api` wrapper,
  docs-UI tab, MCP-bridge evaluation.
- The docs site gains an optional API tab without hex embedding third-party
  UI assets.
- `hex/mcp` is unchanged; any duplication with `huma/mcp` is decided
  explicitly later.
