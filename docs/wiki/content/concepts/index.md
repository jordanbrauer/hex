---
title: Core concepts
summary: "The framework's core vocabulary — App, Container, Binding, Provider, and Bootstrap — and how they fit together."
aliases: [concepts, core concepts, framework concepts]
tags: [concepts, architecture]
owner: "@jordanbrauer"
verified_until: 2027-06-08
infobox:
  kind: Core concepts
  related: "[[App]], [[Container]], [[Providers]], [[What hex is]]"
---

# Core concepts

hex uses a small, exact vocabulary for how an application is assembled. These
five ideas are the foundation the rest of the package reference builds on.
Match them in code, tests, and docs; the reference pages carry the exact API.

## App

The **App** is the application kernel. One per process, it owns the
[[Container]], the ordered provider Registry, and the event bus. `hex.New()`
builds one, `Bootstrap` starts it, and `Shutdown` stops it. Providers never
receive the concrete App; they see the narrower `provider.Application`
interface.

See [[App]] for the full surface (`Register`, `Bootstrap`, `Shutdown`,
`Make`, events, environment).

## Container

The **Container** is the IoC dependency-injection container. It holds named
**Bindings** (factories) and resolves them by name with type-safe generics:
`container.Make[*web.Server](app, "http")`. A factory receives a container
scoped to the current resolution, which is how cycles are reported.

See [[Container]] for `Bind`, `Singleton`, `Make`, `Must`, and cycle errors.

## Binding

A **Binding** is a named factory registered in the Container. It is either:

- **transient** (`Bind`) — the factory runs on every resolution, producing a
  fresh value;
- **singleton** (`Singleton`) — the factory runs at most once; its value or
  error is cached for later resolutions.

Providers register bindings during `Register`; consumers resolve them during
`Boot`, in app setup, or in tests. Avoid using the Container as a service
locator inside domain code — resolve once at the edge and pass the dependency
explicitly.

See [[Container]] for binding and resolution rules.

## Provider

A **Provider** is a service provider — a struct that registers bindings into
the Container during startup and owns the resources it opens. Its lifecycle is
**Register → Boot → Shutdown**:

- **Register** binds lazy factories. It is cheap: no I/O, no goroutines, and no
  `container.Make` calls.
- **Boot** does the expensive work: opens resources, runs migrations, starts
  the HTTP listener, spawns workers.
- **Shutdown** releases resources in reverse registration order (providers that
  do not need cleanup omit it).

Do not call a Provider a module, plugin, or bundle — those names are reserved
for other concepts. See [[Providers]] for the contract, rollback behaviour, and
canonical provider shape.

## Bootstrap

**Bootstrap** is the startup sequence: the Registry calls `Register` on every
provider first, then calls `Boot` on every provider in the same registration
order. All `Register` hooks complete before the first `Boot` hook, so any
provider's `Boot` can resolve a binding registered by any other provider.
Providers registered first are booted first and shut down last.

If a provider's `Boot` fails, the registry shuts down the providers that did
boot in reverse order and joins the rollback errors with the boot error.
`Bootstrap` is idempotent after it completes, but is not serialized across
concurrent callers; call it once from `main`.

See [[Bootstrap]] on the [[App]] reference for the exact lifecycle and
[[Install and scaffold your first project]] for the scaffolded `app/boot.go`.

## How they fit together

```text
App
├── Container ── holds Bindings (named factories; transient or singleton)
└── Registry  ── ordered []Provider
                  │
                  └── Bootstrap
                        ├─ every Provider.Register  // binds into the Container
                        └─ every Provider.Boot      // same order; resolves bindings
                              │
                              └── App.Shutdown      // reverse order
```

## Where to go next

- [[What hex is]] — the broader mental model, including Models and the CLI.
- [[App]] — App lifecycle and surface.
- [[Container]] — Binding semantics, typed resolution, and cycle errors.
- [[Providers]] — the Register → Boot → Shutdown contract.
- [[Install and scaffold your first project]] — see the scaffolded provider
  list and markers in place.
- [[Model]] — the domain layer built on top of this wiring.
