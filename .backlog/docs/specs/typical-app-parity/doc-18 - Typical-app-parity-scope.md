---
id: doc-18
title: Typical-app parity scope
type: specification
created_date: '2026-12-22T02:13:00Z'
updated_date: '2026-12-22T21:40:00Z'
---
# Typical-app parity scope

## Purpose

Define what "feature complete" means for building a typical application with hex (CRUD/API/SaaS/CLI, Laravel/Rails flavour, using AdonisJS as the smaller-scope comparison), and how that work is tracked in Backlog.md without turning into an open-ended ecosystem checklist.

This document is the scope authority for the parity milestone. It does not add capabilities to hex; it defines what counts as finished, what is deliberately excluded, and how completion is proven.

## Definition of parity

Parity means **existing framework surfaces are complete, documented, and exercised end to end** for a typical hex app.

It does **not** mean matching every Laravel or AdonisJS package, nor supporting every storage/transport backend. New subsystems and exhaustive driver coverage are tracked elsewhere and are not parity acceptance criteria.

Hex-style constraints, taken from `AGENTS.md`, `CONTEXT.md`, and [doc-13](.backlog/docs/doc-13%20-%20Model%20and%20operation%20architecture.md):

- Model-first: models are ordinary Go structs with declarative tags; no Active Record magic, facades, or hidden global state.
- Repository ports stay in `domain/<name>/`; SQL adapters live in `infrastructure/<dialect>/`; migrations remain raw SQL.
- Thin wrappers around known-good libraries; escape hatches stay exposed.
- Package per concern; optional behavior lands behind service providers and explicit config.
- Transport-neutral core; HTTP/Lua/CLI/MCP are projections over shared model actions.
- Generated files are first-class source, editable or removable; no runtime model reflection for migrations.
- Tests are black-box (`package <pkg>_test`); fixtures live under `testdata/` embedded via `//go:embed`.

## Capability matrix

Status values: **Done** (existing surface complete enough to exercise in the fixture app), **Unfinished** (existing surface with tracked gaps), **Excluded** (deliberately outside parity).

| Area | Status | Notes / tracking |
|---|---|---|
| Kernel, container, providers, lifecycle | Done | Root app + provider lifecycle; evidence `hextest/hextest_test.go`, `examples/parity/fixtures_test.go`, `examples/parity/app_test.go` |
| Config, CUE schema, env, logging | Done | Named sources and `hex:`/`app:` source-prefix routing (TASK-21); evidence `config/source_prefix_test.go`, `config/config_test.go`, `examples/parity/app_test.go::TestApp_configLayeringUsesSourcePrefixesUserDirAndEnvBindings` |
| CLI, `hex init`, `hex make`, REPL/TUI | Done | Generator coverage below; scaffold fixes TASK-260–264 landed (`cmd/hex/app/command/init/cmd_test.go`, `cmd/hex/app/command/make/*_test.go`); generator UX follow-ups TASK-251/TASK-252 remain tracked |
| HTTP stack (Echo, middleware, static, compression, CORS, CSRF, sessions, errors, health/ready, security headers) | Done | Generic Echo rate-limit middleware in `hex/web/ratelimit` (`web/ratelimit/ratelimit_test.go`); evidence `examples/parity/http_test.go` (views, static, config greeting, cached stats, 429 burst, auth/CSRF CRUD) |
| Validation | Done | `hex/validate` + model action validation; evidence `model/validation_test.go`, `examples/parity/lua_test.go::TestLua_validationErrors`, `examples/parity/app_test.go` |
| Auth, sessions, guards, RBAC, policies, CSRF, crypt, hashing | Done | Evidence `examples/parity/http_test.go::TestHTTP_authCSRFAndModelCRUD`, `examples/parity/browser_test.go::TestBrowser_parityHomePingAndLogin`, `examples/parity/app_test.go::TestApp_modelActionsPolicyValidationHooksQueriesAndRelations`. Richer adapters/account lifecycle/admin UI excluded (TASK-242, TASK-243, TASK-245) |
| Model runtime, actions, schema, hooks, transactions, HTTP/OpenAPI/Lua/CLI/MCP projections | Done | Runtime querying/loading complete (see Persistence row); projections bind primitive query params; evidence `model/query_test.go`, `model/conformance_test.go`, `examples/parity/{http,lua,cli,mcp}_test.go` |
| Persistence querying: filter/sort/pagination, relation/eager loading, seeders/factories, adapter query ergonomics | Done | decision-35/36 landed in TASK-265.1–TASK-265.7: repository-only chainable `model.Query[T]` + `Page[T]`, `hex/model/sql` (`modelsql`), `With` relation loading, primitive action inputs, `Define[T]` read handlers; evidence `model/query_test.go`, `model/sql/modelsql_test.go`, `model/sql/relations_test.go`, `examples/parity/infrastructure/sqlite/repository.go`, `examples/parity/database/{factories,seeders}`, `cmd/hex/app/command/make/{factory,seeder}_test.go`. `TASK-197` remains a non-SQL experiment |
| Migrations and SQL database drivers | Done | Raw SQL migrations; SQLite/Postgres connections; evidence `db/sqlite/*_test.go`, `examples/parity/database`, `examples/parity/app_test.go::TestApp_seedCommandPopulatesUsersProjectsAndTasks`, `db/postgres` integration suite |
| Cache, disk, queue, session, policy drivers | Done | Memory/SQLite/file/local drivers and shared contract suites (`cache/memory/memory_test.go`, `disk/local/local_test.go`, `queue/{memory,sqlite}/*_test.go`, `session/{file,sql}/*_test.go`, `policy/sql/sql_test.go`); parity exercises cache, local-disk uploads, queued job, and sessions in `examples/parity/http_test.go`. Exhaustive external drivers excluded (TASK-20) |
| Events, cron, queue jobs, pool | Done | Queue pipeline and bounded concurrency tracked by TASK-27; evidence `examples/parity/http_test.go::TestHTTP_uploadsUseLocalDiskAndReportJobWritesCache`, `examples/parity/http_test.go::TestHTTP_cronHeartbeatWritesCacheAndEmitsEvent`, `hextest/events_test.go`, `queue/*/*_test.go` |
| Outbound HTTP, retry, rate limiting, i18n, feature flags, clock/id/str/errors | Done | Evidence `ratelimit/ratelimit_test.go`, `web/ratelimit/ratelimit_test.go`, `examples/parity/http_test.go::TestHTTP_rateLimitReturns429AfterBurst`, package tests under `retry/`, `i18n/`, `featureflag/`, `clock/`, `id/`, `str/`, `errors/` |
| Telemetry | Done | Correlation-only logger bridge per ADR-0024; evidence `telemetry/*_test.go`, `log/*_test.go` |
| Views/templates | Done | Evidence `examples/parity/http_test.go::TestHTTP_viewsStaticConfigGreetingStatsAndRateLimit`, `examples/parity/browser_test.go`; layout helpers/extensible goldmark tracked TASK-41 |
| Lua runtime, bindings, REPL, content, site, search, MCP, AI, assets | Done | Evidence `examples/parity/lua_test.go`, `examples/parity/mcp_test.go`, `examples/parity/cli_test.go`; known gaps remain in their own tasks (e.g. TASK-33, TASK-117, TASK-253) |
| Testing: `hextest`, `webtest`, BDD, browser tier | Done | Evidence `hextest/hextest_test.go`, `hextest/{events,queue,cache,disk}_test.go`, `examples/parity/{app,http,cli,lua,mcp,browser}_test.go`, `webtest/webtest_test.go` |
| Test fakes/assertions for queue/events/cache/disk | Done | TASK-267.2 landed; evidence `hextest/events_test.go`, `hextest/queue_test.go`, `hextest/cache_test.go`, `hextest/disk_test.go`, `examples/parity/app_test.go` (`NewEventRecorder`), `examples/parity/http_test.go` |
| Generator coverage for existing seams | Done | TASK-268.1 and TASK-268.2 landed: middleware, event, listener, job, policy, request, test, factory, seeder, init seed command; evidence `cmd/hex/app/command/make/generators_test.go`, `cmd/hex/app/command/make/factory_test.go`, `cmd/hex/app/command/make/seeder_test.go`, `cmd/hex/app/command/init/cmd_test.go`. Custom CLI generators are tracked by m-26 TASK-273–277 (out of parity; TASK-13 superseded) |
| Driver conformance suite | Done | Shared contract suites in `cache/cachetest`, `disk/disktest`, `queue/queuetest`, `session/sessiontest`, `policy/policytest`, exercised by the embedded drivers (TASK-269.1): `TestMemoryCache_satisfiesSharedContract`, `TestLocalDisk_satisfiesSharedContract`, `TestMemoryQueue_satisfiesSharedContract`, `TestSQLiteQueue_satisfiesSharedContract`, `TestFileStore_satisfiesSharedContract`, `TestSQLStore_satisfiesSharedContract` |
| Docs completeness | Done | Parity docs reconciled: `examples/parity/README.md`, `reference/model/sql.md`, `reference/hextest.md`, `reference/web/ratelimit.md`, projection references, contract-suite sections, and doc-18; `just lint` verifies generated manpages and Teal stubs. TASK-250 tracks separate non-parity package reference pages (str, clock, id, hash, gen, concepts index) |
| Manual-controller OpenAPI coverage | Excluded | Settled default: model routes generate OpenAPI 3.1 (`examples/parity/http_test.go::TestHTTP_openAPI31IsGeneratedFromModelMetadata`); manually registered Echo routes do not, and no parity acceptance case requires it |

## In scope for the parity milestone

Ordered by dependency, not by package count:

1. **Persistence completion** — design decision first (model-owned query API vs SQL-adapter helper vs thin goqu wrapper), then query/filter/sort/pagination, relation/eager loading, seeders/factories, adapter ergonomics, and projection metadata needed by HTTP/CLI/MCP/Lua.
2. **Web/config completion** — split TASK-19 so generic rate-limit middleware is standalone; config source-prefix routing (TASK-21); fix existing scaffold issues TASK-260–264 where they affect a generated typical app.
3. **Testing completion** — DB migrate/seed test harness in or alongside `hextest`; queue/event/cache/disk test fakes or assertions where behavior cannot be asserted through existing helpers.
4. **Generator completion** — `make` coverage for existing seams only: middleware, event/listener, job, policy, test, seeder/factory, request validation.
5. **Contract checks** — shared driver conformance suites for existing cache/disk/queue/session/policy interfaces, so future external drivers are cheap to add without making driver count a parity gate.
6. **Canonical fixture app** — one app under `examples/` or an acceptance suite that exercises the whole typical path: migrations + seeder/factory, CRUD model with filters/sort/pagination/relations, validation + policy, session auth, CSRF, cache, local disk, queued job, cron, events, config layering, CLI/REPL, model HTTP + OpenAPI/Lua/CLI/MCP projections, browser smoke.
7. **Docs** — update reference/guides/manpages alongside each slice; no parity slice closes with stale generated manpages or stubs.

Each slice closes only when the fixture app exercises it and its tests pass under the repo gate (`just check`).

## Explicitly excluded from parity

Tracked in `m-1`/`m-24` (`doc-2`) but not in the parity milestone:

- Wholly new subsystems: `hex/mail` (TASK-15), `hex/notify` (TASK-16), `hex/webhook` (TASK-17), realtime/WebSockets/SSE (parts of TASK-26), admin UI (TASK-245).
- Extended auth adapters and account lifecycle flows: API keys, JWT/JWKS, OAuth/OIDC (TASK-242); registration/reset/verification/2FA/session hardening (TASK-243); browser auth acceptance (TASK-244). Password-reset email also depends on excluded `hex/mail`; revisit when mail lands.
- Exhaustive external drivers: Redis/Valkey/memcached cache, S3/GCS/MinIO disk, SQS/RabbitMQ/Kafka queue, Redis session (TASK-20). Embedded/in-process drivers are enough to prove a contract. A single external driver may be added on demand as its own task; it is not a parity gate.
- Opinionated/out-of-scope features: PDF, payments, CMS/admin scaffolding, gRPC, Vault/secrets managers, desktop/actors (TASK-26, decision-20).
- Frontend dev-server/Vite/Inertia integration unless separately promoted by a decision.

Excluded items stay in Backlog where they already live; excluding them here means they are not part of the parity finish line, not that they are cancelled.

## Tracking model

- **Milestone**: `m-25 Typical-app parity` holds only the in-scope work. Relevant existing tasks were moved into it on 2026-12-22; excluded/new-subsystem tasks remain in `m-1`/`m-24`.
- **Epics**: one parent task per in-scope theme (persistence, web/config, testing, generators, contracts, fixture app, docs), with outcome-focused acceptance criteria and child tasks linked with `--parent` and `--depends-on`.
- **Existing tasks moved**: TASK-21, TASK-250, TASK-251–TASK-253, TASK-255, TASK-258, TASK-260–TASK-264. TASK-19 was narrowed to JWT wiring only and stays in `m-1`; generic rate-limit middleware is TASK-266.1. Do not duplicate tasks.
- **Tasks created**: persistence TASK-265.1–TASK-265.7; testing TASK-267.1–TASK-267.2; generators TASK-268.1–TASK-268.2; contracts TASK-269.1; fixture app TASK-270.1; docs TASK-271.1. Split any task that mixes an in-scope change with an excluded subsystem.
- **Priority/order**: dependency-driven. Persistence decision gates persistence implementation and fixture app data work; everything else can proceed in parallel once groomed.
- **Progress**: milestone counts plus updating this matrix at each milestone review. Status is evidence-based: Done requires the fixture app or a black-box test exercising the surface, not merely a merged package. **Parity review (2026-12-22):** every in-scope row is Done; excluded rows remain Excluded. Remaining m-25 tasks TASK-250, TASK-251, TASK-252, TASK-253, TASK-255, TASK-258 are follow-ups outside these parity capability rows.

## Completion criteria

Typical-app parity is complete when:

- Every **Unfinished** row above is Done or explicitly moved to Excluded with an owner decision.
- The canonical fixture app builds, migrates, seeds, starts, and passes unit + HTTP + browser acceptance tests with no external services.
- `just check` passes, generated docs/stubs/manpages match their sources, and no parity slice relies on a `TODO` or deferred comment in runtime code.
- The matrix in this doc reflects the final state and excluded items remain linked in Backlog.

## Settled scope defaults

- Persistence read contract: decision-35 (repository-only chainable `model.Query[T]` + `Page[T]`, `modelsql`, `With` relation loading, primitive action inputs, action-only surfaces).
- Seeders/factories: decision-36 (Laravel-style app-owned generated code under `database/factories` and `database/seeders`, generated `seed` command, gofakeit/v7 defaults; no framework runtime package).
- OpenAPI coverage: model-route OpenAPI stays in parity; manual-controller OpenAPI is out of scope and deferred.
- Timing: this is the pre-1.0 completeness track; completion criteria below are the gate.
- Fixture app location: `examples/parity` nested module, matching the examples layout and browser-smoke harness.
- TASK-41 (layout helpers/extensible goldmark): out of parity; moved to m-24 icebox.
- Relation writes (`Attach`/`Sync`/`CreateRelated`): out of parity; follow-up decision after read parity lands.

## Related

- [decision-35](.backlog/decisions/decision-35%20-%20Persistence-reads-use-a-chainable-model-query-builder-over-repository-ports.md) — persistence read contract.
- [doc-2 Follow-ups and Ideas](.backlog/docs/doc-2%20-%20Follow-ups-and-Ideas.md) — deferred subsystems and out-of-scope list.
- [doc-13 Model and operation architecture](.backlog/docs/doc-13%20-%20Model%20and%20operation%20architecture.md) — model/persistence contracts and explicitly deferred query/relation work.
- [doc-12 Architecture coupling checks and capability inventory](.backlog/docs/doc-12%20-%20Architecture%20coupling%20checks%20and%20capability%20inventory.md) — package boundaries and capability inventory.
- ADR-0029–ADR-0033 (model layer and projections), ADR-0034 (REPL/TUI), ADR-0037 (auth/session/CSRF/authorization), ADR-0024 (telemetry log correlation).
