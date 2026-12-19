Add authentication to an existing hex project.

Emits app-owned auth code using the generator engine and markers:

- `domain/user/user.go` — a safe `hex/model` User with `id`, unique `email`,
  `password_hash` (persisted but hidden from HTTP/Lua/CLI/JSON/YAML/TOML), and
  readonly timestamps. There is no roles column; use `--rbac` for managed RBAC.
- `app/provider/models.go` (or wiring into the existing catalog) registers the
  User with `model.WithoutDefaultActions()` so no automatic CRUD endpoints,
  MCP tools, Lua actions, or CLI model commands appear.
- `infrastructure/<dialect>/user_auth_repository.go` — a SQL adapter over
  `database/sql` and `hex/hash` implementing `auth.UserProvider[user.User]`
  and `auth.PasswordProvider[user.User]` (`FindByID`, `Authenticate`,
  `SetPasswordHash`) plus a `Create` helper for the CLI.
- `database/migrations/<ts>_create_users.{up,down}.sql` once, plus
  `<ts>_create_sessions.{up,down}.sql` when the app has a database. Existing
  users/sessions migrations are never duplicated.
- `app/provider/auth.go` — wires `hex/auth/provider`, `hex/session/provider`,
  `hex/crypt/provider`, the generated repository factory, an example
  `Authorizer` with typed abilities, and `/login`, `/logout`, `/me` routes
  with session-load, auth-guard, and authorizer middleware. With the session
  guard, global middleware runs session load → optional auth guard (Principal
  and user) → CSRF → route guard; it mounts `hex/web/csrf` globally (safe/bearer
  exempt) so rendered
  pages set the XSRF cookie and all cookie-authenticated mutations, including
  login/logout, require a token.
- With a generated frontend (`--templating`/`--frontend` or `hex make
  frontend`), the home template gains login/logout forms with hidden `_csrf`
  fields (`csrfField`) above the `hex:auth-forms` marker; layouts already
  carry the `csrfToken` meta tag and the JS/TS HTMX/fetch helper.
- `app/controller/auth.go` — login/logout/me handlers returning only the safe
  public user projection (id + email). There is no self-registration,
  password-change, or reset UI.
- `config/auth.toml` — the selected guard/provider (session, basic, or file)
  and throttle settings. Config sources are wired into
  `app/provider/config.go`. With `--rbac` it also carries the `[rbac]`
  (`auth.rbac`) enabled/dialect settings.
- `app/command/user/create.go` — an app CLI `user create --email ...` command
  that reads the password from stdin / `--password-stdin` or a hidden prompt
  and hashes it with `hex/hash`. With the file guard it updates
  `config/users.htpasswd`.
- `config/users.htpasswd` (0600, Argon2id PHC) in `--guard file` mode, and
  mounts `myapp key generate` from `hex/crypt/provider` in `app/command/root.go`.

With `--rbac`, managed RBAC is added on top of the same auth scaffold:

- `database/migrations/<ts>_create_authz_rules.{up,down}.sql` from
  `hex/policy/sql` (neutral `kind/subject/object/action/effect` schema; no
  `casbin_rule`, `ptype`, `v0..v5`, or `user_roles`).
- `app/provider/rbac.go` — `provider.RBAC()` wiring `hex/auth/rbac/provider`
  into `app/boot.go` after the database and before `provider.Auth()`, so auth
  guards receive RBAC-enriched `Principal.Roles` and request context carries
  the RBAC service.
- `config/auth.toml` gains `[rbac] enabled = true, dialect = ""`
  (`auth.rbac.*`) and `app/provider/config.go` adds
  `rbacprovider.Configs()`.
- `app/provider/auth.go`'s `Authorizer` uses the Option A RBAC helpers
  (`rbac.Named`, `rbac.Collection`, `rbac.Authorize`, `rbac.Require`) inside
  typed `auth.Authorizer` abilities, keeping ownership checks in Go.
- `app/command/rbac/root.go` — `rbac assign/remove/grant/revoke/list`
  commands persisted through `authz_rules`, mounted in `app/command/root.go`.

Flags:

- `--guard session|basic|file` selects the auth guard (default `session`).
  `session` and `basic` require a configured database; `file` can run without
  one using the local file session store.
- `--rbac` adds managed RBAC (requires a configured database).
- `--dialect sqlite|postgres` overrides the dialect detected from
  `config/database.toml`.

Before writing anything the command preflights target conflicts and every
marker/anchor wiring; a run that cannot wire cleanly leaves the project
untouched. Existing migrations and `config/users.htpasswd` are kept. Use
`--dry-run` to preview and `--format json` for machine-readable actions.
