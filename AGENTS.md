# Instructions for coding agents

This file is a compressed reference for AI coding agents (Claude, Cursor,
Aider, and friends) working in the hex repo. Human contributors should read
`CONTRIBUTING.md`; the two documents overlap but this one is the fast path
for machines.

## What hex is

An opinionated Go application framework — like Laravel, Phoenix, or Hugo —
plus a scaffolding CLI (`cmd/hex`). Everything users need to build a real
Go service lives in this repo: DI container, service providers, event bus,
config, logging, database, HTTP server, view engine, Lua runtime, model/
action layer and its surface projections, and so on. A separate `hex` template
repository (analogous to `laravel/laravel`) will exist for consumer applications;
**this repo is `laravel/framework`**, not the app template.

## Read before you edit

- `CONTEXT.md` — glossary of hex-specific terms (App, Container, Binding,
  Provider, Bootstrap, Disk, Cache, Job, Pool, …). Match this vocabulary
  in code, tests, docs, and commit messages. Never invent a synonym.
- `.backlog/docs/doc-1 - Hex-Framework-Plan.md` — the framework's scope,
  package roster, phase plan. Consult this before adding a new package.
  Planning docs and deferred ideas live in `.backlog/docs/` (tracked with
  `backlog`); ADRs stay in `docs/adr/`.
- `docs/adr/` — architecture decisions that are locked in. Read the ADR
  covering the area you're touching before changing it. If your change
  invalidates an ADR, propose a new ADR to supersede it in the same PR.
- `docs/wiki/content/reference/repl.md` — REPL/TUI surface and component
  reference; `reference/tui.md` — generic `hex/tui`/markup layout DSL;
  `reference/lua/repl-hooks.md` — `require("repl")` UI hooks and `repl/lua`
  adapter.
  Keep them in sync with `repl/`, `repl/lua/`, `repl/provider/`, `tui/markup/`.
- `.agents/skills/` — Agent Skills (spec-compliant `SKILL.md`) for the
  repo's multi-step workflows: `add-hex-package`, `add-generator`,
  `cut-release`, `regen-manpages`, plus the backlog workflow:
  `ship-backlog-task` (implement one TASK-N end-to-end, one commit).
  `drive-backlog-run` and `groom-backlog` are **owner-invoked only** —
  never load or run them from a subagent. Their `references/` files carry
  the detailed conventions that used to live inline here.

## Repo layout

```
/                       # one Go module: github.com/jordanbrauer/hex
├── <package>/          # top-level packages: container, provider, events,
│                       #   config, db, log, cli, cron, cache, disk, tui,
│                       #   repl, web, lua, queue, pool, policy, i18n,
│                       #   featureflag, clock, id, errors, hash, crypt, session,
│                       #   auth, retry,
│                       #   ratelimit, httpx, validate, telemetry, bdd,
│                       #   view, webtest, env, build, hextest, site,
│                       #   content, search, mcp, asset, ai, gen, model, str
├── repl/               # first-class REPL/TUI component + registries;
│                       #   repl/lua = evaluator adapter, require("repl") hooks,
│                       #   app/repl loader; repl/provider = lifecycle/command
├── model/              # transport-neutral model runtime: tags/reflection,
│                       #   schema, catalog, action dispatcher, hooks, transactions,
│                       #   policy seam, errors
├── model/<surface>/    # package-only projections: http, openapi, lua, cli, mcp
│                       #   (plus model/provider and model/lua/provider)
├── <package>/provider/ # optional — service provider that wires the
│                       #   package into hex.App. Consumers register this
│                       #   in their app/boot.go.
├── <package>/lua/      # optional — Lua bindings for the package
├── <package>/lua/provider/  # optional — provider that installs the Lua
│                             #   module into the shared runtime
├── <package>/<driver>/ # subpackages for driver / backend impls,
│                       #   e.g. db/{sqlite,postgres}, cache/memory,
│                       #   disk/local, queue/{memory,sqlite}
├── cmd/hex/            # the scaffolding CLI — itself a hex app: main.go
│                       #   boots hex.New(), app/boot.go + app/provider/
│                       #   + app/command/ mirror what `hex init` scaffolds,
│                       #   and domain/generator + infrastructure/embedfs
│                       #   model the generator engine as a domain (see
│                       #   cmd/hex's own AGENTS-style comments before
│                       #   editing make_*.go)
├── examples/           # runnable example apps (widgets, ai-lua, swapi, …)
├── .agents/skills/     # Agent Skills for repo workflows (see above)
├── .backlog/            # project state: tasks, docs, decisions (backlog CLI)
└── docs/               # ADRs, manpage sources, reference docs
```

## Conventions

### Wrap known-good libraries, don't reinvent

Every `hex/<pkg>` that wraps a well-known library is deliberate and
documented in an ADR. Wrappers stay thin; escape hatches to the
underlying type are expected (`web.Server.Echo()`, `db.DB()`). Do not
fork or vendor (sole exception: `fennel-1.6.1.lua`, with NOTICE.md).
The full wrapper table and dependency policy live in
`.agents/skills/add-hex-package/references/wrapped-libraries.md` —
update it when adding a wrapper.

### Auth and security

Hex auth/security follows ADR-0037 and the threat model at
`docs/wiki/content/operations/threat-model.md`: `hex/auth`, `hex/session`, and
`hex/crypt` cores stay transport/model/provider-free; guards/adapters live in
subpackages and set `Principal` plus log principal correlation; middleware order
is session → auth guard → CSRF → authz; invalid credentials are generic; CSRF
uses the session-bound token (optional `__Host-XSRF-TOKEN` is never trusted
alone); authz is typed Go policy with default deny and 404-before-403
resource loading (no HRN/registry); secrets, hashes, tokens, and keys never
appear in public errors or logs. Deferred features (optional RBAC/Casbin,
JWT/OAuth/API-key, password reset/2FA/registration UI, crypt Lua/CLI encrypt,
actor/queue propagation) stay behind the same seams.

### Model layer

Hex is model-first (ADR-0029). The public term is **Model** — never "resource"
(reserved for frontend `resources/` and MCP resources) — and the vocabulary is
fixed: Model, Action, Repository (port), Catalog, Dispatcher, Projection,
ModelSchema, Hook (model), Transactor, Policy seam.

- A Model is an ordinary Go struct with declarative tags in `domain/<name>/`;
  there is no per-model descriptor file. `model.Define[T]()` reflects it once
  into an immutable cached schema. Bad definitions fail Bootstrap.
- Tags are deliberate: `model` (`primary`, `readonly`/`immutable`, `transient`,
  relations, `-`), `httpx`, `lua`, `cli`, `db`, `validate`. Generic
  `json`/`yaml`/`toml` tags are never read or written by models. IDs are
  declared with `model:"primary"`; naming follows Laravel conventions through
  `hex/str`/inflection.
- Default actions are Laravel-style (`index`, `show`, `store`, `update`,
  `destroy`) plus custom Go actions; options whitelist/disable them or replace
  them by name with a custom action.
  `hex/model` is transport-free — it imports no web, Lua, CLI, MCP, events,
  queue, auth, or provider adapter. Surfaces (`model/http`, `model/lua`,
  `model/cli`, `model/mcp`) are package-only projections that call the shared
  `model.Dispatcher`; never reimplement action logic in a surface. The
  `model/authz` adapter wires `hex/auth` abilities into the policy seam
  (collection/named checks in the dispatcher, resource abilities deferred to
  `auth/http.Can` resource-loading guards/controllers; no HRN or registry).
- Hexagonal persistence: repository ports live in `domain/<name>/`; SQL adapters
  live in `infrastructure/<dialect>/`; raw SQL migrations are standalone files
  generated/hand-edited, never executed by reflecting models. `hex make model`
  scaffolds the model/port/migration/catalog wiring and optional adapter.
- The dispatcher pipeline is validate → policy → write transaction → before hook
  → handler → after hook → commit → after_commit/after_rollback. In-transaction
  hooks stay local (no I/O); side effects and events belong in `AfterCommit`.
- `hex/model/provider` binds `*model.Catalog` as `"models"`; plugin/domain
  providers contribute definitions through `Contribute` during Boot. Surface
  adapters are wired from app providers in Boot and resolve the catalog (and
  optionally a shared dispatcher).
- `hex/model/http` mounts Echo routes and programmatically generated OpenAPI 3.1
  at `/openapi.json` (no Huma, no DTO codegen); `hex/model/lua` builds existing
  `lua.Module` descriptors and Teal stubs; `hex/model/cli` builds Cobra command
  groups; `hex/model/mcp` registers model-action tools on `hex/mcp`. Manual
  Lua/Cobra descriptors/commands coexist.
- View/docs rendering stays separate: models/actions feed data to
  controllers/adapters; `hex/view` and `hex/site` render HTML/pages. Lua script
  modules/plugins, template scripts, and Pug mixins are not Models.
- `just arch` enforces the architecture coupling boundaries (doc-12).

### REPL/TUI boundaries (ADR-0034)

- `hex/repl` owns the embeddable Bubble Tea component (`repl.New`/`repl.Model`),
  runner, compact/full views, colon command/keymap/HUD/hook/browser registries,
  and the default markup layout. Internally it imports only `hex/tui` and
  `hex/tui/markup` (currently `hex/tui/markup`) plus terminal libraries — no
  Lua, model, web, CLI, MCP, or provider glue (`repl/architecture_test.go`).
- `hex/repl/lua` owns the Lua/Teal/Fennel evaluator adapter, the UI-only
  `require("repl")` module, the Go `Scope` seam, and `app/repl/*.{lua,tl,fnl}`
  loading via `LoadFS`. `hex/lua/repl` remains the evaluation/session adapter
  (`Console`, `Eval`, completion, history, scripted loop), not the UI owner.
- `hex/repl/provider` owns Register/Boot/Shutdown lifecycle, config/catalog
  resolution, and `Command(app)`. Generated apps register `provider.Repl()` last
  in `app/boot.go` and mount `replprovider.Command(app)` in
  `app/command/root.go`. No generator creates `app/repl` hook scripts.
- `hex/tui` stays generic (inline markup, layout DSL, spinner/progress,
  renderer); `hex/tui/console` is the Cobra structured-output/prompt API, not the
  Bubble Tea REPL. Do not add REPL-specific state or Lua/model imports to `tui`.

### No import aliases

Go's namespaces handle same-name imports without aliasing. Only use
aliases when the compiler forces you to disambiguate two `hex` packages
imported into the same file. Consumers of the scaffolder never see
aliases in generated code — templates enforce this.

### Test data as real files under `testdata/`, embedded via `//go:embed`

Never inline schema, `.feature`, `.cue`, `.po`, `.toml`, or template
fixtures as Go string literals. Put them in `testdata/`, embed the
directory, and read via `fs.FS`. This keeps fixtures diff-friendly,
syntax-highlighted, and independently editable.

### Test packages and boundaries

Tests are black-box: every test file uses the `package <pkg>_test`
convention and exercises only the exported API. Never add test-only
exported methods, unexported test seams, or mutable globals to
production code to make something testable — if the public surface
can't reach a behaviour, that's an API design gap to fix properly
(e.g. an option, a constructor), not to hack around. Sole exception:
`package main` entrypoints, which cannot be imported — their tests
stay in `package main`.

### Test naming

`TestX_behaviourItGuarantees` — the underscore-separated suffix
describes the *guarantee under test*, not the setup. Subtests use
`t.Run("thing it does", …)` with sentence-case names.

### Provider lifecycle: Register → Boot → Shutdown

- **Register**: bind singletons into the container. Cheap, no I/O, no
  goroutines. Providers that install Lua modules do it here.
- **Boot**: open resources, run migrations, start goroutines. Any
  expensive work goes here. Order matches registration order.
- **Shutdown**: reverse-order cleanup. Only providers that need it
  implement `Shutdown`.

Never call `container.Make` inside `Register()` — bind a lazy closure
instead. Full rules and the canonical provider shape:
`.agents/skills/add-hex-package/references/provider-lifecycle.md`.

### Scaffolder marker comments

Generators insert registrations above marker comments (`//
hex:providers`, `// hex:commands`, `// hex:routes`, `// hex:events`,
`// hex:models`, `// hex:seeders`, `// hex:web-provider`, `// hex:lua-modules`) in the scaffolded app's tree.
`Service.WireBefore` anchors on a bare code line for order-sensitive
wiring (the frontend's disk provider above `provider.Web()`).
`// hex:repl` is a reserved hand-wiring point in
`app/provider/repl_bindings.go` for Lua module bindings — no generator writes to
it yet. REPL UI hooks are separate embedded `app/repl/*.{lua,tl,fnl}` scripts
loaded by `hex/repl/provider` (`WithHooks`), also not generated. The marker must be the first non-whitespace token
on its own line — Go docstrings do not qualify. Never delete markers from
templates or scaffolded apps. Full contract:
`.agents/skills/add-generator/references/markers.md`.

### Generated Teal stubs

A Lua module's Teal type stub (`<pkg>/lua/<module>.d.tl`) is generated
from its descriptor: `hex gen lua` renders the explicit catalogue of
`gen.Entry` constructors in `gen/framework/catalog.go` — each entry pairs
a `func() *lua.Module` constructor with the stub's target path — writing
each module's `Params`/`Returns`/`Record`/`StubDoc` metadata (auxiliary
`Record` declarations render after the module's own record) with a
`DO NOT EDIT` header. Never hand-edit a generated stub — change the
descriptor and run `just lua`. `just lua-check` regenerates, then fails on
any `*.d.tl` entry in `git status`: a stale committed stub and an untracked
new stub (a newly catalogued module) both fail it, so a generated file
cannot be forgotten. It also runs `gen/framework/cmd/luacheck`, which fails
when a tracked `<pkg>/lua/*.d.tl` stub has no catalogue Target (an orphan
left behind after a catalogue entry or Target changed). hex(3) renders from
the same descriptors, so stale stubs fail both gates. Two `gen/framework`
tests guard the catalogue itself: `TestCatalog_coversEveryDescriptorBackedBindingPackage`
fails when a top-level `<pkg>/lua` package declares `func New(...) *lua.Module` but
has no catalogue entry, and `TestCatalog_rawFunctionsDeclareStubMetadata`
fails when a catalogued module's `lua.Raw` function carries neither `Params`
nor `Returns` — check it with `lua.Function.IsRaw` — because the generated
stub cannot describe that function. `TestOrphanStubs_namesStubsWithNoCatalogueTarget`
and `TestOrphanStubs_isEmptyForTheExistingCatalogue` cover the orphan gate.
Adding a module to the catalogue is what opts it into generation. The renderers and the
`gen man`/`gen lua` commands live in `hex/gen`; consumer apps mount them
with their own catalogue (TASK-129).

## Building and testing

```
just frontend       # pnpm install --frozen-lockfile + build the docs/wiki frontend (NOT committed; CI does this)
just docs-site      # frontend + hex gen docs → dist/wiki, verified; CI: every push to main + PRs
just example-site   # examples/wiki frontend + hex gen docs → dist/wiki-example, verified (CI)
just arch           # architecture coupling fitness check
just build          # go build ./... (compile check; writes no binaries)
just examples       # build + vet + test every example module under examples/
just bin            # go build -o hex ./cmd/hex — the runnable CLI
just install        # go install ./cmd/hex (into your Go bin dir)
just test           # go test ./... (unit; no server requirements)
just race           # go test -race ./...
just test-integration  # integration-tagged suite (currently db/postgres)
just postgres-up    # start the pinned compose Postgres fixture (port 5433)
just postgres-down  # stop the fixture and delete its volume
just cover          # HTML coverage report
just fmt            # gofmt -s -w .
just vet            # go vet ./...
just lint           # fmt-check + lua-check (Teal stub drift) + man-check (manpage drift) + golangci-lint
just lua            # regenerate the generated Teal stubs (`hex gen lua`)
just vuln           # govulncheck ./... against vuln.go.dev (needs the network; CI: every push + PR)
just check          # lint + vet + race + examples — the pre-commit gate
just tidy           # go mod tidy
just clean          # remove coverage + testcache
```

`fmt-check`, `lua-check` and `man-check` are `[private]` recipes — helpers
folded into `lint`, not meant to be run standalone in normal workflow (though
`just fmt-check` / `just lua-check` / `just man-check` still work directly).

The frontend recipes (`frontend`, `frontend-example`, `frontend-watch`,
`docs-site`, `example-site`) need Node 22. pnpm is the standard package
manager: every frontend (`docs/wiki`, `examples/wiki`, and
`examples/swapi`, which has its own `install-fe`/`build-fe` recipes)
pins it via `packageManager`, so Node's bundled corepack provisions the
exact version (`corepack enable` once, or use `corepack pnpm`). Their
`pnpm-lock.yaml` files are committed, and the root build recipes
(`frontend`, `frontend-example`) install with `--frozen-lockfile`;
`frontend-watch` installs mutably so it can update the lockfile.

Dependabot (`.github/dependabot.yml`) keeps the module graph, the
Actions and all three frontend lockfiles current: weekly gomod entries
(root, `examples/swapi`, `examples/bare-hex-app`), a weekly
github-actions entry, and weekly npm entries for `docs/wiki`,
`examples/wiki` and `examples/swapi`. GitHub has no separate pnpm
ecosystem — the npm entries read each project's committed
`pnpm-lock.yaml` by directory detection. Frontend minor/patch bumps are
grouped into one PR per project (majors stay separate), like the gomod
`go-dependencies` group. Dependabot only schedules on the default
branch, so a config change produces PRs only after it lands on `main`.

`db/postgres` is covered by an integration suite, not the unit run. The
tests live in `//go:build integration` files, so `just test`, `just race`,
`just check` and the CI unit matrix neither compile nor run them; the `qa`
job additionally runs `go vet -tags=integration ./...` so the tagged tree
stays compilable. Start the pinned fixture with `just postgres-up` and run
`just test-integration` (the recipe defaults `HEX_TEST_POSTGRES_DSN` to the
fixture unless you export your own; the role needs `CREATE DATABASE`).
Every test creates a uniquely named database and drops it in `t.Cleanup`,
so the suite is `t.Parallel`-safe. `github.com/lib/pq` is a direct
dependency only because the integration test opens connections and quotes
identifiers with it — it was already in the module graph as the driver
golang-migrate's Postgres package uses.

`just check` is the full pre-commit gate. `just vuln` is deliberately not
part of it: govulncheck needs the network for the vulnerability database,
which would break `check`'s hermetic guarantee. It runs as its own `vuln`
job in CI instead, over the root module only.

Every PR must pass `just check` before merging. CI runs that gate plus
the tagged vet, across nine jobs: `qa` (gofmt + vet + golangci-lint, and
`go vet -tags=integration` for the tagged tree) and `docs` (generated
Teal stubs must match their module descriptors, and manpage markdown must
match the command tree — see `just lua-check` and `just man-check`) run in
parallel with `build`;
`browser` runs the chromedp/browser-tier tests with one bounded retry for
known browser flakes;
`docs-site` builds both wiki frontends and both sites with `just
docs-site` and `just example-site`, failing if any promised artifact
is missing (it publishes nothing — the release workflow attaches the
site archive);
`examples` runs `just examples` over every nested example module
(`examples/*/go.mod` — invisible to the root `go build ./...`);
`integration` is ubuntu-only, runs a Postgres service pinned to the same
image as `compose.yaml`, and executes the same `just test-integration`
recipe contributors run; `vuln` runs the same `just vuln` recipe
(govulncheck, pinned in the justfile and run outside go.mod); `test`
(race-enabled) only runs if `qa` and `build` both pass.

A separate `codeql` workflow (`.github/workflows/codeql.yml`) runs
CodeQL's default Go query pack — dataflow/taint analysis, not linting —
on push to `main`, on PRs, and weekly, uploading to Security → Code
scanning. It is informational: no other job depends on it.

## Known flaky tests

None known at the moment. The CI `browser` job retries a failing browser
command once per explicit flake policy (chromedp/Chromium startup flakes);
that retry is infrastructure tolerance, not a catalogued flaky test. If you
introduce or discover a flake, document it here along with the reproducer
command so future contributors don't spin their wheels on it.

## Dependency policy

New direct dependencies require justification (PR description or ADR);
wrapping a well-known library is preferred; prefer pure Go; vendor
(unmaintained upstreams) only with a NOTICE.md. Details:
`.agents/skills/add-hex-package/references/wrapped-libraries.md`.

## Docs discipline

Every meaningful package has a top-of-file package comment that answers
"what is this and when do you use it?". Every exported symbol has a
docstring that reads as full sentences with punctuation. Every ADR:

- Numbered sequentially, filename `NNNN-kebab-case-title.md`
- Sections: **Decision**, **Context**, **Consequences** (applies to ADRs from
  0018 onward; ADRs 0001–0017 are grandfathered in their original prose form)
- Written in past tense — an ADR records a decision that's been made,
  not a proposal

## Commit and PR conventions

See `CONTRIBUTING.md` — one-line summary: imperative mood, present
tense, no conventional-commits prefix required, reference issues with
`Closes #N` on their own line at the end of the body.
