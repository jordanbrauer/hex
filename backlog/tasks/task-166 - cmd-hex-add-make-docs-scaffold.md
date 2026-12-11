---
id: TASK-166
title: 'cmd/hex: add make docs scaffold'
status: Done
assignee: []
created_date: '2026-12-11T20:02:00Z'
updated_date: '2026-12-11T22:30:00Z'
labels:
  - cli
  - docs
  - scaffolder
milestone: m-11
dependencies:
  - TASK-161
type: feature
ordinal: 166000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Consumer apps need the collocated docs source shape without hand-copying it. Add a `hex make docs` generator that emits docs/wiki/{content,theme,resources,package.json} and wires the docs artifact workflow after the docs layout is established.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex make docs emits the docs/wiki source layout with content, theme, resources, frontend config and a starter page.
- [x] #2 The generated docs source builds with the docs frontend and gen docs; no framework theme or assets are embedded.
- [x] #3 Marker wiring/config is idempotent and covered by generator tests.
- [x] #4 Help, examples and docs describe the command; gofmt/vet/build/race tests are green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add cmd/hex/app/command/make/docs with options, command, help, examples, generation and idempotent justfile/.gitignore wiring.
2. Add starter docs templates under infrastructure/embedfs/templates/docs (site.toml, starter page, minimal theme, Vite frontend, README) and register the make subcommand.
3. Add generator tests: scaffold tree, gen docs artifact build, refusal/dry-run, idempotent rerun and config wiring.
4. Update docs (make/gen references, docs guide), regenerate manpages, add an example usage.
5. Verify gofmt, vet, build, race, fresh temp scaffold + gen docs artifact, docs-site/example-site, man-check/lint; independent review; one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built `hex make docs` as a starter docs-source scaffolder, not a copy of hex's docs.

Key decisions:
- New cmd/hex/app/command/make/docs package + templates/docs embedfs tree. It emits docs/wiki/{content,theme,resources,package.json,vite.config.js,README.md}: one starter page, theme.toml tokens, nine page templates + header/footer partials, plain CSS/JS, and a Vite build writing ../../dist/wiki/assets. site.toml declares theme="../theme" and assets="../../../dist/wiki/assets", so `hex gen docs` and `--serve` need no flags.
- The starter is deliberately minimal: plain html/template + Vite only (no Tailwind/Alpine/htmx/FlexSearch), one page, no theme/assets dir. The generated site depends on no framework theme/content/assets; everything is copied into docs/wiki and owned by hand.
- Theme templates are copied verbatim through a new generator Service.Copy (repo.Read + writeFile) because they are html/template sources for the site engine; RenderFile would evaluate their actions as generator templates. Domain tests cover verbatim copy and refusal.
- Wiring is config, not a Go marker: AppendJustfile appends one managed `# hex:docs recipes` block (docs-install/docs-fe/docs-build/docs-serve) to an existing justfile; AppendGitignore merges node_modules/, pnpm-debug.log, /dist/. Both are presence-checked and idempotent. A conflicting docs-* recipe is refused before any file is written (plain, @quiet, parameterized, dependency headers; imported justfiles are documented as out of scope). A missing justfile is left alone; a missing .gitignore is created.
- Title/project name are validated against quotes/backslashes/control characters before writing because they land in quoted TOML/JSON/YAML; the title defaults to the humanized module name and --title overrides it. All targets are preflighted before the first write.
- Wired into the make group; long.md/example.sh, hex(1), CLI references, the docs guide, README and markers.md updated.

Evidence:
- gofmt -l . empty; go build ./...; go vet ./...; go test -race ./... all green.
- go test -race ./cmd/hex/app/command/make/docs/... ./cmd/hex/domain/generator/... green; TestGenMan/TestRoot green; just lint 0 issues (fmt/lua/man checks clean after staging).
- Fresh temp project (module github.com/acme/acme): `hex make docs` -> 19 files + justfile/.gitignore wiring; second run refuses before writing; --force rerun byte-identical with no duplicate recipe/ignore lines; pnpm install + pnpm run build -> dist/wiki/assets/{css/app.css,js/app.js}; `hex gen docs` -> index, 404, start/, start/overview/, tags, tag/start, lexicon, stats, search, search-index.json, graph.json with assets preserved; `gen docs --serve` returned 200 for /, /start/overview, /tags, /tag/start, /lexicon, /stats, /search?q=Welcome and /assets/*.
- just docs-site and just example-site green.
- Review: round 1 4/4 ACs PASS, no blocking; round 2 4/4 ACs PASS but one blocking finding on justfile recipe detection (@quiet/parameterized/imported). Fixed plain/@quiet/parameterized/dependency cases and documented imported-file scope; the repro shapes are now covered by tests. A third review round was not run because the skill caps at two.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added `hex make docs`, which scaffolds docs/wiki (site.toml, one starter page, a minimal theme.toml + nine page templates + partials, plain CSS/JS, Vite config, README) and wires docs-install/docs-fe/docs-build/docs-serve into an existing justfile plus docs outputs into .gitignore. Added generator.Service.Copy for verbatim scaffold assets, wired the command into the make group, and documented it in hex(1), the CLI references, the docs guide, README and the generator marker reference.
Why: consumer apps need the collocated docs source shape without hand-copying it, and `hex gen docs` should build the scaffold without a framework-provided theme or content (doc-10; decision-11/ADR-0023).
Verification: gofmt/build/vet/race green; docs/generator command tests green; just lint 0 issues; a fresh scaffold's frontend build writes dist/wiki/assets and gen docs produces the complete dist/wiki while preserving assets; gen docs --serve routes 200; just docs-site and just example-site green.
Risks: the justfile conflict check reads the project's own justfile (imported recipes are reported by just); the starter ships no lockfile, so the app runs pnpm install once and commits it.
<!-- SECTION:FINAL_SUMMARY:END -->
