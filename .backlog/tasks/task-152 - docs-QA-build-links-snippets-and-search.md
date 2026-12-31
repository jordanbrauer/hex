---
id: TASK-152
title: 'docs: QA — build, links, snippets and search'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T19:22:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
  - TASK-132
  - TASK-133
  - TASK-134
  - TASK-135
  - TASK-136
  - TASK-137
  - TASK-138
  - TASK-139
  - TASK-140
  - TASK-141
  - TASK-142
  - TASK-143
  - TASK-144
  - TASK-145
  - TASK-146
  - TASK-147
  - TASK-148
  - TASK-149
  - TASK-150
  - TASK-151
ordinal: 152000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Final documentation QA once the reference/guides batches land: run `just docs-site`, check graph dead links/stats, verify every page is in the search index and reachable from nav, check aliases/redirects, compile/run representative snippets, scan for stale command/config/reference names, and fix or file follow-ups. Also confirm the docs remain honest pre-1.0 and that no README/manpage canonical links were changed yet (hosting later).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 just docs-site passes and the promised build outputs exist; dead links reported by site stats are zero or explicitly triaged.
- [x] #2 Every new page is reachable from a section index and present in search/graph; aliases work.
- [x] #3 Representative commands/snippets from the guides compile/run; stale spellings (gen-man/gen-lua, agent, old config keys) are gone.
- [x] #4 Final report lists any remaining gaps/follow-ups; no README/manpage link changes.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Build and inspect the site: just docs-site, section-index reachability, search-index/graph membership, alias resolution, dead/red link crawl.
2. Sweep pages for stale facts against source (gen-man/gen-lua, agent, old keys/paths, removed pages) and fix the drift notes on TASK-145 (reference/db MigrateSteps) and TASK-147 (reference/disk embedded defaults); other source-side drift recorded, not fixed.
3. Verify representative commands/snippets: scaffold + generators + serve/curl, testing-guide harness, guide programs against documented output, gen man/lua, site build/serve, alias build.
4. Re-run gates (docs-site, lua-check, man-check, gofmt, build, vet, test -race) and write the report in the ticket.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Docs QA sweep completed (docs-only diff: 5 content pages + this ticket). Evidence:

1) Build/links/stats: `just docs-site` exit 0; assert-site outputs all exist (index.html, search-index.json, graph.json, assets/css/app.css, assets/js/app.js, stats/index.html). Site stats: 59 entries, 42 tags, 379 links, 0 red links. Own crawler over every built HTML file: 0 rendered `wikilink--missing` spans, 0 dead internal hrefs. Served `hex site serve` returns 200 for /, /search, /search?q=…, /api/graph, /search-index.json and 404 for the retired /welcome, /repl, /hooks (documented as intentional until redirect support, TASK-154).

2) Reachability/search/graph/aliases: all 59 content pages appear in their section index.html, in search-index.json `docs[].id`, and in graph.json nodes (the 60th node is the /stats route). Every graph node has >=1 inbound wikilink (before this pass /reference/retry and /reference/style-guide had none; inbound links added from reference/httpx.md and guides/build-and-style-a-docs-site.md). Alias resolution proved two ways: `[[Provider]]` resolves to /reference/provider (title "Providers") in the real corpus, and a throwaway 2-page site linked via two aliases resolved to the right href with graph edges, while the alias URL itself 404s (aliases are linkable names, not redirects — as the style guide states).

3) Stale facts: `gen-man`/`gen-lua`, `hex agent`, `hex.toml`, and old URL links are absent from docs/wiki/content (the repo-wide rename test TestRepo_hasNoStaleGeneratorCommandReferences also passes). Fixed two reference/guide contradictions recorded on earlier tickets and three smaller drift items: (a) reference/db.md now says MigrateSteps errors when a step runs past either end (`sqlite: migrate steps 1: file does not exist`, `sqlite: migrate steps -3: limit 2 short`) instead of claiming a nil no-op — reproduced against db/sqlite + db/postgres; (b) reference/disk.md now qualifies the "no disks"/"several disks, no default" errors with the embedded diskprovider.Configs() merge (default = "local", [disks.local]) and uses the merged-set message ([local media uploads]) — reproduced by registering the real provider over merged sources; (c) style guide: stale `hex.toml` replaced with `app.toml`, placeholder-pages sentence refreshed; (d) `[[Retry]]`/`[[Docs style guide]]` links close the two orphan pages. Style guide remains consistent with the corpus (single-column 46rem layout, guide header/TOC/backlinks verified in the rendered pages; callouts, chroma highlighting, verified pills render; section nav wraps for mobile; empty concepts section shows the theme’s "Coming soon" state).

4) Snippets/commands: extracted all 91 package-declaring Go fences from the corpus into a scratch module (`replace github.com/jordanbrauer/hex =>` checkout). 66 compile as-is; the 25 failures are only guide-local imports (example.com/<app>/…) or `//go:embed` fixture dirs, never hex API drift. Ran 47 documented Go-program/text-block pairs: 30+ exact matches; remaining diffs are timestamps, random trace IDs, stdout/stderr interleaving, or missing fixture dirs. Re-ran against the repo-built ./hex in temp dirs: `hex init` transcripts/layout, web scaffold serve (/healthz 200, JSON 404 root before routes, /notes Notes.Index after make controller, /js/app.js 200, `just install-fe`/`build-fe` output incl. tailwind v4.3.5, /css/app.css 200), `hex make migration` pair, `hex make command --group` transcript and its documented dry-run failure, `hex publish web` refusal + `--all --dry-run` + unknown-component list, `hex gen man` (hex.1/hex.3) and `hex gen lua` (13 stubs), `hex site build` silent + output tree + alias build, `hex site serve` silent start. The testing guide’s full harness (domain/note, app/app.go, app/provider/web.go, app_test.go, acceptance_test.go, embedded feature) reproduces from the page and passes `go test -race -count=1 ./...`.

Gates: `just docs-site`, `just lint` (fmt-check + lua-check + man-check + golangci-lint 0 issues), `gofmt -l .` empty, `go build ./...`, `go vet ./...`, `go test -race ./...` (100 packages ok). No README/manpage/theme/Go changes; no engine features.

Review: two independent subagent rounds. Round 1: AC1–AC4 PASS, one blocking accuracy finding in the new disk text (the merged-set error names `local`) plus two nits; all fixed. Round 2: no blocking findings, all four ACs PASS, ready to commit.

Source-doc drift recorded for a later docs-sync pass (NOT changed here — no production code in this ticket):
- webtest/bdd/bdd.go package doc says the Client factory runs ONCE PER SCENARIO; code, reference/webtest/bdd.md and the testing guide build one client per suite.
- telemetry/telemetry.go Options.Exporter comment says "Defaults to ExporterStdout"; ExporterNone is the zero value (the reference page documents the trap; the provider maps config to stdout).
- web/provider/serve.go Long help and ServeCommand comment say a deferred Shutdown drains the server; the scaffold’s main calls os.Exit after Execute, so defers never run (docs document the trap; the help text does not).
- web.Options comments claim CORS defaults true and `""` disables the health route; behaviour is the opposite/false (per TASK-136).
- view.Names docstring says the result is sorted; it is not. httpx package doc claims Retry-After handling, a request-ID header, and idempotent-only retries — none are true (per TASK-136).
- disk/disk.go path rules + Writer truncation timing, cron/cron.go’s non-existent WithRobfigOption, cron/provider’s orphaned ShutdownTimeout comment (per TASK-137).
- ai/tool.go and site/domain.go doc comments contradict behaviour (per TASK-140).
- lua/provider/config/repl.toml comment says "Teal by default" while the value is fennel; lua/provider/repl.go --mode help lists only teal|lua though fennel/fnl are accepted (per TASK-139).
- docs/adr/0026-lua-binding-descriptors.md still spells the CLI command `gen-lua`; the command is `hex gen lua`. (Reviewer finding; ADRs are historical, so left alone.)
- Static export bug: `hex site build` writes search/index.html filtering d.t/d.d/d.x/d.g, but search-index.json emits id/url/title/summary/aliases/tags/infobox/body — the exported /search/ page always says "No results". `hex site serve` search and the docs theme’s ⌘K palette (FlexSearch over the same index) work. Needs an engine ticket; the build-and-style guide only claims the page reads the index, which is true.
- Generator robustness observed during QA: `hex make command user:list` (invalid Go identifier) writes unparseable Go, which then breaks later marker wiring ("format after import wiring: missing , in argument list"). No docs claim contradicted; candidate follow-up.\n- Still true by design: concepts/ is empty and the theme renders its "Coming soon" empty state; retired URLs 404 until TASK-154.\n\nNo README or docs/man canonical-link changes; manpages still regenerate byte-identical.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
QA’d the completed docs corpus and fixed the contradictions QA found.

Changed (docs/wiki/content only): reference/db.md (MigrateSteps errors past either end instead of returning nil — reproduced against db/sqlite/db/postgres); reference/disk.md (embedded diskprovider.Configs() merge now qualifies the no-disks/multi-disks errors, merged-set message `[local media uploads]`, merged-namespace default rules); reference/style-guide.md (stale `hex.toml` → `app.toml`, refreshed placeholder-page sentence); reference/httpx.md + guides/build-and-style-a-docs-site.md (inbound links to the two previously orphaned pages, Retry and Docs style guide). Ticket updated with the report and the source-drift list.

Why: TASK-145 and TASK-147 left explicit contradictions on those reference pages, and the corpus had two orphan pages and a stale config filename.

Verification: just docs-site exit 0 (59 entries, 42 tags, 379 links, 0 red links; 0 rendered missing wikilinks; 0 dead internal hrefs; all 59 pages in section indexes, search-index.json and graph.json; aliases resolve, alias URLs 404 as designed); 91 Go fences extracted (66 compile, failures only app-local imports/embed fixtures), 47 documented program/output pairs run (30+ exact, rest timestamps/IDs/stderr/fixtures), full testing-guide harness passes go test -race, and every re-runnable CLI transcript (init/make/gen/publish/site build/serve) matches in temp dirs with the repo-built ./hex. Gates: just lint 0 issues, gofmt clean, go build, go vet, go test -race (100 packages).

Risks: source-doc drift is recorded, not fixed (list in notes) — notably the static export’s /search/ page field mismatch and stale Go doc comments; concepts/ is still an empty section by design; retired URLs stay 404 until TASK-154. No README/manpage/theme/production changes.
<!-- SECTION:FINAL_SUMMARY:END -->
