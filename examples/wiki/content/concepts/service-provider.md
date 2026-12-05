---
title: Service Provider
summary: How hex wires dependencies — the Register → Boot → Shutdown lifecycle, and why bindings are lazy.
aliases: [provider, providers, service provider]
tags: [concepts, lifecycle]
owner: "@jorb"
verified_until: 2024-01-01
infobox:
  kind: Core concept
  hooks: "Register → Boot → Shutdown"
  binding: "lazy singletons in the container"
  related: "[[Getting Started]]"
---

# Service Provider

A **provider** is how a package plugs into a hex app. It has three optional
hooks, run in a strict order:

1. **Register** — bind factories into the container. Cheap: no I/O, no
   goroutines.
2. **Boot** — open resources, run migrations, start goroutines.
3. **Shutdown** — reverse-order cleanup for providers that need it.

Registrations are **lazy singletons**: the factory runs on first resolution,
so boot order only has to satisfy *registration* order, not construction.

```go
type Cache struct{ provider.Base }

func (p *Cache) Register(app provider.Application) error {
    app.Singleton("cache", func(c *container.Container) (any, error) {
        return memory.New(), nil
    })
    return nil
}
```

## Freshness, demonstrated

This page's `verified_until` is in the past, so it renders an **expired**
pill and counts toward the site's freshness stats — the same signal a docs
team uses to find content that needs a reread. Set a future date to mark it
verified.

Back to [[Getting Started]] for the run commands.
