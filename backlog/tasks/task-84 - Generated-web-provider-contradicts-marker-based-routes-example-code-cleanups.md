---
id: TASK-84
title: Generated web provider contradicts marker-based routes; example/code cleanups
status: To Do
assignee: []
created_date: '2026-12-06T19:21:00Z'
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
- [ ] #1 Generated web scaffold has one consistent route story; init tests updated.
- [ ] #2 swapi TODO removed; bare-hex-app README added.
- [ ] #3 The three sentinels removed (or justified).
<!-- AC:END -->
