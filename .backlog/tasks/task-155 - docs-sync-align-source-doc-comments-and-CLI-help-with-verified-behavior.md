---
id: TASK-155
title: 'docs-sync: align source doc comments and CLI help with verified behavior'
status: Done
assignee: []
created_date: '2026-12-08T19:33:00Z'
updated_date: '2026-12-08T19:51:00Z'
labels:
  - docs
  - adr
milestone: m-10
dependencies: []
ordinal: 155000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Follow-up from m-9 docs QA (TASK-152 notes). Documentation-only changes inside the code tree: verify each claim against source/tests/probes, then correct the comment/help text and regenerate generated docs. No behavior changes.

Items: `webtest/bdd` once-per-scenario/client and unimplemented-step claims; `telemetry.Options.Exporter` stdout-default comment; `web/provider/serve.go` deferred-shutdown help; `web.Options` CORS/health comments; `view.Names` sorted claim; `httpx` package doc (Retry-After/request idempotent-only); stale `disk/disk.go`, `cron/cron.go`, `cron/provider` comments; `ai/tool.go`, `site/domain.go`; `lua/provider/config/repl.toml` "Teal by default" + `--mode` help; `hex make domain` template comment promising `// hex:repl` wiring. Add a short rename note to ADR-0026 for the `gen-lua` → `gen lua` spelling (do not rewrite its substance). Leave real behavior bugs to TASK-156/TASK-157.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Every listed comment/help/ADR/template item is verified against source/tests and corrected; no production behavior changes.
- [x] #2 Generated artifacts stay in sync: `just man-check`, `just lua-check`, and `gen man`/`gen lua` produce no unintended drift.
- [x] #3 No stale claims remain for the listed items; source-doc drift discovered beyond the list is recorded, not silently fixed.
- [x] #4 gofmt/build/vet/test-race and just docs-site/lint stay green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Verify each listed claim against source, tests and probes (bdd client lifecycle + post-form step, telemetry zero value, serve/Exit shutdown, web CORS/health conventions, view.Names order, httpx retry/header claims, disk path/truncation/URL rules, cron robfig passthrough, ai tool errors, site Tag.Slug, REPL modes/default, scaffold // hex:repl comment).
2. Correct comment/help/template prose only (no behavior changes); add the ADR-0026 rename note; record extra source-doc drift found (disk/path.go, web package doc, site Flags.Draft, httpx Options.RetryOn, disk URL).
3. Regenerate docs/man (and Teal stubs if needed) and confirm man-check/lua-check see no unintended drift.
4. Gates: gofmt -l, go build, go vet, go test -race, just docs-site, just lua-check, just man-check, GOTOOLCHAIN=go1.26.11 just lint; then independent reviewer.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Verification notes so far (probes): bdd factory called 1x for a 2-scenario suite (temporary MapFS probe); 'When I post form to' fails with 'cannot find step definition for step: When I post form to "/login":' (temporary probe); disk.CleanPath: 'a/./b'->'a/b', '.'->'.', 'a/../b'/''/'/a' -> ErrInvalidPath; disk/local Writer opens with O_TRUNC (truncates at open, not Close); disk/local.URL returns ErrNotSupported without URLPrefix and prefix+path with one (TestURL_*); os.Exit(0) skips a deferred shutdown (tiny probe + a scaffold-shaped probe app with a Shutdown-printing provider printed nothing on exit); robfig cron.New defaults location to time.Local and hex exposes only WithSeconds; fantasy NewAgentTool handler errors abort the turn (TASK-140 finding, docs/reference/ai.md); site build slugifies tag slugs and never filters on Flags.Draft. Extra source-doc drift found and fixed (beyond the ticket list, same claims families): disk/path.go cleanPath "." claim, disk.Disk.URL file:// claim, web package doc listing CORS as pre-wired, web.Options zero-value "full middleware stack", site.Flags.Draft "unpublished" implying exclusion, httpx.Options.RetryOn "idempotent methods only", telemetry const comments "Default for dev"/"Production default". Wiki consequences updated because the source drift they described no longer exists: reference/webtest/bdd.md (package-doc sentences), reference/cli/overview.md (flag help text parenthetical), reference/web.md (ServeCommand deferred-shutdown sentence).

Review round 1 (independent subagent): AC1/AC2/AC4 PASS; AC3 FAIL on two accuracy defects plus bookkeeping. Fixed: (B1) disk/local/local.go Writer doc repeated the wrong truncation timing ('Close truncates') -> truncates at open via O_CREATE|O_TRUNC; (B2) lua/provider/repl.go module list made the enumeration complete (config/env/events/log from lua/provider; db/cache/queue/policy/disk/i18n/ai/search/site from their own providers); (B3) same-family REPL drift corrected and recorded: lua/repl/repl.go Options.Mode/ModeTeal comments and package doc, lua/provider/provider.go Configs() mode list, examples/swapi/config/repl.toml old 'Teal by default / teal|lua' block; plus docs/wiki/content/reference/cli/overview.md unknown-mode wording (an unknown --mode is ignored, so the next precedence source wins). Re-ran gofmt/build/vet/test -race, man-check, lua-check, just docs-site and GOTOOLCHAIN=go1.26.11 just lint: all green. Noted, not fixed (cross-cutting docs/skills, may change with TASK-156): AGENTS.md, .agents/skills/add-generator/references/markers.md and init/AGENTS.md.tmpl still present // hex:repl as a generator-wired marker list entry though no generator writes to it yet.

Review round 2 (fresh independent subagent, same brief): AC1/AC2/AC4 PASS, items 1-11 PASS, all round-1 fixes PASS except one residual in a comment six lines above a fixed docstring. Fixed it: lua/repl/repl.go package doc no longer claims the CLI has a 'bare' Lua environment and no longer names a non-existent 'ai/agent' module (list now db/cache/config/disk/env/events/i18n/log/policy/queue/search/site/ai). Also applied the round-2 nits: web.Options zero-value wording (CORS/compression opt-in, no Disable* set), lua/provider/repl.go resolveMode comment aligned to 'Teal code fallback', and docs/man/hex.7.md's hand-authored // hex:repl entry now says the marker is reserved (no generator writes to it yet). Round-2 verdict listed only that one blocking comment; per the skill's two-round cap no third review was run. Re-ran the full gate after the fixes: gofmt clean, go build, go vet, go test -race ./... (100 packages), just docs-site, just man-check, just lua-check, GOTOOLCHAIN=go1.26.11 just lint (golangci-lint 2.15.0, 0 issues). Final artifacts: gen man rewrites only docs/man/hex.1.md with the intended repl help change; gen lua rewrites the 13 stubs byte-identically. Still recorded, not fixed (docs/skills marker lists; may change with TASK-156): AGENTS.md:132, .agents/skills/add-generator/references/markers.md:9, cmd/hex/infrastructure/embedfs/templates/init/AGENTS.md.tmpl:52 present // hex:repl in the generator-wired marker list although no generator writes to it yet.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Corrected every source doc comment, CLI help string, template comment, ADR note and affected wiki sentence the m-9 docs QA flagged, so the prose now matches verified behaviour.

Changed: webtest/bdd (client is once per suite, not per scenario; removed the unregistered POST-form example; states no body/JS steps); telemetry.Options.Exporter (zero value is ExporterNone); web/provider serve doc+Long (RunE does not drain; os.Exit skips deferred Shutdown); web.Options CORS opt-in and ""/"-" health conventions (+ package doc); view.Names order; httpx package doc and RetryOn (no Retry-After, no request-ID, retries are not idempotent-only); disk path rules/ErrInvalidPath/Writer truncation/URL (+ disk/path.go and disk/local.go); cron New (no WithRobfigOption; timezone time.Local) and cron/provider orphaned ShutdownTimeout comment; ai.NewTool handler errors are critical (IsError is the recoverable path); site Tag.Slug is the slug and Draft does not hide; lua/provider repl.toml/scaffold+swapi config/Configs()/--mode help and repl docs (three modes, fennel scaffold default, Teal code fallback); // hex:repl template+swapi comment no longer promises generator wiring (docs/man/hex.7.md reserved note); ADR-0026 short gen-lua -> gen lua naming note (substance untouched). Three wiki sentences that described the now-fixed drift were updated.

Why: m-9 docs QA (TASK-152 notes) recorded these source-side contradictions; TASK-155 aligns prose only, leaving real bugs to TASK-156/TASK-157.

Verification: probes (bdd factory 1 call for 2 scenarios; POST-form step fails as documented; disk CleanPath/Writer/URL; os.Exit+defer probe incl. scaffold-shaped app; robfig time.Local; fantasy tool-error semantics); gofmt clean, go build, go vet, go test -race ./... (100 packages), just docs-site, just man-check, just lua-check, GOTOOLCHAIN=go1.26.11 just lint (golangci-lint 2.15.0, 0 issues); gen man only the intended hex.1 repl help change, gen lua byte-identical. Independent review: two rounds, after fixes AC1-AC4 PASS and 0 open blocking findings on the listed items.

Risks: comment/help strings are now tied to current behaviour, so TASK-156 (scaffold main shutdown, repl default/help) and any generator wiring of // hex:repl will need these lines revisited; the marker-list docs (AGENTS.md, add-generator markers.md, init AGENTS template) still imply // hex:repl is generator-wired and are recorded, not changed.
<!-- SECTION:FINAL_SUMMARY:END -->
