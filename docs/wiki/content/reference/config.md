---
title: Configuration
summary: "How hex/config layers TOML and CUE sources with env.yaml bindings, addresses values as <namespace>.<key> or <source>:<namespace>.<key>, validates with CUE, and exposes a Store plus a package-level default."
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
`config.String("database.dsn")`. A named layer can also be read directly with a
source prefix such as `config.String("hex:database.dsn")`. Environment variables
are not a second config format — a YAML binding file (`env.yaml`) maps dotted
config keys to environment variable names, and optional CUE schemas validate the
effective values.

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

store.String("hex:database.dsn")      // raw layer from named source "hex"
store.String("app:database.dsn")      // raw layer from named source "app"
```

The first path segment must be a loaded namespace. A path without a dot
(`"server"`) is not a value lookup; `Unmarshal` is the only method that accepts a
bare namespace, because it decodes the whole namespace. A source-prefixed path
splits on its first colon; the part after the colon follows the same
`<namespace>.<key>` syntax (`Unmarshal` also accepts `"<source>:<namespace>"`).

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
	config.Source{Name: "hex", FS: logprovider.Configs()}, // framework defaults + schema
	config.Source{Name: "app", FS: config.Files},          // application config/, last
},
```

`hex publish <component>` copies a provider's embedded defaults into your
`config/` directory when you want to inspect or edit them. See
[[Install and scaffold your first project]] for the scaffolded wiring.

Scaffolded SQLite apps leave `database.dsn` empty in `config/database.toml`.
At Boot, `hex/db/provider` resolves it through `sqlite.DefaultPath(<binary>)`
to the OS per-user state directory (Linux `$XDG_STATE_HOME/<binary>/` or
`~/.local/state/<binary>/`, macOS `~/Library/Application Support/<binary>/`,
Windows `%LOCALAPPDATA%\<binary>\`) and writes the effective path back to the
config Store. Override it by setting `database.dsn` in `config/database.toml`
or by binding the key to an environment variable in `config/env.yaml`.

### Named sources and source-prefix reads

`config.Source{Name, FS}` names a layer for source-prefixed reads. `Source`
implements `fs.FS`, so it goes directly in the existing ordered
`Config.Sources []fs.FS` slice and can be interleaved with unnamed `fs.FS`
layers. Unnamed layers keep working for merged reads but are not addressable by
a source prefix; a `Source` with an empty `Name` behaves as unnamed. Names that
contain a colon or whitespace, and a `Source` with a nil `FS`, fail `Load`.

Names are convention-only — not reserved or enforced:

| Prefix | Conventional owner | Assigned by |
|---|---|---|
| `hex` | official framework providers | consumer wiring |
| `app` | the consumer's own `config/` directory | consumer wiring |
| `<vendor>` | third-party packages | consumer picks in their factory |

A prefixed read returns the raw TOML contributed by the layers registered under
that name, merged in `Sources` order (a later source with the same name wins per
key). It does **not** apply `UserDir`, `env.yaml`/OS environment overrides, or a
`Store.Set` on the merged path; those only affect the unprefixed merged view.
Use it to inspect what one layer contributed, not as an override mechanism. The
source's own `Store.Set("<source>:<namespace>.<key>", value)` updates that
source view in memory only.

```text
Merged path      database.dsn
  Set(merged) > env > UserDir/<namespace>.toml > later Sources > earlier Sources

Prefixed path    hex:database.dsn
  raw TOML from Sources named "hex", later duplicate name wins per key
```

The prefix parser operates on the lookup path, not the value: values such as
`postgres://user:pass@host:5432/db` read verbatim. A colon in a lookup path
always starts a source prefix. Later sources win in the merged view when two
sources share a namespace; this remains a known, unenforced collision hazard for
third-party configs.

Error-returning typed accessors — `GetString`, `GetInt`, `GetBool`,
`GetFloat64`, `GetDuration`, and `GetStringSlice` — return `(value, error)` and
surface a validation error for an unknown source prefix, an empty prefix
(`":database.dsn"`), a missing path after the prefix (`"hex:"`), a malformed
prefix such as `"hex::..."` or one containing whitespace, an unknown namespace,
or a malformed path. A valid path whose key is unset returns the zero value and
`nil`. The legacy `String`, `Int`, `Bool`, `Float64`, `Duration`, and
`StringSlice` accessors remain compatibility wrappers that discard those errors
and return the zero value (and `Has` is false on any resolution error).
`Lookup`, `Set`, and `Unmarshal` also return prefix/namespace validation errors.
CUE validation still runs once at `Load` against the merged effective values.

### User overrides

`Config.UserDir` is an optional on-disk directory. For a namespace, `Load` looks
for the namespace's first-seen TOML filename inside `UserDir` and merges it over
the layered sources. With `SourcesDir: "defaults"` and a namespace whose
first-seen file is `server.toml`, the override is `UserDir/server.toml`.

- A leading `~/` in `UserDir` expands to the user's home directory.
- A missing `UserDir` or a missing per-namespace file is ignored.
- A malformed or unreadable user file fails `Load` with the file path.

Scaffolded apps enable this layer by default without hand-editing: the
generated `app/provider/config.go` resolves `UserDir` at runtime through
`os.UserConfigDir()` joined with the binary name:

| OS | User config directory |
|---|---|
| Linux | `$XDG_CONFIG_HOME/<binary>` (falling back to `~/.config/<binary>`) |
| macOS | `~/Library/Application Support/<binary>` |
| Windows | `%AppData%\<binary>` |

A file such as `<dir>/server.toml` therefore overrides project `config/server.toml`
for that user while environment bindings still win.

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

Every accessor takes a `<namespace>.<key.path>` string, optionally prefixed as
`<source>:<namespace>.<key.path>`. The `Get*` methods propagate path validation
errors (unknown namespace, malformed path, unknown/malformed source prefix) and
return the zero value with `nil` for a valid path whose key is unset. The
legacy methods return the zero value on any error, so prefer `Get*`, `Has`, or
`Lookup` when errors or missing-key distinctions matter.

| Error-returning method | Returns | Notes |
|---|---|---|
| `GetString(path)` | `(string, error)` | `""` and `nil` when the path is valid but unset. |
| `GetInt(path)` | `(int, error)` | `0` and `nil` when the path is valid but unset. |
| `GetBool(path)` | `(bool, error)` | `false` and `nil` when the path is valid but unset. |
| `GetFloat64(path)` | `(float64, error)` | `0` and `nil` when the path is valid but unset. |
| `GetDuration(path)` | `(time.Duration, error)` | Parses strings such as `5s` or `1h30m`. |
| `GetStringSlice(path)` | `([]string, error)` | `nil` and `nil` when the path is valid but unset. |
| `Lookup(path)` | `(any, error)` | Value plus path validation errors; missing keys return `(nil, nil)`. |

| Compatibility wrapper | Returns | Notes |
|---|---|---|
| `String(path)` | `string` | `""` when unset or on any path error. |
| `Int(path)` | `int` | `0` when unset or on any path error. |
| `Bool(path)` | `bool` | `false` when unset or on any path error. |
| `Float64(path)` | `float64` | `0` when unset or on any path error. |
| `Duration(path)` | `time.Duration` | Parses strings such as `5s` or `1h30m`; zero on error. |
| `StringSlice(path)` | `[]string` | `nil` when unset or on any path error. |
| `Has(path)` | `bool` | Reports whether the path resolves to a set value; false on any path error. |

Viper performs the conversion. TOML already carries types; a bound environment
variable arrives as a string and is cast on read (`"9000"` to `int`, `"true"` to
`bool`, `"5s"` to `time.Duration`).

### Namespaces, schema, and the escape hatch

| Method | Signature | Notes |
|---|---|---|
| `Namespaces()` | `[]string` | Sorted list of loaded namespaces. |
| `Unmarshal(path, target)` | `error` | Dotted path for a key, or a bare namespace for the whole block. Uses `mapstructure` tags. |
| `Set(path, value)` | `error` | Runtime override. Unknown namespace, source prefix, or malformed path is an error; a prefixed path updates that source view only. |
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
| `GetString`, `GetInt`, `GetBool`, `GetFloat64`, `GetDuration`, `GetStringSlice` | Zero value and an error telling you to call `config.SetDefault`. |
| `Set`, `Unmarshal`, `Lookup` | An error telling you to call `config.SetDefault`. |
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
| `Sources` | Ordered `[]fs.FS` layer stack; framework `Configs()` first, app files last. Wrap layers in `config.Source{Name, FS}` for source-prefix reads. |
| `SourcesDir` | Subdirectory scanned in every source; empty means the source root. |
| `UserDir` | Optional on-disk override directory; `~` expands. Scaffolded apps pass `os.UserConfigDir()/<binary>`. |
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
| Unknown namespace | `Get*`, `Lookup`, `Set` and `Unmarshal` return an error; legacy wrappers return zero and `Has` is false. |
| Known namespace, missing key | `Get*` return zero and `nil`; `Lookup` returns `(nil, nil)`; legacy wrappers return zero and `Has` is false. |
| Unknown source prefix (`typo:database.dsn`) | `Get*`, `Lookup`, `Set` and `Unmarshal` return a validation error; legacy wrappers return zero and `Has` is false. |
| Empty/malformed source prefix (`:db.x`, `hex:`, `hex::db.x`) | `Get*`, `Lookup`, `Set` and `Unmarshal` return a validation error; legacy wrappers return zero and `Has` is false. |
| Known source missing that namespace | `Get*`, `Lookup`, `Set` and `Unmarshal` return an error naming the source; legacy wrappers return zero and `Has` is false. |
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
| No package-level default | Legacy read wrappers return zero values; `Get*`, `Lookup`, `Set` and `Unmarshal` error. |

A `Store` is built once and then read concurrently by providers and handlers.
Treat TOML, `UserDir`, and the environment as the supported inputs; `Set` is an
in-memory override for tests and tooling, not a hot-reload mechanism. Register
the config provider before anything that reads it, and set environment variables
before `Load` so CUE validates the values the process will actually read.

## Pitfalls

- **Legacy accessors swallow errors.** `String`, `Int`, and the rest return
  zero values for a typo, unknown namespace, or unknown/malformed source prefix.
  Use `GetString`, `GetInt`, and the other `Get*` accessors (or `Lookup`) when
  you need the validation error, `Has` for set/unset, or `Unmarshal` for a
  structured block.
- **`env.yaml` is not config.** It only declares bindings. Adding a value there
  does nothing; add the value to a TOML file and bind its environment variable.
- **Source-prefixed reads are raw layer views.** They bypass `UserDir`,
  environment overrides, and merged `Store.Set`; use an unprefixed path for the
  effective value. Use `Get*` or `Lookup` for error-returning reads and prefix
  validation.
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
  `config/schema_test.go`, `config/source_prefix_test.go`,
  `config/package_test.go`
- Guides: [[Install and scaffold your first project]] — `config/`,
  `app/provider/config.go`, and `hex publish`; [[Configure environments and secrets]] —
  layering, `.env` overlays, and secrets boundaries in a scaffold.
- Related: [[Environments]], [[Providers]], [[App]], [[Container]],
  [[Feature flags]], [[Internationalisation]]
