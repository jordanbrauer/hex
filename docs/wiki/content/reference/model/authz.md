---
title: Model authorization
summary: "Wire hex/auth typed abilities into hex/model actions: split collection/resource mapping, default deny, route Can guards, resource-loading 404-before-403 ordering, and system/anonymous/CLI/REPL principals."
aliases: [model authz, model authorization, hex/model/authz, action abilities, model action mapping, action scopes, route Can]
tags: [reference, model, security]
verified_until: 2027-06-18
infobox:
  package: "`hex/model/authz`"
  related: "[[Model]], [[Auth]], [[Model HTTP and OpenAPI]], [[Errors]], [[Authorize requests with auth]]"
---

# Model authorization

`hex/model/authz` (package `modelauthz`) is the adapter between `hex/auth`
typed abilities and `hex/model` actions. It maps model action names to the split
collection, resource, and named ability model without an HRN, resource registry,
or resolvers, and implements `model.Policy` for the dispatcher's policy seam.
The package imports only `hex/auth`, `hex/errors`, and `hex/model`; model core
stays auth-free and auth core stays model-free.

## When to use it

- You want `model.WithPolicy` to enforce `auth.Authorizer` abilities for a
  model's collection and named capabilities while keeping ownership rules in
  typed Go policies.
- You want resource routes to load an instance first and then authorize the
  loaded `*T` with 404-before-403 ordering via `authhttp.Can`.
- You want one canonical forbidden shape across HTTP, Lua, MCP, CLI, and the
  dispatcher with safe `action`/`resource_type`/`resource_id` metadata.

Do not use it to register resource identifiers or string permissions; matching
is by Go map key and typed resource pointers.

## Action mapping

`ConventionalBinding` maps action names by convention:

| Model action | Ability | Scope | Callback receives |
|---|---|---|---|
| `index` | `viewAny` | collection | no resource |
| `store` | `create` | collection | no resource |
| `show` | `view` | resource | loaded `*T` |
| `update` | `update` | resource | loaded `*T` |
| `destroy` | `delete` | resource | loaded `*T` |
| custom action | its action name | resource (default) | loaded `*T` |

Override any action with `WithBindings`, including mapping a custom action to a
collection or named ability:

```go
policy, err := modelauthz.NewPolicy[Widget](authorizer,
	modelauthz.WithBindings(map[string]modelauthz.Binding{
		"publish": {Ability: "publish_all", Scope: modelauthz.ScopeCollection},
		"echo":    {Ability: "reports.echo", Scope: modelauthz.ScopeNamed},
	}),
)
if err != nil {
	return err
}

widgets := model.Define[Widget](
	model.WithRepository(repo),
	model.WithPolicy(policy),
)
```

`NewPolicy` requires a non-nil `*auth.Authorizer`; invalid options return
canonical `model.authz.invalid_config` (`invalid_argument`).

## Dispatcher policy behaviour

`Policy[T].Authorize` maps the `model.PolicyRequest` action and evaluates:

- **Collection abilities** immediately with `auth.CheckCollection[T]`. Callbacks
  receive no resource; missing abilities deny (anonymous → 401, authenticated →
  403) with canonical safe metadata.
- **Named abilities** immediately with `auth.CheckNamed`.
- **Resource abilities** without loading anything. Anonymous callers are
  unauthorized; a resource ability missing from the `Authorizer` is forbidden
  with safe `action` and `resource_type` attributes; a defined resource ability
  is deferred to the controller/route guard. The dispatcher never fetches a
  resource for ownership policy and never invokes a resource callback, so it
  cannot double-check or contradict the controller's decision.

A request-scoped Authorizer installed in context with `auth.WithAuthorizer`
takes precedence over the configured one; otherwise the policy installs its
configured Authorizer for the check. Policy callback errors are canonicalized
by `hex/auth`, so roles, callback reasons, and custom attributes never leak.

## Resource-loading routes and controllers

Load the resource first, then authorize the loaded `*T`. `authhttp.Can` is the
Echo v5 route middleware for that flow:

```go
loader := func(c *echo.Context) (*Widget, error) {
	widget, err := repo.Get(c.Request().Context(), c.Param("id"))
	if err != nil {
		return nil, err // missing -> canonical not_found (404)
	}
	return widget, nil
}

srv.Echo().PATCH("/widgets/:id", updateWidget,
	guard.Require(),
	authhttp.Can(auth.AbilityUpdate, loader),
)

func updateWidget(c *echo.Context) error {
	widget, ok := authhttp.ResourceFrom[Widget](c.Request().Context())
	if !ok {
		return errors.Internal("widget.missing_loaded", "loaded widget missing")
	}
	// Act on the loaded instance; dispatcher policy defers update back to this path.
	return runUpdate(c, widget)
}
```

`authhttp.Can` orders decisions as load → 404 → authorize → 401/403 →
handler:

- Loader errors (including canonical `not_found`) short-circuit before any
  policy callback, so missing resources are 404 before unauthenticated 401 or
  denied 403; backend errors (for example 503) propagate unchanged.
- Anonymous callers with an existing resource are canonical `unauthorized`
  (401); authenticated callers denied by policy or missing the ability are
  canonical `forbidden` (403) with safe `action`, `resource_type`, and
  `resource_id` attributes.
- A loader returning `(nil, nil)` reaches `auth.Can`'s nil-resource rejection
  (`auth.nil_resource`, 400) without invoking a policy callback.
- The loaded `*T` is available through `authhttp.ResourceFrom[T]`, avoiding a
  second fetch in the handler.

For controllers/services that are not middleware, use the same order: load,
then `auth.Check`/`auth.Can` on the loaded pointer, then act. Do not repeat the
same resource check in both a route guard and handler with different rules.

Named standalone abilities use `authhttp.CanNamed("reports.export")` with no
resource; `authhttp.Require()` is the HTTP counterpart of `auth.Require` for
authentication-only routes. Auth middleware (`Optional`/`Require`) authenticates
(401); `authhttp.Can`/`CanNamed` and controller `auth.Check` authorize (403).

## Projections and principals

| Surface | How authorization context arrives | Notes |
|---|---|---|
| HTTP (`auth/http`) | Session/basic guard or custom middleware binds Principal + Authorizer | `model/http` routes call the dispatcher; collection/named abilities are checked there. Raw resource controllers use `authhttp.Can` first. |
| MCP (`model/mcp`) | The MCP request `context.Context` passed to `Dispatcher.Invoke` | Wrap/mount the endpoint with the app's auth middleware; without a Principal the dispatcher policy sees anonymous and denies. |
| Lua/REPL (`model/lua`) | `modellua.Options.Context` (and the provider's `Context` field) | Supply a context carrying `auth.System()` and/or an Authorizer for REPL/CLI work; nil defaults to an anonymous `context.Background()`. |
| CLI (`model/cli`) | Cobra command context (`root.ExecuteContext`) | Set a system principal context for trusted CLI model commands, or an app principal when commands act for a user. |
| Dispatcher | Caller-provided `context.Context` | Same collection/named rules; resource abilities are deferred to controllers. |

`auth.System()` is the canonical authenticated system principal for CLI/REPL
work; it has ID `"system"` and `KindSystem`, and policies such as
`auth.Authenticated()` or `principal.IsSystem()` can allow trusted operations.
`auth.Anonymous()` is unauthenticated and receives canonical 401 whenever a
policy or guard requires authentication. Because generated auth-safe models
disable default CRUD/projections and resource actions require a controller or
route guard for ownership, restrict exposed actions with `Options.Actions` or
`WithoutCRUD` on projections that should not call resource actions directly.

## Errors and metadata

Forbidden errors are canonical `hex/errors` values: code `forbidden`, kind
`forbidden`, generic `"forbidden"` public message, and only safe attributes
(`action`, `resource_type`, `resource_id`). Model/action context is added by
the dispatcher and projected consistently:

- HTTP renders RFC 9457 `application/problem+json` through the shared
  `hex/web` boundary with `model`/`action`, public `attrs`, and one error report.
- Lua returns a structured error table whose public `attrs` preserve the safe
  auth attributes and whose rendered message carries model/action context
  (Lua's flat attrs also carry `model`/`action` context when those keys are not
  already used by the error).
- MCP returns a structured tool error with the envelope plus top-level
  `model`/`action`; CLI bubbles the `*model.Error` unchanged.

## Failure modes

| Situation | Result |
|---|---|
| Nil Authorizer or invalid binding override | `model.authz.invalid_config` (`invalid_argument`). |
| Missing collection/named ability, authenticated | Canonical `forbidden` (403) with `action` attr. |
| Missing collection/named ability, anonymous | Canonical `unauthorized` (401). |
| Missing resource ability, authenticated | Canonical `forbidden` (403) with `action`/`resource_type`. |
| Resource ability defined on dispatcher | Deferred; no fetch, no resource callback. |
| Resource missing in `authhttp.Can` loader | Loader error (typically 404) before authorization. |
| Resource exists, anonymous `authhttp.Can` | Canonical `unauthorized` (401). |
| Resource exists, denied `authhttp.Can` | Canonical `forbidden` (403) with safe metadata; policy internals dropped. |

## References

- GoDoc: [`hex/model/authz`](https://pkg.go.dev/github.com/jordanbrauer/hex/model/authz)
- ADR-0037 (`docs/adr/0037-auth-sessions-guards-and-typed-authorization.md`)
- Tests: `model/authz/authz_test.go`,
  `model/authz/architecture_test.go`, `auth/http/can_test.go`,
  `model/authz_conformance_test.go`,
  `model/authz_http_conformance_test.go`
- Related: [[Model]], [[Auth]], [[Model HTTP and OpenAPI]],
  [[Authorize requests with auth]], [[Errors]],
  [[Threat model and security checklist]]
