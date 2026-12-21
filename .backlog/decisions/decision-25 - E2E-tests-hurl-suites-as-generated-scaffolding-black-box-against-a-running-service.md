---
id: decision-25
title: >-
  E2E tests: hurl suites as generated scaffolding, black-box against a running
  service
date: '2026-12-08T15:58:00Z'
status: proposed
---
## Context

hex ships three test tiers, all of them Go-only and in-process:

- `hex/hextest` boots a real `hex.App` with `t.Cleanup` shutdown.
- `hex/webtest` runs real requests through `httptest.NewServer` around the
  app's Echo instance — real middleware, routing, cookies and redirects —
  and asserts on the rendered HTML with goquery. Its package doc calls this
  end-to-end, and it is: the full in-process request path.
- `hex/bdd` layers Gherkin features over both via gobdd, with
  `hex/webtest/bdd.Register` supplying the standard step vocabulary.

None of them crosses a process or deployment boundary, and all of them
require Go code to exist before a test does. Nothing in the framework can be
pointed at a running service — a built binary, a staging deployment, or
(eventually) production — and nothing lets a non-Go contributor write a test.
`decision-16` covers the adjacent gap (JavaScript execution, browser
drivers); this record covers the one that needs no new runtime dependency at
all.

Hurl (https://github.com/Orange-OpenSource/hurl) is a single-binary CLI that
runs declarative `.hurl` files: HTTP method + URL, headers, body, chained
captures, and assertions on status/headers/JSONPath/XPath, with
`hurl --test` aggregating per-file results and emitting JUnit, TAP, JSON and
HTML reports. Its syntax is plain text and its engine is an external binary,
so supporting it costs the framework no dependency, no package, and no
runtime code.

## Decision

**Pending — needs the owner.** The recommendation under review: hurl suites
are generated scaffolding, not framework code, and they run black-box against
a live service. Nothing is built until this is ratified; the points below are
the proposal, not established practice.

1. **No `hex/e2e` package and no `hex e2e` command.** The generated justfile
   recipe owns the shelling out, exactly as `air`, `goreleaser`, `pnpm` and
   `golangci-lint` are already handled in scaffolded projects: an external
   dev dependency declared in a `# Install once:` comment, never in
   `go.mod`, never vendored. This keeps `go test ./...` hermetic, keeps
   `cmd/hex` free of `exec.Command` (it has none today), and follows
   ADR-0023's line — the toolchain is scaffolding the consumer owns after
   generation, not framework runtime.

2. **Convention: `e2e/` at the project root, split into `smoke/` and
   `flows/`.** Not `testdata/` (reserved for fixtures) and not `internal/`
   (not Go). The split is load-bearing rather than tidy: hurl has no tag or
   selector mechanism — `--from-entry`/`--to-entry` are per-file only — so a
   directory boundary is the only way to run a subset.
   - `e2e/smoke/` — read-only, idempotent entries. Safe against any target,
     including one whose data the suite does not own.
   - `e2e/flows/` — stateful, mutating entries. Disposable targets only.

3. **Entries are target-agnostic.** `{{base_url}}` is the one required
   variable, supplied by the harness and never defined in a file. No entry
   encodes an environment name, a DSN, or a host. Secrets arrive through
   `--secret`/`--secrets-file` and are never committed. This is what makes
   the same suite reusable against local, staging and production targets, and
   it keeps the framework's hex-specific setup confined to the local
   orchestration path.

4. **Local orchestration is a `test-e2e` recipe.** It builds the binary,
   exports `HEX_ENV=development` (deliberately **not** `test`: the `.env.test`
   overlay redirects drivers to memory/in-process — see ADR-0016 and
   `hextest`'s doc — which would make the suite assert against a database
   that does not exist), points the app at a run-scoped database (a SQLite
   file under `tmp/`; a uniquely named Postgres database created and dropped
   around the run, mirroring the `db/postgres` integration suite), overrides
   the listen address so it cannot collide with `just dev`, backgrounds the
   binary under a `trap` teardown, waits for readiness through
   `e2e/smoke/00-health.hurl` with `--retry`, and runs `hurl --test` with
   `--report-junit` into `tmp/e2e/` (`/tmp/` is already gitignored, so no
   `.gitignore` wiring is required). Migrations need no separate step: the db
   provider's `Migrator` runs on Boot.

5. **`test-e2e-remote BASE_URL=…` runs only `e2e/smoke/`.** Three lines, and
   it cannot run a mutating entry even by accident, because the glob excludes
   them. This is the harness for pointing the suite at a deployed target.
   hex does not run or observe that itself — see the non-goal below.

6. **Isolation depends on env bindings the scaffold does not ship today.**
   `init/config_embed.go.tmpl` sets `EnvMapFile = ""` ("no env-var overrides
   are wired") and `init/provider_config.go.tmpl` leaves `EnvFile: ".env"`
   commented out, so `HEX_DB_DSN` and `SERVER_ADDRESS` are inert in a
   freshly scaffolded app, and `env.dist`'s `DATABASE_DSN=` advertises a
   binding that does not exist. `--e2e` therefore also scaffolds a minimal
   `config/env.yaml`, sets `EnvMapFile` to it, adds it to the `//go:embed`
   line, and enables `.env` loading. This is a fix the scaffold needs
   independently; e2e is merely the first feature that cannot work without
   it.

7. **Gating: format in `check`, the suite in its own workflow.**
   `hurlfmt --check e2e/` needs no server, database or network, so
   `format-e2e` joins `fmt-check`/`lint`/`vet`/`race` in `check`. `test-e2e`
   does not — it is heavy — and runs in a dedicated `e2e.yml` workflow
   (pull requests, pushes to `main`, `workflow_dispatch`, concurrency
   cancellation, pinned hurl version, report artifact on failure). The SQLite
   default dialect keeps that job container-free; a Postgres app gets a
   service container in the same template.

8. **Two flavours of end-to-end, distinguished by the boundary.** `webtest`
   is in-process end-to-end (full request path, app linked into the test
   binary); a hurl suite is black-box end-to-end (nothing linked in, the
   target is just a URL and a wire protocol). `webtest`'s claim stands and
   gains the boundary sentence; CONTEXT.md gains entries for the new terms
   rather than amending the existing vocabulary.

9. **Generated set.** `e2e/smoke/00-health.hurl` (load-bearing: it is also
   the readiness probe), `e2e/smoke/10-home.hurl` (frontend-gated, asserting
   content type and a stable structural marker rather than copy),
   `e2e/flows/README.md` (so a tidy-minded contributor cannot delete the
   empty directory), `e2e/README.md` (the convention doc: assert shape not
   data, mark suite traffic with `-A hex-smoke/1.0` for logs and telemetry,
   numbering is cosmetic because test mode runs files in parallel —
   `--jobs 1` when state is shared, pin a hurl syntax floor), the justfile
   recipes wired above a `# hex:e2e` marker, `config/env.yaml` plus the three
   `config` edits from point 6, and `e2e.yml`.

10. **Both entry points.** `hex init --e2e` for greenfield (requires `--web`
    and auto-enables it, mirroring how `--frontend` behaves) and
    `hex make e2e --ci=github` for existing apps, which refuses rather than
    guessing when the project has no justfile or the marker is missing.

**Rejected in the recommendation:**

- **A `hex/e2e` Go package wrapping the binary** (`e2e.New(t, app).Run(...)`).
  It cannot be exercised by hex's hermetic `go test ./...`, so it would ship
  a package whose own tests skip or hide behind a build tag; it duplicates
  orchestration the recipe must own anyway; and it invites the framework into
  deployed-target territory.
- **A `hex e2e` cobra command.** Same problem, plus it would put
  `exec.Command` into `cmd/hex` for the first time.
- **Per-entry selectors/skips.** hurl provides none; the directory split is
  the mechanism, not a workaround to be replaced later.
- **Running the suite against production.** Deferred as user-land (see
  non-goal), not deferred by omission.

**Non-goal.** hex ships the convention and the local harness. It does not
run, schedule, or observe suites against deployed targets, does not manage
staging or production credentials, and learns nothing about the deployment
environment: `base_url` is a variable, not a runtime `env.Environment` value
(ADR-0016 stays a strict three-value enum with no staging, for exactly this
reason).

## Open items

- **Owner sign-off.** The recommendation above is unratified; the two
  questions that most need a call are whether `e2e/` should ship with the
  `smoke/`+`flows/` split from day one (it exists for a production target
  that is out of scope now) and whether the `config/env.yaml` scaffolding
  belongs here or lands first as its own `config` fix.
- **Seed data blocks `flows/`.** `db/` has migrations but no seeder, so no
  entry can log in as an existing user or POST-then-GET a record it owns.
  The directory ships with a README and no entries until seeding exists. This
  is a `db/` gap, tracked separately so it does not sink this feature.
- **Reference consumer.** `examples/swapi` is a real hex app with routes, a
  database and a template-generated justfile, and it already runs in CI via
  `just examples`; adopting the generated output there is the only honest
  proof that the template produces a suite that passes — the role
  `examples/wiki` plays for `hex/site`.
- **hurl version policy.** `hurlfmt` output has changed across major
  versions, so an unpinned dev machine versus pinned CI can produce phantom
  `check` drift. Pin the version in the recipe comment and CI; if that proves
  brittle in practice, demote `format-e2e` to CI-only.
- **Promotion path for production smoke.** Which entries qualify for
  `smoke/`, how often it runs post-deploy, and where results go is
  application-side. The framework's contribution is the directory boundary
  that makes promotion safe.
- **Docs and ADR.** `docs/wiki/content/reference/e2e.md` alongside the
  existing `bdd.md`/`webtest.md`/`hextest.md` pages, a `hex make e2e`
  manpage (subject to `man-check`), CONTEXT.md terms, and the `# hex:e2e`
  marker in `markers.md` + the scaffold's own `AGENTS.md` template. Once the
  generator lands, an ADR records what actually shipped (next free number
  0027).

## Consequences

If the recommendation is accepted:

- The framework gains a fourth test tier without gaining a dependency,
  package, or runtime code path; `go test ./...` stays hermetic and `cmd/hex`
  stays exec-free.
- Consumer projects get an e2e harness that is readable and writable by
  non-Go contributors, and one suite that can follow a project from local
  runs to a deployed target.
- The generated justfile and `check` gate grow by a recipe and a format
  check, and the scaffold grows `config/env.yaml` — which also makes
  `env.dist` and the `.env` documentation true for the first time.
- `decision-16` (browser drivers) is untouched: hurl executes no JavaScript,
  so a `smoke/` suite complements rather than replaces a future browser tier.
- Scratch reports and run-scoped databases land under the already-ignored
  `tmp/`, so no ignore rules and no committed artefacts change.

## Groom note (2026-12-21)

Parked/deferred by owner call during backlog grooming: no task references
this proposal and no hurl suites exist in the tree; decision-26 (accepted,
Lua-authored acceptance steps) owns the acceptance-testing story for now.
The 'next free number 0027' note above is historical (ADR-0027 shipped).
