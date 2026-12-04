# Provider lifecycle: Register → Boot → Shutdown

- **Register**: bind singletons into the container. Cheap — no I/O, no
  goroutines. Providers that install Lua modules do it here.
- **Boot**: open resources, run migrations, start goroutines. Any expensive
  work goes here. Boot order matches registration order; on failure, all
  already-booted providers are rolled back with a fresh bounded context.
- **Shutdown**: reverse-order cleanup. Only providers that need it
  implement `Shutdown` (the `Shutdowner` interface is optional).

## The Register-time trap

Do **not** call `container.Make` inside `Register()` — the value you need
may not be bound yet, and singleton errors get cached (see `hex/container`
docs). If you need a value in Register, defer it: bind a closure that
resolves the dependency lazily on first call.

## Shape

Embed `provider.Base` for no-op defaults and implement only what you need:

```go
type Cache struct {
    provider.Base
}

func (p *Cache) Register(app provider.Application) error { ... }
func (p *Cache) Boot(ctx context.Context, app provider.Application) error { ... }
```

Providers interact with the app only through the narrow
`provider.Application` interface (Bind/Singleton/Make/On/Emit/Environment)
— never take `*hex.App` directly.

Config-carrying providers embed their defaults (TOML) and schema (CUE)
from the provider package — see `cache/provider` for the canonical
arrangement.
