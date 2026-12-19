# Security policy

## Supported versions

hex is pre-1.0 (see `go.mod`). There is no long-term-support branch —
security fixes land on `main` and ship in the next tagged release.
Always run the latest tag; older tags do not receive backports.

## Reporting a vulnerability

Please **do not open a public issue** for security reports.

Use [GitHub's private vulnerability reporting](https://github.com/jordanbrauer/hex/security/advisories/new)
(Security tab → "Report a vulnerability"). This opens a private
advisory visible only to the maintainer until a fix is ready.

Include, where relevant:

- The package(s) affected (e.g. `hex/policy`, `hex/lua`, `cmd/hex`)
- A minimal reproduction (code, config, or scaffolded project)
- The potential impact (what an attacker gains)
- Whether the issue originates in hex's own code or in a wrapped
  upstream dependency (see the wrapped-library table in `.agents/skills/add-hex-package/references/wrapped-libraries.md`) — if
  it's upstream, please also report it there

## Scope

In scope:

- hex library packages (`hex/*`)
- the `hex` scaffolding CLI (`cmd/hex`), including generated project
  templates
- the vendored Fennel compiler (`lua/fennel/fennel.lua`) — though
  fixes here are typically a version bump; see `lua/fennel/NOTICE.md`

Out of scope:

- Vulnerabilities in wrapped upstream libraries with no hex-specific
  exploitation path — report those to the upstream project directly
- Vulnerabilities in applications *built with* hex that stem from
  application code, not the framework

### Auth and security model

The framework's auth/security foundation (session and Basic guards, htpasswd
files, typed authorization, hybrid CSRF, secure cookie defaults, CORS/security
headers, AEAD keyring/key generation, canonical auth errors) is documented in
the public [threat model and security checklist](docs/wiki/content/operations/threat-model.md)
and ADR-0037 (`docs/adr/0037-auth-sessions-guards-and-typed-authorization.md`).
Applications own their users, migrations, role claims, login UX, and
authorization policies; generated auth code is editable application source.
Deferred features are listed in that threat model (optional RBAC/Casbin,
JWT/OAuth/API-key guards, registration/password reset/2FA/remember, crypt
Lua/CLI encrypt helpers, and actor/queue principal propagation).

### Lua plugins (`.hex/command/`)

Lua, Teal, and Fennel plugins discovered under `.hex/command/` are
**trusted, repo-local code**. Each invocation runs with the full
`hex/lua` environment — the Lua standard library (`os`, `io`, `require`)
plus the modules hex preloads (`disk`, `log`) and every module the
application adds — so a plugin has the same authority as a Makefile, git
hook, or test helper in that repository. There is no sandbox: this is an
explicit threat model, not a claim of isolation. See the `lua/plugin`
package docs and [ADR-0017](docs/adr/0017-lua-plugin-discovery.md).

Tripwire: no mechanism may load Lua that is not repo-local — a
third-party generator install, a remote plugin registry, or a
config-publish flow that fetches plugin code — before sandbox mode lands
(TASK-86, post-1.0). Any proposal for such a feature must cite this
posture and `.backlog/decisions/decision-6` first.

## Response

There's no formal SLA (small maintainer team), but reports are
triaged as they arrive. A fix ships as a patch release once
confirmed; credit is given in the release notes unless you ask
otherwise.
