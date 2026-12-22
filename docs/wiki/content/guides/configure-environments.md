---
title: Configure environments and secrets
summary: "Layer provider defaults, app TOML, environment variables and .env overlays; select development, test or production; and keep secrets out of committed config."
aliases: [configuration and environments, config layering, per-environment config, environment variables, .env files]
tags: [guides, configuration, environment]
owner: "@jordanbrauer"
verified_until: 2027-06-08
---

# Configure environments and secrets

hex configuration has three inputs and a fixed precedence. TOML files carry
values, `config/env.yaml` declares which environment variables may override
which keys, and `.env` files populate those variables per environment. `hex/config` merges
all of it once — when the config [[Provider]] registers — and validates the
result with CUE before the app boots. The runtime environment chooses which
`.env` overlay is read; it never selects a TOML file.

This guide wires that stack into a scaffold and reads the effective values back
after each step, so you can see the precedence instead of taking it on faith.
Every command below ran against the current scaffolder and runtime. The exact
API is in [[Configuration]], the environment enum is in [[Environments]], and
the values-as-data / bindings-as-declarations split is ADR-0005
(`docs/adr/0005-toml-config-with-yaml-env-map.md`).

## Before you start

- The `hex` CLI from [[Install and scaffold your first project]], on your
  `PATH`.
- Go 1.26 or newer.
- An empty parent directory to scaffold into. A temp directory is fine; delete
  it when you finish.

The commands assume a released CLI. If your CLI came from a checkout, its
pseudo-version is not on the module proxy, so add the `go mod edit -replace`
step from the install guide's troubleshooting section before `go mod tidy`.

## Scaffold a project to experiment in

```bash
hex init configenv --module example.com/configenv --db sqlite --web --yes
cd configenv
go mod tidy
```

```text
hex project created at configenv

Next steps:
  cd configenv
  go mod tidy
  go run .
```

The scaffold leaves `database.dsn` empty; boot resolves it through
`sqlite.DefaultPath("configenv")` to the OS per-user state directory (Linux
`$XDG_STATE_HOME/configenv/configenv.db` or
`~/.local/state/configenv/configenv.db`, macOS
`~/Library/Application Support/configenv/configenv.db`, Windows
`%LOCALAPPDATA%\configenv\configenv.db`), creates the directory, and writes the
effective path back into the config Store. No repo-local `data/` directory is
scaffolded; set `database.dsn` in `config/database.toml` to override it.

The config files in a scaffold:

- `config/app.toml` — the `app` namespace for app-wide settings.
- `config/server.toml`, `config/log.toml`, `config/repl.toml` — published copies
  of framework defaults.
- `config/database.toml` — generated from `--db`, so its DSN and pool reflect
  this project rather than the provider default.
- `config/schema.cue` — app-owned CUE constraints.
- `config/config.go` — the `embed.FS` holding `config/`; it also exposes the
  `EnvMapFile` constant.
- `app/provider/config.go` — the config provider factory: the layer stack, the
  OS-resolved user config directory, the env map, and the optional `.env` file.
- `.env.dist` — a committed template that names the variables an app expects.

## Read the effective configuration

The scaffold has no config-inspection command, but apps that register both
`hex/config/provider` and `hex/lua/provider` — every scaffold does — install the
`config` Lua module, which reads the booted config Store. Write a scratch script
at the project root:

```lua
-- probe.lua
local c = require("config")

print("address: " .. c.string("server.address"))
print("dsn: " .. c.string("database.dsn"))
print("driver: " .. c.string("database.driver"))
print("greeting: " .. c.string("app.greeting"))
print("namespaces: " .. table.concat(c.namespaces(), ","))
```

Run it through the app's `run` command:

```bash
go run . run probe.lua
```

```text
2026/12/08 11:46:31 INFO db/provider: ready driver=sqlite
address: :8080
dsn: /home/you/.local/state/configenv/configenv.db
driver: sqlite
greeting:
namespaces: app,database,log,repl,server
```

The timestamp on the database line varies, and the `dsn` path reflects your OS
and home directory (the transcript shows Linux's default). Everything else is
stable for this scaffold: `server.address` comes from `config/server.toml`,
`database.*` from `config/database.toml`, and the five namespaces are one per
TOML file.

`greeting` is blank because `config/app.toml` declares no keys yet. A missing
key is not an error — typed accessors return the type's zero value (see
[[Configuration]]'s pitfalls). The guide fills it in below.

## Know the layering order

For a single key, the highest-priority source wins:

```text
Store.Set (runtime override, in memory)
  > OS environment variables
  > .env.<environment>
  > .env
  > UserDir/<namespace>.toml (optional)
  > config/*.toml (the app's files, last in Config.Sources)
  > provider Configs() defaults (earlier Config.Sources entries)
```

Two details make that order work:

- **Sources are per key.** The app's `config/` directory is the last entry in
  `app/provider/config.go`, and each enabled framework provider contributes its
  embedded defaults before it. A later source overrides only the keys it
  declares; the rest survive from earlier sources.
- **Environment variables are declarations plus values.** `config/env.yaml` only
  maps a dotted config key to an environment variable name. The value comes from
  the OS environment or an `.env` file, and it outranks every TOML layer.

The scaffold enables `UserDir` by default at the OS user config directory
resolved at runtime through `os.UserConfigDir()`: `$XDG_CONFIG_HOME/configenv`
(or `~/.config/configenv`) on Linux,
`~/Library/Application Support/configenv` on macOS, and `%AppData%\configenv`
on Windows. A file there such as `server.toml` overrides project config and
framework defaults while environment variables still win; no template edit is
required. Missing directories or files are ignored, while malformed or
unreadable user files fail boot with that file's path. Namespaces and `UserDir`
expansion are covered in [[Configuration]].

Wrap a layer in `config.Source{Name: "hex", FS: ...}` (or `"app"`) if you want
to inspect that layer directly: `config.String("hex:database.dsn")` (or
`config.GetString("hex:database.dsn")` when you want an error) returns the raw
TOML from the `hex` source and bypasses environment, `.env`, `UserDir`, and
merged runtime overrides. `GetString` and the other `Get*` accessors return
validation errors for an unknown/malformed source prefix or unknown namespace,
while the legacy `String`/`Int`/... wrappers return zero values. The unprefixed
path stays the effective value; source naming, ordering, colon-in-lookup-key
caveats, and prefix validation errors are covered in [[Configuration]].
`examples/parity/app_test.go` exercises source-prefixed reads, the optional user
config directory override, and env bindings in one fixture app.

### Watch a provider default lose

`config/server.toml` is a published copy of the web provider's embedded
`server.toml`. Change `address` in the app file to `:8081` and read it back:

```bash
go run . run probe.lua 2>&1 | grep '^address'
```

```text
address: :8081
```

Now delete the `address` line from `config/server.toml` entirely and run the same
command:

```text
address: :8080
```

Nothing failed. The app file no longer claims the key, so the web provider's
embedded default (`address = ":8080"`) fills it. Editing a published copy is how
you override a default; deleting the key hands the decision back to the
provider.

## Add your own namespace

`config/app.toml` already creates the `app` namespace; it ships with only a
comment. Add a key:

```toml
# config/app.toml
greeting = "hello from app.toml"
```

Framework namespaces ship their own CUE schemas. Namespaces your app owns get
constraints in `config/schema.cue`, whose top-level fields are namespace names:

```cue
// config/schema.cue
app: {
	greeting!: string
}
```

Run the probe again; the greeting now resolves and the namespace list is
unchanged:

```bash
go run . run probe.lua
```

```text
2026/12/08 11:46:34 INFO db/provider: ready driver=sqlite
address: :8080
dsn: /home/you/.local/state/configenv/configenv.db
driver: sqlite
greeting: hello from app.toml
namespaces: app,database,log,repl,server
```

`greeting!` makes the field required, and `string` rejects any other type. A
`?` suffix marks a field optional, and CUE disjunctions such as
`"staging" | "production"` declare enums. Keep one file per namespace: adding
`config/billing.toml` creates a `billing` namespace, addressed as
`billing.<key>` and constrained by a `billing` field in `schema.cue` or by a
`config/billing.cue` file.

> [!NOTE]
> Do not name a file `server.production.toml` expecting an overlay. It creates a
> separate namespace called `server.production`, and the namespace's dotted name
> then collides with the `<namespace>.<key>` path syntax. Per-environment values
> belong in environment variables, as below.

## Bind environment variables

Add the binding file. Namespaces are top-level keys; leaves map dotted config
keys to environment variable names:

```yaml
# config/env.yaml
server:
  address: SERVER_ADDRESS

database:
  driver: DATABASE_DRIVER
  dsn: DATABASE_DSN

app:
  greeting: APP_GREETING
```

Two edits make the file live. The scaffold embeds only `*.toml` and `*.cue`, and
its `EnvMapFile` is empty, so an `env.yaml` added without these edits is never
read:

```go
// config/config.go
//go:embed *.toml *.cue env.yaml
var Files embed.FS

// EnvMapFile is the path inside Files to the env-var binding YAML.
const EnvMapFile = "env.yaml"
```

`app/provider/config.go` already passes `EnvMap: config.Files` and
`EnvMapFile: config.EnvMapFile` to the provider, so no further wiring is needed.
Set the variable on the command line and read the value back:

```bash
SERVER_ADDRESS=:9090 go run . run probe.lua
```

```text
2026/12/08 11:46:34 INFO db/provider: ready driver=sqlite
address: :9090
dsn: /home/you/.local/state/configenv/configenv.db
driver: sqlite
greeting: hello from app.toml
namespaces: app,database,log,repl,server
```

The environment value beat the TOML layers without touching a file. Only
string leaves become bindings — a number or boolean in `env.yaml` is ignored —
and a non-empty `EnvMapFile` naming a file the FS does not contain is a `Load`
error rather than a silent skip.

> [!WARNING]
> Environment variables are read when a value is read, not snapshotted at
> `Load`. Changing a variable after boot changes later reads, and those new
> values are not re-validated against CUE. Set the variables before `Load` so
> validation checks the values the process will actually use.

## Add per-environment overlays

The environment selects an `.env` overlay. Enable `.env` loading in the config
provider factory:

```go
// app/provider/config.go — inside provider.Config()
EnvFile: ".env",
```

The scaffold leaves that line commented out. `.env` is gitignored; the
per-environment files are committed and carry only non-secret overrides. These
examples point at explicit repo-local DSNs under `./data/`, whose parent
directory SQLite does not create, so make it once:

```bash
mkdir -p data
```

```bash
# .env — local defaults, gitignored
DATABASE_DSN=./data/local.db
APP_GREETING=hello from .env
```

```bash
# .env.test — committed
DATABASE_DSN=./data/test.db
SERVER_ADDRESS=:9091
```

```bash
# .env.production — committed, no secrets
DATABASE_DSN=./data/prod.db
SERVER_ADDRESS=:9092
APP_GREETING=hello from .env.production
```

`hex/config` loads `<EnvFile>.<Environment>` first and the base `.env` second,
and godotenv never overwrites an existing variable. That gives the order: OS
environment first, then `.env.<environment>`, then `.env`, then TOML. The same
probe under each environment:

| Command | Overlay read | `address` | `dsn` | `greeting` |
|---|---|---|---|---|
| `go run . run probe.lua` | `.env` | `:8080` | `./data/local.db` | `hello from .env` |
| `HEX_ENV=test go run . run probe.lua` | `.env.test` + `.env` | `:9091` | `./data/test.db` | `hello from .env` |
| `HEX_ENV=production go run . run probe.lua` | `.env.production` + `.env` | `:9092` | `./data/prod.db` | `hello from .env.production` |

The production-shaped run in full:

```text
2026/12/08 11:46:36 INFO db/provider: ready driver=sqlite
address: :9092
dsn: ./data/prod.db
driver: sqlite
greeting: hello from .env.production
namespaces: app,database,log,repl,server
```

Keys the overlay leaves alone still come from `.env` or TOML; the test run keeps
the `.env` greeting. And the OS environment outranks both files:

```bash
HEX_ENV=production SERVER_ADDRESS=:9999 APP_GREETING="hello from the shell" go run . run probe.lua
```

```text
2026/12/08 11:46:36 INFO db/provider: ready driver=sqlite
address: :9999
dsn: ./data/prod.db
driver: sqlite
greeting: hello from the shell
namespaces: app,database,log,repl,server
```

## Choose the environment

There are exactly three environments: `development`, `test`, and `production`.
Aliases resolve case-insensitively; `HEX_ENV` wins over `APP_ENV`, and both win
over the `go test` heuristic and the development default.

| Value | Resolves to | Overlay read |
|---|---|---|
| unset | `development` (or `test` under `go test`) | `.env` (`.env.test` under `go test`) |
| `development`, `dev`, `local` | `development` | `.env` |
| `test`, `testing`, `ci` | `test` | `.env.test` |
| `production`, `prod`, `live` | `production` | `.env.production` |
| `staging`, or any unknown string | ignored by detection; falls back to `APP_ENV`, the test heuristic, then development | `.env` (`.env.test` under `go test`) |

An alias selects the canonical overlay, so CI uses the test files:

```bash
HEX_ENV=ci go run . run probe.lua 2>&1 | grep -E '^(address|dsn)'
```

```text
address: :9091
dsn: ./data/test.db
```

`staging` is deliberately not an alias. Detection ignores an unparseable value
instead of failing, which is why the typo below silently becomes development:

```bash
HEX_ENV=staging go run . run probe.lua 2>&1 | grep -E '^(address|dsn)'
```

```text
address: :8080
dsn: ./data/local.db
```

`env.Parse` is the strict entry point: it returns `*env.UnknownError` for
`staging` and anything else unrecognised, so startup code that must reject a
typo should call it instead of relying on detection. To distinguish a staging
deployment from production, deploy production code with a separate config key
(for example a `tier` key in a namespace you own) — do not add a fourth
environment (ADR-0016,
`docs/adr/0016-runtime-environment-first-class.md`). `hex.New(hex.WithEnvironment(...))`
overrides detection entirely and is covered in [[Environments]].

## See validation fail

CUE validation runs at the end of `Load`, against the merged values — including
values bound from environment variables. Set a driver outside the schema's enum:

```bash
HEX_ENV=production DATABASE_DRIVER=mysql go run . run probe.lua
```

```text
FATA boot
  error=
  │ bootstrap: provider: register *provider.Provider: config: database: schema validation failed (database.cue)
  │   - driver: 2 errors in empty disjunction:
  │   - driver: conflicting values "postgres" and "mysql"
  │   - driver: conflicting values "sqlite" and "mysql"
exit status 1
```

The app never boots: config loading happens during provider registration, and a
failure aborts registration. The error names the namespace, the schema file, and
every conflict. Editing `config/database.toml` to `driver = "mysql"` produces the
same failure, because validation does not care which layer supplied the value.

Three more failure modes are worth knowing before you debug one:

- **Schemas are opt-in per namespace.** A loaded namespace without a schema is
  skipped unless the provider sets `StrictValidation: true`; turn it on when you
  want every namespace constrained.
- **An orphan schema fails `Load`.** A field in `config/schema.cue` or a
  `<namespace>.cue` file with no matching TOML namespace is an error, because it
  is almost always a typo.
- **`Store.Set` bypasses validation.** The runtime override in tests and tooling
  writes a value without checking CUE; call `Validate(namespace)` yourself if
  the guarantee matters.

## Keep secrets out of committed config

The boundary is the source of the value, not the file extension:

| Location | Committed | Holds |
|---|---|---|
| `config/*.toml`, `config/*.cue` | Yes | Non-secret defaults and constraints. |
| `config/env.yaml` | Yes | Variable names only — never values. |
| `.env` | No (gitignored) | Local values, which may be secrets. |
| `.env.test`, `.env.production` | Yes | Non-secret per-environment overrides. |
| The deployment platform's environment | No | Production secrets, set at deploy time. |

- Put credentials and API keys in environment variables, not in TOML. When the
  AI component is enabled, its factory falls back to `OPENAI_API_KEY` (or
  `ANTHROPIC_API_KEY`) when the matching `ai.<provider>.api_key` is unset;
  uncommenting the `api_key` block in `config/ai.toml` pins the secret in a
  committed file and is not recommended for production.
- `env.yaml` declares variable names, not values. A leaf is a name such as
  `MYAPP_API_KEY`, and the secret lives in the environment that name points at.
- `.env.dist` is the committed template: variable names for a new contributor
  to copy into a gitignored `.env`. The scaffold writes `LOG_LEVEL` there and
  mentions the mapping lives in `config/env.yaml`; `LOG_LEVEL` only takes effect
  once you add a `log.level: LOG_LEVEL` binding to that file.
- Do not bake `.env` into an image or ship it to a server. The platform's OS
  environment wins over every file, so production secrets can stay entirely
  outside the artifact.
- `.env.test` and `.env.production` are safe to commit only while they hold
  non-secret values such as a DSN host, a port, or a pool size.

## Where to go next

- [[Configuration]] — every `Load` field, the Store API, `UserDir`, and the full
  precedence table.
- [[Environments]] — `env.Parse` versus `env.Detect`, aliases, and the testing
  heuristic.
- [[Feature flags]] — runtime toggles that must not be modelled as config.
- [[App in tests]] — `hextest.NewApp`, which pins the environment to test.
- [[hex publish]] — `hex publish` for a framework provider's config files.
- [[Install and scaffold your first project]] — the scaffold this guide starts
  from, including the checkout-build workaround.
