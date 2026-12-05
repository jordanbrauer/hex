---
id: TASK-56
title: 'hex wiki serve: live rebuild on content change'
status: Done
assignee: []
created_date: '2026-12-05T16:42:00Z'
updated_date: '2026-12-05T20:20:00Z'
labels:
  - feature
  - wiki
milestone: m-3
dependencies: []
ordinal: 56000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Authoring UX gap: serve builds the site once at boot; any content edit requires a restart. Add a watcher (poll mtimes every ~500ms is fine for v1 — no fsnotify dependency needed) that rebuilds wiki.Site + render.Renderer on change and atomically swaps them behind an accessor, with routes reading through the accessor. Keep it opt-in-able so production usage is unchanged (default on with --dev). Document the debounce behavior in long.md.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex wiki serve accepts --watch, defaulting on when --dev is set and off otherwise, so production serving is unchanged
- [x] #2 When watching, the served site rebuilds after content edits are debounced (~500ms poll, quiet-period debounce) without a restart
- [x] #3 wiki/provider can rebuild and atomically swap the *wiki.Site and *render.Renderer behind an accessor; routes and MCP tools read the current snapshot, and in-flight requests finish on the snapshot they started with
- [x] #4 A failed rebuild logs the error and keeps serving the previous snapshot instead of crashing or serving a partial site
- [x] #5 Rebuilds log the changed-file count and entry count through hex/log, and long.md documents the poll/debounce/limit behaviour
- [x] #6 Black-box tests cover: provider reload swaps rendered output; serve picks up an edited file; a broken edit keeps the previous page
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Refactor wiki/provider to build a site+renderer snapshot, guard it with an RWMutex, expose Reload(ctx) and read all routes/MCP tools through the current snapshot (closing the retired site only after in-flight readers finish).
2. Add a ~500ms mtime poller with quiet-period debounce and a max-wait ceiling in cmd/hex/app/command/wiki/serve; call provider.Reload, log changed files/entries on success and the error (keep serving) on failure, and stop it on shutdown.
3. Add the --watch flag (default: on with --dev, off otherwise) plus Options.Watch, and document the debounce/limit behaviour in serve/long.md.
4. Add black-box tests: provider reload swaps output, provider reload failure keeps the old snapshot, serve watch picks up an edit, and serve watch keeps the old page after a broken edit.
5. Verify gofmt/vet/test -race, exercise the binary end to end, regenerate manpages with gen-man.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented a swappable site snapshot in wiki/provider plus a content watcher in cmd/hex/app/command/wiki/serve.

Design:
- provider.Provider now holds a mutex-guarded *snapshot {*wiki.Site, *render.Renderer}. Reload(ctx) builds the new pair, swaps it under a write lock, then closes the retired site's search index; every route and MCP tool acquires the snapshot per request and holds the read lock for the response, so in-flight requests finish on the snapshot they started with and the old index is never closed underneath them. Site() follows reloads; docs warn not to cache the container binding across reloads.
- serve's --watch flag defaults to dev (explicit --watch=false wins). The watcher (watch.go) polls the markdown tree every 500ms comparing mtime+size, waits for a 300ms quiet period, and caps deferral at 2s so a continuous edit burst still rebuilds. It logs 'wiki: rebuilt files=<n> entries=<n>' via hex/log, logs 'wiki: rebuild failed; serving the previous site' and keeps the old snapshot on error, and exits on shutdown before the kernel drains.
- serve registers search -> wiki -> web so wiki's Boot mounts routes before web's Boot starts accepting requests; this closes a pre-existing serve-only race where a client could hit the echo router while routes were still being inserted (new -race tests exposed it). Section landing pages now resolve through the snapshot, so their content follows reloads.
- long.md/manpage document poll/debounce/max-wait, the failure behaviour, and the restart-only scope (sections/theme).

Evidence:
- Provider tests (package provider_test): Reload swaps entry/index/search-index output and Site(); failed reload keeps the previous site and page; concurrent GET /entries, /search, /search-index.json during 5 reloads under -race; section landing follows reload.
- Serve tests (package serve_test): watch rebuild after an edit; broken edit logs the failure, keeps the old page at 200, and recovers on the next good save; --dev turns watching on; --dev --watch=false does not rebuild.
- Manual (./hex --verbose wiki serve <tmp> --dev): before 'Original body.', edit appeared after ~1.2s; broken frontmatter -> HTTP 200 with previous body + ERRO line; recovery rebuilt; log showed 'INFO wiki: rebuilt files=1 entries=2'.
- gates: gofmt clean, go build ./..., go vet ./..., go test -race ./... all pass; go run ./cmd/hex gen-man is idempotent (docs/man/hex.1.md committed). golangci-lint not installed locally — lint deferred to CI.
- Review: independent subagent round 1 = 6/6 ACs PASS, 0 blocking findings. Post-review changes were test hardening (log-capture failure assertion, --watch=false test, search paths in the concurrency test), doc clarifications, and the provider-ordering fix above; all gates re-run green (serve package -race run 4x).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: wiki/provider serves a swappable site+renderer snapshot with Reload (routes/MCP read the current snapshot); 'hex wiki serve --watch' (default on with --dev) polls content mtimes every 500ms, debounces 300ms with a 2s ceiling, atomically rebuilds, logs changed files/entries, and keeps the previous snapshot with an error log when a rebuild fails. serve now registers wiki before web so routes are mounted before the listener accepts requests. long.md and the generated manpage document the behaviour.
Why: content edits no longer need a server restart during authoring; production serving is unchanged unless --watch/--dev is used.
Verification: gofmt clean; go build ./...; go vet ./...; go test -race ./... green (incl. new provider and serve tests); gen-man idempotent; manual binary run showed live reload (~1.2s), broken-edit survival at HTTP 200, recovery, and rebuild logs. golangci-lint unavailable locally (CI).
Risks: sections and theme are still read at startup, so new top-level section dirs/template edits need a restart (documented); caching the 'wiki' container binding across Reload is unsafe (documented on Binding/Site); the broader framework still starts web's listener in Boot before later providers mount, which serve works around by ordering.
<!-- SECTION:FINAL_SUMMARY:END -->
