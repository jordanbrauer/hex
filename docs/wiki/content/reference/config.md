---
title: Configuration
summary: "How hex/config layers TOML and CUE sources with env.yaml bindings, addresses values as <namespace>.<key>, validates with CUE, and exposes a Store plus a package-level default."
aliases: [config, configuration, config store, configuration store, namespaces, env.yaml, hex/config]
tags: [reference, configuration]
verified_until: 2027-06-08
infobox:
  package: "`hex/config`"
  provider: "`hex/config/provider`"
  related: "[[Environments]], [[Providers]], [[App]]"
---

# Configuration

`hex/config` turns a stack of TOML files into a [[Container]]-friendly `Store`.
Each TOML file is one **Namespace**, named after the file: `database.toml`
becomes the `database` namespace, and its keys are read with dotted paths such as
`config.String("database.dsn")`. Environment variables are not a second config
format — a YAML binding file (`env.yaml`) maps dotted config keys to environment
variable names, and optional CUE schemas validate the effective values.

The package follows one rule throughout: **values are data, bindings are
declarations**. TOML holds values, `env.yaml` only names environment variables
(ADR-0005, `docs/adr/0005-toml-config-with-yaml-env-map.md`), and CUE describes
constraints. Do not put application settings in `env.yaml`.

## When to use it

- A provider contributes defaults and a schema through its exported `Configs()`
  `fs.FS`; the app's own `config/` directory is layered last so it can override
  anything.
- `main` or a provider reads a value with the package-level `config.String`,
  `config.Int`, and friends after `hex/config/provider` has installed the default
  `Store`.
- A command or handler that needs a typed block calls `Store.Unmarshal` instead
  of reading keys one at a time.
- Tests build a `Store` from an `fstest.MapFS` or `embed.FS` and pass it
  explicitly.

Do not use config as a runtime feature flag. Flags belong to
[[Feature flags|featureflag]]; config is loaded once at startup, and only the
explicit `Store.Set` override changes a value afterwards.

## The mental model

One namespace per TOML file, and one dotted path per value:

```text
config/
  database.toml      -> namespace "database"
  server.toml        -> namespace "server"
  schema.cue         -> constraints for any namespace
  database.cue       -> constraints for "database"
```

```go
store.String("database.dsn")          // namespace "database", key "dsn"
store.Int("server.port")              // namespace "server",   key "port"
store.String("example.log.level")     // namespace "example",  path "log.level"
```

The first path segment must be a loaded namespace. A path without a dot
(`"server"`) is not a value lookup; `Unmarshal` is the only method that accepts a
bare namespace, because it decodes the whole namespace.

Effective values resolve in this order, highest priority first:

```text
Store.Set (runtime override, in memory)
  > environment variables bound by env.yaml
  > UserDir/<namespace>.toml
  > later Config.Sources entries
  > earlier Config.Sources entries
```

The `.env` files feed the environment-variable step, not the TOML steps:

```text
OS environment  >  .env.<Environment>  >  .env  >  config values
```

CUE validation runs once at the end of `Load`, against the effective values — so
a bad environment override fails as loudly as a bad TOML value.

## Layering

### Sources and `Configs()`

`Config.Sources` is an ordered `[]fs.FS`. Every source is scanned in the same
`SourcesDir` (empty means the source root). For a namespace that appears in
several sources, the first TOML file is read and each later file is merged over
it, so the last source wins per key. A missing source directory is not an error.

Config-carrying framework providers expose their defaults and schema as an
`fs.FS` through `Configs()`. A provider's `Configs()` returns a directory
containing `<namespace>.toml` and usually `<namespace>.cue`; add it to `Sources`
before the application's own files:

```go
Sources: []fs.FS{
	logprovider.Configs(), // framework defaults + schema
	config.Files,          // the application's config/ directory, last
},
```

`hex publish <component>` copies a provider's embedded defaults into your
`config/` directory when you want to inspect or edit them. See
[[Install and scaffold your first project]] for the scaffolded wiring.

### User overrides

`Config.UserDir` is an optional on-disk directory. For a namespace, `Load` looks
for the namespace's first-seen TOML filename inside `UserDir` and merges it over
the layered sources. With `SourcesDir: "defaults"` and a namespace whose
first-seen file is `server.toml`, the override is `UserDir/server.toml`.

- A leading `~/` in `UserDir` expands to the user's home directory.
- A missing `UserDir` or a missing per-namespace file is ignored.
- A malformed user file fails `Load`.

### Environment variables and `env.yaml`

`Config.EnvMap` plus `Config.EnvMapFile` point at an **Env Map**: a YAML file
whose top-level keys are namespaces and whose leaves map dotted config keys to
environment variable names:

```yaml
database:
  dsn: MYAPP_DATABASE_DSN
  pool:
    max_open_conns: MYAPP_DATABASE_POOL_MAX_OPEN_CONNS

server:
  port: MYAPP_SERVER_PORT
```

`Load` flattens those nested leaves to dotted keys, then binds each one with
Viper's `BindEnv`. Only string leaves become bindings; any other YAML value is
ignored. When `EnvMapFile` is empty, no bindings are applied. A configured but
missing `EnvMapFile` is an error, unlike a missing `.env`.

Environment variables are read when a value is accessed, not snapshotted at
`Load`. Changing `MYAPP_SERVER_PORT` after `Load` changes the next
`store.Int("server.port")`; environment values that changed after `Load` are not
re-validated against CUE.

### `.env` files and environments

`Config.EnvFile` names an optional `.env` file. When `Config.Environment` is
non-empty, `Load` reads `<EnvFile>.<Environment>` first, then the base `.env`,
and godotenv never overwrites an already-set variable. The result is the order
above: OS environment beats `.env.<environment>`, which beats `.env`.

`hex/config/provider` fills `Environment` from `app.Environment()`, so a
scaffolded app that opts into `.env` loading gets `.env.test` or
`.env.production` automatically. Missing `.env` files are ignored; a malformed
one is an error.

> [!NOTE]
> `Environment` selects `.env` overlays only. It does not merge
> `<namespace>.<environment>.toml` files: a file named `server.production.toml`
> creates a separate namespace called `server.production`, and the namespace's
> dotted name then collides with the path syntax. Keep one TOML file per
> namespace and use environment variables for per-environment values.

## The Store

### Typed accessors

Every accessor takes a `<namespace>.<key.path>` string. A missing key, an
unknown namespace, or a malformed path returns the zero value rather than an
error; call `Has` when the distinction matters.

| Method | Returns | Notes |
|---|---|---|
| `String(path)` | `string` | `""` when unset. |
| `Int(path)` | `int` | `0` when unset. |
| `Bool(path)` | `bool` | `false` when unset. |
| `Float64(path)` | `float64` | `0` when unset. |
| `Duration(path)` | `time.Duration` | Parses strings such as `5s` or `1h30m`. |
| `StringSlice(path)` | `[]string` | `nil` when unset. |
| `Has(path)` | `bool` | Reports whether the path resolves to a set value. |

Viper performs the conversion. TOML already carries types; a bound environment
variable arrives as a string and is cast on read (`"9000"` to `int`, `"true"` to
`bool`, `"5s"` to `time.Duration`).

### Namespaces, schema, and the escape hatch

| Method | Signature | Notes |
|---|---|---|
| `Namespaces()` | `[]string` | Sorted list of loaded namespaces. |
| `Unmarshal(path, target)` | `error` | Dotted path for a key, or a bare namespace for the whole block. Uses `mapstructure` tags. |
| `Set(path, value)` | `error` | Runtime override. Unknown namespace or malformed path is an error. |
| `Validate(namespace)` | `error` | Re-runs the CUE schema against current values; no-op when the namespace has no schema. |
| `Schema(namespace)` | `cue.Value` | The unified schema, or the zero `cue.Value` when none exists. |
| `Viper(namespace)` | `*viper.Viper` | Escape hatch for Viper methods hex does not wrap; `nil` when not loaded. |

`Set` writes a Viper override and therefore outranks environment variables. It
does **not** validate by default: the override bypasses CUE until you call
`Validate(namespace)`. Keep `Set` for tests and tooling; production paths should
change TOML or an environment variable and restart.

### Package-level default

`SetDefault(store)` installs a process-wide `Store`; the package-level accessors
delegate to it. This is what lets application code call `config.String(...)`
without threading the `Store` through every constructor. The provider calls it
during `Register`.

| Symbol | With no default installed |
|---|---|
| `String`, `Int`, `Bool`, `Float64`, `Duration`, `StringSlice` | The type's zero value. |
| `Has` | `false`. |
| `Namespaces` | `nil`. |
| `Default` | `nil`. |
| `Set`, `Unmarshal` | An error telling you to call `config.SetDefault`. |
| `ViperFor` | `nil`. |

`SetDefault(nil)` clears the default, which is useful in tests. The default is
stored atomically; reads from many goroutines are safe. `Set` mutates the
`Store`; `Validate` reads it, so do not call `Set` while other goroutines are
serving traffic.

## CUE validation

Schemas live beside the TOML files and are discovered in the same `SourcesDir`:

- **`schema.cue`** is a whole-tree file. Each top-level field is a namespace
  name, and its value constrains that namespace.
- **`<namespace>.cue`** constrains one namespace; its top-level fields are that
  namespace's keys.
- Both forms unify when both exist, and every source's contribution unifies with
  the others.

`Load` validates every namespace that has a schema after TOML, user, and
environment merging. A schema for a namespace that has no TOML file is an error
even when `StrictValidation` is off — that is almost always a typo or an orphaned
file.

`Config.StrictValidation` flips the default for namespaces **without** a schema:
when true, every loaded TOML namespace must have one, or `Load` fails. It is off
by default so a consumer can adopt schemas one namespace at a time.

A violation returns one error naming the namespace, the schema file, and every
CUE conflict:

```text
config: database: schema validation failed (database.cue)
  - driver: 2 errors in empty disjunction:
  - driver: conflicting values "postgres" and "mysql"
  - driver: conflicting values "sqlite" and "mysql"
```

## Example

The example embeds two namespaces, a binding file, and nothing else. Setting
`APP_SERVER_PORT` demonstrates an environment override; without it the TOML
default `8080` wins.

```toml
# defaults/server.toml
port = 8080
host = "localhost"
```

```toml
# defaults/database.toml
dsn = "sqlite://./data.db"
timeout = "5s"
```

```yaml
# env.yaml
server:
  port: APP_SERVER_PORT
database:
  dsn: APP_DATABASE_DSN
```

```go
package main

import (
	"embed"
	"fmt"
	"io/fs"
	"time"

	"github.com/jordanbrauer/hex/config"
)

//go:embed defaults/*.toml env.yaml
var files embed.FS

type Database struct {
	DSN     string        `mapstructure:"dsn"`
	Timeout time.Duration `mapstructure:"timeout"`
}

func main() {
	store, err := config.Load(config.Config{
		Sources:    []fs.FS{files},
		SourcesDir: "defaults",
		EnvMap:     files,
		EnvMapFile: "env.yaml",
	})
	if err != nil {
		panic(err)
	}

	fmt.Println("namespaces:", store.Namespaces())
	fmt.Println("server.port:", store.Int("server.port"))
	fmt.Println("database.timeout:", store.Duration("database.timeout"))

	var db Database
	if err := store.Unmarshal("database", &db); err != nil {
		panic(err)
	}

	fmt.Printf("database: %+v\n", db)
}
```

```bash
APP_SERVER_PORT=9000 go run .
```

```text
namespaces: [database server]
server.port: 9000
database.timeout: 5s
database: {DSN:sqlite://./data.db Timeout:5s}
```

## Provider

`hex/config/provider` loads the `Store` and installs it as the package-level
default. It also binds the `*config.Store` into the [[Container]] under the name
`config`, so providers that need the store resolve it with
`container.Make[*config.Store](app, "config")`.

| Field | Meaning |
|---|---|
| `Sources` | Ordered `[]fs.FS` layer stack; framework `Configs()` first, app files last. |
| `SourcesDir` | Subdirectory scanned in every source; empty means the source root. |
| `UserDir` | Optional on-disk override directory; `~` expands. |
| `EnvMap` | `fs.FS` containing the env-var binding YAML. |
| `EnvMapFile` | Path within `EnvMap`; empty disables env bindings. |
| `EnvFile` | Optional `.env` path. |
| `StrictValidation` | Require a CUE schema for every loaded namespace. |

The provider passes `app.Environment()` as `Config.Environment`, so it also
selects `<EnvFile>.<environment>`. It has no `Environment` field of its own.

Config loading happens in `Register`, not `Boot`. That is deliberate: every
provider registered after it reads config during its own `Register`, so the
config provider must be registered first. A failure to load aborts registration
and the app never boots.

```go
// app/provider/config.go
package provider

import (
	"io/fs"

	"github.com/jordanbrauer/hex/config/provider"
	logprovider "github.com/jordanbrauer/hex/log/provider"

	"example.com/app/config"
)

func Config() *provider.Provider {
	return &provider.Provider{
		Sources: []fs.FS{
			logprovider.Configs(),
			config.Files,
		},
		EnvMap:     config.Files,
		EnvMapFile: config.EnvMapFile,
		UserDir:    "~/.config/myapp",
	}
}
```

## Failure modes and threading

| Situation | Result |
|---|---|
| Path has no dot (`store.String("server")`) | Zero value; use `Unmarshal` to decode a whole namespace. |
| Unknown namespace | Zero value and `Has` false; `Set` and `Unmarshal` return an error. |
| Known namespace, missing key | Zero value and `Has` false. |
| Malformed TOML in a source | `Load` error naming the namespace and layer. |
| Malformed user override | `Load` error. |
| Missing `UserDir` or override file | Ignored. |
| Missing `EnvMapFile` | `Load` error. |
| Malformed `env.yaml` | `Load` error. |
| Non-string leaf in `env.yaml` | Ignored; it becomes no binding. |
| Missing `.env` | Ignored. |
| Malformed `.env` | `Load` error. |
| Schema violation at `Load` | `Load` error naming the namespace and schema file. |
| Schema for a namespace with no TOML | `Load` error. |
| `StrictValidation` and a namespace has no schema | `Load` error. |
| `Set` writes a value that violates the schema | No error until `Validate(namespace)` is called. |
| Environment changes after `Load` | Later reads see the new value; it is not re-validated. |
| No package-level default | Read accessors return zero values; `Set` and `Unmarshal` error. |

A `Store` is built once and then read concurrently by providers and handlers.
Treat TOML, `UserDir`, and the environment as the supported inputs; `Set` is an
in-memory override for tests and tooling, not a hot-reload mechanism. Register
the config provider before anything that reads it, and set environment variables
before `Load` so CUE validates the values the process will actually read.

## Pitfalls

- **Missing values are silent.** `String`, `Int`, and the rest return zero
  values for a typo in either the namespace or the key. Use `Has` for required
  settings, or `Unmarshal` into a struct with validation you control.
- **`env.yaml` is not config.** It only declares bindings. Adding a value there
  does nothing; add the value to a TOML file and bind its environment variable.
- **The first segment is always a namespace.** Dotted config keys live *inside*
  a namespace; `server.port` is a valid path only because `server.toml` exists.
- **Environment is read live.** A `Setenv` after `Load` changes later reads, so
  a startup-only assumption can break in tests that mutate the environment.
- **`Set` is not validated.** After a runtime override, call
  `Validate(namespace)` or your CUE guarantee is gone.
- **Schema typos fail `Load` up front.** A `schema.cue` field or
  `<namespace>.cue` file with no matching TOML namespace aborts `Load`; delete
  the orphan or add the TOML file.
- **`Sources` may be empty.** `Load` succeeds with an empty `Store`; that is a
  wiring mistake, not a validation error, so assert on `Namespaces()` if the app
  requires config.

## References

- GoDoc: [`hex/config`](https://pkg.go.dev/github.com/jordanbrauer/hex/config),
  [`hex/config/provider`](https://pkg.go.dev/github.com/jordanbrauer/hex/config/provider)
- ADR-0005 (`docs/adr/0005-toml-config-with-yaml-env-map.md`) — TOML for values,
  YAML for env-var bindings.
- ADR-0016 (`docs/adr/0016-runtime-environment-first-class.md`) — the runtime
  environment and `.env.<environment>` layering.
- Tests: `config/config_test.go`, `config/env_overlay_test.go`,
  `config/schema_test.go`, `config/package_test.go`
- Guides: [[Install and scaffold your first project]] — `config/`,
  `app/provider/config.go`, and `hex publish`; [[Configure environments and secrets]] —
  layering, `.env` overlays, and secrets boundaries in a scaffold.
- Related: [[Environments]], [[Providers]], [[App]], [[Container]],
  [[Feature flags]], [[Internationalisation]]
