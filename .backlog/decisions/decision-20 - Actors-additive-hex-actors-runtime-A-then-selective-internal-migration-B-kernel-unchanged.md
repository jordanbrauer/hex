---
id: decision-20
title: >-
  Actors: additive hex/actors runtime (A) then selective internal migration (B),
  kernel unchanged
date: '2026-12-07T03:16:00Z'
status: proposed
---

## Context

Owner interest (2026-12-06): evaluate an actor system on
`github.com/anthdm/hollywood`, potentially as the framework's underlying
concurrency model, with actor stats/interaction surfaced in the REPL and a
production incident/debugging story, while Echo stays the web layer and the
Cobra CLI stays the top-level shell.

Audited Hollywood v1.0.5:

- `actor.Engine` with `Spawn`, `Send`, `Request(pid, msg, timeout)`, `Stop`,
  `Poison`, `SendRepeat`, `BroadcastEvent`.
- Supervision: `WithMaxRestarts`, `WithRestartDelay`, `WithInboxSize`,
  `WithMiddleware`; lifecycle messages and events for
  started/stopped/restarted/max-restarts-exceeded/duplicate-ID/dead-letter/
  remote-unreachable.
- `actor.Context` with `Respond`, `Request`, `SpawnChild`, `Parent`/`Children`,
  `GetPID`, `Forward`.
- Remote actors over dRPC + protobuf; cluster with self-managed membership
  (no NATS dependency).
- No first-class mailbox-depth/latency/stats API — introspection beyond
  lifecycle events must be our instrumentation (middleware + wrappers).

hex today: kernel owns a container, provider registry and events bus; Echo
starts in the web provider's Boot; queue consumers, cron, pools and the site
watcher are goroutine-based; the REPL runs inside a booted app and already
resolves provider preloaded Lua modules.

## Decision (direction; details open)

**A → B, kernel unchanged.** Adopt Hollywood as an additive runtime first,
prove it on stateful subsystems, then selectively migrate internals.

### A. Additive `hex/actors` (first)

- New provider: `Boot` creates the engine, binds it (`"actors"`), spawns
  declared actors, subscribes to the lifecycle event stream and bridges it to
  `hex/events`, `hex/log` and telemetry; `Shutdown` poisons actors, drains,
  stops the engine. Register declares; Boot starts (no I/O in Register).
- Spawn helpers resolve dependencies from the container **once at spawn**
  and inject them through the actor constructor
  (`eng.Spawn(func() actor.Receiver { return NewOrders(repo, cache) }, "orders", ...)`).
  **No one-container-per-actor**: the container is a static DI graph, actors
  are dynamic state + mailbox + supervision; per-actor containers would
  duplicate singletons and fight the resolution-chain model. If decision-15
  lands resource scopes, an actor may own a scope, not a whole container.
- Echo integration is three patterns, not one: request/response handlers
  (`Request` with timeout, errors mapped to HTTP) for stateful domains;
  actor-owned WebSocket/SSE hubs with Echo upgrading/forwarding; and a
  debug/admin provider mounting `GET /debug/actors` (+ per-actor inspect and
  pause/resume/stop), auth-guarded and **off by default** — never
  actor-per-request.
- REPL: an `actors` Lua module (`list`, `inspect`, `tell`, `request`,
  `pause`, `resume`, `stop`, `events`, `stats`) available because the REPL
  runs in-process. Cobra remains the shell: a later `hex actors` client can
  talk to the admin API for production instances.
- Production story: pause/resume for triage, dead-letter inspection/replay
  (bridge to `hex/queue`), max-restart alerts, OTel span per message via
  middleware, trace IDs in actor logs, `/debug/actors` for dashboards.

### B. Selective internal migration (later)

Migrate subsystems where supervision and mailbox state actually pay: queue
consumers, cron scheduler, WebSocket/SSE hubs, site watcher (TASK-56),
session/rate-limit state. Keep `hex/queue` for durability (actors are
in-memory execution, not the durable log). The kernel, Echo and Cobra stay
unchanged; actors do **not** become the App's core abstraction.

## Open questions

- **Lifecycle ordering:** actors must be poisoned after web stops accepting
  traffic but before their dependencies (db/cache providers) shut down. That
  ordering is not expressible today; decide how (dedicated late-boot /
  early-shutdown phase, or a documented provider ordering convention).
- **Restart vs dependency failure:** max-restarts + backoff + alerting, and
  actors must surface dependency errors rather than restart-loop.
- **Which subsystem proves A first:** a WebSocket/SSE hub (new surface) vs
  the queue consumer (existing concurrency) vs the site watcher.
- **Admin surface:** HTTP `/debug/actors` per instance first, cluster/dRPC
  remote control later; auth model (token, dev-only default) and audit.
- **Observability gaps:** mailbox depth/throughput/latency require our own
  middleware/wrappers; define the minimal metric set before promising stats.
- **Remote/cluster:** protobuf message contracts, versioning, TLS, and
  whether multi-node actor placement is ever a requirement.
- **Testing:** engine per test, deterministic single-actor ordering, and
  `hextest`/fixture conventions for actor tests.
- **Lua/REPL ergonomics:** how actor request/response maps to Lua tuples
  (ties into decision-18's `(value, err)` convention).
- **Dependency policy:** Hollywood is small and single-maintainer; wrapping
  it behind `hex/actors` preserves a future swap (same pattern as other
  wrapped libraries). ADR when accepted.

## Groom note (2026-12-21)

Parked/deferred by owner call during backlog grooming: no actor runtime work
is scheduled and no task cites this decision. ADR-0036/doc-15/doc-16 and the
error-model wiki pages should read it as parked, not in-flight.

## Consequences

- No actor code or dependencies land until this is accepted and an ADR is
  written; the kernel is explicitly not being rewritten.
- When accepted, work is split into: `hex/actors` provider + spawn helpers,
  admin provider/endpoints, REPL module, observability bridge, a proving
  subsystem, then selective migrations.
- `hex/queue`, `hex/pool`, `hex/cron` remain valid; actors complement rather
  than replace them.
