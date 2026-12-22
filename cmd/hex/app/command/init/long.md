Scaffold a new hex application in the given directory (or the current one).

Run without a name to scaffold into `.`; otherwise a subdirectory named `<name>`
is created. Interactive prompts fill in the Go module path, the binary name, the
database dialect, and which framework components to enable. Pass `--yes` to skip
the prompts and take the flag defaults instead.

The compiled binary name defaults to the project directory name; pass `--bin`
to set it independently, for example when scaffolding into a directory whose
name should not name the binary.

The generated project is runnable immediately: it wires an app kernel, a
provider registry, config, logging, and an embedded Lua REPL, and drops the
`// hex:*` marker comments that `hex make` uses to auto-wire new code. It also
scaffolds `database/seeders/database_seeder.go` (with the `// hex:seeders`
marker) and the `seed` command wired into `app/command/root.go`; `seed` runs
`DatabaseSeeder` after boot migrations and nothing seeds automatically on boot.

The generated SQLite provider leaves `database.dsn` empty and resolves it at
boot through `sqlite.DefaultPath`, which follows the OS per-user state
directory: `$XDG_STATE_HOME/<binary>/<binary>.db` or
`~/.local/state/<binary>/<binary>.db` on Linux,
`~/Library/Application Support/<binary>/<binary>.db` on macOS, and
`%LOCALAPPDATA%\<binary>\<binary>.db` on Windows. The directory is created on
first boot. Set `database.dsn` in `config/database.toml` (or bind it to an
environment variable) to override the default; `--db postgres` keeps its
`postgres://localhost:5432/<binary>?sslmode=disable` DSN and `--db none` omits
the database provider.

The generated config provider enables a per-user override layer by default,
resolved at runtime through `os.UserConfigDir()`: `$XDG_CONFIG_HOME/<binary>`
(or `~/.config/<binary>`) on Linux, `~/Library/Application Support/<binary>` on
macOS, and `%AppData%\<binary>` on Windows. Per-namespace files such as
`server.toml` merge over project config and framework defaults but below
environment bindings; a missing directory or file is ignored, while a
malformed or unreadable override fails boot with the file path.

Pass `--repl=false` to omit the REPL/`run` commands, the repl provider and
Lua bindings, and `config/repl.toml` from the scaffold.

Developer tooling — `.editorconfig`, a `.golangci.yml` lint config, and a
`.goreleaser.yaml` release config — is scaffolded by default. Opt out with
`--editorconfig=false`, `--lint=false`, or `--goreleaser=false`. Pass `--github`
to also scaffold a `.github/workflows/release.yml` that runs goreleaser on
tag push (implies `--goreleaser`).

Frontend views default to Go `html/template` (`.gotmpl`). Pass
`--templating jade` with `--web --frontend` to generate Pug starter views and
wire the FS-aware Jade compiler into the view provider.

Pass `--auth` to scaffold password authentication (implies `--web`): an
auth-safe `domain/user` model (hidden `password_hash`, default CRUD actions
disabled), SQL user repository, `config/auth.toml`, session middleware and
provider wiring, `/login`, `/logout`, and `/me` routes, an app `user create`
CLI command, a `myapp key generate` mount, and `users`/`sessions` migrations.
The generated User model has no roles column; roles stay application-owned or
come from a custom provider. Pass `--rbac` with `--auth` (requires a database)
to opt into managed RBAC: a neutral `authz_rules` migration from
`hex/policy/sql`, `app/provider/rbac.go` wiring `hex/auth/rbac/provider`,
`[rbac]` settings in `config/auth.toml`, Option A RBAC `Authorizer` helpers,
and `rbac assign/remove/grant/revoke/list` app CLI commands. Choose the guard
with `--guard session` (default), `--guard basic`, or `--guard file`
(HTTP Basic backed by a 0600 Argon2id `config/users.htpasswd`; `file` is the
only guard allowed with `--db none`). Combined with `--frontend js|ts`,
session auth also emits CSRF-wired layouts/forms (meta token, hidden `_csrf`
fields on login/logout) and the JS/TS HTMX/fetch/XSRF helper under
`web/resources/js/`.
