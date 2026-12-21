---
id: decision-15
title: >-
  Resource management in the container: lazy cleanup, health checks, and
  lifecycle ownership
date: '2026-12-06T22:34:00Z'
status: proposed
---

## Context

`hex/container` resolves named bindings lazily but owns no resource
lifecycle: a factory can construct a connection, client, or worker pool,
and nothing in the container ever releases it. Today lifecycle belongs to
service providers (`Register → Boot → Shutdown`, reverse order), which is
where framework packages put it (`db/provider` opens the pool in Boot and
closes it in Shutdown). That covers provider-owned resources and nothing
else: a consumer that lazily binds its own client has no close path, and
the container has no health-check surface.

Reference points:

- **samber/do v2.1.0** (which decision-3's chain design matches) has
  scopes with shutdown reports, but resources are provider-owned there
  too.
- **hynek/svcs** (Python) is the model being considered: a Registry of
  recipes `(factory, takes_container, enter, ping)`; a Container caches
  instances and keeps an ordered `_on_close` list; `close()` runs cleanups
  **LIFO**, is idempotent, and the container is reusable afterwards.
  Health checks are `ping` callables attached to recipes; `get_pings()`
  binds them to a container and `ping()` **acquires** the service before
  checking it.

hex differs from svcs in ways that constrain any port:

1. **No scopes.** Containers derived by `Make` (decision-3) exist for one
   resolution; they are not request/unit-of-work scopes. Cleanup must
   therefore belong to the shared `state` and run at app shutdown, not at
   the end of a `Make`.
2. **Recipes and instances are conflated** in `bindings`/`onces`. A
   Registry/Container split would be a rewrite, not an additive feature.
3. **Two lifecycles risk.** Providers already own resources; a
   container-level cleanup pass must not double-close provider resources
   or reorder against provider shutdown.

## Decision

**Pending — deliberately open.** The owner is not yet sure this belongs in
the container at all. Options, in order of increasing surface:

### A. Container-level resources

```go
type Cleanup func(context.Context) error
type ResourceFactory func(*Container) (any, Cleanup, error)

func (c *Container) Resource(name string, fn ResourceFactory)
func (c *Container) Close(ctx context.Context) error
func (c *Container) Health(ctx context.Context) map[string]error
```

`state` tracks acquired cleanups; `Close` runs them LIFO, idempotent,
`errors.Join`. `App.Shutdown` calls providers first, then
`container.Close`. Singleton-only (transient resources would accumulate
cleanups forever without scopes). Rule: **one owner per resource** —
container resources are values the container constructs and nobody else
closes; provider-opened resources stay provider-owned.

Pros: serves standalone `container` users; lifecycle code sits where
resources are created; additive (`Bind`/`Singleton`/`Make` untouched).
Cons: second lifecycle to reason about; ownership rule must be enforced by
docs and review, not the type system.

### B. App-level lifecycle hooks

`app.OnShutdown(name, fn)` running LIFO after provider shutdown, plus an
app-level health registry. Pros: one lifecycle, tiny. Cons: standalone
container users get nothing; `provider.Application` grows a method
(breaking for any external implementer); resources created via
`container.Make` still aren't tracked.

### C. Providers-only, documented

No code: state that resource lifecycle belongs in a provider and add the
missing guidance. Pros: zero surface. Cons: leaks remain possible for
ad-hoc bindings; no health checks.

### D. Scopes/handles

A per-acquisition `Acquire(name) (T, release, error)` or real scope
objects, enabling request-scoped resources. Pros: closest to svcs and the
only shape that makes transient resources manageable. Cons: a new
lifecycle concept for the framework, likely post-1.0, and it changes how
`Make` is taught.

## Open questions

- **Health semantics:** svcs *acquires* services when pinging, so a
  readiness probe validates lazy construction. Should hex's `Health`
  check only already-acquired resources (no side effects, recommended
  default) or acquire on demand?
- **Reuse after close:** svcs containers are reusable after `close()`.
  Should a closed hex container be terminal (`ErrClosed` on `Make`) or
  reset like svcs?
- **Double-close protection:** can the one-owner rule be made mechanical
  (e.g. `Resource` refuses a name already bound by a provider, or
  providers get an explicit ownership flag), or is documentation enough?
- **Where health lives:** container, `App`, or a small `hex/health`
  package that aggregates checkers from both?
- **Interaction with `App.Shutdown` context:** if providers hang, does
  the container cleanup still run (and with what deadline)?
- **Does decision-3's scoped container change anything?** Cleanup is
  per-`state`, not per-resolution, so probably not — but the docs must
  say so.

## Consequences

Until this is decided, no resource-management code lands and the gap is
documented rather than half-solved. Provider-owned resources remain the
only lifecycle, and lazily-bound consumer resources can leak on shutdown.
Whichever option is chosen needs an ADR if it adds a second lifecycle or
changes `provider.Application`.

## Groom note (2026-12-21)

Parked/deferred by owner call during backlog grooming: the open questions
above remain unanswered and no resource-management work is scheduled.
doc-12 should not read this as an active design gate.
