---
title: Install and scaffold your first project
summary: "Install the hex CLI, scaffold a runnable project with hex init, and serve it on port 8080."
aliases: [install, installation, quickstart, scaffold a project]
tags: [guides, install, cli]
verified_until: 2027-06-08
---

# Install and scaffold your first project

This guide takes you from an empty directory to a running hex app: install the
CLI, scaffold a project, boot the server, and generate your first route. It is
the shortest path to something you can open in a browser; the mental model is
in [[What hex is]].

## Before you start

- macOS or Linux. The release pipeline publishes CLI archives for both, on
  amd64 and arm64.
- Go 1.26 or newer if you build or run a project. The Homebrew formula is a
  prebuilt binary and needs no Go toolchain; `go run` and `go test` do.
- Homebrew if you want the package install; otherwise use the Go toolchain.

hex is pre-1.0. Pin the CLI to a tag rather than tracking a branch, and read
the release notes before upgrading.

## Install the CLI

The CLI is `github.com/jordanbrauer/hex/cmd/hex`. Pick one install path.

### Homebrew

```sh
brew tap jordanbrauer/hex https://github.com/jordanbrauer/hex
brew install jordanbrauer/hex/hex
```

The formula installs the `hex` binary and its `hex(1)`, `hex(3)`, `hex(5)`,
and `hex(7)` manpages, so `man hex` works offline.

### Go toolchain

```sh
go install github.com/jordanbrauer/hex/cmd/hex@v0.0.8-alpha
```

Install the newest tag explicitly. hex publishes prerelease tags, and
`@latest` ignores prereleases — it resolves to a much older release whose
scaffold cannot resolve hex at all. The
[releases page](https://github.com/jordanbrauer/hex/releases) lists the
current tag. `go install` writes the binary to `$(go env GOPATH)/bin`; that
directory has to be on your `PATH`.

### From a checkout

Contributors build the CLI from the repository instead; `CONTRIBUTING.md` has
the full setup.

```sh
git clone https://github.com/jordanbrauer/hex
cd hex
go install ./cmd/hex
```

A binary built this way reports a pseudo-version such as
`v0.0.8-alpha.0.20261208002600-e4443d66d778`, and writes that version into the
projects it scaffolds. If the commit is not published, see "Troubleshooting".

### Verify the install

```sh
hex --version
```

```text
hex version v0.0.8-alpha
```

A checkout install prints the longer pseudo-version instead, and a Homebrew
install reports the tag without the leading `v` — `hex version 0.0.8-alpha` —
because the release pipeline stamps the tag itself. Also worth a look before
you generate anything:

```sh
hex init --help
hex make --help
```

## Scaffold a project

`hex init` creates a complete project. The flags below pick the
SQLite database, add the HTTP stack, and skip the interactive prompts:

```sh
hex init quickstart --db sqlite --web --yes
```

- `--db sqlite` wires a pure-Go SQLite database provider and scaffolds
  migrations.
- `--web` adds the Echo HTTP server and a routes provider.
- `--auth` adds the generated authentication scaffold (implies `--web`):
  auth-safe `domain/user` model, SQL auth repository, session login/logout/me
  routes, `config/auth.toml`, `user create` CLI, and `myapp key generate`.
  Choose `--guard session|basic|file`; add `--rbac` for managed RBAC
  (`authz_rules` migration, rbac provider, `rbac` CLI; see
  [[Manage roles with RBAC]]). Default auth is role-free with no `--roles`
  flag or roles schema.
  Combined with `--frontend js|ts`, layouts get the CSRF meta tag, home gets
  login/logout forms with hidden `_csrf` fields, and `web/resources/js/csrf.*`
  sends the token on HTMX/fetch mutations.
- `--yes` takes the flag defaults instead of prompting for the module path,
  binary name, database, and components. Drop it to answer those questions
  yourself; `hex init --help` lists every component flag.

The generator prints one `→` line per path it creates and ends with the next
steps:

```text
hex project created at quickstart

Next steps:
  cd quickstart
  go mod tidy
  go run .
```

Run the generator's next steps:

```sh
cd quickstart
go mod tidy
```

`go mod tidy` resolves the rest of the module graph. The SQLite scaffold leaves
`database.dsn` empty; boot resolves it to the OS per-user state directory
(Linux `$XDG_STATE_HOME/quickstart/quickstart.db` or
`~/.local/state/quickstart/quickstart.db`, macOS
`~/Library/Application Support/quickstart/quickstart.db`, Windows
`%LOCALAPPDATA%\quickstart\quickstart.db`) and creates that directory. There
is no repo-local `data/` directory; set `database.dsn` in
`config/database.toml` to override it.

## Run the server

```sh
go run . serve
```

```text
2026/12/07 19:28:41 INFO db/provider: ready driver=sqlite
2026/12/07 19:28:41 INFO web: serving (press Ctrl+C to stop)
```

The timestamps and request IDs vary between runs; the two lines are the
database and web providers reporting readiness. The server binds `:8080`, as
declared in `config/server.toml`, and logs every request it serves.

Leave it running and check the health probe from a second terminal:

```sh
curl -s -o /dev/null -w '%{http_code}\n' http://localhost:8080/healthz
```

```text
200
```

A fresh scaffold has no routes yet, so the root path returns a JSON 404:

```sh
curl -s http://localhost:8080/
```

```text
{"type":"about:blank","title":"Not Found","status":404,"detail":"Not Found","instance":"/","code":"not_found","kind":"not_found","retryable":false,"request_id":"..."}
```

`go run .` without a subcommand prints the command tree and exits. The
scaffold wires `serve` from the web provider, `repl` from `hex/repl/provider`
(`replprovider.Command(app)` mounted in `app/command/root.go`), `run` from the
Lua provider, and `version` from the CLI provider. `provider.Repl()` is the last
entry in `app/boot.go` so it boots after every Lua module, model catalog, and
contributed hook. Pass `--repl=false` to opt out: the `repl`/`run` commands,
the repl provider and Lua bindings, and `config/repl.toml` are then omitted.

## The generated layout

```text
quickstart/
├── main.go
├── app/
│   ├── boot.go
│   ├── build/
│   ├── command/
│   ├── controller/
│   └── provider/
├── config/
├── database/
├── domain/
├── infrastructure/
├── lib/
├── go.mod
├── justfile
├── README.md
└── AGENTS.md
```

- `main.go` boots the App, executes the command tree, shuts providers down, and
  exits with the command's status.
- `app/boot.go` is the provider Registry: the list order is the boot order.
  `// hex:providers` marks where new providers are inserted.
- `app/provider/` holds one file per provider. By default it includes
  `repl.go` (the first-class REPL provider) and `repl_bindings.go` (Lua module
  bindings above the reserved `// hex:repl` marker); both are omitted with
  `--repl=false`, while `lua.go` stays. `routes.go` owns HTTP route
  registration above `// hex:routes`. No `app/repl/` hook scripts are
  generated; embed your own and pass them with `provider.WithHooks`
  ([[REPL Lua hooks]]).
- `app/command/` is the cobra command tree; `root.go` carries the
  `// hex:commands` marker.
- `app/controller/` is where `hex make controller` writes handlers.
- `config/` holds per-namespace TOML (`app`, `database`, `log`, `repl`,
  `server`) and `schema.cue`, where your own config constraints go.
  `config/repl.toml` carries the interactive REPL's default `mode` (omitted
  with `--repl=false`). Per-user overrides live under the OS user config dir
  (`$XDG_CONFIG_HOME/<binary>` or `~/.config/<binary>` on Linux,
  `~/Library/Application Support/<binary>` on macOS, `%AppData%\<binary>` on
  Windows) and layer above project config but below environment bindings. The
  layering rules and Store API are in [[Configuration]].
- `database/` embeds the migrations (`migrations.go` plus SQL files under
  `migrations/`).
- `domain/`, `infrastructure/`, and `lib/` are empty homes for business logic,
  adapters, and local utilities.
- `justfile`, `.air.toml`, `.editorconfig`, `.golangci.yml`, and
  `.goreleaser.yaml` are developer tooling scaffolded by default; `README.md`
  and `AGENTS.md` document the project for humans and coding agents. Opt out
  of the lint and release files with `--lint=false` or `--goreleaser=false`,
  and of the REPL surface with `--repl=false`.

## Add your first route

Generators find the project by walking up to `go.mod`, so run them anywhere
inside it.

```sh
hex make domain order
hex make controller orders
```

The first command writes `domain/order/` — the entity, the `Repository` port,
the service, and sentinel errors. The second writes `app/controller/orders.go`
and registers it in `app/provider/routes.go` above `// hex:routes`, so
`GET /orders` exists without you editing a route table.

Restart the server (`Ctrl+C`, then `go run . serve`) and request the route:

```sh
curl http://localhost:8080/orders
```

```text
Orders.Index
```

The generated handler returns its own name until you fill in the method body.
`hex make --help` lists the rest: `provider`, `command`, `adapter`,
`migration`, `frontend`, `docs`, `auth`, and `lua`. `hex make auth` adds the
same authentication scaffold to an existing web app; see
[[Authorize requests with auth]].

## Troubleshooting

**`unable to open database file (14)` while booting.** An explicit SQLite
`database.dsn` points into a directory that does not exist; SQLite does not
create parent directories. Create that directory and boot again (for the
scaffold's explicit examples, `mkdir -p data`), or clear `database.dsn` to use
the per-user default that boot creates.

**`bind: address already in use`.** Another process owns `:8080`. Stop it, or
change `address` in `config/server.toml` and restart.

**`go mod tidy` cannot resolve the hex version in `go.mod`.** The CLI came
from a checkout whose commit is not published, so the pseudo-version it wrote
does not exist on the module proxy. Point the require at your checkout:

```sh
go mod edit -replace github.com/jordanbrauer/hex=/path/to/hex
go mod tidy
```

**`error: go.mod not found (are you inside a hex project?)`.** `hex make` ran
outside a project. `cd` into the scaffold and run it again.

## Where to go next

- [[Build your first web app]] — continues from here with controllers, views,
  static assets, and a test; [Guides](/guides/) lists the rest.
- [[Manage roles with RBAC]] — optional managed RBAC, `--rbac` scaffold,
  neutral `authz_rules` store, role/permission CLI, and typed ownership.
- [[CLI]] — the command tree, global flags, plugin commands, and exit codes.
- [[hex init]] — every scaffold flag and prompt, the generated layout, and the
  traps around version pinning and `--force`.
- [[hex make]] — every generator, the files it writes, and the marker contract.
- [[hex gen]] — build or live-preview a docs site (`gen docs`).
- [[hex publish]] — publish framework configs, and the retired `hex site`
  commands.
- [Reference](/reference/) — the package pages and the generated manpages.
- [App](/reference/app) — the App, Container, Binding, Provider, and
  Bootstrap vocabulary in depth.
- [[What hex is]] — the mental model behind the files you just generated.
- [[REPL]] — console into the booted container and query the database by hand.
