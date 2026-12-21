# Contributing to hex

Thanks for wanting to contribute. This document is the human-facing
counterpart to [`AGENTS.md`](./AGENTS.md) (which is the same content
compressed for AI coding agents).

By participating, you're expected to uphold the
[Code of Conduct](./CODE_OF_CONDUCT.md). Found a security issue? See
[`SECURITY.md`](./SECURITY.md) instead of opening a public issue.

## Before you start

1. Read [`CONTEXT.md`](./CONTEXT.md) — hex has a strict vocabulary for
   its core concepts (App, Container, Binding, Provider, Bootstrap,
   Disk, Cache, Job, Pool, …). Match it in code, tests, docs, and
   commit messages.
2. Skim the framework plan (backlog doc-1,
   [`.backlog/docs/doc-1 - Hex-Framework-Plan.md`](./.backlog/docs/doc-1%20-%20Hex-Framework-Plan.md))
   for the scope and package roster.
3. If your change touches an area covered by an [ADR](./docs/adr), read
   the relevant ADR first. If your change invalidates one, propose a
   new ADR that supersedes it in the same PR.

## Development setup

```sh
git clone https://github.com/jordanbrauer/hex
cd hex

# Verify everything is wired.
just check
```

Common recipes:

```sh
just build          # go build ./...
just docs-site      # build+verify the docs site artifact (needs Node 22 + pnpm; CI runs this)
just example-site   # build+verify the example wiki site (needs Node 22 + pnpm; CI runs this)
just examples       # build + vet + test every example module under examples/
just test           # go test ./... (no server requirements)
just race           # go test -race ./...
just test-integration # db/postgres suite against HEX_TEST_POSTGRES_DSN
just postgres-up    # start the pinned Postgres fixture on port 5433
just postgres-down  # stop the fixture and delete its volume
just cover          # HTML coverage report at coverage.html
just fmt            # gofmt -s -w .
just fmt-check      # fail if anything would change
just vet            # go vet ./...
just lint           # fmt-check + lua-check + man-check + golangci-lint (see .golangci.yml)
just lua            # regenerate the generated Teal stubs (`hex gen lua`)
just vuln           # govulncheck ./... against vuln.go.dev (needs the network)
just check          # lint (fmt-check + lua-check + man-check + golangci-lint) + vet + race + examples — the pre-commit gate
just tidy           # go mod tidy
```

Every PR must pass `just check`. CI runs that gate plus
`go vet -tags=integration ./...`, across eight jobs: `qa` (gofmt + vet +
golangci-lint, and the tagged vet) and `docs` (generated Teal stubs must
match their module descriptors, and manpage markdown must match the command
tree — see `just lua-check` and `just man-check`) run in parallel with
`build`; `docs-site` builds both wiki frontends and both sites with
`just docs-site` and `just example-site`, failing if a promised
artifact is missing (it publishes nothing; releases attach the
tarball); `examples` runs
`just examples` over every nested example module (`examples/*/go.mod`,
which the root `go build ./...` cannot see); `integration` is ubuntu-only
and runs `just test-integration` against a Postgres service pinned to the
same image as `compose.yaml`; `vuln` runs `just vuln` (govulncheck against
vuln.go.dev, tool pinned in the justfile and run outside go.mod — it is
not part of `just check` because it needs the network); `test` (race-enabled)
runs only after `qa` and `build` both succeed.

A separate `codeql` workflow runs CodeQL's default Go queries on push to
`main`, on PRs, and weekly, with results in Security → Code scanning. It
feeds nothing else and no job waits on it.

Postgres-backed tests are out-of-band. `db/postgres` tests carry a
`//go:build integration` tag and a `HEX_TEST_POSTGRES_DSN` gate, so unit
runs need no server. Start the pinned fixture with `just postgres-up` and
run `just test-integration`, or export the DSN to point at your own server
(the role needs `CREATE DATABASE`). Each test creates and drops its own
database, so the suite is parallel-safe. CI runs the same recipe in the
ubuntu-only `integration` job.

The integration test imports `github.com/lib/pq` directly — to open
connections and quote identifiers — which makes it a direct dependency;
it was already in the module graph as the driver golang-migrate's Postgres
package uses.

Examples keep their own modules so they build exactly as a consumer's
app would. `just examples` discovers them by globbing for `go.mod`, so
a new example is gated automatically — no list to maintain. Add no
network-dependent example tests; if you must, gate them on
`testing.Short()` and pass `-short` from the recipe.

## Requirements

- Go 1.26 or newer.
- [`just`](https://github.com/casey/just) if you want the recipe
  convenience; the underlying commands are plain `go`.
- [`golangci-lint`](https://golangci-lint.run) for `just lint`. Install the
  pinned version with `just lint-tool` (it matches CI). Newer Go toolchains
  emit export data that older golangci-lint releases cannot read, so a stale
  global binary fails for toolchain reasons rather than code reasons.
- Node 22 for the wiki frontend recipes (`just frontend`,
  `just frontend-example`, `just docs-site`, `just example-site`).
  pnpm is the standard package manager; each frontend's `package.json`
  pins it via `packageManager`, so Node's bundled corepack provisions the
  exact version — run `corepack enable` once (or prefix commands with
  `corepack pnpm`). Dependabot covers those lockfiles too: the weekly npm
  entries for `docs/wiki`, `examples/wiki` and `examples/swapi` read each
  committed `pnpm-lock.yaml` (there is no pnpm ecosystem) and group
  minor/patch bumps into one PR. It only runs against the default branch,
  so new entries show up as PRs after merge.
- A Docker-compatible runtime with Compose v2 for the optional
  `db/postgres` integration suite (`just postgres-up`).

## What to work on

Open issues tagged `good first issue` are safe starting points. If you
want to build something bigger, open a discussion issue first so the
scope can be agreed before code moves.

Areas that welcome contributions:

- **New drivers** for existing packages (e.g. `disk/s3`, `disk/gcs`,
  `queue/sqs`, `cache/redis`, `db/mysql`). Follow the pattern of the
  existing driver in the same package.
- **View preprocessors** for `hex/view` (see `view/md` and `view/jade`).
- **Framework Lua modules** (see the pattern under `db/lua`, `cache/lua`,
  and friends).
- **Documentation** — better package docstrings, tutorial content
  under `docs/`, more runnable examples under `examples/`.
- **Tests** — coverage gaps, new webtest / bdd scenarios for existing
  behaviour.

## Commit style

Use imperative mood in the subject: **"add X"**, **"fix Y"**,
**"rename Z"** — describe what the commit does, not what it did.

Keep the subject under ~72 characters. Use a blank line before the
body. Explain the *why* in the body, not the *what* (the diff already
tells you what changed).

Reference issues at the end of the body:

```
add cache/redis driver

Wires a Redis-backed Cache implementation using go-redis/v9. Follows
the same shape as cache/memory: byte + generic surfaces, TTL semantics,
container binding via cache/provider with driver = "redis".

Closes #42
```

There's no required `feat:` / `fix:` / etc. prefix — the ticket
reference at the bottom does that job, and prefixes add noise when
scanning `git log`.

## Pull requests

- **Small, single-purpose PRs.** If your branch does two things, split
  it. Reviewers can approve small PRs faster and catch more.
- **Descriptions matter.** Explain the motivation, the design choice,
  and any alternatives you rejected. If your change is a bug fix,
  include steps to reproduce the bug.
- **Every PR must pass `just check`** before it can be merged. CI runs
  the same gate.
- **Include tests** for behaviour changes. Fixtures live under
  `testdata/` and get embedded via `//go:embed` — never inline them as
  Go string literals.
- **Update documentation** in the same PR. If you add or change public
  API, update the package doc comment. Follow the docs style guide
  ([`docs/wiki/content/reference/style-guide.md`](./docs/wiki/content/reference/style-guide.md)).
  If you touch REPL behaviour, update
  `docs/wiki/content/reference/repl.md` and
  `docs/wiki/content/reference/lua/repl-hooks.md`. If you make a load-bearing
  decision, add an ADR under `docs/adr/`.

## Code conventions

Full detail lives in [`AGENTS.md`](./AGENTS.md). The most-cited ones:

- **Wrap known-good libraries** rather than roll your own. Every
  wrapper is documented in an ADR.
- **No import aliases** unless the compiler forces you to disambiguate.
- **Testdata as real files**, not string literals. Embed with
  `//go:embed`.
- **Test names** are `TestX_behaviourItGuarantees` — the suffix
  describes the *guarantee*, not the setup.
- **Provider lifecycle**: `Register` binds cheap; `Boot` opens
  resources; `Shutdown` closes them in reverse. Do not `container.Make`
  inside `Register` — defer expensive resolution into a factory closure.
- **Docstrings are full sentences** with punctuation. Every exported
  symbol has one. Every package has a top-of-file comment answering
  "what is this and when do you use it?".

## Adding a new package

1. Open a discussion or issue first — is it in scope for hex?
2. If yes, write the ADR under `docs/adr/NNNN-kebab-case-title.md`
   (past tense: it records a decision that's been made).
3. Add the package to the "In scope" table in the framework plan
   (backlog doc-1).
4. Add the package to the wrapped-libraries table in `AGENTS.md` if it
   wraps something.
5. Ship the package + its `provider/` subpackage + tests + doc comment.
6. Link it in the top-level `README.md` package matrix.

## Known flaky tests

None known at the moment. The CI `browser` job retries a failing browser
command once per explicit flake policy; that is infrastructure tolerance, not
a catalogued flaky test. If you introduce or discover a flake, document it
here and in `AGENTS.md` with the reproducer command so future
contributors don't spin their wheels on it.

## Code of conduct

Be kind. Assume good faith. Argue about ideas, not people. If you feel
uncomfortable, say so — the project maintainer will listen.

## License

By submitting a pull request, you agree that your contributions will be
licensed under the [MIT License](./LICENSE) that covers the project.
