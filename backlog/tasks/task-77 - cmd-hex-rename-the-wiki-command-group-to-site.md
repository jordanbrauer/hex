---
id: TASK-77
title: 'cmd/hex: rename the wiki command group to site'
status: To Do
assignee: []
created_date: '2026-12-05T20:21:00Z'
updated_date: '2026-12-05T20:31:00Z'
labels:
  - chore
  - cli
milestone: m-3
dependencies: []
ordinal: 77000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Owner call (decision-13, accepted): full rename + framework-level token prefix.

1) Rename the Go package: git mv wiki/ site/; package clauses, imports, doc comments, test packages (site_test), subpackage paths (site/theme, site/render, site/provider, site/lua, site/lua/provider, site/enrich). Keep the Site type name.
2) Rename the CLI group: cmd/hex/app/command/wiki → .../site (package site), root.go wiring/import name, command Use/Short, per-command long.md + example.sh; regenerate manpages (go run ./cmd/hex gen-man, commit docs/man). No `hex wiki` alias.
3) Provider: default bindings wiki/wiki.renderer/wiki.blocks → site/site.renderer/site.blocks; namespace default wiki → site; embedded config files wiki.toml/cue → site.toml/cue; FLATTEN the [site] section: top-level title, description, github_url beside [[sections]]/[markdown]/[search]. Update the config struct accordingly.
4) Content projects: docs/wiki/content/wiki.toml → site.toml (flattened) and examples/wiki/content/wiki.toml → site.toml; update READMEs.
5) Design tokens: --wiki-* → --hex-* in Tokens.CSS(), theme docs, the Tailwind @theme bridge and default token block in docs/wiki + examples/wiki app.css, and every var() reference; update any test assertions that grep --wiki-.
6) Update every user-facing reference: README, CONTRIBUTING, AGENTS.md, .agents/skills (ship-backlog-task mentions wiki paths/just docs-site), justfile recipes (docs-site/docs-serve use ./hex site ...), docs/wiki + example READMEs, CI comments. Add a one-line package-rename note to ADR-0022/0023 (bodies otherwise unchanged, they are history).
7) Keep feature vocabulary: wikilink/backlinks/[[…]]/.hex/command stay. Do not touch historical backlog docs/decisions text.

Verification: gofmt -l ., go build ./..., go vet ./..., go test -race ./... (all 80+ packages), both npm builds, gen-man clean, ./hex site serve/build smoke (docs + example), and greps proving no live references to `hex wiki`, `wiki.toml`, `--wiki-`, `wiki/provider`, `hex/wiki` remain outside historical backlog/ADR text. Black-box tests only; update asserting tests. golangci-lint is absent — lint deferred to CI.
<!-- SECTION:DESCRIPTION:END -->
