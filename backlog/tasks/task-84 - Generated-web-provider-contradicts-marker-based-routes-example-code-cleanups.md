---
id: TASK-84
title: Generated web provider contradicts marker-based routes; example/code cleanups
status: Done
assignee: []
created_date: '2026-12-06T19:21:00Z'
updated_date: '2026-12-07T00:46:00Z'
labels:
  - bug
  - scaffolder
milestone: m-3
dependencies: []
ordinal: 84000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Groom finding F29. (1) `templates/init/components/web/provider.go.tmpl` says routes go in a `Configure` method with a `TODO: register routes`, while the same scaffold emits `routes.go` registering above `// hex:routes` (and `make controller` writes there) — two contradictory route stories in every `hex init --web` project. (2) `examples/swapi/app/provider/web.go:15` has a vestigial `// TODO: register routes` (routes live in routes.go). (3) `examples/bare-hex-app` lacks a README while other examples have one. (4) Code sentinels: `db/lua/lua_test.go:237` dead `_ = strings.Contains`; `cmd/hex/app/command/init/cmd.go:877` `_ = aiprovider.Configs` import hack; `web/provider/serve.go` takes an unused app parameter.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Generated web scaffold has one consistent route story; init tests updated.
- [x] #2 swapi TODO removed; bare-hex-app README added.
- [x] #3 The three sentinels removed (or justified).
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Rewrite templates/init/components/web/provider.go.tmpl to a single route story: no Configure/TODO, doc comment points at app/provider/routes.go + // hex:routes; mirror in examples/swapi/app/provider/web.go; clarify web/provider Configure doc as a server-options hook.
2. Add a black-box init test in cmd/hex/app/command/init/cmd_test.go proving app/provider/web.go points at routes.go (no TODO/Configure route story) while routes.go keeps the // hex:routes marker.
3. Add examples/bare-hex-app/README.md in the swapi/wiki style (what it demos, how to run).
4. Remove sentinels: db/lua/lua_test.go strings sentinel + import, cmd/hex/app/command/init/cmd.go aiprovider.Configs import hack, web/provider/serve.go unused *hex.App param (update init root template + swapi root command).
5. Verify: gofmt -l ., go build ./..., go vet ./..., go test -race ./..., just bin + temp scaffold inspect, go run ./cmd/hex gen-man diff clean; then fresh reviewer subagent.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Started: git clean at e11e561.

Implemented: (1) templates/init/components/web/provider.go.tmpl no longer sets Configure or carries a 'TODO: register routes'; its doc comment points at app/provider/routes.go and the // hex:routes marker. Mirrored in examples/swapi/app/provider/web.go and clarified web/provider's Configure field doc (server options only, runs at the end of Register). Added TestInit_webProviderPointsRoutesAtRoutesFile (black-box init scaffold): asserts web.go has no Configure/TODO route story and points at routes.go, and that routes.go keeps a bare // hex:routes line. (2) swapi TODO gone; examples/bare-hex-app/README.md added in the swapi/wiki style. (3) Removed db/lua/lua_test.go's strings import + '_ = strings.Contains'; removed init/cmd.go's aiprovider import + '_ = aiprovider.Configs' (ai.toml is template-generated); ServeCommand() drops the unused *hex.App parameter (pre-1.0 source change, both call sites updated: init root.go.tmpl and swapi app/command/root.go). Evidence: overlay probes show the init test fails if the old Configure/TODO template or a marker-less routes.go returns; just bin scaffold (--web and --web --frontend ts) inspected and compiled after a temp replace + go mod tidy; hex make controller users wired above the marker; generated --web scaffold served /healthz and the new route; go test -race ./... 86 ok / 0 FAIL; just examples clean; gen-man produces no docs/man diff; gofmt/go vet clean. golangci-lint cannot typecheck locally (stdlib export-data version), so lint is deferred to CI.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: the init web-provider template and swapi's copy now tell one route story — routes live in app/provider/routes.go above // hex:routes, Configure is for server-level options — with a new black-box init test that enforces both the pointer and a bare marker line; added examples/bare-hex-app/README.md; removed the three named sentinels (db/lua strings sentinel, init aiprovider import hack, ServeCommand's unused app parameter). Why: every hex init --web project carried two contradictory route stories, and the sentinels were dead code. Verification: gofmt clean, go build, go vet, go test -race ./... (86 ok), just examples, gen-man no diff, temp scaffolds inspected/compiled and make controller wiring exercised. Risks: ServeCommand signature change is source-breaking for pre-1.0 consumer apps (all in-repo callers updated); web/provider package doc still says routes can be registered in Boot (pre-existing, non-blocking, tracked in review notes); other pre-existing sentinels outside the named three were left alone.
<!-- SECTION:FINAL_SUMMARY:END -->
