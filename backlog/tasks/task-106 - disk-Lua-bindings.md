---
id: TASK-106
title: 'disk: Lua bindings'
status: Done
assignee: []
created_date: '2026-12-07T01:14:00Z'
updated_date: '2026-12-07T18:23:00Z'
labels:
  - lua
  - feature
milestone: m-8
dependencies:
  - TASK-103
ordinal: 106000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Milestone "Lua API parity": add Lua bindings for hex/disk in the decision-18 module-descriptor shape (File storage (local + future drivers) — put/get/delete/exists/url/list.). Follow the (value, err) tuple convention and ship a generated Teal stub; register from the package's provider in Register (soft no-op when no shared lua env). Do not add a new binding implementation style — extend the descriptor/builder if something is missing.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex/disk/lua exposes New(bindings) *lua.Module with documented functions and a generated stub.
- [x] #2 Provider installs the module in Register and no-ops cleanly without a shared lua environment.
- [x] #3 Black-box Lua tests cover each function and the error path; Teal type-check test passes.
- [x] #4 wrapped-libraries/AGENTS/docs updated only if the surface changes them.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add hex/disk/lua: Bindings (Disk, Context), New descriptor with get/put/delete/exists/list/url/size, module.md + docs/*.md, generated disk.d.tl.
2. Catalog the disk module in cmd/hex/app/command/genlua and generate the stub.
3. Install the module from disk/provider Register against the default disk, soft no-op without a shared lua env.
4. Add black-box Lua tests (each function, error path, byte-oriented round-trip), Teal type-check tests, genlua stub-drift test, and provider install/no-op tests.
5. Update docs that list framework Lua modules if needed, regenerate manpages, run gofmt/build/vet/race/examples/lua-check/man-check/lint.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built hex/disk/lua in the decision-18 Cobra shape: New(Bindings{Disk, Context}) *lua.Module with private handlers, embedded module.md + docs/<fn>.md, and a disk.d.tl stub generated from the genlua catalog (no hand-written stub). Functions: get, put, delete, exists, list, url, size. get/put are byte-oriented (Lua strings, not []byte arrays); list takes an optional prefix (""/"." = root) and returns a Lua array table; url surfaces disk.ErrNotSupported as the (nil, message) tuple. Bindings.Context defaults to context.Background().

Extended the scope by one natural function (size) beyond the ticket list; it is a one-liner over disk.Size and is covered by tests.

disk/provider now installs the module in Register for the default disk only, resolving the shared "lua" environment softly (silent no-op when absent, matching cache/db/queue). Multi-disk Lua selection stays out of scope and is documented.

Noted the intentional name overlap with the CLI plugin runtime's own require("disk") primitive (lua/plugin/runtime.go): plugin commands run in a fresh per-invocation environment, so there is no runtime collision; module.md and hex(7) cross-reference the two.

Tests: black-box package lua_test covers every function, argument errors, driver errors, not-found, traversal/absolute path rejection, binary/NUL round-trip, empty/missing list, context propagation; Teal stub validity + sample type-check + mistyped-sample rejection; genlua stub-freshness test; provider install-with-shared-env (proves default disk) and clean no-op without one.

Evidence: gofmt clean, go build, go vet, go test -race ./... (91 packages, 0 failures), just examples, just lua-check, go run ./cmd/hex gen-man no drift, GOTOOLCHAIN=go1.26.11 golangci-lint 0 issues (just lint passes with the change staged).

Docs: regenerated docs/man/hex.3.md (disk module section); updated the stale gen-lua descriptor path in AGENTS.md/justfile; added the plugin-vs-app disk distinction to hex(7). No new dependencies; wrapped-libraries table unchanged.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added hex/disk/lua (module descriptor, 7 handlers, module.md, per-function docs, generated disk.d.tl), cataloged it in genlua, installed it from disk/provider Register against the default disk with a soft no-op, added black-box Lua + Teal + provider tests, and refreshed generated/manual docs.

Why: decision-18 Lua API parity for file storage, in the established module-descriptor style with a generated Teal stub.

Verification: gofmt clean; go build; go vet; go test -race ./... (91 packages, 0 failures); just examples; just lua-check; gen-man no drift; golangci-lint v2.15.0 0 issues.

Risks: the module name "disk" also exists inside the CLI plugin runtime (different environment; documented). Multi-disk selection from Lua is intentionally not bound. size is a small additive function beyond the ticket list.
<!-- SECTION:FINAL_SUMMARY:END -->
