---
id: TASK-77
title: 'cmd/hex: rename the wiki command group to site'
status: Done
assignee: []
created_date: '2026-12-05T20:21:00Z'
updated_date: '2026-12-05T20:40:00Z'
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

Verification: gofmt -l ., go build ./..., go vet ./..., go test -race ./... (all 80+ packages), both npm builds, gen-man clean, ./hex site serve/build smoke (docs + example), and greps proving no live references to `hex wiki`, `wiki.toml`, `--wiki-`, `wiki/provider`, `hex/wiki` remain outside historical .backlog/ADR text. Black-box tests only; update asserting tests. golangci-lint is absent — lint deferred to CI.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. git mv wiki site; package clauses site/site_test, imports, doc comments, subpackages; rename wiki.go -> options.go; go build/vet/test slices.
2. git mv cmd/hex/app/command/wiki -> .../site (package site), root wiring, Use "site", long.md/example.sh, gen-man + docs/man.
3. Provider: bindings site/site.renderer/site.blocks, namespace site, embedded site.toml/site.cue, flatten [site] section in config struct + fixtures.
4. Content projects: docs/wiki + examples/wiki content/wiki.toml -> site.toml (flattened), READMEs.
5. Design tokens --wiki-* -> --hex-*: Tokens.CSS(), theme docs, Tailwind bridge + default block + every var() in both app.css, test assertions.
6. Sweep user-facing refs (README, CONTRIBUTING, AGENTS.md, CONTEXT.md, .agents/skills, justfile, docs/wiki + example READMEs, CI comments, .gitignore) + one-line rename note in ADR-0022/0023.
7. Verify: gofmt -l ., go build, go vet, go test -race, npm builds both sites (assert --hex-color-bg in built CSS, no --wiki-), just bin + ./hex site build docs + example, gen-man clean, final greps; review; commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Slice 1 done: git mv wiki site (wiki.go -> options.go); package clauses site/site_test; imports/docs swept; subpackages site/{theme,render,provider,lua,lua/provider,enrich}. Lua module renamed require("site")/site.block so the module name matches the package (not in decision-13 keep-list; noted as a call).
Slice 2 done: git mv cmd/hex/app/command/wiki -> .../site, Use "site", root wiring sitecmd, long.md/example.sh rewritten, manpages regenerated (gen-man idempotent).
Slice 3 done: bindings site/site.renderer/site.blocks, namespace default "site", embedded site.toml/site.cue, [site] section flattened in siteConfig + sitecfg.SiteFile + provider fixture; generated serve config emits top-level title/description.
Slice 4 done: docs/wiki/content/site.toml + examples/wiki/content/site.toml flattened, READMEs updated.
Slice 5 done: --wiki-* -> --hex-* in Tokens.CSS, both app.css Tailwind bridges/default blocks, every var()/max-w-(--hex-max-width) reference; --radius-wiki/rounded-wiki -> --radius-hex/rounded-hex; theme testdata assertions updated. Both npm builds verified: --hex-color-bg present, zero --wiki- in built CSS.
Slice 6 done: README, AGENTS.md, justfile, .github/release.yml, .gitignore, .agents/skills (ship-backlog-task/drive-backlog-run), docs/wiki + examples/wiki READMEs/content, ADR-0022/0023 rename note only. Client theme storage key wiki-theme -> hex-theme for consistency with framework tokens.
Deliberately NOT renamed: MCP tool name search_wiki (named in frozen ADR-0021; no decision asked for it), feature vocabulary (wikilink/backlinks/[[...]]), docs/wiki + examples/wiki directory names, examples/wiki content title "hex wiki demo", fixture asset placeholders wiki.css/wiki.js.

Review round 1 (fresh general-purpose subagent): 7/7 contract items PASS, 0 blocking findings; 7 non-blocking nits, all fixed: doc comment "Wiki's" -> "The site's", TestProvider_blocksExtensionComposesWithSiteBuild, dropped unforced sitecmd import alias, provider test now asserts Site().Info().Title == "Test Docs" (flattened-config regression), dogfood test also asserts ADR-0022 body substance ("ported zine core"), .gitignore comment/dead globs cleaned, docs/wiki README tree line.
Final evidence: gofmt -l . clean; go build ./... ; go vet ./... ; go test -race ./... -> 83 ok / 0 FAIL; both npm ci && npm run build pass, built public/css/app.css has --hex-color-bg=1 and --wiki-=0 and emits rounded-hex{border-radius:var(--radius-hex)} / max-w-\(--hex-max-width\); go run ./cmd/hex gen-man idempotent (checksums stable, docs/man/hex.1.md regenerated); ./hex site build against docs/wiki and examples/wiki render pages and copy assets with inline :root{--hex-*}; ./hex site serve --dev returns 200 for /, /repl, /search-index.json; ./hex wiki -> unknown command; greps: 18 allowed hits (ADR bodies + rename notes, "hex wiki demo" content titles, dogfood assertion), 0 hits for require("wiki")/wiki-theme/wiki.cue/wiki.blocks/wiki.renderer. golangci-lint absent -> lint deferred to CI (just check not run).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Renamed the documentation generator from hex/wiki to hex/site end to end, per decision-13: package wiki->site (subpackages theme/render/provider/lua/lua-provider/enrich, tests site_test, Site type kept), CLI group `hex wiki`->`hex site` with no alias and regenerated manpages, container bindings wiki*->site*, config namespace+files wiki.toml/cue->site.toml/cue with the [site] table flattened (title/description/github_url beside [[sections]]/[markdown]/[search]) across the provider struct, sitecfg SiteFile, generated serve config, embedded defaults and both content projects; design tokens --wiki-*->--hex-* (plus --radius-wiki/rounded-wiki->--radius-hex/rounded-hex) in Tokens.CSS, both Tailwind bridges/default blocks, every var() and the token tests; user-facing refs swept (README, AGENTS.md, justfile, CI comments, .agents/skills, both site READMEs/content) and one-line rename notes added to ADR-0022/0023.

Why: "wiki" described the engine, not the general site/docs CLI; framework-level --hex-* tokens stop site-naming the design system. Ordered before TASK-57/71/73 so manpages and help text regenerate once.

Verification: gofmt clean, go build, go vet, go test -race (83 packages, 0 failures), both npm builds with --hex-/--wiki- assertions on built CSS, gen-man idempotent, ./hex site build+serve smoke on docs and example sites, and greps showing no live wiki references outside historical ADR/backlog text.

Risks: breaking pre-1.0 rename for consumers of hex/wiki, the `wiki`/`wiki.renderer`/`wiki.blocks` bindings, the [site] config shape and the Lua module name (require("site")); the MCP tool name search_wiki was intentionally kept because frozen ADR-0021 names it. Deliberate: docs/wiki and examples/wiki directory names and the example content title "hex wiki demo" stay.
<!-- SECTION:FINAL_SUMMARY:END -->
